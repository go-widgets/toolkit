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

func anchorList() (*VirtualList[int], *mvvm.ObservableList[int]) {
	m := mvvm.NewObservableList(make([]int, 40)...)
	v := NewVirtualList(m, func(int) int { return 20 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	v.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 50})
	return v, m
}

// A VirtualList keeps no anchor: a direct ScrollOffset write survives a model
// change, as the VirtualGrid fix makes it for the grid.
func TestVirtualListDirectScrollOffsetWriteSurvivesAnInsert(t *testing.T) {
	v, m := anchorList()
	v.ScrollOffset = 120
	v.MarkDirty()
	m.Insert(0, 1)
	if v.ScrollOffset != 140 {
		t.Fatalf("ScrollOffset = %d, want 140 (one 20px row inserted above)", v.ScrollOffset)
	}
}

func TestVirtualListSetBoundsClampsAndEmptyKeepsTheOffset(t *testing.T) {
	v, _ := anchorList()
	v.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 70})
	v.ScrollTo(1 << 20)
	if v.ScrollOffset != 730 {
		t.Fatalf("ScrollOffset = %d, want 730", v.ScrollOffset)
	}
	v.SetBounds(toolkit.Rect{})
	if v.ScrollOffset != 730 {
		t.Fatalf("empty bounds changed ScrollOffset to %d", v.ScrollOffset)
	}
	// A zero-width phase with a tall height would clamp the offset to 0 if
	// only the height were tested: bounds with no area keep the offset.
	v.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 0, H: 1000})
	if v.ScrollOffset != 730 {
		t.Fatalf("zero-width bounds changed ScrollOffset to %d", v.ScrollOffset)
	}
	v.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 80, H: 110})
	if v.ScrollOffset != 690 {
		t.Fatalf("ScrollOffset = %d after growing, want 690", v.ScrollOffset)
	}
}
