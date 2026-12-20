// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"strings"
)

// Selection is a (start, end) range of TextView positions. Positions
// are (line, col) pairs in rune coordinates -- same model the TextView
// cursor uses. Start <= End in canonical order; SelectionRange
// normalises any (anchor, cursor) pair the caller hands it.
//
// Selection is pure data; the TextView holds one + uses it to drive
// painting + range-delete + clipboard ops.
type Selection struct {
	StartLine, StartCol int
	EndLine, EndCol     int
}

// IsEmpty reports whether the selection covers zero characters.
func (s Selection) IsEmpty() bool {
	return s.StartLine == s.EndLine && s.StartCol == s.EndCol
}

// Decoration is a remote co-editor's presence in a shared buffer: their caret
// and (optional) selection, painted in the co-editor's own colour with a small
// name tag, so a collaborative editorview shows who is editing where. The host
// (e.g. a CRDT-backed editor like loom) supplies one Decoration per active
// co-editor via TextView.Decorations; the same list feeds a "co-editors" combo.
// It is pure data — the TextView only paints it, never mutates it.
type Decoration struct {
	// Label is the co-editor's name, shown as a tag beside their caret.
	Label string
	// Color is the co-editor's colour: caret, name tag, and (tinted) the
	// selection band. Alpha is applied to the band automatically.
	Color RGBA
	// CursorLine, CursorCol place the co-editor's caret (rune coordinates).
	CursorLine, CursorCol int
	// Selection is the co-editor's highlighted range; an empty Selection
	// (Start == End) paints just the caret with no band.
	Selection Selection
}

// SelectionRange returns a canonical Selection from an anchor + a
// cursor: whichever pair is "earlier" in document order becomes the
// start.
func SelectionRange(anchorLine, anchorCol, cursorLine, cursorCol int) Selection {
	if anchorLine < cursorLine || (anchorLine == cursorLine && anchorCol <= cursorCol) {
		return Selection{anchorLine, anchorCol, cursorLine, cursorCol}
	}
	return Selection{cursorLine, cursorCol, anchorLine, anchorCol}
}

// SelectionText returns the substring covered by sel in lines (a
// TextView's Lines slice). Empty selection returns "".
func SelectionText(lines []string, sel Selection) string {
	if sel.IsEmpty() {
		return ""
	}
	if sel.StartLine == sel.EndLine {
		runes := []rune(lines[sel.StartLine])
		if sel.EndCol > len(runes) {
			sel.EndCol = len(runes)
		}
		return string(runes[sel.StartCol:sel.EndCol])
	}
	var b strings.Builder
	first := []rune(lines[sel.StartLine])
	b.WriteString(string(first[sel.StartCol:]))
	b.WriteByte('\n')
	for li := sel.StartLine + 1; li < sel.EndLine; li++ {
		b.WriteString(lines[li])
		b.WriteByte('\n')
	}
	last := []rune(lines[sel.EndLine])
	if sel.EndCol > len(last) {
		sel.EndCol = len(last)
	}
	b.WriteString(string(last[:sel.EndCol]))
	return b.String()
}

// DeleteSelection removes the selected range from lines + returns
// the new lines slice. The result always has at least one line (an
// empty line at minimum).
func DeleteSelection(lines []string, sel Selection) []string {
	if sel.IsEmpty() {
		return lines
	}
	first := []rune(lines[sel.StartLine])
	last := []rune(lines[sel.EndLine])
	if sel.EndCol > len(last) {
		sel.EndCol = len(last)
	}
	merged := string(first[:sel.StartCol]) + string(last[sel.EndCol:])
	out := make([]string, 0, len(lines)-(sel.EndLine-sel.StartLine))
	out = append(out, lines[:sel.StartLine]...)
	out = append(out, merged)
	out = append(out, lines[sel.EndLine+1:]...)
	return out
}

// --- TextView selection API ----------------------------------------------

