// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strconv"
	"strings"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
)

// TextSpan is a coloured run within a single line, in half-open rune
// coordinates [Start, End). A TextView.Highlighter returns a slice of
// these to paint syntax-highlighted source: any rune not covered by a
// span keeps the default ink. Spans may overlap — a later span in the
// slice wins for the runes it covers. Start/End are clamped to the
// line's rune length at paint time, so a highlighter need not worry
// about off-by-one bounds. Color reuses the toolkit's RGBA (a painter
// colour), so a highlighter composes theme colours directly.
type TextSpan struct {
	Start, End int
	Color      RGBA
}

// TextView is the multi-line cousin of Entry. Its reactive state is MVVM-only:
// the committed contents live on the Text() Observable (a host binds or
// subscribes to it, and every edit Sets it — there is no OnChange callback),
// and the caret line/col, the vertical scroll offset, the selection range and
// the focus flag are each exposed through their own Observable accessor so a
// host can bind or drive them without touching a field. The line buffer and the
// in-flight IME preview are internal editing state.
//
// This is the foundation a native wasmdesk editor builds on top of: syntax
// highlighting, search/replace and find can live above TextView without it
// growing those concerns.
type TextView struct {
	Base
	Damager

	// AccessibleName is the editor's accessible name ("Go cell 3"), reported as
	// A11yInfo.Name. A CodeEditor falls back to its Language when it is empty.
	AccessibleName string

	// Decorations are remote co-editors' carets + selections in a shared
	// buffer, each painted in its own colour with a name tag (see the
	// Decoration type). Empty for a solo editor; the host keeps it in sync
	// with the collaboration session. Painted on top of the local selection
	// so a co-editor's presence is always visible.
	Decorations []Decoration

	// Highlighter, when non-nil, turns each line into coloured runs at
	// paint time: Draw calls Highlighter(lineIndex, line) and paints
	// the returned TextSpans in their colours, with any uncovered runes
	// falling back to the default ink (theme.OnSurface). When nil (the
	// zero value) Draw paints every line in a single ink exactly as it
	// always has — a host adds syntax highlighting by setting this hook
	// without the widget growing a lexer of its own.
	Highlighter func(lineIndex int, line string) []TextSpan

	// ShowLineNumbers, when true, reserves a left gutter sized to the
	// widest line number and paints right-aligned 1-based line numbers
	// there; the text, caret and selection all shift right by the
	// gutter width. When false (the zero value) there is no gutter and
	// layout is byte-identical to before this field existed.
	ShowLineNumbers bool

	// GutterColor is the ink for the line-number gutter. The zero value
	// (a fully-transparent RGBA, A==0) means "unset": Draw then falls
	// back to a muted tone (dimInk) that reads on any theme.
	GutterColor RGBA

	// RowBackground, when non-nil, is consulted once per visible buffer
	// line to paint a full-width background band behind that line — over
	// the Surface fill, under the gutter number, the ink and the caret.
	// It returns (colour, true) to paint the band in colour, or
	// (_, false) to leave the row on the plain Surface. This is the seam
	// a CodeEditor uses for its current-line highlight, a search UI for
	// match rows, or a diff view for added / removed rows, without
	// TextView growing any of those concerns. When nil (the zero value)
	// no band is painted and rendering is byte-identical to before this
	// field existed.
	RowBackground func(lineIndex int) (RGBA, bool)

	// OnHistory, when non-nil, is called after the undo history changes:
	// edit is true when an edit was recorded (a new step, which drops the
	// redo steps), false after Undo, Redo, SetHistory or ClearHistory. A
	// host enables its Undo/Redo controls from CanUndo/CanRedo here.
	OnHistory func(edit bool)

	// lines is the working buffer (one element per visible line). The Text()
	// Observable mirrors strings.Join(lines, "\n"); edits mutate lines then
	// sync(). It stays a plain slice (not an Observable) because slices are not
	// comparable and the editing code splices individual lines in place.
	lines []string
	// text / curLine / curCol / scroll / sel / focus are the reactive state,
	// each the single source of truth for its datum, reached through the
	// Text()/CursorLine()/CursorCol()/ScrollLine()/Selection()/Focused()
	// accessors. Lazily created so a bare &TextView{} works.
	text    *mvvm.Observable[string]
	curLine *mvvm.Observable[int]
	curCol  *mvvm.Observable[int]
	scroll  *mvvm.Observable[int]
	sel     *mvvm.Observable[Selection]
	focus   *mvvm.Observable[bool]
	// histWired records that Disabled() is already subscribed to OnHistory.
	histWired bool
	// composition holds the in-progress IME preview string (dead-key output, CJK
	// candidate, …). Non-empty while an IME composition is active; cleared on
	// EventCompositionEnd. Draw paints it in a muted colour at the cursor; the
	// preview is NOT part of the buffer until the host commits via EventChar, so
	// Text() sees only committed input.
	composition string
	pre         preeditMeta // cursor and segments of composition, from SetPreedit

	// rev counts the edits (see InputRevision); marked, markStart and markEnd
	// are the input-method composition range, in UTF-16 units over the whole
	// buffer. Unlike composition, the marked text IS in the buffer. See
	// textview_input.go.
	rev                uint64
	marked             bool
	markStart, markEnd int

	// caretHidden suppresses the insertion caret while it is true, even when the
	// view is focused — the seam a host uses to blink the caret (it toggles this on
	// a timer). Zero value false keeps the caret visible, so nothing changes for a
	// host that never touches it. The IME composition preview is unaffected.
	caretHidden bool

	// dmgLine/dmgCol are the caret cell the last caret report left painted: the
	// next caret move damages it (to erase the old caret) along with the new one.
	dmgLine, dmgCol int
	// dmgSel says the selection last reported was not empty, so its bands are
	// still to erase.
	dmgSel bool

	// caretBand, when non-nil, paints a band only behind the caret's line, under
	// RowBackground. bandOnCaret says whether it is on: a caret move then damages
	// two bands instead of the whole view. It is private so that the exported
	// RowBackground stays the host's own, opaque hook (a move repaints the whole
	// view while one is set).
	caretBand   func(lineIndex int) (RGBA, bool)
	bandOnCaret func() bool

	// overlayOnCaret, when non-nil and true, says an overlay positioned from the
	// caret (the CodeEditor's completion popup) is showing: a caret move then
	// repaints the whole view, so the overlay's old place is not left stale.
	overlayOnCaret func() bool

	// lineLocal, when non-nil and true, says Highlighter colours each line from
	// that line alone and from nothing an edit changes, so an edit damages only
	// the rows it touched. A Highlighter without it is the host's own, opaque
	// hook: an edit repaints the whole view.
	lineLocal func() bool

	// shown is the last frame painted, for editDamage.
	shown shownFrame

	// numStr is the line count numFor as the gutter measures it.
	numFor int
	numStr string

	// undo/redo hold point-in-time snapshots taken before each
	// mutating edit (see pushUndo). Ports the go-widgets/tui
	// TextEditor's undo model: one snapshot per mutation (no
	// coalescing of consecutive keystrokes -- simplest correct
	// behaviour, matching the sibling's documented choice).
	undo, redo []tvSnapshot
	// hist, when set, owns undo and redo instead of the snapshot stacks. See
	// [TextView.SetHistoryDelegate].
	hist *HistoryDelegate

	// selAnchorLine/selAnchorCol remember where a mouse selection began: an
	// EventClick records the caret it placed as the anchor, and each
	// EventMouseDrag extends the selection from that anchor to the dragged-to
	// caret. Kept private -- callers drive programmatic selection through
	// SetSelection/SelectAll instead.
	selAnchorLine, selAnchorCol int

	// matchBands are search-match highlight ranges pushed by a host through the
	// CodeEditor match-highlight API (SetMatchHighlights / SetCurrentMatch): a
	// soft fill behind every match plus a stronger outline box for the current
	// one. Painted under the text like a selection band, on top of RowBackground
	// and the local/remote selections so a match on the caret line still reads.
	// Empty (nil) for an editor with no active search. See matchhighlight.go.
	matchBands []matchBand

	// ShowScrollbars, when true, gives the view a vertical scrollbar (when the
	// buffer is taller than the window) and a horizontal one (when a line is wider
	// than the text area), drawn in the toolkit's shared scrollbar style inside the
	// border. Zero value false: no bar, no horizontal scrolling, byte-identical to
	// before the field existed. CodeEditor turns it on. See textview_scroll.go.
	ShowScrollbars bool

	// NoVerticalScroll, when true, lays out every line (the view never scrolls
	// vertically: ScrollLine stays 0, no vertical bar, no minimap, the wheel's
	// vertical delta is ignored) so a host can size the view to PreferredHeight and
	// let the page scroll. The horizontal bar (ShowScrollbars) is kept for long
	// lines, and the caret, selection and IME work as usual. Zero value false. See
	// textview_height.go.
	NoVerticalScroll bool

	// prefH is the lazily created PreferredHeight Observable.
	prefH *mvvm.Observable[int]

	// ShowMinimap, when true (and ShowScrollbars is), shows a minimap — a
	// scaled-down overview of the whole buffer with the visible range as a slider —
	// left of the vertical scrollbar. Zero value false. See textview_minimap.go.
	ShowMinimap bool

	// MinimapWhenFixed, with ShowMinimap, ShowScrollbars and NoVerticalScroll, keeps
	// the minimap in a size-to-content view: a whole-buffer overview (no slider,
	// nothing to scroll) with the same marks, narrower than the scrolling one and
	// hidden when the view is under 480 logical px wide. A press on it moves the
	// caret to that line (Shift or a drag extends the selection) instead of
	// scrolling. Zero value false: NoVerticalScroll keeps its minimap off.
	MinimapWhenFixed bool

	// minimap and friends: the embedded overview widget, the syntax spans the
	// CodeEditor feeds it, the caller's marks (+ scratch buffer for marks plus
	// matches), and the slider-grab state of a press-drag on it.
	minimap *CodeMinimap
	mmSpans [][]TextSpan
	mmMarks []MinimapMark
	mmBuf   []MinimapMark
	mmGrab  int
	mmDrag  bool

	// annOn turns the annotation gutter on; ann is the annotation model and panel
	// state. See textview_annotations.go.
	annOn bool
	ann   annState

	// hscroll is the horizontal scroll offset in device pixels (ScrollX); only
	// non-zero while ShowScrollbars is true. colsOK/colsMax cache the widest line in
	// runes so the scrollbar geometry is O(1) per draw instead of a pass over the
	// buffer; sync/adopt/restore invalidate it. vdrag/hdrag carry a thumb grab.
	hscroll      *mvvm.Observable[int]
	colsOK       bool
	colsMax      int
	vdrag, hdrag scrollDrag
}

