// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/vt"
)

func tpos(line, col int) vt.Pos { return vt.Pos{Line: line, Col: col} }

// termSize is the terminal's grid, columns then rows.
func termSize(t *Terminal) (int, int) { return t.Screen().Cols(), t.Screen().Rows() }

// hostedTerm is an 8 x 4 terminal of 8 x 12 cells flush against its frame.
func hostedTerm() (*Terminal, *recSink) {
	t := NewTerminal(8, 4, 10)
	t.SetPadding(0)
	t.SetCellSize(8, 12)
	t.SetBounds(Rect{X: 7, Y: 5, W: 64, H: 48})
	s := &recSink{}
	t.SetDamageSink(s)
	return t, s
}

func expectRects(t *testing.T, s *recSink, want ...Rect) {
	t.Helper()
	if len(s.got) != len(want) {
		t.Fatalf("got %v, want %v", s.got, want)
	}
	for i := range want {
		if s.got[i] != want[i] {
			t.Fatalf("got %v, want %v", s.got, want)
		}
	}
	s.got = nil
}

func TestTerminalWriteDamagesTheChangedCellsAndTheCursor(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("ab"))
	// "ab" at columns 0-1 of row 0; the cursor moves from column 0 to 2.
	expectRects(t, s, Rect{X: 0, Y: 0, W: 24, H: 12})
	tm.Write([]byte("\x1b[3;5Hz"))
	// The cursor leaves (row 0, col 2); "z" lands at (2,4) and the cursor ends at (2,5).
	expectRects(t, s, Rect{X: 16, Y: 0, W: 8, H: 12}, Rect{X: 32, Y: 24, W: 16, H: 12})
}

// vt reports the cells a write touched without comparing values (it keeps no
// copy of the screen), so rewriting a cell with its own content damages it.
func TestTerminalWriteOfIdenticalContentDamagesTheWrittenSpan(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("ab\x1b[H"))
	s.got = nil
	tm.Write([]byte("ab\x1b[H"))
	expectRects(t, s, Rect{X: 0, Y: 0, W: 16, H: 12})
}

// A write that changes nothing (a cursor report request, say) damages nothing.
func TestTerminalWriteOfNothingDamagesNothing(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("ab"))
	s.got = nil
	tm.Write(nil)
	expectRects(t, s)
}

func TestTerminalScrollingWriteDamagesAll(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4"))
	s.got = nil
	tm.Write([]byte("\r\n5"))
	expectRects(t, s, Rect{})
}

// The model keeps a scrolled-back view on the lines it shows, and reports any
// output while scrolled back as damaging the whole view.
func TestTerminalScrolledBackViewStaysPutOnOutput(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
	tm.ScrollBy(2)
	s.got = nil
	tm.Write([]byte("\r\n7"))
	expectRects(t, s, Rect{})
	if got := tm.ScrollOffset().Get(); got != 3 {
		t.Fatalf("offset %d, want 3 (the view stayed on its lines)", got)
	}
	if got := tm.Screen().ViewOffset(); got != 3 {
		t.Fatalf("model offset %d, want 3", got)
	}
}

// The observable follows the model's clamping and the alternate screen (which
// has no history), and a stale one is resynchronised on read.
func TestTerminalScrollOffsetFollowsTheModel(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
	tm.ScrollOffset().Set(99)
	if got := tm.ScrollOffset().Get(); got != tm.Screen().ScrollbackLen() {
		t.Fatalf("offset %d, want the history length %d", got, tm.Screen().ScrollbackLen())
	}
	tm.Screen().ScrollView(-1) // the model moved by itself
	if got := tm.ScrollOffset().Get(); got != tm.Screen().ViewOffset() {
		t.Fatalf("stale offset %d, model %d", got, tm.Screen().ViewOffset())
	}
	s.got = nil
	tm.Write([]byte("\x1b[?1049h"))
	tm.ScrollOffset().Set(2) // no history on the alternate screen
	if got := tm.ScrollOffset().Get(); got != 0 {
		t.Fatalf("alternate screen offset %d, want 0", got)
	}
}

// A wide character takes two cells: its band covers both, and so does the
// cursor sitting on either.
func TestTerminalWideCellDamageCoversBothCells(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("\x1b[1;3H世\x1b[H"))
	s.got = nil
	tm.Write([]byte("\x1b[1;3H")) // the cursor onto the lead
	tm.Write([]byte("\x1b[1;4H")) // then onto the tail
	if len(s.got) == 0 {
		t.Fatal("no damage for the cursor moves")
	}
	for _, r := range s.got {
		if r.X%8 != 0 || r.W%8 != 0 {
			t.Fatalf("%v cuts a cell", r)
		}
	}
	s.got = nil
	tm.Write([]byte("\x1b[1;4Hx")) // overwrite the tail: the pair is rewritten
	if len(s.got) != 1 || s.got[0].X > 16 || s.got[0].X+s.got[0].W < 32 {
		t.Fatalf("got %v, want a band over columns 2-3", s.got)
	}
}

