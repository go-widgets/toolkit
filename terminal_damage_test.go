// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/toolkit/vt"
)

func tpos(line, col int) vt.Pos { return vt.Pos{Line: line, Col: col} }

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

func TestTerminalWriteOfIdenticalContentDamagesNothing(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("ab\x1b[H"))
	s.got = nil
	tm.Write([]byte("ab\x1b[H"))
	expectRects(t, s)
}

func TestTerminalScrollingWriteDamagesAll(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4"))
	s.got = nil
	tm.Write([]byte("\r\n5"))
	expectRects(t, s, Rect{})
}

func TestTerminalScrolledBackViewStaysPutOnOutput(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
	tm.ScrollBy(2)
	s.got = nil
	tm.Write([]byte("\r\n7"))
	expectRects(t, s) // the lines on display did not change
}

// Scrollback lines keep the width they had: after a resize the snapshot
// truncates the wider ones and pads the narrower ones.
func TestTerminalSnapshotNormalisesScrollbackWidths(t *testing.T) {
	for _, cols := range []int{4, 12} {
		tm, s := hostedTerm()
		tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
		tm.ScrollBy(2)
		tm.Screen().Resize(cols, 4)
		s.got = nil
		tm.Write([]byte("\r\n7"))
		var a, b termSnap
		tm.capture(&a)
		tm.capture(&b)
		if len(a.cells) != cols*4 || a.cols != cols {
			t.Fatalf("cols %d: snapshot has %d cells over %d cols", cols, len(a.cells), a.cols)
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
	tm.selA, tm.selB, tm.hasSel = tpos(0, 1), tpos(0, 3), true
	tm.markSelection(termSel{})
	expectRects(t, s, Rect{X: 8, Y: 0, W: 24, H: 12})
	// Extend across to the second row: row 0 grows to its end, row 1 appears.
	old := tm.selState()
	tm.selB = tpos(1, 2)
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
		tm.selA, tm.selB, tm.hasSel = tpos(0, 1), tpos(0, 3), true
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
	tm.selA, tm.selB, tm.hasSel = tpos(0, 1), tpos(0, 3), true
	if got := testing.AllocsPerRun(100, func() { tm.markSelection(old) }); got != 0 {
		t.Fatalf("unhosted selection report allocated %.1f objs/op", got)
	}
}

// A selection is anchored to scrollback lines: when output pushes lines into
// the scrollback it moves on screen even if no visible cell changed, so the
// whole widget is reported; without a selection only the cursor moved.
func TestTerminalSelectionAnchoredToScrollbackDamagesAllOnScroll(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("\x1b[4;1H")) // cursor on the last row of a blank screen
	s.got = nil
	tm.Write([]byte("\n")) // a blank line scrolls into the scrollback
	for _, r := range s.got {
		if r == (Rect{}) {
			t.Fatalf("no selection: got the whole widget %v", s.got)
		}
	}
	s.got = nil
	tm.selA, tm.selB, tm.hasSel = tpos(2, 0), tpos(2, 3), true
	tm.Write([]byte("\n"))
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("with a selection: got %v, want the whole widget", s.got)
	}
}
