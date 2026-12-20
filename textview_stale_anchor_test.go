package toolkit

import (
	"strings"
	"testing"
)

// staleAnchorText is 30 lines, so a press on line 20 puts the anchor well past
// the end of any short replacement text.
func staleAnchorText() string {
	ls := make([]string, 30)
	for i := range ls {
		ls[i] = "line " + string(rune('A'+i%26))
	}
	return strings.Join(ls, "\n")
}

// TestTextViewMinimapShiftPressAfterSetTextStaysInTheText: the minimap press
// kept its anchor in line/column numbers, SetText did not move it, and the
// Shift+press range ended past the text: SelectionText and DeleteSelection
// sliced past the line.
func TestTextViewMinimapShiftPressAfterSetTextStaysInTheText(t *testing.T) {
	tv := NewTextView(staleAnchorText())
	tv.CursorCol().Set(3)
	tv.minimapMoveCaret(20, false) // anchor (20, 3)
	tv.SetText("a\nb")
	tv.minimapMoveCaret(1, true)
	mustNotPanic(t, "SelectionText", func() {
		if got := tv.SelectionText(); got != "b" {
			t.Errorf("SelectionText %q, want \"b\"", got)
		}
	})
	mustNotPanic(t, "DeleteSelection", tv.DeleteSelection)
	if got := tv.Text().Get(); got != "a\n" {
		t.Errorf("text after DeleteSelection %q, want \"a\\n\"", got)
	}
}

// TestTextViewMouseDragAfterSetTextStaysInTheText: the same anchor, reached
// without the minimap (a click, then the text replaced, then a drag).
func TestTextViewMouseDragAfterSetTextStaysInTheText(t *testing.T) {
	tv := NewTextView(staleAnchorText())
	tv.SetBounds(Rect{X: 0, Y: 0, W: 200, H: 100})
	tv.SetInputSelection(150, 150) // anchor deep in the text
	tv.SetText("ab\ncd")
	tv.OnEvent(Event{Kind: EventMouseDrag, X: 5, Y: 5})
	mustNotPanic(t, "SelectionText", func() { _ = tv.SelectionText() })
	mustNotPanic(t, "DeleteSelection", tv.DeleteSelection)
}

// TestTextViewStaleSelectionAfterSetText: the selection itself, not only the
// anchor, named lines that were gone.
func TestTextViewStaleSelectionAfterSetText(t *testing.T) {
	tv := NewTextView(staleAnchorText())
	tv.SelectAll()
	tv.SetText("a")
	mustNotPanic(t, "SelectionText", func() { _ = tv.SelectionText() })
	mustNotPanic(t, "DeleteSelection", tv.DeleteSelection)
}

// TestTextViewHostTextChangeClampsTheSelection: a host-set Text() goes through
// adopt, not SetText.
func TestTextViewHostTextChangeClampsTheSelection(t *testing.T) {
	tv := NewTextView(staleAnchorText())
	tv.Text() // create the observable so its subscriber adopts a host Set
	tv.SelectAll()
	tv.minimapMoveCaret(20, false)
	tv.Text().Set("x\ny")
	tv.minimapMoveCaret(1, true)
	mustNotPanic(t, "SelectionText", func() { _ = tv.SelectionText() })
	mustNotPanic(t, "DeleteSelection", tv.DeleteSelection)
}

// TestTextViewAnchorIsClampedInRunes: columns are rune columns, so a multi-byte
// line is clamped by its rune count, not its byte length.
func TestTextViewAnchorIsClampedInRunes(t *testing.T) {
	tv := NewTextView("ééééé\nééééé")
	tv.minimapMoveCaret(1, false)
	tv.CursorCol().Set(4)
	tv.minimapMoveCaret(1, false) // anchor (1, 4)
	tv.SetText("éé\nüü✓")
	if tv.selAnchorLine != 1 || tv.selAnchorCol != 3 {
		// (1,4) on a 3-rune line: clamped to the line end, 3.
		t.Errorf("anchor (%d,%d), want (1,3)", tv.selAnchorLine, tv.selAnchorCol)
	}
	tv.SetText("éé")
	if tv.selAnchorLine != 0 || tv.selAnchorCol != 2 {
		t.Errorf("anchor (%d,%d), want (0,2): 2 runes, 4 bytes", tv.selAnchorLine, tv.selAnchorCol)
	}
}

// TestTextViewEmptiedTextClampsToTheOrigin: SetText("") leaves one empty line.
func TestTextViewEmptiedTextClampsToTheOrigin(t *testing.T) {
	tv := NewTextView(staleAnchorText())
	tv.minimapMoveCaret(20, false)
	tv.SetText("")
	tv.minimapMoveCaret(0, true)
	if tv.selAnchorLine != 0 || tv.selAnchorCol != 0 {
		t.Errorf("anchor (%d,%d), want (0,0)", tv.selAnchorLine, tv.selAnchorCol)
	}
	mustNotPanic(t, "SelectionText", func() {
		if got := tv.SelectionText(); got != "" {
			t.Errorf("SelectionText %q, want empty", got)
		}
	})
	mustNotPanic(t, "DeleteSelection", tv.DeleteSelection)
}

// TestTextViewDeletingTheAnchorLinesMovesTheAnchor: a direct edit (not SetText)
// that removes the anchor's line reaches the same clamp through sync.
func TestTextViewDeletingTheAnchorLinesMovesTheAnchor(t *testing.T) {
	tv := NewTextView(staleAnchorText())
	tv.minimapMoveCaret(20, false)
	tv.SetSelection(Selection{2, 0, 25, 0})
	tv.DeleteSelection()
	if tv.selAnchorLine >= len(tv.lines) {
		t.Errorf("anchor line %d of %d lines", tv.selAnchorLine, len(tv.lines))
	}
}

// TestTextViewSelectionInsideTheTextIsLeftAlone: the clamp only moves what is
// out of range.
func TestTextViewSelectionInsideTheTextIsLeftAlone(t *testing.T) {
	tv := NewTextView("hello\nworld")
	tv.SetSelection(Selection{0, 1, 1, 3})
	tv.sync()
	if got := tv.Selection().Get(); got != (Selection{0, 1, 1, 3}) {
		t.Errorf("selection %v changed", got)
	}
}

// TestTextViewClampWithNoLinesDoesNothing: no line to clamp onto, no panic.
func TestTextViewClampWithNoLinesDoesNothing(t *testing.T) {
	tv := NewTextView("x")
	tv.lines = nil
	mustNotPanic(t, "clampSelectionToBuffer", tv.clampSelectionToBuffer)
}