// HasSelection reports whether the TextView's selection covers > 0
// characters of the text. A selection lying wholly outside it covers none, so
// this agrees with SelectionText and DeleteSelection.
func (t *TextView) HasSelection() bool { return !t.clampedSel(t.Selection().Get()).IsEmpty() }

// SelectionText returns the selected substring, or "". A selection that reaches
// outside the text gives the part inside it.
func (t *TextView) SelectionText() string {
	return SelectionText(t.lines, t.clampedSel(t.Selection().Get()))
}

// ClearSelection collapses the selection to (CursorLine, CursorCol).
func (t *TextView) ClearSelection() {
	cl, cc := t.CursorLine().Get(), t.CursorCol().Get()
	t.Selection().Set(Selection{cl, cc, cl, cc})
}

// SetSelection records a new (start, end) selection without moving
// the cursor.
func (t *TextView) SetSelection(sel Selection) { t.Selection().Set(sel) }

// SelectAll selects the entire buffer + parks the cursor at its end. When a
// caret subscriber replaces the text meanwhile, the selection still covers the
// new text, but the caret may stay on an earlier line of it.
func (t *TextView) SelectAll() {
	n := len(t.lines)
	if n == 0 {
		return
	}
	// A subscriber of any of the three may replace the text, so each step measures
	// the text as it is by then, and the selection, whose clamp needs no caret,
	// comes last.
	t.CursorLine().Set(n - 1)
	_, col := t.clampedPos(t.CursorLine().Get(), math.MaxInt)
	t.CursorCol().Set(col)
	t.Selection().Set(t.clampedSel(Selection{0, 0, math.MaxInt, 0}))
}

// DeleteSelection removes the selected text + parks the cursor at
// the deletion point. No-op when the selection is empty.
func (t *TextView) DeleteSelection() {
	sel := t.clampedSel(t.Selection().Get())
	if sel.IsEmpty() || t.Disabled().Get() {
		return
	}
	t.settleCaret() // Undo must not bring back a caret outside the text
	t.pushUndo()
	sel = t.clampedSel(sel) // both ran host code, which may have replaced the text
	t.lines = DeleteSelection(t.lines, sel)
	t.CursorLine().Set(sel.StartLine)
	t.CursorCol().Set(sel.StartCol)
	t.ClearSelection()
	t.sync()
}

// CopySelection returns the selected text and, when non-empty, writes
// it to the toolkit's global Clipboard (see clipboard.go) so it can
// be pasted into any other text widget. Leaves the buffer untouched.
// An empty selection is a no-op on the clipboard (mirrors a
// Ctrl+C-with-nothing-selected not clobbering whatever was copied
// before).
func (t *TextView) CopySelection() string {
	s := t.SelectionText()
	if s != "" {
		SetClipboardText(s)
	}
	return s
}

// CutSelection returns the selected text, writes it to the global
// Clipboard (when non-empty) + removes it from the buffer.
func (t *TextView) CutSelection() string {
	if t.Disabled().Get() {
		return "" // a cut edits: a Disabled view neither copies nor deletes
	}
	s := t.SelectionText()
	if s != "" {
		SetClipboardText(s)
	}
	t.DeleteSelection()
	return s
}

// Paste inserts text at the cursor (after first deleting the
// selection if any). "\n" splits lines. The whole operation --
// selection removal + insertion -- is a single undo step. Callers
// that want to paste the toolkit's global Clipboard contents pass
// ClipboardText() (this is what the Ctrl+V key path does); Paste
// itself stays a plain "insert this text" primitive so callers can
// also use it to insert arbitrary programmatic text.
func (t *TextView) Paste(text string) {
	if t.Disabled().Get() {
		return
	}
	t.settleCaret()
	if t.HasSelection() {
		// DeleteSelection pushes undo; insertText below joins it into
		// the same step (no separate push).
		t.DeleteSelection()
	} else if text != "" {
		t.pushUndo()
	}
	t.insertText(text)
}
