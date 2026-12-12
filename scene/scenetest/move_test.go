// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// A widget moved to a container reconciled BEFORE its old one (lower z) must be
// repainted exactly as when it is moved to one reconciled after it.
func TestMoveToEarlierParentRepaints(t *testing.T) {
	full := Rect{X: 0, Y: 0, W: 100, H: 80}
	w := newRep(Rect{X: 10, Y: 10, W: 40, H: 40}, red)
	x := newRep(Rect{X: 20, Y: 20, W: 40, H: 40}, green)
	b := newBox(full, toolkit.RGBA{})
	a := newBox(full, toolkit.RGBA{}, w)
	root := newBox(full, grey, b, x, a)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { a.kids = nil; b.kids = []toolkit.Widget{w} },
	})
}

func TestMoveToLaterParentRepaints(t *testing.T) {
	full := Rect{X: 0, Y: 0, W: 100, H: 80}
	w := newRep(Rect{X: 10, Y: 10, W: 40, H: 40}, red)
	x := newRep(Rect{X: 20, Y: 20, W: 40, H: 40}, green)
	b := newBox(full, toolkit.RGBA{}, w)
	a := newBox(full, toolkit.RGBA{})
	root := newBox(full, grey, b, x, a)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { b.kids = nil; a.kids = []toolkit.Widget{w} },
	})
}

func TestMoveToEarlierParentWithLayout(t *testing.T) {
	full := Rect{X: 0, Y: 0, W: 100, H: 80}
	w := newRep(Rect{X: 60, Y: 10, W: 20, H: 20}, red)
	b := newBox(Rect{X: 0, Y: 0, W: 50, H: 80}, toolkit.RGBA{})
	a := newBox(Rect{X: 50, Y: 0, W: 50, H: 80}, toolkit.RGBA{}, w)
	root := newBox(full, grey, b, a)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { a.kids = nil; b.kids = []toolkit.Widget{w}; w.SetBounds(Rect{X: 10, Y: 10, W: 20, H: 20}) },
	})
}

// Siblings shifted by a layout pass (no report, no Invalidate) are repainted at
// both their old and their new place.
func TestRelayoutShiftRepaints(t *testing.T) {
	full := Rect{X: 0, Y: 0, W: 60, H: 60}
	a := newRep(Rect{X: 0, Y: 0, W: 60, H: 20}, red)
	b := newRep(Rect{X: 0, Y: 20, W: 60, H: 20}, blue)
	root := newBox(full, grey, a, b)
	n := newRep(Rect{X: 0, Y: 0, W: 60, H: 20}, green)
	scenetest.SelfReportOracle(t, root, 60, 60, nil, []func(){
		func() {
			a.SetBounds(Rect{X: 0, Y: 20, W: 60, H: 20})
			b.SetBounds(Rect{X: 0, Y: 40, W: 60, H: 20})
			root.kids = []toolkit.Widget{n, a, b}
		},
	})
}

// Scrolling a ScrollView that nobody invalidated repaints what it shows.
func TestScrollWithoutInvalidateRepaints(t *testing.T) {
	r := newRep(Rect{X: 10, Y: 330, W: 40, H: 40}, red)
	content := newBox(Rect{X: 0, Y: 0, W: 100, H: 400}, toolkit.RGBA{}, r)
	sv := toolkit.NewScrollView(content)
	sv.SetBounds(Rect{X: 10, Y: 10, W: 100, H: 100})
	sv.SetContentSize(100, 400)
	sv.OffsetY().Set(250)
	root := newBox(Rect{X: 0, Y: 0, W: 120, H: 120}, grey, sv)
	scenetest.SelfReportOracle(t, root, 120, 120, nil, []func(){
		func() { sv.OffsetY().Set(240) },
		func() { sv.OffsetY().Set(0) },
	})
}
