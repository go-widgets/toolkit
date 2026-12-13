// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

type rectSink struct{ got []toolkit.Rect }

func (s *rectSink) Damage(r toolkit.Rect) { s.got = append(s.got, r) }

// damageGrid is 4 columns of 20x20 cells in a 80x50 viewport: 2.5 rows show.
func damageGrid() (*VirtualGrid[int], *mvvm.ObservableList[int], *rectSink) {
	m := mvvm.NewObservableList(make([]int, 40)...)
	g := NewVirtualGrid(m, toolkit.Size{W: 20, H: 20},
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 50})
	s := &rectSink{}
	g.SetDamageSink(s)
	return g, m, s
}

func TestVirtualGridReportsEachKindOfChange(t *testing.T) {
	g, m, s := damageGrid()
	moved := map[string]func(){
		"ScrollTo":     func() { g.ScrollTo(20) },
		"ScrollBy":     func() { g.ScrollBy(-5) },
		"ScrollByRows": func() { g.ScrollByRows(1) },
		"wheel":        func() { g.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 1}) },
		"Insert":       func() { m.Insert(0, 1) },
		"RemoveAt":     func() { m.RemoveAt(0) },
		"Move":         func() { m.Move(0, 2) },
		"Clear":        func() { m.Clear(); m.Append(make([]int, 40)...) },
	}
	for name, do := range moved {
		g.ScrollTo(15) // a known, mid-range offset
		before := len(s.got)
		do()
		if len(s.got) == before {
			t.Errorf("%s reported no damage", name)
		}
	}
}

func TestVirtualGridNoOpScrollReportsNothing(t *testing.T) {
	g, _, s := damageGrid()
	g.ScrollTo(0) // already at the top
	g.ScrollBy(-9)
	if len(s.got) != 0 {
		t.Fatalf("a scroll that moved nothing reported %v", s.got)
	}
}

func TestVirtualGridReplaceReportsExactlyItsCell(t *testing.T) {
	g, m, s := damageGrid()
	m.Set(5, 7) // row 1, column 1
	want := toolkit.Rect{X: 20, Y: 20, W: 20, H: 20}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set reported %v, want exactly [%v]", s.got, want)
	}
	s.got = nil
	m.Set(9, 7) // row 2, cut by the viewport at y=50
	want = toolkit.Rect{X: 20, Y: 40, W: 20, H: 10}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set on the cut row reported %v, want exactly [%v]", s.got, want)
	}
	s.got = nil
	m.Set(39, 7) // far below the viewport
	if len(s.got) != 0 {
		t.Fatalf("Set out of view reported %v", s.got)
	}
	_ = g
}

func TestVirtualGridCellRect(t *testing.T) {
	g, _, _ := damageGrid()
	g.ScrollTo(5)
	for _, c := range []struct {
		i    int
		want toolkit.Rect
		ok   bool
	}{
		{0, toolkit.Rect{X: 0, Y: 0, W: 20, H: 15}, true},   // top edge cut
		{7, toolkit.Rect{X: 60, Y: 15, W: 20, H: 20}, true}, // whole cell
		{9, toolkit.Rect{X: 20, Y: 35, W: 20, H: 15}, true}, // bottom edge cut
		{12, toolkit.Rect{}, false},                         // row 3, below
		{-1, toolkit.Rect{}, false},                         // not a cell
		{40, toolkit.Rect{}, false},                         // past the model
	} {
		r, ok := g.CellRect(c.i)
		if ok != c.ok || (ok && r != c.want) {
			t.Errorf("CellRect(%d) = %v, %v; want %v, %v", c.i, r, ok, c.want, c.ok)
		}
	}
}

// A grid with no room or no cell size has no cell rectangles, and asking for
// one neither panics nor reports.
func TestVirtualGridCellRectDegenerateGrids(t *testing.T) {
	g, _, s := damageGrid()
	g.SetBounds(toolkit.Rect{W: 0, H: 50})
	if r, ok := g.CellRect(0); ok {
		t.Errorf("zero width: CellRect(0) = %v, true", r)
	}
	g.SetBounds(toolkit.Rect{W: 80, H: 50})
	g.CellSize.H = 0
	if r, ok := g.CellRect(0); ok {
		t.Errorf("zero cell height: CellRect(0) = %v, true", r)
	}
	g.CellSize = toolkit.Size{W: 0, H: 20}
	if r, ok := g.CellRect(0); ok {
		t.Errorf("zero cell width: CellRect(0) = %v, true", r)
	}
	g.CellSize = toolkit.Size{W: 20, H: -20}
	if r, ok := g.CellRect(0); ok {
		t.Errorf("negative cell height: CellRect(0) = %v, true", r)
	}
	g.MarkCellDirty(0)
	if len(s.got) != 0 {
		t.Fatalf("reported %v", s.got)
	}
}

func TestVirtualGridMarkCellDirtyOutOfViewReportsNothing(t *testing.T) {
	g, _, s := damageGrid()
	g.MarkCellDirty(-1)
	g.MarkCellDirty(39)
	g.MarkCellDirty(400)
	if len(s.got) != 0 {
		t.Fatalf("reported %v", s.got)
	}
	g.MarkCellDirty(1)
	if len(s.got) != 1 {
		t.Fatalf("a visible cell reported %v", s.got)
	}
}

// A grid narrower than one cell lays out one column; CellRect clips the cell to
// the grid width, which Draw clips to as well.
func TestVirtualGridCellRectNarrowerThanOneCell(t *testing.T) {
	g, _, _ := damageGrid()
	g.SetBounds(toolkit.Rect{X: 10, Y: 10, W: 12, H: 50})
	want := toolkit.Rect{X: 0, Y: 20, W: 12, H: 20}
	if r, ok := g.CellRect(1); !ok || r != want {
		t.Fatalf("CellRect(1) = %v, %v; want %v, true", r, ok, want)
	}
}

// Replacing an item reports its cell and leaves the scroll offset exactly as the
// host set it, even when the stored anchor is stale.
func TestVirtualGridReplaceLeavesOffsetAlone(t *testing.T) {
	g, m, s := damageGrid()
	g.ScrollOffset = 70 // a direct write: the anchor still says row 0
	g.MarkDirty()
	s.got = nil
	m.Set(30, 9)
	if g.ScrollOffset != 70 {
		t.Fatalf("Set moved ScrollOffset to %d, want 70", g.ScrollOffset)
	}
	if len(s.got) != 0 { // item 30 is row 7: out of view at offset 70
		t.Fatalf("Set reported %v", s.got)
	}
}