// A band that starts on a tail or ends on a lead is widened to the whole pair.
func TestTerminalBandsAreWidenedToWholeWidePairs(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("世"))
	s.got = nil
	tm.markBand(0, 1, 1) // the tail alone
	expectRects(t, s, Rect{X: 0, Y: 0, W: 16, H: 12})
	tm.markBand(0, 0, 0) // the lead alone
	expectRects(t, s, Rect{X: 0, Y: 0, W: 16, H: 12})
}

// Dragging back onto the anchor drops the selection; a drag whose lines were
// renumbered by an eviction is over.
func TestTerminalDragBackToTheAnchorAndAcrossAnEviction(t *testing.T) {
	cw, ch := GlyphAdvance(), GlyphHeight()
	tm, _ := newTestTerminal(t, 8, 2)
	tm.Write([]byte("hello"))
	tm.OnEvent(Event{Kind: EventClick, X: cw, Y: 0})
	tm.OnEvent(Event{Kind: EventMouseDrag, X: 3 * cw, Y: 0})
	if tm.Selection() != "ell" {
		t.Fatalf("selection %q, want ell", tm.Selection())
	}
	tm.OnEvent(Event{Kind: EventMouseDrag, X: cw, Y: 0})
	if tm.Selection() != "" {
		t.Fatalf("selection %q after dragging back to the anchor", tm.Selection())
	}
	small := NewTerminal(8, 2, 1)
	small.SetPadding(0)
	small.SetBounds(Rect{W: 8 * cw, H: 2 * ch})
	small.Write([]byte("a\r\nb\r\nc"))
	small.OnEvent(Event{Kind: EventClick, X: 0, Y: 0})
	small.Write([]byte("\r\nd\r\ne")) // evicts lines: the anchor is stale
	small.OnEvent(Event{Kind: EventMouseDrag, X: 3 * cw, Y: ch})
	if small.Selection() != "" || small.selecting {
		t.Fatalf("a drag across an eviction made a selection %q", small.Selection())
	}
}

func TestTerminalWideCellIsDrawnOnceAcrossTwoColumns(t *testing.T) {
	tm, _ := hostedTerm()
	tm.Write([]byte("a世b"))
	p := &swipeRec{}
	tm.Draw(p, DefaultLight())
	want := []Rect{{X: 7, Y: 5, W: 8, H: 12}, {X: 7 + 8, Y: 5, W: 16, H: 12}, {X: 7 + 24, Y: 5, W: 8, H: 12}}
	if len(p.clips) != len(want) {
		t.Fatalf("clips %v, want %v", p.clips, want)
	}
	for i := range want {
		if p.clips[i] != want[i] {
			t.Fatalf("clips %v, want %v", p.clips, want)
		}
	}
}

func TestTerminalCursorOnAWidePairInvertsBothCells(t *testing.T) {
	tm, _ := newTestTerminal(t, 6, 2)
	cw, ch := GlyphAdvance(), GlyphHeight()
	w, h := 6*cw, 2*ch
	theme := DefaultLight()
	for _, seq := range []string{"世\x1b[1;1H", "世\x1b[1;2H"} { // on the lead, then the tail
		tm.Write([]byte("\x1b[2J\x1b[H" + seq))
		buf := makeSurface(w, h)
		tm.Draw(newP(buf, w), theme)
		if pixelAt(buf, w, 2*cw-1, 1) != theme.OnSurface || pixelAt(buf, w, 0, 1) != theme.OnSurface {
			t.Errorf("%q: the cursor did not invert both cells", seq)
		}
	}
}

// Each glyph is drawn inside a clip of exactly its own cell, so the damage of
// one cell is exact whatever the font's metrics are.
func TestTerminalClipsEachGlyphToItsCell(t *testing.T) {
	tm, _ := hostedTerm()
	tm.Write([]byte("a b"))
	p := &swipeRec{}
	tm.Draw(p, DefaultLight())
	want := []Rect{{X: 7, Y: 5, W: 8, H: 12}, {X: 7 + 16, Y: 5, W: 8, H: 12}}
	if len(p.clips) != len(want) || p.clips[0] != want[0] || p.clips[1] != want[1] {
		t.Fatalf("clips %v, want %v", p.clips, want)
	}
	if p.popped != len(want) {
		t.Fatalf("%d clips popped, want %d", p.popped, len(want))
	}
}