// Text is the committed contents as a shared [mvvm.Observable]: a host binds it
// two-way (or subscribes) instead of touching a field, and every edit Sets it —
// so a Set is the only way to change the text and there is no change callback.
// A host that Sets it directly (a VM→widget push) reloads the line buffer.
// Lazily created so a bare &TextView{} works.
func (t *TextView) Text() *mvvm.Observable[string] {
	if t.text == nil {
		t.text = mvvm.NewObservable(strings.Join(t.lines, "\n"))
		t.text.Subscribe(func(s string) {
			// Only a host-driven Set diverges from the buffer; sync()'s own
			// echo (join(lines) == s) is skipped so there is no loop.
			if strings.Join(t.lines, "\n") != s {
				t.adopt(s)
				t.shown.ok = false
				t.MarkDirty() // any line may have changed
			}
		})
	}
	return t.text
}

// CursorLine is the caret's 0-based buffer line as a bindable Observable.
func (t *TextView) CursorLine() *mvvm.Observable[int] {
	if t.curLine == nil {
		t.curLine = mvvm.NewObservable(0)
		t.curLine.Subscribe(func(int) { t.caretMoved() })
	}
	return t.curLine
}

// CursorCol is the caret's 0-based rune column on its line, bindable.
func (t *TextView) CursorCol() *mvvm.Observable[int] {
	if t.curCol == nil {
		t.curCol = mvvm.NewObservable(0)
		t.curCol.Subscribe(func(int) { t.caretMoved() })
	}
	return t.curCol
}

// ScrollLine is the buffer line painted at the top of the viewport — the
// vertical scroll offset — as a bindable Observable. Draw windows from here,
// the wheel shifts it, and every cursor move scrolls it to keep the caret
// visible. Reads clamp on the fly (clampedScrollLine), so a stale value after
// the buffer shrank is harmless.
func (t *TextView) ScrollLine() *mvvm.Observable[int] {
	if t.scroll == nil {
		t.scroll = mvvm.NewObservable(0)
		t.scroll.Subscribe(func(int) { t.MarkDirty() }) // every row moves
	}
	return t.scroll
}

