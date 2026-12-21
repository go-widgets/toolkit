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

func anchorGrid(n int) (*VirtualGrid[int], *mvvm.ObservableList[int]) {
	m := mvvm.NewObservableList(make([]int, n)...)
	g := NewVirtualGrid(m, toolkit.Size{W: 20, H: 20},
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 50})
	return g, m
}

// A direct ScrollOffset write followed by MarkDirty must not leave the anchor
// stale: the next model change keeps the view where the host put it.
func TestVirtualGridDirectScrollOffsetWriteSurvivesAnInsert(t *testing.T) {
	g, m := anchorGrid(40)
	g.ScrollOffset = 120
	g.MarkDirty()
	m.Insert(0, 1)
	if g.ScrollOffset != 120 {
		t.Fatalf("ScrollOffset = %d after an insert above the view, want 120", g.ScrollOffset)
	}
}

// A direct ScrollOffset write at the bottom, then a removal that shortens the
// content, lands where ScrollTo to the same offset lands: the resync reads the
// offset against the model it was written for, not the shorter one.
func TestVirtualGridDirectWriteAtTheBottomMatchesScrollTo(t *testing.T) {
	for _, kind := range []string{"RemoveAt", "Insert"} {
		t.Run(kind, func(t *testing.T) {
			change := func(m *mvvm.ObservableList[int]) {
				if kind == "RemoveAt" {
					m.RemoveAt(0)
				} else {
					m.Insert(0, 1)
				}
			}
			want, wm := anchorGrid(37)
			want.ScrollTo(150)
			change(wm)
			got, gm := anchorGrid(37)
			got.ScrollOffset = 150
			got.MarkDirty()
			change(gm)
			if got.ScrollOffset != want.ScrollOffset {
				t.Fatalf("ScrollOffset %d after a direct write, %d after ScrollTo", got.ScrollOffset, want.ScrollOffset)
			}
		})
	}
}

// A removal above a view that sits at the bottom keeps the top item at the same
// cut: the sub-row remainder is taken from the offset against the model before
// the change (145 % 20 = 5), not from it re-clamped against the shorter model
// (130 % 20 = 10), which would jump the view by 5 px.
func TestVirtualGridRemovalAtTheBottomKeepsTheSubRowCut(t *testing.T) {
	g, m := anchorGrid(37)
	g.ScrollTo(145)
	m.RemoveAt(0)
	if g.ScrollOffset != 125 {
		t.Fatalf("ScrollOffset = %d after RemoveAt(0) from 145, want 125", g.ScrollOffset)
	}
}

// A direct CellSize write must resync the anchor too.
func TestVirtualGridDirectCellSizeWriteSurvivesAnAppend(t *testing.T) {
	g, m := anchorGrid(80)
	g.ScrollTo(100)
	g.CellSize = toolkit.Size{W: 20, H: 10}
	g.MarkDirty()
	first, _ := g.VisibleRange()
	m.Append(1)
	after, _ := g.VisibleRange()
	if after != first {
		t.Fatalf("first visible cell %d -> %d after an append at the end", first, after)
	}
}

// After SetBounds grows the grid, the exported offset is the clamped one, so a
// hover formula built on it agrees with CellRect at every pixel.
func TestVirtualGridHoverAgreesWithCellRectAfterResize(t *testing.T) {
	g, _ := anchorGrid(40)
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 70})
	g.ScrollTo(1 << 20) // bottom
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 110})
	b := g.Bounds()
	cols := b.W / g.CellSize.W
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			i := ((y+g.ScrollOffset)/g.CellSize.H)*cols + x/g.CellSize.W
			r, ok := g.CellRect(i)
			if !ok || x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
				t.Fatalf("pixel (%d,%d): hover cell %d is not under it (rect %v ok=%v, ScrollOffset=%d)",
					x, y, i, r, ok, g.ScrollOffset)
			}
		}
	}
}

// An empty grid cannot say what the valid range is, so it must not clamp: the
// position survives a zero-size phase.
func TestVirtualGridZeroBoundsKeepTheOffset(t *testing.T) {
	g, m := anchorGrid(40)
	g.ScrollTo(100)
	g.SetBounds(toolkit.Rect{})
	if g.ScrollOffset != 100 {
		t.Fatalf("ScrollOffset = %d after emptying the bounds, want 100", g.ScrollOffset)
	}
	m.Append(1)
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 50})
	if g.ScrollOffset != 100 {
		t.Fatalf("ScrollOffset = %d after restoring the bounds, want 100", g.ScrollOffset)
	}
	if first, _ := g.VisibleRange(); first != 20 {
		t.Fatalf("first visible cell = %d, want 20", first)
	}
	// A zero width alone (height kept) is empty as well.
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 0, H: 50})
	g.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 50})
	if g.ScrollOffset != 100 {
		t.Fatalf("ScrollOffset = %d after a zero-width phase, want 100", g.ScrollOffset)
	}
}

// A clamp that does not change the offset reports nothing.
func TestVirtualGridSetBoundsWithinRangeReportsNothing(t *testing.T) {
	g, _ := anchorGrid(40)
	g.ScrollTo(20)
	s := &rectSink{}
	g.SetDamageSink(s)
	g.SetBounds(g.Bounds())
	if len(s.got) != 0 {
		t.Fatalf("an unchanged SetBounds reported %v", s.got)
	}
}