func TestTerminalScrollByDamagesAll(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5"))
	s.got = nil
	tm.ScrollBy(1)
	expectRects(t, s, Rect{})
	tm.ScrollBy(0) // no change
	expectRects(t, s)
}

func TestTerminalWholeWidgetEvents(t *testing.T) {
	tm, s := hostedTerm()
	for name, f := range map[string]func(){
		"focus":    func() { tm.SetFocused(true) },
		"resize":   func() { tm.SetBounds(Rect{X: 7, Y: 5, W: 80, H: 48}) },
		"cellsize": func() { tm.SetCellSize(9, 13) },
		"padding":  func() { tm.SetPadding(2) },
		"font":     func() { tm.SetFont(nil) },
	} {
		s.got = nil
		f()
		if len(s.got) == 0 || s.got[0] != (Rect{}) {
			t.Errorf("%s: got %v, want the whole widget", name, s.got)
		}
	}
	s.got = nil
	tm.SetFocused(true) // unchanged
	tm.SetBounds(Rect{X: 17, Y: 5, W: 80, H: 48})
	expectRects(t, s)
}

func TestTerminalSelectionDamagesTheHighlightedCells(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("abcdefgh\r\nijklmnop"))
	s.got = nil
	tm.Screen().SetSelection(tpos(0, 1), tpos(0, 3))
	tm.markSelection(termSel{})
	expectRects(t, s, Rect{X: 8, Y: 0, W: 24, H: 12})
	// Extend across to the second row: row 0 grows to its end, row 1 appears.
	old := tm.selState()
	tm.Screen().SetSelection(tpos(0, 1), tpos(1, 2))
	tm.markSelection(old)
	expectRects(t, s, Rect{X: 8, Y: 0, W: 56, H: 12}, Rect{X: 0, Y: 12, W: 24, H: 12})
	// Dropping it damages what it covered.
	tm.ClearSelection()
	expectRects(t, s, Rect{X: 8, Y: 0, W: 56, H: 12}, Rect{X: 0, Y: 12, W: 24, H: 12})
}

func TestTerminalDamageIsClippedToTheBounds(t *testing.T) {
	tm, s := hostedTerm()
	tm.SetBounds(Rect{X: 7, Y: 5, W: 60, H: 40}) // 7 x 3 cells, 4 px and 4 px spare
	s.got = nil
	tm.Write([]byte("\x1b[1;1H1234567"))
	for _, r := range s.got {
		if r.X < 0 || r.Y < 0 || r.X+r.W > 60 || r.Y+r.H > 40 {
			t.Fatalf("%v leaves the 60 x 40 bounds", r)
		}
	}
}

func TestTerminalUnhostedDamageAllocatesNothing(t *testing.T) {
	tm := NewTerminal(8, 4, 10)
	tm.SetPadding(0)
	tm.SetCellSize(8, 12)
	tm.SetBounds(Rect{W: 64, H: 48})
	tm.ScrollOffset()
	n := []byte("ab")
	if got := testing.AllocsPerRun(100, func() {
		tm.Write(n)
		tm.ScrollBy(1)
		tm.ScrollBy(-1)
		tm.SetFocused(true)
		tm.SetFocused(false)
		tm.SetBounds(Rect{W: 64, H: 48})
		tm.ClearSelection()
	}); got != 0 {
		t.Fatalf("unhosted terminal allocated %.1f objs/op", got)
	}
}

// Without a known cell size nothing can be located: every report is the
// whole widget, whichever of the two metrics is missing.
func TestTerminalWithoutCellMetricsDamagesAll(t *testing.T) {
	for name, set := range map[string]func(*Terminal){
		"cellW": func(tm *Terminal) { tm.cellW = 0 },
		"cellH": func(tm *Terminal) { tm.cellH = 0 },
	} {
		tm, s := hostedTerm()
		set(tm)
		tm.Write([]byte("ab"))
		if len(s.got) != 1 || s.got[0] != (Rect{}) {
			t.Errorf("%s write: got %v, want the whole widget", name, s.got)
		}
		s.got = nil
		tm.Screen().SetSelection(tpos(0, 1), tpos(0, 3))
		tm.markSelection(termSel{})
		if len(s.got) != 1 || s.got[0] != (Rect{}) {
			t.Errorf("%s selection: got %v, want the whole widget", name, s.got)
		}
	}
}