// Selection is the (start, end) range the host paints highlighted + range-deletes
// via DeleteSelection / cut+paste via CopySelection / CutSelection / Paste, as a
// bindable Observable. An empty selection (Start == End) means "no selection";
// HasSelection() is the convenience predicate.
func (t *TextView) Selection() *mvvm.Observable[Selection] {
	if t.sel == nil {
		t.sel = mvvm.NewObservable(Selection{})
		t.sel.Subscribe(func(s Selection) {
			// Bands span rows. A caret moving its empty selection along paints
			// none, before or after.
			if !s.IsEmpty() || t.dmgSel {
				t.MarkDirty()
			}
			t.dmgSel = !s.IsEmpty()
		})
	}
	return t.sel
}

// HasFocus reports (and drives) keyboard focus as a bindable Observable: Draw
// paints the accent border + caret while it is true. It is the single source of
// truth behind the Focusable methods below.
func (t *TextView) HasFocus() *mvvm.Observable[bool] {
	if t.focus == nil {
		t.focus = mvvm.NewObservable(false)
		t.focus.Subscribe(func(bool) { t.MarkDirty() }) // border colour and caret
	}
	return t.focus
}

// SetFocused implements Focusable: it writes HasFocus().
func (t *TextView) SetFocused(focused bool) { t.HasFocus().Set(focused) }

// Focused implements Focusable: it reads HasFocus().
func (t *TextView) Focused() bool { return t.HasFocus().Get() }

// CaretVisible reports whether the insertion caret is currently drawn (when the
// view is focused). It is true by default.
func (t *TextView) CaretVisible() bool { return !t.caretHidden }

// SetCaretVisible shows or hides the insertion caret without disturbing focus,
// selection or the IME preview. A host blinks the caret by toggling this on a
// timer; setting it back to true (e.g. on a keystroke) makes the caret solid
// again so it never blinks off mid-typing.
func (t *TextView) SetCaretVisible(v bool) {
	if t.caretHidden != v {
		return // already in that state: nothing to repaint
	}
	t.caretHidden = !v
	if t.Focused() {
		t.MarkDirtyRect(t.caretRect(t.CursorLine().Get(), t.CursorCol().Get())) // a blink touches one column
	}
}

// sync publishes the line buffer onto the Text() Observable, firing its
// subscribers. Called at the end of every mutating edit — the OnChange
// replacement. The Set is idempotent, so re-syncing an unchanged buffer is a
// no-op.
func (t *TextView) sync() {
	t.colsOK = false
	t.rev++
	t.marked = false // any edit ends a composition; SetMarkedInput re-marks after
	t.reanchorAnnotations()
	t.clampSelectionToBuffer()
	t.refreshPreferredHeight()
	// Before the Set, whose subscribers may Set the text again.
	t.editDamage()
	t.Text().Set(strings.Join(t.lines, "\n"))
}

// adopt reloads the line buffer from a host-set Text() value and clamps the
// caret into the new bounds. It does NOT touch the Text() Observable (the caller
// is that Observable's subscriber), so there is no feedback loop.
func (t *TextView) adopt(s string) {
	t.colsOK = false
	t.rev++
	t.marked = false
	if s == "" {
		t.lines = []string{""}
	} else {
		t.lines = strings.Split(s, "\n")
	}
	t.reanchorAnnotations()
	// The selection first: moving the caret notifies its subscribers, and one
	// that reads SelectionText must not see a selection past the new text.
	t.clampSelectionToBuffer()
	t.clampCursorToBuffer()
	t.refreshPreferredHeight()
}

// clampCursorToBuffer pins the caret line into [0, len(lines)-1] and its column
// into the resulting line, after the buffer was replaced under it.
func (t *TextView) clampCursorToBuffer() {
	cl := t.CursorLine().Get()
	if cl > len(t.lines)-1 {
		cl = len(t.lines) - 1
	}
	if cl < 0 {
		cl = 0
	}
	t.CursorLine().Set(cl)
	t.clampCol()
}

// clampSelectionToBuffer pulls the selection and the mouse anchor back inside
// the buffer after it was replaced or edited under them. Both are (line, rune
// column) positions, so a SetText to a shorter text left them past the end and
// SelectionText / DeleteSelection sliced past the line. Every path that replaces
// the buffer ends in sync or adopt, which is why the clamp lives here and not in
// each gesture that reads the anchor (minimap press, mouse drag).
func (t *TextView) clampSelectionToBuffer() {
	if len(t.lines) == 0 {
		return
	}
	t.selAnchorLine, t.selAnchorCol = t.clampedPos(t.selAnchorLine, t.selAnchorCol)
	t.Selection().Set(t.clampedSel(t.Selection().Get()))
}

// clampedSel returns the part of s that exists in the buffer, its start before
// its end; the zero Selection when the buffer has no line.
//
// Whoever slices the lines by the selection reads it through here. An edit
// changes the lines, then moves the caret, which notifies subscribers, and only
// its sync clamps the stored selection: until then the stored one may name text
// that is gone. SetSelection also stores whatever the host gives it.
func (t *TextView) clampedSel(s Selection) Selection {
	if len(t.lines) == 0 {
		return Selection{}
	}
	sl, sc := t.clampedPos(s.StartLine, s.StartCol)
	el, ec := t.clampedPos(s.EndLine, s.EndCol)
	return SelectionRange(sl, sc, el, ec)
}

// clampedPos returns (line, col) pinned to a position that exists in the buffer.
//
// A line past the end goes to the END of the last line, not to its old column on
// it: two ends in document order must stay in order, and (0,5)-(1,0) clamped
// column by column onto a 2-rune last line came out as (0,2)-(0,0).
func (t *TextView) clampedPos(line, col int) (int, int) {
	last := len(t.lines) - 1
	if line > last {
		return last, len([]rune(t.lines[last]))
	}
	line = max(0, line)
	return line, max(0, min(col, len([]rune(t.lines[line]))))
}

