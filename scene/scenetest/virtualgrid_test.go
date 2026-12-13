// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
	"github.com/go-widgets/toolkit/virtual"
)

// gridFixture is a VirtualGrid whose Render paints a selected and a hovered
// cell differently, the way an application keeps that state: in its own
// fields, reporting the cells it changes through MarkCellDirty.
type gridFixture struct {
	g          *virtual.VirtualGrid[int]
	m          *mvvm.ObservableList[int]
	sel, hover int
}

func newGridFixture() *gridFixture {
	items := make([]int, 40)
	for i := range items {
		items[i] = i
	}
	f := &gridFixture{m: mvvm.NewObservableList(items...), sel: -1, hover: -1}
	f.g = virtual.NewVirtualGrid(f.m, toolkit.Size{W: 20, H: 20},
		func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, item int) {
			p.FillRect(r, toolkit.RGB(uint8(40+item*7%200), uint8(i*29%255), 90))
			if i == f.sel {
				p.StrokeRect(r, toolkit.RGB(250, 20, 20), 2)
			}
			if i == f.hover {
				p.FillRect(toolkit.Rect{X: r.X + 6, Y: r.Y + 6, W: 8, H: 8}, toolkit.RGB(240, 240, 60))
			}
		})
	// 4 columns x 3.5 rows in view: the bottom row is cut by the viewport.
	f.g.SetBounds(Rect{X: 5, Y: 5, W: 90, H: 70})
	return f
}

func (f *gridFixture) setSelected(i int) {
	old := f.sel
	f.sel = i
	f.g.MarkCellDirty(old)
	f.g.MarkCellDirty(i)
}

func (f *gridFixture) setHover(i int) {
	old := f.hover
	f.hover = i
	f.g.MarkCellDirty(old)
	f.g.MarkCellDirty(i)
}

// Scrolling (wheel and programmatic) repaints the viewport with no Invalidate.
func TestVirtualGridScrollReportsItsOwnDamage(t *testing.T) {
	f := newGridFixture()
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	wheel := func(d int) func() {
		return func() { f.g.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: d}) }
	}
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		wheel(2),
		wheel(1),
		func() { f.g.ScrollBy(7) }, // a sub-row shift: the bottom row is cut mid-cell
		func() { f.g.ScrollTo(3) },
		func() { f.g.ScrollTo(1 << 20) },
		wheel(-3),
		func() { f.g.ScrollByRows(2) },
	})
}

// Every kind of model change repaints; replacing one item repaints its cell
// only (the unit test in package virtual asserts the rectangle).
func TestVirtualGridModelChangesReportTheirOwnDamage(t *testing.T) {
	f := newGridFixture()
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { f.m.Append(99) },
		func() { f.m.Insert(0, 55) },
		func() { f.m.RemoveAt(1) },
		func() { f.m.Move(2, 5) },
		func() { f.g.ScrollBy(35) },
		func() { f.m.Insert(0, 56) }, // above the viewport: the anchor keeps the cells
		func() { f.m.Clear() },
		func() { f.m.Append(make([]int, 40)...) },
	})
}

// Replacing an item repaints that cell, in view or half cut, and nothing else
// is needed.
func TestVirtualGridReplaceReportsItsCell(t *testing.T) {
	f := newGridFixture()
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { f.m.Set(0, 200) },
		func() { f.m.Set(5, 201) },
		func() { f.m.Set(14, 202) }, // the cut bottom row
		func() { f.m.Set(39, 203) }, // scrolled out of view
		func() { f.g.ScrollBy(25) },
		func() { f.m.Set(12, 204) },
	})
}

// A host-owned selection reports the cell it left and the cell it reached.
func TestVirtualGridSelectionReportsItsOwnDamage(t *testing.T) {
	f := newGridFixture()
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { f.setSelected(0) },
		func() { f.setSelected(5) },
		func() { f.setSelected(14) }, // the cut row
		func() { f.setSelected(14) }, // unchanged
		func() { f.setSelected(-1) },
		func() { f.g.ScrollBy(25) },
		func() { f.setSelected(13) },
		func() { f.setSelected(39) }, // out of view
	})
}

