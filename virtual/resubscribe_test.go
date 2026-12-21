// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/toolkit"
)

// A Model assigned between two Draws is subscribed by the next ScrollTo,
// SetBounds or CheckFields, not only by Draw: an insert above the view into the
// new model keeps the view on the same item, and a change to the old model no
// longer moves the grid. The grid is 4 columns of 20 px; ScrollTo(100) anchors
// item 20, and 4 items inserted above it move the view down one row, to 120.
func TestVirtualGridHearsAReassignedModelBeforeDraw(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after func(g *VirtualGrid[int])
	}{
		{"ScrollTo", func(g *VirtualGrid[int]) { g.ScrollTo(100) }},
		{"SetBounds", func(g *VirtualGrid[int]) { g.SetBounds(toolkit.Rect{W: 80, H: 50}); g.ScrollTo(100) }},
		{"CheckFields", func(g *VirtualGrid[int]) { g.CheckFields(); g.ScrollTo(100) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, old := anchorGrid(40)
			nm := mvvm.NewObservableList(make([]int, 40)...)
			g.Model = nm
			tc.after(g)

			insertTop(old, 4)
			if g.ScrollOffset != 100 {
				t.Fatalf("an insert into the old model moved the grid to %d, want 100", g.ScrollOffset)
			}
			insertTop(nm, 4)
			if g.ScrollOffset != 120 {
				t.Fatalf("ScrollOffset = %d after 4 items inserted above the view of the new model, want 120", g.ScrollOffset)
			}
		})
	}
}

// insertTop inserts n items at index 0, one event each.
func insertTop(m *mvvm.ObservableList[int], n int) {
	for i := 0; i < n; i++ {
		m.Insert(0, -1)
	}
}

// SetBounds and CheckFields subscribe on their own, without a ScrollTo.
func TestVirtualGridSubscribesWithoutScrollTo(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(g *VirtualGrid[int])
	}{
		{"SetBounds", func(g *VirtualGrid[int]) { g.SetBounds(toolkit.Rect{W: 80, H: 50}) }},
		{"CheckFields", func(g *VirtualGrid[int]) { g.CheckFields() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, _ := anchorGrid(40)
			nm := mvvm.NewObservableList(make([]int, 40)...)
			g.Model = nm
			tc.call(g)
			if g.subscribed != nm {
				t.Fatalf("%s did not subscribe the newly assigned Model", tc.name)
			}
		})
	}
}