// settleCaret puts the caret on a position that exists in the buffer, giving a
// buffer without a line (a zero TextView) its first one. CursorLine and CursorCol
// are the host's to set, so the caret may be anywhere: keys, typing, Paste and the
// completion popup run this before they read the caret.
func (t *TextView) settleCaret() {
	if len(t.lines) == 0 {
		t.lines = []string{""}
		t.MarkDirty() // the gutter numbers the new line
	}
	l, c := t.clampedPos(t.CursorLine().Get(), t.CursorCol().Get())
	t.CursorLine().Set(l)
	// That notified, and a subscriber may have replaced the text.
	_, c = t.clampedPos(t.CursorLine().Get(), c)
	t.CursorCol().Set(c)
}

// caret returns the caret's position in the text. An edit reads it here each time
// it needs it: OnHistory and the subscribers of Text and of the caret run in the
// middle of an edit, and may have moved the caret out or replaced the text since
// [TextView.settleCaret]. The buffer must have a line.
func (t *TextView) caret() (line, col int) {
	return t.clampedPos(t.CursorLine().Get(), t.CursorCol().Get())
}

// maxUndo caps the undo history so a long editing session can't grow
// the snapshot stack without bound.
const maxUndo = 200

// tvSnapshot is a point-in-time copy of the buffer + cursor +
// selection, used to restore a prior state on Undo/Redo.
type tvSnapshot struct {
	lines []string
	line  int
	col   int
	sel   Selection
}

// snapshot captures the current buffer + cursor + selection. It records the caret
// inside the text: the host may have put it outside, and may call Undo or Redo
// itself, so no key has settled it.
func (t *TextView) snapshot() tvSnapshot {
	s := tvSnapshot{lines: make([]string, len(t.lines)), sel: t.Selection().Get()}
	copy(s.lines, t.lines)
	if len(t.lines) > 0 {
		s.line, s.col = t.caret()
	}
	return s
}

// restore replaces the buffer + cursor + selection with s. It does not publish;
// Undo/Redo sync() after restoring.
func (t *TextView) restore(s tvSnapshot) {
	t.lines = s.lines
	t.colsOK = false
	t.CursorLine().Set(s.line)
	t.CursorCol().Set(s.col)
	t.Selection().Set(s.sel)
}

// pushUndo records the current state before a mutation and drops any
// redo history -- a fresh edit invalidates the redo branch. Callers
// invoke this immediately before the mutation it should undo, and
// only when the operation will actually mutate the buffer (so purely
// no-op edits -- e.g. Backspace at the buffer start, an empty
// EventChar -- don't waste a stack slot).
func (t *TextView) pushUndo() {
	if t.hist != nil {
		// The delegate records the edit itself; a snapshot of the buffer is exactly
		// what it must not be given back.
		t.historyChanged(true)
		return
	}
	t.undo = append(t.undo, t.snapshot())
	if len(t.undo) > maxUndo {
		t.undo = t.undo[len(t.undo)-maxUndo:]
	}
	t.redo = nil
	t.historyChanged(true)
}

// Undo restores the buffer + cursor + selection to the state before
// the most recent mutation, pushing the current state onto the redo
// stack. No-op when there is nothing to undo.
func (t *TextView) Undo() {
	if !t.CanUndo() {
		return
	}
	if t.hist != nil {
		t.hist.Undo()
		t.historyChanged(false)
		return
	}
	t.redo = append(t.redo, t.snapshot())
	last := t.undo[len(t.undo)-1]
	t.undo = t.undo[:len(t.undo)-1]
	t.restore(last)
	t.sync()
	t.historyChanged(false)
}

// Redo re-applies the most recently undone mutation, pushing the
// current state back onto the undo stack. No-op when there is
// nothing to redo.
func (t *TextView) Redo() {
	if !t.CanRedo() {
		return
	}
	if t.hist != nil {
		t.hist.Redo()
		t.historyChanged(false)
		return
	}
	t.undo = append(t.undo, t.snapshot())
	last := t.redo[len(t.redo)-1]
	t.redo = t.redo[:len(t.redo)-1]
	t.restore(last)
	t.sync()
	t.historyChanged(false)
}

// NewTextView builds a TextView pre-loaded with initial text (split
// on "\n"). Empty initial text creates a single empty line so the
// cursor always has a row to live on.
func NewTextView(initial string) *TextView {
	t := &TextView{}
	if initial == "" {
		t.lines = []string{""}
	} else {
		t.lines = strings.Split(initial, "\n")
	}
	return t
}

// SetText replaces the entire buffer + parks the cursor at (0,0). It goes
// through the Text() Observable, so bindings/subscribers fire.
func (t *TextView) SetText(s string) {
	if s == "" {
		t.lines = []string{""}
	} else {
		t.lines = strings.Split(s, "\n")
	}
	// Before the caret moves: its subscribers may read the selection.
	t.clampSelectionToBuffer()
	t.CursorLine().Set(0)
	t.CursorCol().Set(0)
	t.sync()
}