// A band that lies wholly outside the bounds, or only touches their edge,
// reports nothing (and never an empty rectangle, which means "everything").
func TestTerminalBandsOutsideTheBoundsReportNothing(t *testing.T) {
	tm, s := hostedTerm() // 64 x 48 bounds, 8 x 12 cells
	tm.markBand(0, 8, 8)  // starts exactly at the right edge
	tm.markBand(0, 9, 9)  // beyond it
	tm.markBand(4, 0, 0)  // starts exactly at the bottom edge
	tm.markBand(5, 0, 0)  // beyond it
	expectRects(t, s)
	tm.markBand(0, 7, 9) // straddles the right edge: clipped
	expectRects(t, s, Rect{X: 56, Y: 0, W: 8, H: 12})
	tm.markBand(3, 0, 0)
	expectRects(t, s, Rect{X: 0, Y: 36, W: 8, H: 12})
}

// Selection changes on an unhosted terminal allocate nothing either.
func TestTerminalUnhostedSelectionAllocatesNothing(t *testing.T) {
	tm := NewTerminal(8, 4, 10)
	tm.SetPadding(0)
	tm.SetCellSize(8, 12)
	tm.SetBounds(Rect{W: 64, H: 48})
	tm.ScrollOffset()
	tm.Write([]byte("abcdefgh"))
	old := termSel{}
	tm.Screen().SetSelection(tpos(0, 1), tpos(0, 3))
	if got := testing.AllocsPerRun(100, func() { tm.markSelection(old) }); got != 0 {
		t.Fatalf("unhosted selection report allocated %.1f objs/op", got)
	}
}

// The model keeps a selection on the same text when output scrolls it into
// the history, and clears it when a cell inside it changes.
func TestTerminalSelectionKeptAcrossScrollAndClearedOnChange(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("abc\r\ndef"))
	tm.Screen().SetSelection(tpos(0, 0), tpos(0, 2))
	tm.Write([]byte("\r\n\r\n\r\n\r\n")) // "abc" is now in the history
	if got := tm.Selection(); got != "abc" {
		t.Fatalf("selection after the scroll = %q, want abc", got)
	}
	tm.Screen().ClearSelection()
	tm.Write([]byte("\x1b[Hxyz\x1b[H"))
	sb := tm.Screen().ScrollbackLen()
	tm.Screen().SetSelection(tpos(sb, 0), tpos(sb, 2))
	if tm.Selection() != "xyz" {
		t.Fatalf("selection = %q, want xyz", tm.Selection())
	}
	s.got = nil
	tm.Write([]byte("Q"))
	if tm.Selection() != "" {
		t.Fatalf("selection %q survived a change inside it", tm.Selection())
	}
	if len(s.got) == 0 {
		t.Fatal("the cleared highlight was not reported")
	}
}

// Lines evicted from the history renumber every position: a selection then
// is reported with the whole widget.
func TestTerminalEvictionWithASelectionDamagesAll(t *testing.T) {
	tm := NewTerminal(8, 4, 1)
	tm.SetPadding(0)
	tm.SetCellSize(8, 12)
	tm.SetBounds(Rect{X: 7, Y: 5, W: 64, H: 48})
	s := &recSink{}
	tm.SetDamageSink(s)
	tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
	tm.Screen().SetSelection(tm.Screen().ViewPos(3, 0), tm.Screen().ViewPos(3, 0))
	s.got = nil
	tm.Write([]byte("\r\n7"))
	expectRects(t, s, Rect{})
}

// The eviction rule stands on its own: with nothing damaged in the model, a
// selection that was held while lines were evicted still reports everything,
// and without a selection the same eviction reports nothing.
func TestTerminalEvictionRuleIsIndependentOfTheModelsDamage(t *testing.T) {
	tm, s := hostedTerm()
	tm.Screen().SetSelection(tpos(0, 1), tpos(0, 3))
	tm.Screen().ClearDamage()
	s.got = nil
	held := tm.selState()
	ev := tm.Screen().Evicted()
	tm.markWritten(tm.cursorState(), held, ev-1)
	expectRects(t, s, Rect{})
	tm.markWritten(tm.cursorState(), held, ev)
	expectRects(t, s)
	tm.Screen().ClearSelection()
	tm.Screen().ClearDamage()
	s.got = nil
	tm.markWritten(tm.cursorState(), termSel{}, ev-1)
	expectRects(t, s)
}

// A write that changes every row end to end is one whole-widget report, not
// a band per row.
func TestTerminalWriteOfEveryCellDamagesAllAsOne(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx")) // 4 rows of 8, no scroll
	expectRects(t, s, Rect{})
}
