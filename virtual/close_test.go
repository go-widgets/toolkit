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

// After Close, no call subscribes again, not even after a Model is assigned:
// the model must keep no reference to a closed list.
func TestVirtualListCloseIsFinal(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(v *VirtualList[int])
	}{
		{"Draw", func(v *VirtualList[int]) { v.Draw(&recPainter{}, theme()) }},
		{"ScrollTo", func(v *VirtualList[int]) { v.ScrollTo(30) }},
		{"ScrollBy", func(v *VirtualList[int]) { v.ScrollBy(10) }},
		{"ScrollByRows", func(v *VirtualList[int]) { v.ScrollByRows(1) }},
		{"SetBounds", func(v *VirtualList[int]) { v.SetBounds(toolkit.Rect{W: 40, H: 60}) }},
		{"VisibleRange", func(v *VirtualList[int]) { v.VisibleRange() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
				func(int) int { return 10 }, nil)
			v.SetBounds(toolkit.Rect{W: 40, H: 100})
			v.Close()
			nm := mvvm.NewObservableList(make([]int, 50)...)
			v.Model = nm
			tc.call(v)
			if v.unsub != nil || v.subscribed != nil {
				t.Fatalf("%s subscribed a closed list again", tc.name)
			}
			off := v.ScrollOffset
			insertTop(nm, 3)
			if v.ScrollOffset != off {
				t.Fatalf("a closed list heard its model: offset %d → %d", off, v.ScrollOffset)
			}
		})
	}
}

// A closed list hears no removal, so it must not draw rows the model no longer
// has: Draw reads every visible item, and a stale index would ask for one past
// the end.
func TestVirtualListClosedDrawsAShrunkModel(t *testing.T) {
	m := mvvm.NewObservableList(make([]int, 50)...)
	drawn := 0
	v := NewVirtualList(m, func(int) int { return 10 },
		func(_ painter.Painter, _ *toolkit.Theme, _ toolkit.Rect, i int, _ int) {
			if i >= m.Len() {
				t.Fatalf("drew row %d of a %d-item model", i, m.Len())
			}
			drawn++
		})
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Draw(&recPainter{}, theme())
	v.Close()
	for m.Len() > 3 {
		m.RemoveAt(m.Len() - 1)
	}
	drawn = 0
	v.Draw(&recPainter{}, theme())
	if drawn != 3 {
		t.Fatalf("drew %d rows of a 3-item model, want 3", drawn)
	}
	if first, count := v.VisibleRange(); first != 0 || count != 3 {
		t.Fatalf("VisibleRange = %d, %d, want 0, 3", first, count)
	}
}

// A closed list rebuilds its height index on every read, so a Draw must build
// it once, not once for itself and again for the visible range it computes.
func TestVirtualListClosedDrawBuildsTheIndexOnce(t *testing.T) {
	const n = 50
	calls := 0
	v := NewVirtualList(mvvm.NewObservableList(make([]int, n)...),
		func(int) int { calls++; return 10 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Close()
	calls = 0
	v.Draw(&recPainter{}, theme())
	if calls != n {
		t.Fatalf("one Draw of a closed %d-row list called RowHeight %d times, want %d", n, calls, n)
	}
}

// After Close, no call subscribes the grid again, not even after a Model is
// assigned.
func TestVirtualGridCloseIsFinal(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(g *VirtualGrid[int])
	}{
		{"Draw", func(g *VirtualGrid[int]) { g.Draw(&recPainter{}, theme()) }},
		{"ScrollTo", func(g *VirtualGrid[int]) { g.ScrollTo(100) }},
		{"ScrollBy", func(g *VirtualGrid[int]) { g.ScrollBy(20) }},
		{"ScrollByRows", func(g *VirtualGrid[int]) { g.ScrollByRows(1) }},
		{"SetBounds", func(g *VirtualGrid[int]) { g.SetBounds(toolkit.Rect{W: 80, H: 40}) }},
		{"CheckFields", func(g *VirtualGrid[int]) { g.CheckFields() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, old := anchorGrid(40)
			g.Close()
			nm := mvvm.NewObservableList(make([]int, 40)...)
			g.Model = nm
			tc.call(g)
			if g.unsub != nil || g.subscribed != nil {
				t.Fatalf("%s subscribed a closed grid again", tc.name)
			}
			off := g.ScrollOffset
			insertTop(nm, 4)
			insertTop(old, 4)
			if g.ScrollOffset != off {
				t.Fatalf("a closed grid heard a model: offset %d → %d", off, g.ScrollOffset)
			}
		})
	}
}