// Draw paints border + fill + every visible line + (when Focused) a
// 1-px vertical cursor stroke at the cursor's screen position.
//
// Lines that would render past the bottom of the bounds are
// painted-but-clipped by the raster helpers; wrap in a ScrollView
// for proper scrollable behaviour.
func (t *TextView) Draw(p painter.Painter, theme *Theme) {
	t.refreshPreferredHeight() // catches a font change inherited via CurrentFont
	r := t.Bounds()
	border := theme.Border
	if t.HasFocus().Get() {
		border = theme.Accent
	}
	fillRect(p, r.X, r.Y, r.W, r.H, theme.Surface)
	strokeRect(p, r.X, r.Y, r.W, r.H, border)
	lineH := t.glyphHeight() + lineGap() // the font + the line spacing (4 logical px)
	// With scrollbars the rows are clipped to the window minus the bars, and the
	// text (not the gutter) to the text area, scrolled left by ScrollX. Without
	// them clipR is r, txtR is unused and textX is the historical origin.
	vb, hb := t.bars()
	t.noteFrame(vb, hb)
	clipR := r
	txtR := Rect{X: r.X + t.textLeftInset(), Y: r.Y, W: r.W - t.textLeftInset(), H: r.H}
	if vb {
		clipR.W = r.W - 1 - scrollbarTrack()
		txtR.W -= 1 + scrollbarTrack()
	}
	txtR.W -= t.minimapW()
	if hb {
		clipR.H = r.H - 1 - scrollbarTrack()
		txtR.H = clipR.H
	}
	textX := r.X + t.textLeftInset() - t.clampedScrollX()
	gutterInk := t.GutterColor
	if gutterInk.A == 0 {
		gutterInk = dimInk(theme)
	}
	// Window from ScrollLine so a buffer taller than the bounds is reachable;
	// clip to the bounds so a partially-visible trailing line never bleeds past
	// the bottom edge into a neighbour. At ScrollLine == 0 with a buffer that
	// fits, start is 0 and every line is drawn exactly where it was before.
	start := t.clampedScrollLine()
	localSel := t.Selection().Get()
	// A row is four paints: A the full-width row band (current-line highlight,
	// diff row …; the band brackets the glyph box, 2 px above, one full line pitch
	// tall, so consecutive bands tile without a seam), B the selection bands then
	// the search-match bands (under the text so the glyphs stay legible; matches
	// on top of selections so a match on a selected line still reads), C the gutter
	// number, right-justified so every number's right edge lands at gutterPadL +
	// numbersWidth, and D the text. Without scrollbars they run A,B,C,D per row,
	// as always. With scrollbars the text may be scrolled under the gutter, so
	// A+C run in one pass clipped to the window and B+D in a second clipped to the
	// text area: two clip pushes per frame instead of per row, and A/C never
	// overlap B/D so the picture is the same.
	rowA := func(i, y int) {
		if t.caretBand != nil {
			if bg, ok := t.caretBand(i); ok {
				fillRect(p, r.X+1, y-lineGap()/2, r.W-2, lineH, bg)
			}
		}
		if t.RowBackground != nil {
			if bg, ok := t.RowBackground(i); ok {
				fillRect(p, r.X+1, y-lineGap()/2, r.W-2, lineH, bg)
			}
		}
	}
	rowB := func(i, y int) {
		t.paintSelectionBand(p, i, textX, y, lineH, r, localSel, tintBand(theme.Accent))
		for _, d := range t.Decorations {
			t.paintSelectionBand(p, i, textX, y, lineH, r, d.Selection, tintBand(d.Color))
		}
		t.paintMatchBands(p, i, textX, y, lineH, r)
	}
	rowC := func(i, y int) {
		if t.ShowLineNumbers {
			num := strconv.Itoa(i + 1)
			nx := r.X + t.gutterPadL() + t.numbersWidth() - t.textWidth(num)
			t.drawText(p, nx, y, num, gutterInk)
		}
	}
	rowD := func(i, y int) {
		line := t.lines[i]
		if t.Highlighter == nil {
			t.drawText(p, textX, y, line, theme.OnSurface)
			return
		}
		t.drawSpans(p, textX, y, line, t.Highlighter(i, line), theme.OnSurface)
	}
	// eachRow visits the rows that can show in the clip in force: the window
	// itself, or less when a host repaints only its damage.
	above, below, inkKnown := t.rowInk()
	eachRow := func(fn func(i, y int)) {
		first, end := 0, len(t.lines)-start
		if inkKnown {
			first, end = rowsInClip(p, r.Y+textInset(), lineH, above, below, end)
		}
		for i := start + first; i < start+end; i++ {
			y := r.Y + textInset() + (i-start)*lineH
			if y >= clipR.Y+clipR.H {
				break // fully below the viewport
			}
			fn(i, y)
		}
	}
	if !t.ShowScrollbars {
		withClip(p, r, func() {
			eachRow(func(i, y int) { rowA(i, y); rowB(i, y); rowC(i, y); rowD(i, y) })
		})
	} else {
		withClip(p, clipR, func() { eachRow(func(i, y int) { rowA(i, y); rowC(i, y) }) })
		withClip(p, txtR, func() { eachRow(func(i, y int) { rowB(i, y); rowD(i, y) }) })
	}
	t.drawScrollbars(p, theme, vb, hb)
	t.drawMinimap(p, theme)
	t.drawAnnotationGutter(p, theme, start, lineH)
	// With scrollbars a caret (or co-editor caret) scrolled out of the text area
	// is not drawn: it would land on the gutter, a scrollbar or the border.
	inView := func(cx, cy int) bool {
		return !t.ShowScrollbars || (cx >= txtR.X && cx < txtR.X+txtR.W &&
			cy >= r.Y && cy+t.glyphHeight() <= clipR.Y+clipR.H)
	}
	// The carets are clipped to the window like the rows are: after a wheel
	// scroll the cursor line can be off-screen, and an unclipped caret would
	// paint above or below the view, where damage clamped to the widget rect
	// never repaints it (#672).
	withClip(p, clipR, func() {
		if t.HasFocus().Get() {
			cx := textX + t.CursorCol().Get()*t.glyphAdvance()
			cy := r.Y + textInset() + (t.CursorLine().Get()-start)*lineH
			if !t.caretHidden && inView(cx, cy) {
				fillRect(p, cx, cy-scaled(1), 1, t.glyphHeight()+scaled(2), theme.OnSurface)
			}
			// IME composition preview: render the pending string in the
			// muted SurfaceAlt tone starting at the cursor, so the user
			// sees dead-key / CJK candidates without them entering the
			// buffer. Underlined by a 1-px SurfaceAlt strip beneath.
			if t.composition != "" {
				pre := t.pre.view(t.composition)
				_, px := t.drawPreedit(p, theme, cx, cy, pre)
				if pre.Cursor >= 0 {
					fillRect(p, px, cy-scaled(1), 1, t.glyphHeight()+scaled(2), theme.OnSurface)
				}
			}
		}
		// Remote co-editor carets + name tags, on top of everything, each in the
		// co-editor's colour, so a collaborative session shows who is where.
		for _, d := range t.Decorations {
			if d.CursorLine < start || d.CursorLine >= len(t.lines) {
				continue
			}
			cx := textX + d.CursorCol*t.glyphAdvance()
			cy := r.Y + textInset() + (d.CursorLine-start)*lineH
			if cx < r.X || cx > r.X+r.W || !inView(cx, cy) {
				continue
			}
			// The caret and its tag overhang the glyphs by a few logical pixels, which
			// scale with the glyphs (as the local caret's do).
			fillRect(p, cx, cy-scaled(1), scaled(2), t.glyphHeight()+scaled(2), d.Color)
			if d.Label != "" {
				tagW := t.textWidth(d.Label) + scaled(4)
				tagY := cy - t.glyphHeight() - scaled(3)
				if tagY < r.Y {
					tagY = cy // flip below the top edge
				}
				fillRect(p, cx, tagY, tagW, t.glyphHeight()+scaled(2), d.Color)
				t.drawText(p, cx+scaled(2), tagY+scaled(1), d.Label, tagInk(d.Color))
			}
		}
	})
	t.drawAnnotationPanel(p, theme, start, lineH)
}

