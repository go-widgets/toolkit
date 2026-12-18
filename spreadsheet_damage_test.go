// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// hostedSheet is a 5 x 6 sheet that fits entirely in its bounds, at (7,5).
func hostedSheet() (*Spreadsheet, *recSink) {
	sp := NewSpreadsheet(5, 6)
	sp.SetBounds(Rect{X: 7, Y: 5, W: spRowHdrW() + 5*spColW() + 20, H: spHeaderH() + 6*spRowH() + 20})
	s := &recSink{}
	sp.SetDamageSink(s)
	return sp, s
}

// local cell and header rectangles of a sheet that is not scrolled.
func sheetCell(col, row int) Rect {
	return Rect{X: spRowHdrW() + col*spColW(), Y: spHeaderH() + row*spRowH(), W: spColW(), H: spRowH()}
}
func sheetColHdr(col int) Rect {
	return Rect{X: spRowHdrW() + col*spColW(), Y: 0, W: spColW(), H: spHeaderH()}
}
func sheetRowHdr(row int) Rect {
	return Rect{X: 0, Y: spHeaderH() + row*spRowH(), W: spRowHdrW(), H: spRowH()}
}

func TestSpreadsheetSetCellDamagesTheCell(t *testing.T) {
	sp, s := hostedSheet()
	sp.SetCell(2, 3, "42")
	expectRects(t, s, sheetCell(2, 3))
	sp.SetCell(2, 3, "42") // same value: nothing
	expectRects(t, s)
	sp.SetCell(2, 3, "42.0") // another spelling of the same number
	expectRects(t, s)
}

func TestSpreadsheetSetCellDamagesTheDependents(t *testing.T) {
	sp, s := hostedSheet()
	sp.SetCell(0, 0, "1")
	sp.SetCell(1, 0, "=A1*2")
	sp.SetCell(1, 1, "=B1+1")
	s.got = nil
	sp.SetCell(0, 0, "5")
	expectRects(t, s, sheetCell(0, 0), sheetCell(1, 0), sheetCell(1, 1))
}

func TestSpreadsheetManyChangedCellsDamageAll(t *testing.T) {
	sp, s := hostedSheet()
	sp.SetCell(0, 0, "1")
	for row := 0; row < 6; row++ {
		for col := 1; col < 5; col++ {
			sp.SetCell(col, row, "=A1")
		}
	}
	s.got = nil
	sp.SetCell(0, 0, "2") // 25 cells change
	expectRects(t, s, Rect{})
}

func TestSpreadsheetOffscreenCellDamagesNothing(t *testing.T) {
	sp := NewSpreadsheet(5, 40)
	sp.SetBounds(Rect{X: 0, Y: 0, W: spRowHdrW() + 5*spColW() + 20, H: spHeaderH() + 5*spRowH()})
	s := &recSink{}
	sp.SetDamageSink(s)
	sp.SetCell(1, 30, "x")
	expectRects(t, s)
	sp.SetCell(1, 1, "x")
	expectRects(t, s, sheetCell(1, 1))
}

func TestSpreadsheetSelectionMoveDamagesBothCellsAndTheirHeaders(t *testing.T) {
	sp, s := hostedSheet()
	sp.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"})
	expectRects(t, s, sheetCell(0, 0), sheetCell(0, 1), sheetColHdr(0), sheetRowHdr(0), sheetColHdr(0), sheetRowHdr(1))
	sp.OnEvent(Event{Kind: EventClick, X: spRowHdrW() + 3*spColW() + 4, Y: spHeaderH() + 4*spRowH() + 4})
	expectRects(t, s, sheetCell(0, 1), sheetCell(3, 4), sheetColHdr(0), sheetRowHdr(1), sheetColHdr(3), sheetRowHdr(4))
	sp.OnEvent(Event{Kind: EventClick, X: spRowHdrW() + 3*spColW() + 9, Y: spHeaderH() + 4*spRowH() + 9}) // same cell
	expectRects(t, s)
	sp.OnEvent(Event{Kind: EventClick, X: 2, Y: 2}) // a header band selects nothing
	expectRects(t, s)
}

func TestSpreadsheetCursorThatScrollsDamagesAll(t *testing.T) {
	sp := NewSpreadsheet(5, 40)
	sp.SetBounds(Rect{X: 0, Y: 0, W: spRowHdrW() + 5*spColW() + 20, H: spHeaderH() + 5*spRowH()})
	s := &recSink{}
	sp.SetDamageSink(s)
	for i := 0; i < 5; i++ {
		sp.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"})
	}
	if r, c := sp.ScrollOffset(); r != 0 || c == 0 {
		t.Fatalf("expected the sheet to have scrolled rows, got offset (%d,%d)", r, c)
	}
	last := s.got[len(s.got)-1]
	if last != (Rect{}) {
		t.Fatalf("last report %v, want the whole widget", last)
	}
}

func TestSpreadsheetScrollDamagesAll(t *testing.T) {
	sp := NewSpreadsheet(5, 40)
	sp.SetBounds(Rect{X: 0, Y: 0, W: spRowHdrW() + 5*spColW() + 20, H: spHeaderH() + 5*spRowH()})
	s := &recSink{}
	sp.SetDamageSink(s)
	sp.ScrollBy(0, 3)
	expectRects(t, s, Rect{})
	sp.ScrollBy(0, 0)
	expectRects(t, s)
	sp.OnEvent(Event{Kind: EventScroll, Delta: -1})
	expectRects(t, s, Rect{})
	sp.ScrollBy(0, -99) // clamped to the top, which is a move
	expectRects(t, s, Rect{})
	sp.ScrollBy(0, -1) // already at the top
	expectRects(t, s)
}

