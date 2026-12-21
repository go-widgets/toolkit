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

// TestVirtualGridFillingAnEmptyModelStaysAtTheTop loads items into a grid that
// shows none: there is no visible item to keep in place, so the view starts at
// the first one.
func TestVirtualGridFillingAnEmptyModelStaysAtTheTop(t *testing.T) {
	m := mvvm.NewObservableList[int]()
	g := NewVirtualGrid(m, toolkit.Size{W: 20, H: 20},
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	g.SetBounds(toolkit.Rect{W: 80, H: 40})
	g.VisibleRange()
	m.Append(make([]int, 60)...)
	if first, _ := g.VisibleRange(); first != 0 || g.ScrollOffset != 0 {
		t.Fatalf("first cell %d, offset %d; want 0, 0", first, g.ScrollOffset)
	}
	// The next insert above a visible item still keeps that item in place.
	g.ScrollTo(40)
	for i := range 4 {
		m.Insert(0, i)
	}
	if first, _ := g.VisibleRange(); first != 12 || g.ScrollOffset != 60 {
		t.Fatalf("after an insert above: first cell %d, offset %d; want 12, 60", first, g.ScrollOffset)
	}
}

// TestVirtualListFillingAnEmptyModelStaysAtTheTop is the same for the list.
func TestVirtualListFillingAnEmptyModelStaysAtTheTop(t *testing.T) {
	m := mvvm.NewObservableList[int]()
	v := NewVirtualList(m, func(int) int { return 20 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	v.SetBounds(toolkit.Rect{W: 80, H: 40})
	v.VisibleRange()
	m.Append(make([]int, 60)...)
	if first, _ := v.VisibleRange(); first != 0 || v.ScrollOffset != 0 {
		t.Fatalf("first row %d, offset %d; want 0, 0", first, v.ScrollOffset)
	}
	// The next insert above a visible row still keeps that row in place.
	v.ScrollTo(40)
	m.Insert(0, 1)
	m.Insert(0, 2)
	if first, _ := v.VisibleRange(); first != 4 || v.ScrollOffset != 80 {
		t.Fatalf("after an insert above: first row %d, offset %d; want 4, 80", first, v.ScrollOffset)
	}
}