// paintSelectionBand fills the highlight for selection sel on buffer line i, in
// colour c, under the text. Nothing is painted when the line is outside sel or
// sel is empty. A line that the selection spans through (not the last line)
// extends to the right edge, so the selected newline reads as selected.
func (t *TextView) paintSelectionBand(p painter.Painter, i, textX, y, lineH int, r Rect, sel Selection, c RGBA) {
	if sel.IsEmpty() || i < sel.StartLine || i > sel.EndLine {
		return
	}
	x0, x1 := t.bandXRange(i, textX, r, sel)
	fillRect(p, x0, y-lineGap()/2, x1-x0, lineH, c)
}

// bandXRange is the horizontal extent of the band for range sel on buffer line
// i, in absolute pixels: it starts at sel.StartCol on the start line (else at
// the text origin) and ends at sel.EndCol on the end line (else at the widget's
// right edge, so a range spanning through the line reads as covering its
// newline). Shared by paintSelectionBand and paintMatchBands so the selection
// highlight and the search-match highlight place their bands identically.
func (t *TextView) bandXRange(i, textX int, r Rect, sel Selection) (x0, x1 int) {
	adv := t.glyphAdvance()
	sc := 0
	if i == sel.StartLine {
		sc = sel.StartCol
	}
	x0 = textX + sc*adv
	if i < sel.EndLine {
		x1 = r.X + r.W - 1 // range continues onto the next line
	} else {
		x1 = textX + sel.EndCol*adv
	}
	return x0, x1
}

// tintBand returns c at the selection-band alpha, so the highlight tints the
// row without hiding the glyphs painted on top of it.
func tintBand(c RGBA) RGBA { return RGBA{R: c.R, G: c.G, B: c.B, A: 0x55} }

// tagInk returns a legible ink (black or white) for text on a co-editor tag of
// colour c, chosen by c's perceived luminance.
func tagInk(c RGBA) RGBA {
	if int(c.R)*299+int(c.G)*587+int(c.B)*114 > 128*1000 {
		return RGBA{A: 0xFF}
	}
	return RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
}

// editsText reports whether ev would change a text field's contents or submit
// it: typed and committed characters, IME composition, and the editing keys
// (delete, newline/submit, cut, paste, undo, redo). A disabled text widget drops
// these; navigation, copy and selection are not in the set.
func editsText(ev Event) bool {
	switch ev.Kind {
	case EventChar, EventCompositionStart, EventCompositionUpdate, EventCompositionEnd:
		return true
	case EventKeyDown:
		switch ev.Code {
		case "Backspace", "Enter", "Ctrl+X", "Ctrl+V", "Ctrl+Z", "Ctrl+Y", "Ctrl+Shift+Z":
			return true
		}
	}
	return false
}

// OnEvent dispatches the editing operations. A Disabled view ignores every
// editing event and the click that would focus it; scrolling, caret movement,
// selection and copy still work, as in a native disabled text area.
func (t *TextView) OnEvent(ev Event) {
	comp, open, draft := t.composition, t.ann.open, t.ann.draft
	t.onEvent(ev)
	// Text, caret, selection, scroll and focus report themselves through their
	// observables, and OpenAnnotation reports the panel moving to another line;
	// what is left is the preview, the panel closing and the draft being typed.
	if t.composition != comp || t.ann.open != open || t.ann.draft != draft {
		t.MarkDirty()
	}
}

func (t *TextView) onEvent(ev Event) {
	if t.Disabled().Get() && editsText(ev) {
		return
	}
	if t.annEvent(ev) {
		return
	}
	switch ev.Kind {
	case EventClick:
		if t.Disabled().Get() {
			// No focus and no caret, but the scrollbars and the minimap stay live:
			// scrolling a disabled view is reading it, not operating it.
			_ = t.barPress(ev) || t.minimapPress(ev)
			return
		}
		t.HasFocus().Set(true)
		if t.barPress(ev) || t.minimapPress(ev) || t.annGutterPress(ev) {
			return // the click landed on a scrollbar, the minimap or the annotation gutter, not on the text
		}
		if len(t.lines) == 0 {
			return
		}
		// Place the caret under the click (mapping ev.X/ev.Y back through
		// Draw's line/col layout) and start a fresh, collapsed selection
		// anchored there so a following drag can extend it.
		cl, cc := t.caretAt(ev.X, ev.Y)
		t.CursorLine().Set(cl)
		t.CursorCol().Set(cc)
		t.selAnchorLine, t.selAnchorCol = cl, cc
		t.ClearSelection()
		t.scrollCaretIntoView()
	case EventScroll:
		// Native wheel scroll: shift the viewport by Delta lines (clamped at
		// both ends). Independent of the caret, exactly like every sibling
		// content widget that gained native scroll in v0.98.0.
		t.scrollBy(ev.Delta)
		if ev.DeltaX != 0 {
			t.scrollXBy(ev.DeltaX * 3 * t.glyphAdvance())
		}
	case EventMouseUp:
		t.vdrag.release()
		t.hdrag.release()
		t.mmDrag = false
	case EventMouseDrag:
		if t.barDrag(ev) || t.minimapDrag(ev) {
			return // a scrollbar thumb is being dragged, not a text selection
		}
		if len(t.lines) == 0 {
			return
		}
		// Extend the selection from the click anchor to the caret under the
		// dragged pointer, moving the cursor with it.
		cl, cc := t.caretAt(ev.X, ev.Y)
		t.CursorLine().Set(cl)
		t.CursorCol().Set(cc)
		t.Selection().Set(SelectionRange(t.selAnchorLine, t.selAnchorCol, cl, cc))
		t.scrollCaretIntoView()
	case EventKeyDown:
		t.handleKey(ev.Code)
		t.scrollCaretIntoView()
	case EventChar:
		// If an IME composition was in flight, the incoming char is
		// the commit result — clear the preview BEFORE inserting so
		// the buffer + display stay consistent.
		t.composition = ""
		t.settleCaret()
		if ev.Code != "" {
			t.pushUndo()
		}
		t.insertText(ev.Code)
		t.scrollCaretIntoView()
	case EventCompositionStart, EventCompositionUpdate:
		// Preview only — do NOT touch the buffer. Repaint responsibility
		// lies with the host, who typically calls the widget's Draw
		// method after each composition event.
		t.composition = ev.Code
	case EventCompositionEnd:
		// Cancel / commit-without-follow-up: drop the preview. When
		// the host follows up with EventChar (commit path), the
		// EventChar arm above will re-clear + insert.
		t.composition = ""
	}
}