func TestSpreadsheetEditorDamagesItsCell(t *testing.T) {
	sp, s := hostedSheet()
	sp.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowRight"})
	s.got = nil
	sp.BeginEdit()
	expectRects(t, s, sheetCell(1, 0))
	sp.OnEvent(Event{Kind: EventChar, Code: "7"})
	// The editor's own damage, forwarded (the text and the caret): its cell.
	expectRects(t, s, sheetCell(1, 0), sheetCell(1, 0))
	sp.CancelEdit()
	expectRects(t, s, sheetCell(1, 0))
	sp.CancelEdit() // nothing open
	expectRects(t, s)

	sp.BeginEdit()
	sp.OnEvent(Event{Kind: EventChar, Code: "9"})
	s.got = nil
	sp.CommitEdit() // value changed: the cell once
	expectRects(t, s, sheetCell(1, 0))
	sp.BeginEdit()
	s.got = nil
	sp.CommitEdit() // value unchanged: the editor overlay still goes
	expectRects(t, s, sheetCell(1, 0))
}

func TestSpreadsheetEnterCommitsAndMoves(t *testing.T) {
	sp, s := hostedSheet()
	sp.OnEvent(Event{Kind: EventChar, Code: "3"})
	s.got = nil
	sp.OnEvent(Event{Kind: EventKeyDown, Code: "Enter"})
	expectRects(t, s, sheetCell(0, 0), sheetCell(0, 0), sheetCell(0, 1), sheetColHdr(0), sheetRowHdr(0), sheetColHdr(0), sheetRowHdr(1))
}

func TestSpreadsheetWholeWidgetEvents(t *testing.T) {
	sp, s := hostedSheet()
	b := sp.Bounds()
	for name, f := range map[string]func(){
		"focus":  func() { sp.SetFocused(true) },
		"resize": func() { sp.SetBounds(Rect{X: b.X, Y: b.Y, W: b.W + 5, H: b.H}) },
		"font":   func() { sp.SetFont(nil) },
	} {
		s.got = nil
		f()
		if len(s.got) == 0 || s.got[0] != (Rect{}) {
			t.Errorf("%s: got %v, want the whole widget", name, s.got)
		}
	}
	s.got = nil
	sp.SetFocused(true)
	r := sp.Bounds()
	sp.SetBounds(Rect{X: r.X + 9, Y: r.Y, W: r.W, H: r.H}) // a pure move
	expectRects(t, s)
}

// Unhosted, SetCell costs what the formula model's own SetCell costs: the
// before/after comparison is skipped.
func TestSpreadsheetUnhostedSetCellAddsNoAllocation(t *testing.T) {
	sp := NewSpreadsheet(5, 6)
	ref := sp.cur
	model := testing.AllocsPerRun(100, func() { sp.model.SetCell(ref, "7") })
	if got := testing.AllocsPerRun(100, func() { sp.SetCell(0, 0, "7") }); got > model {
		t.Fatalf("Spreadsheet.SetCell allocated %.1f objs/op, the model alone %.1f", got, model)
	}
}

func TestSpreadsheetUnhostedDamageAllocatesNothing(t *testing.T) {
	sp := NewSpreadsheet(5, 40)
	sp.SetBounds(Rect{X: 0, Y: 0, W: spRowHdrW() + 5*spColW() + 20, H: spHeaderH() + 5*spRowH()})
	down := Event{Kind: EventKeyDown, Code: "ArrowDown"}
	up := Event{Kind: EventKeyDown, Code: "ArrowUp"}
	if got := testing.AllocsPerRun(100, func() {
		sp.OnEvent(down)
		sp.OnEvent(up)
		sp.ScrollBy(0, 1)
		sp.ScrollBy(0, -1)
		sp.SetFocused(true)
		sp.SetFocused(false)
		sp.SetBounds(Rect{X: 0, Y: 0, W: spRowHdrW() + 5*spColW() + 20, H: spHeaderH() + 5*spRowH()})
	}); got != 0 {
		t.Fatalf("unhosted sheet allocated %.1f objs/op", got)
	}
}

// A cell scrolled out of view on any side, or only touching the grid's edge,
// reports nothing (an empty rectangle would mean "everything").
func TestSpreadsheetCellsOutsideTheViewReportNothing(t *testing.T) {
	sp := NewSpreadsheet(20, 40)
	sp.SetBounds(Rect{X: 0, Y: 0, W: spRowHdrW() + 3*spColW() + 8, H: spHeaderH() + 3*spRowH() + 8})
	s := &recSink{}
	sp.SetDamageSink(s)
	sp.ScrollBy(5, 5)
	s.got = nil
	for _, c := range [][2]int{{4, 6}, {6, 4}, {4, 4}, {19, 6}, {6, 39}, {5 + 4, 5 + 4}} {
		sp.markCell(c[0], c[1])
	}
	expectRects(t, s)
	// markClipped with a cell that merely abuts the clip.
	sp.markClipped(Rect{X: 10, Y: 0, W: 5, H: 5}, Rect{X: 0, Y: 0, W: 10, H: 10}, Rect{})
	sp.markClipped(Rect{X: 0, Y: 10, W: 5, H: 5}, Rect{X: 0, Y: 0, W: 10, H: 10}, Rect{})
	expectRects(t, s)
}

// An unhosted sheet does not look at its cells when one is set.
func TestSpreadsheetUnhostedSetCellKeepsNoSnapshot(t *testing.T) {
	sp := NewSpreadsheet(5, 6)
	sp.SetBounds(Rect{W: 200, H: 150})
	sp.SetCell(1, 1, "3")
	if cap(sp.vals) != 0 {
		t.Fatalf("unhosted SetCell snapshotted %d cells", cap(sp.vals))
	}
}