// A host-owned hover follows the pointer across cells.
func TestVirtualGridHoverReportsItsOwnDamage(t *testing.T) {
	f := newGridFixture()
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { f.setHover(0) },
		func() { f.setHover(1) },
		func() { f.setHover(5) },
		func() { f.setHover(14) },
		func() { f.setHover(-1) },
		func() { f.g.ScrollBy(25) },
		func() { f.setHover(13) },
		func() { f.setHover(3) },
	})
}

// A VirtualGrid that does not move reports nothing, and a scroll tick adds no
// allocation of its own to Render once warm.
func TestVirtualGridScrollRenderZeroAlloc(t *testing.T) {
	f := newGridFixture()
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	s := scene.New(root)
	buf := make([]byte, 4*100*80)
	p := painter.NewPixelPainter(buf, 100, 80)
	theme := toolkit.DefaultLight()
	f.g.ScrollBy(10)
	s.Render(p, theme)
	f.g.ScrollBy(-10)
	s.Render(p, theme)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			f.g.ScrollBy(10)
		} else {
			f.g.ScrollBy(-10)
		}
		s.Render(p, theme)
	})
	draw := testing.AllocsPerRun(200, func() { f.g.Draw(p, theme) })
	idle := testing.AllocsPerRun(200, func() { s.Render(p, theme) })
	t.Logf("scroll + Render: %.1f allocs/op, Draw alone: %.1f, idle Render: %.1f", got, draw, idle)
	if got > draw {
		t.Fatalf("VirtualGrid scroll + Render allocated %.1f objs/op, but Draw alone allocates %.1f", got, draw)
	}
	if idle != 0 {
		t.Fatalf("an unchanged VirtualGrid allocated %.1f objs/op per frame, want 0", idle)
	}
}

func newBigGrid(cell toolkit.Size, b Rect, n int) (*virtual.VirtualGrid[int], *mvvm.ObservableList[int]) {
	items := make([]int, n)
	for i := range items {
		items[i] = i
	}
	m := mvvm.NewObservableList(items...)
	g := virtual.NewVirtualGrid(m, cell,
		func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, item int) {
			p.FillRect(r, toolkit.RGB(uint8(40+item*7%200), uint8(i*29%255), 90))
		})
	g.SetBounds(b)
	return g, m
}

// A host that writes the public ScrollOffset (then MarkDirty) leaves the stored
// anchor stale; replacing an item must not make the view jump while reporting
// one cell.
func TestVirtualGridReplaceAfterDirectScrollOffsetWrite(t *testing.T) {
	g, m := newBigGrid(toolkit.Size{W: 20, H: 20}, Rect{X: 5, Y: 5, W: 80, H: 50}, 60)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { g.ScrollOffset = 120; g.MarkDirty() },
		func() { m.Set(30, 500) },
	})
}

// Same through CellSize: the anchor was computed for the old cell height.
func TestVirtualGridReplaceAfterDirectCellSizeWrite(t *testing.T) {
	g, m := newBigGrid(toolkit.Size{W: 20, H: 20}, Rect{X: 5, Y: 5, W: 80, H: 50}, 60)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { g.ScrollTo(100) },
		func() { g.CellSize = toolkit.Size{W: 40, H: 40}; g.MarkDirty() },
		func() { m.Set(10, 501) },
	})
}

// A grid narrower than one cell clips its painting to Bounds, so MarkCellDirty
// covers every painted pixel.
func TestVirtualGridNarrowerThanOneCell(t *testing.T) {
	sel := -1
	g := virtual.NewVirtualGrid(mvvm.NewObservableList(1, 2), toolkit.Size{W: 40, H: 20},
		func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, _ int) {
			p.FillRect(r, toolkit.RGB(uint8(40+i*60), 90, 90))
			if i == sel {
				p.FillRect(toolkit.Rect{X: r.X + 30, Y: r.Y + 2, W: 8, H: 8}, toolkit.RGB(240, 240, 60))
			}
		})
	g.SetBounds(Rect{X: 10, Y: 10, W: 25, H: 50})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, g)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { sel = 0; g.MarkCellDirty(0) },
		func() { sel = 1; g.MarkCellDirty(0); g.MarkCellDirty(1) },
	})
}