// handleKey runs the per-key navigation + delete operations.
func (t *TextView) handleKey(code string) {
	t.settleCaret()
	cl, cc := t.caret()
	switch code {
	case "Backspace":
		if cc > 0 || cl > 0 {
			t.pushUndo()
		}
		t.backspace()
	case "Enter":
		t.pushUndo()
		t.splitLine()
	case "Ctrl+Shift+M":
		t.OpenAnnotation(cl) // no-op unless EnableAnnotations
	case "Ctrl+Z":
		t.Undo()
	case "Ctrl+Y", "Ctrl+Shift+Z":
		t.Redo()
	case "Ctrl+C":
		t.CopySelection()
	case "Ctrl+X":
		t.CutSelection()
	case "Ctrl+V":
		t.Paste(ClipboardText())
	case "ArrowLeft":
		t.cursorLeft()
	case "ArrowRight":
		t.cursorRight()
	case "ArrowUp":
		if cl > 0 {
			t.CursorLine().Set(cl - 1)
			t.clampCol()
		}
	case "ArrowDown":
		if cl < len(t.lines)-1 {
			t.CursorLine().Set(cl + 1)
			t.clampCol()
		}
	case "Home":
		t.CursorCol().Set(0)
	case "End":
		t.CursorCol().Set(len([]rune(t.lines[cl])))
	}
}

// insertText inserts s at the cursor; "\n" inside s splits lines. The caller has
// settled the caret, before its undo step.
func (t *TextView) insertText(s string) {
	if s == "" {
		return
	}
	for _, ch := range s {
		if ch == '\n' {
			t.splitLine()
			continue
		}
		cl, cc := t.caret()
		runes := []rune(t.lines[cl])
		runes = append(runes[:cc], append([]rune{ch}, runes[cc:]...)...)
		t.lines[cl] = string(runes)
		t.CursorLine().Set(cl)
		t.CursorCol().Set(cc + 1)
	}
	t.sync()
}

// splitLine breaks the current line at the cursor + moves the
// cursor to col 0 of the new line.
func (t *TextView) splitLine() {
	cl, cc := t.caret()
	cur := []rune(t.lines[cl])
	left := string(cur[:cc])
	right := string(cur[cc:])
	t.lines[cl] = left
	t.lines = append(t.lines[:cl+1], append([]string{right}, t.lines[cl+1:]...)...)
	t.CursorLine().Set(cl + 1)
	t.CursorCol().Set(0)
	t.sync()
}

// backspace removes the char before the cursor (or merges lines).
func (t *TextView) backspace() {
	cl, cc := t.caret()
	if cc > 0 {
		runes := []rune(t.lines[cl])
		t.lines[cl] = string(append(runes[:cc-1], runes[cc:]...))
		t.CursorLine().Set(cl)
		t.CursorCol().Set(cc - 1)
		t.sync()
		return
	}
	if cl == 0 {
		return // at buffer start; nothing to delete
	}
	prev := []rune(t.lines[cl-1])
	t.lines[cl-1] = string(prev) + t.lines[cl]
	t.lines = append(t.lines[:cl], t.lines[cl+1:]...)
	t.CursorCol().Set(len(prev)) // notifies, so after the lines are whole again
	t.CursorLine().Set(cl - 1)
	t.sync()
}

// cursorLeft handles the wrap-to-previous-line case.
func (t *TextView) cursorLeft() {
	cl, cc := t.caret()
	if cc > 0 {
		t.CursorCol().Set(cc - 1)
		return
	}
	if cl > 0 {
		end := len([]rune(t.lines[cl-1])) // read before the line's subscribers run
		t.CursorLine().Set(cl - 1)
		t.CursorCol().Set(end)
	}
}

// cursorRight handles the wrap-to-next-line case.
func (t *TextView) cursorRight() {
	cl, cc := t.caret()
	line := []rune(t.lines[cl])
	if cc < len(line) {
		t.CursorCol().Set(cc + 1)
		return
	}
	if cl < len(t.lines)-1 {
		t.CursorLine().Set(cl + 1)
		t.CursorCol().Set(0)
	}
}

// visibleLines is how many whole buffer lines fit vertically within the bounds
// (minus the 4px top inset) at the current line height. Floored at 1 so a very
// short widget still shows the caret's line and scrolling stays well-defined. A
// non-positive height or line height both collapse to 0 — no lines fit.
func (t *TextView) visibleLines() int {
	if t.NoVerticalScroll {
		return max(len(t.lines), 1) // every line is laid out
	}
	_, hb := t.bars()
	avail := t.Bounds().H
	if hb {
		avail -= scrollbarTrack() // the horizontal bar takes the window's last rows
	}
	return t.linesFitIn(avail)
}

// linesFitIn is visibleLines for a window avail pixels tall.
func (t *TextView) linesFitIn(avail int) int {
	lineH := t.glyphHeight() + lineGap() // > 0: glyphHeight is always positive
	h := avail - textInset()
	if h <= 0 {
		return 0
	}
	n := h / lineH
	if n < 1 {
		n = 1
	}
	return n
}

// maxScrollLine is the highest ScrollLine that still leaves a full window of
// lines on screen: len(lines) - visibleLines(), floored at 0 so a buffer that
// already fits never scrolls.
func (t *TextView) maxScrollLine() int {
	m := len(t.lines) - t.visibleLines()
	if m < 0 {
		m = 0
	}
	return m
}

// clampedScrollLine returns ScrollLine clamped to [0, maxScrollLine()] WITHOUT
// mutating the Observable, so an out-of-range value (set directly, or left stale
// after the buffer shrank) never paints or hit-tests outside the valid window.
func (t *TextView) clampedScrollLine() int {
	s := t.ScrollLine().Get()
	if s < 0 {
		s = 0
	}
	if m := t.maxScrollLine(); s > m {
		s = m
	}
	return s
}

