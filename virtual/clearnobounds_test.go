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

// TestVirtualGridEmptiedWithoutBoundsReopensAtTheTop empties a scrolled grid
// while it has no bounds (a hidden pane), refills it, then shows it again: the
// item it was scrolled to is gone, so it opens at the first one.
func TestVirtualGridEmptiedWithoutBoundsReopensAtTheTop(t *testing.T) {
	for _, tc := range []struct {
		name  string
		empty func(*mvvm.ObservableList[int])
	}{
		{"Clear", func(m *mvvm.ObservableList[int]) { m.Clear() }},
		{"RemoveAt", func(m *mvvm.ObservableList[int]) {
			for m.Len() > 0 {
				m.RemoveAt(m.Len() - 1)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := mvvm.NewObservableList(make([]int, 60)...)
			g := NewVirtualGrid(m, toolkit.Size{W: 20, H: 20},
				func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
			g.SetBounds(toolkit.Rect{W: 80, H: 40})
			g.ScrollTo(110)
			g.SetBounds(toolkit.Rect{})
			tc.empty(m)
			m.Append(make([]int, 60)...)
			g.SetBounds(toolkit.Rect{W: 80, H: 40})
			if first, _ := g.VisibleRange(); first != 0 || g.ScrollOffset != 0 {
				t.Fatalf("first cell %d, offset %d; want 0, 0", first, g.ScrollOffset)
			}
		})
	}
}

// TestVirtualGridResetRefilledByAnotherSubscriberReopensAtTheTop hands a
// hidden, scrolled grid a Reset whose model is already full again, as when
// another subscriber refills it on the Reset before the grid is told: the grid
// still goes back to the top, as a Reset promises. mvvm calls its subscribers
// in map order, so the event is delivered directly instead of hoping another
// subscriber runs first.
func TestVirtualGridResetRefilledByAnotherSubscriberReopensAtTheTop(t *testing.T) {
	m := mvvm.NewObservableList(make([]int, 60)...)
	g := NewVirtualGrid(m, toolkit.Size{W: 20, H: 20},
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	g.SetBounds(toolkit.Rect{W: 80, H: 40})
	g.ScrollTo(110)
	g.SetBounds(toolkit.Rect{})
	g.onChange(mvvm.ListEvent[int]{Kind: mvvm.ListReset})
	g.SetBounds(toolkit.Rect{W: 80, H: 40})
	if first, _ := g.VisibleRange(); first != 0 || g.ScrollOffset != 0 {
		t.Fatalf("first cell %d, offset %d; want 0, 0", first, g.ScrollOffset)
	}
}

// TestVirtualGridChangedWithoutBoundsKeepsItsOffset is the other side: a change
// that leaves items in the model does not scroll a hidden grid.
func TestVirtualGridChangedWithoutBoundsKeepsItsOffset(t *testing.T) {
	m := mvvm.NewObservableList(make([]int, 60)...)
	g := NewVirtualGrid(m, toolkit.Size{W: 20, H: 20},
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	g.SetBounds(toolkit.Rect{W: 80, H: 40})
	g.ScrollTo(110)
	g.SetBounds(toolkit.Rect{})
	m.RemoveAt(59)
	g.SetBounds(toolkit.Rect{W: 80, H: 40})
	if first, _ := g.VisibleRange(); first != 20 || g.ScrollOffset != 110 {
		t.Fatalf("first cell %d, offset %d; want 20, 110", first, g.ScrollOffset)
	}
}
