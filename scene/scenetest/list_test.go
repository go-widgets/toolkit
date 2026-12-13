// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"strconv"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

func listItems(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "row " + strconv.Itoa(i)
	}
	return out
}

// A ListBox reports its own changes: selection, scrolling, focus, multi
// selection and drag-reorder leave the incremental frame equal to a full
// repaint, with nothing ever calling Scene.Invalidate.
func TestListBoxReportsItsOwnDamage(t *testing.T) {
	l := toolkit.NewListBox(listItems(30))
	l.MultiSelect = true
	l.Reorderable = true
	l.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 90})
	bare := &toolkit.ListBox{Items: listItems(3)} // lazily created observables
	bare.SetBounds(Rect{X: 10, Y: 110, W: 80, H: 40})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 160}, grey, l, bare)
	key := func(code string, shift bool) func() {
		return func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code, Shift: shift}) }
	}
	click := func(x, y int, shift, ctrl bool) func() {
		return func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: x, Y: y, Shift: shift, Ctrl: ctrl}) }
	}
	scenetest.SelfReportOracle(t, root, 100, 160, nil, []func(){
		func() { l.SetFocused(true) },
		func() { l.SetFocused(true) }, // unchanged
		key("ArrowDown", false),
		key("ArrowDown", false),
		key("ArrowDown", true), // shift: extends the range
		key("PageDown", false),
		key("End", false),
		key("Home", false),
		click(20, 30, false, false),
		click(20, 50, true, false),
		click(20, 70, false, true),
		func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 3}) },
		func() { l.ScrollRow().Set(5) },
		func() { l.Selected().Set(7) },
		func() { l.SelectAll() },
		func() { l.ToggleSelect(2) },
		func() { l.SetSelection(1, 3) },
		func() { l.SelectRange(4, 9) },
		func() { l.ClearSelection() },
		func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventDragMove, Y: 40}) },
		func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventDragLeave}) },
		func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventDragMove, Y: 60}) },
		func() {
			l.OnEvent(toolkit.Event{Kind: toolkit.EventDrop, Y: 20, Code: toolkit.ListRowDragPrefix + "9"})
		},
		func() { bare.Selected().Set(1) },
		func() { bare.ScrollRow().Set(1) },
		func() { l.SetFocused(false) },
	})
}

// Selecting and scrolling a ListBox adds no allocation beyond ListBox.Draw.
func TestListBoxSelectAndRenderZeroAlloc(t *testing.T) {
	l := toolkit.NewListBox(listItems(30))
	l.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 90})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 110}, grey, l)
	s := scene.New(root)
	p := painter.NewPixelPainter(make([]byte, 4*100*110), 100, 110)
	theme := toolkit.DefaultLight()
	s.Render(p, theme)
	down := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"}
	up := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowUp"}
	for i := 0; i < 3; i++ {
		l.OnEvent(down)
		s.Render(p, theme)
		l.OnEvent(up)
		s.Render(p, theme)
	}
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			l.OnEvent(down)
		} else {
			l.OnEvent(up)
		}
		s.Render(p, theme)
	})
	draw := testing.AllocsPerRun(200, func() { l.Draw(p, theme) })
	if got > draw {
		t.Fatalf("ListBox select + Render allocated %.1f objs/op, Draw alone %.1f: the damage path allocates", got, draw)
	}
}