// scrollBy shifts ScrollLine by delta lines (negative scrolls up), clamped to
// [0, maxScrollLine()] and written back immediately.
func (t *TextView) scrollBy(delta int) {
	t.ScrollLine().Set(t.ScrollLine().Get() + delta)
	t.ScrollLine().Set(t.clampedScrollLine())
}

// scrollCaretIntoView nudges ScrollLine so the caret's line (CursorLine) stays
// within the visible window: up if it sits above the top line, down if at or
// past the last visible line. Called after every cursor move so typing or
// arrowing off the visible region follows the caret (Wave 4 keep-caret-visible).
func (t *TextView) scrollCaretIntoView() {
	t.scrollCaretIntoViewX()
	vis := t.visibleLines()
	if vis <= 0 {
		return
	}
	cl := t.CursorLine().Get()
	s := t.ScrollLine().Get()
	if cl < s {
		t.ScrollLine().Set(cl)
	} else if cl >= s+vis {
		t.ScrollLine().Set(cl - vis + 1)
	}
	t.ScrollLine().Set(t.clampedScrollLine())
}

// gutterPadL is the breathing space from the widget's left edge to the line
// numbers; gutterPadR the space between the numbers and the text. Both are
// metric-scaled so the gutter stays airy at any resolution.
func (t *TextView) gutterPadL() int { return scaled(10) + t.annGutter() }
func (t *TextView) gutterPadR() int { return scaled(12) }

// numbersWidth is the width of the widest line number (the last line's), which
// every line number is right-justified within.
func (t *TextView) numbersWidth() int {
	// The geometry is asked for many times a keystroke: keep the string.
	if n := len(t.lines); n != t.numFor || t.numStr == "" {
		t.numFor, t.numStr = n, strconv.Itoa(n)
	}
	return t.textWidth(t.numStr)
}

// gutterWidth is the pixel width reserved for the line-number gutter, or 0 when
// ShowLineNumbers is false. It sizes to the widest number (the last line's) plus
// padding, so the number column never jitters as the cursor moves between rows
// of different index widths.
func (t *TextView) gutterWidth() int {
	if !t.ShowLineNumbers {
		return 0
	}
	return t.gutterPadL() + t.numbersWidth() + t.gutterPadR()
}

// textLeftInset is where the text (and caret) begins, from the widget's left
// edge: right after the gutter when line numbers show (the gutter already
// carries its right padding), else a small base inset so text isn't flush to
// the border. Draw and caretAt share this so click-to-caret cannot drift.
func (t *TextView) textLeftInset() int {
	if t.ShowLineNumbers {
		return t.gutterWidth()
	}
	return scaled(4) + t.annGutter()
}

// drawSpans paints line at (x, y) as coloured runs: every rune starts
// at the base ink, spans overwrite the runes they cover (later spans
// win), and consecutive same-colour runes are coalesced into a single
// drawText so proportional fonts stay correctly kerned within a run.
// Out-of-range span bounds are clamped, so a highlighter can be sloppy
// about edges without corrupting the paint.
func (t *TextView) drawSpans(p painter.Painter, x, y int, line string, spans []TextSpan, base RGBA) {
	runes := []rune(line)
	if len(runes) == 0 {
		return
	}
	colors := make([]RGBA, len(runes))
	for i := range colors {
		colors[i] = base
	}
	for _, sp := range spans {
		s, e := sp.Start, sp.End
		if s < 0 {
			s = 0
		}
		if e > len(runes) {
			e = len(runes)
		}
		for j := s; j < e; j++ {
			colors[j] = sp.Color
		}
	}
	cx := x
	runStart := 0
	for i := 1; i <= len(runes); i++ {
		if i == len(runes) || colors[i] != colors[runStart] {
			seg := string(runes[runStart:i])
			t.drawText(p, cx, y, seg, colors[runStart])
			cx += t.textWidth(seg)
			runStart = i
		}
	}
}

// caretAt maps a widget-local (x, y) to a (line, col) caret position -- the
// inverse of Draw's placement, where line i sits at local y == 4+i*lineH and
// column c at local x == 4+gutterW+c*glyphAdvance. The line is clamped to the
// buffer and the column to that line's rune length; the column rounds to the
// nearest gap so a click on a glyph's right half lands after it. Callers
// guarantee len(lines) > 0 before calling.
func (t *TextView) caretAt(x, y int) (line, col int) {
	lineH := t.glyphHeight() + lineGap() // > 0: glyphHeight is always positive
	if inset := textInset(); y >= inset {
		line = (y - inset) / lineH
	}
	// Map the viewport row back to an absolute buffer line through the scroll
	// offset, so a click after scrolling lands on the line the user sees.
	line += t.clampedScrollLine()
	if line > len(t.lines)-1 {
		line = len(t.lines) - 1
	}
	adv := t.glyphAdvance() // > 0 for every real font (Draw assumes the same)
	col = (x - t.textLeftInset() + t.clampedScrollX() + adv/2) / adv
	if col < 0 {
		col = 0
	}
	if maxCol := len([]rune(t.lines[line])); col > maxCol {
		col = maxCol
	}
	return line, col
}

// CaretPixel returns the top-left device pixel of the caret cell for a 0-based
// (line, col) position, using the SAME layout Draw and caretAt share
// (textLeftInset + the gutter, and the line pitch) — so a host or a test harness
// can place/probe the caret without duplicating the gutter/advance math (which
// drifts the moment the gutter padding or font changes). It is the inverse of
// caretAt: caretAt(CaretPixel(l,c)) == (l,c) for an in-range cell.
func (t *TextView) CaretPixel(line, col int) (x, y int) {
	r := t.Bounds()
	x = r.X + t.textLeftInset() + col*t.glyphAdvance() - t.clampedScrollX()
	y = r.Y + textInset() + (line-t.clampedScrollLine())*(t.glyphHeight()+lineGap())
	return x, y
}

// clampCol clamps CursorCol to the current line's rune length, used
// after ArrowUp / ArrowDown lands on a shorter line.
func (t *TextView) clampCol() {
	_, col := t.caret()
	t.CursorCol().Set(col)
}
