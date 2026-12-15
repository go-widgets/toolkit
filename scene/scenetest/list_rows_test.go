// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

func listKey(l *toolkit.ListBox, code string, shift bool) func() {
	return func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code, Shift: shift}) }
}

func listClick(l *toolkit.ListBox, y int, shift, ctrl bool) func() {
	return func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: y, Shift: shift, Ctrl: ctrl}) }
}

// A selection move that stays in the window repaints only the rows involved, and
// the frame still equals a full repaint (#672). The list fits its box, so nothing
// scrolls; the second list overflows and also scrolls.
func TestListBoxRowDamageMatchesFullRepaint(t *testing.T) {
	for _, multi := range []bool{false, true} {
		fit := toolkit.NewListBox(listItems(8))
		fit.MultiSelect = multi
		fit.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 160})
		root := newBox(Rect{X: 0, Y: 0, W: 100, H: 180}, grey, fit)
		scenetest.SelfReportOracle(t, root, 100, 180, nil, []func(){
			func() { fit.SetFocused(true) },
			listKey(fit, "ArrowDown", false),
			listKey(fit, "ArrowDown", false),
			listKey(fit, "ArrowUp", false),
			listKey(fit, "End", false),
			listKey(fit, "Home", false),
			listKey(fit, "PageDown", false),
			listKey(fit, "PageUp", false),
			listClick(fit, 40, false, false),
			listClick(fit, 100, false, false),
			listClick(fit, 20, false, true),
			listClick(fit, 60, false, true),
			listClick(fit, 120, true, false),
			listKey(fit, "ArrowDown", true),
			listKey(fit, "ArrowUp", true),
			func() { fit.Selected().Set(-1) },
			func() { fit.Selected().Set(3) },
			func() { fit.ToggleSelect(5) },
			func() { fit.SetSelection(1, 2) },
			func() { fit.SelectRange(2, 6) },
			func() { fit.SelectAll() },
			func() { fit.ClearSelection() },
		})

		long := toolkit.NewListBox(listItems(40))
		long.MultiSelect = multi
		long.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 90})
		root = newBox(Rect{X: 0, Y: 0, W: 100, H: 110}, grey, long)
		scenetest.SelfReportOracle(t, root, 100, 110, nil, []func(){
			listKey(long, "ArrowDown", false),
			listKey(long, "ArrowDown", false),
			listKey(long, "ArrowDown", false),
			listKey(long, "ArrowDown", false), // the cursor reaches the last visible row
			listKey(long, "ArrowDown", false), // and scrolls
			listKey(long, "ArrowUp", false),
			listKey(long, "PageDown", false),
			listKey(long, "End", false),
			listKey(long, "Home", false),
			listClick(long, 40, false, false),
			listClick(long, 70, false, true),
			func() { long.ScrollTo(6) },
			func() { long.Selected().Set(8) },
			func() { long.Selected().Set(30) }, // off screen
			func() { long.ToggleSelect(30) },
			listKey(long, "ArrowDown", true),
			listKey(long, "ArrowDown", true),
			func() { long.SelectAll() },
		})
	}
}

// The same, in sectioned mode, where header rows shift the visual row of an item.
func TestSectionedListBoxRowDamageMatchesFullRepaint(t *testing.T) {
	l := toolkit.NewSectionedListBox(
		toolkit.ListSection{Title: "Favorites", Items: []string{"Home", "Documents", "Pictures"}},
		toolkit.ListSection{Items: []string{"Music", "Movies"}}, // no caption
		toolkit.ListSection{Title: "Settings", Items: []string{"General", "Display", "Sound", "Keyboard"}},
	)
	l.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 120})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 140}, grey, l)
	scenetest.SelfReportOracle(t, root, 100, 140, nil, []func(){
		func() { l.SetFocused(true) },
		listKey(l, "ArrowDown", false),
		listKey(l, "ArrowDown", false),
		listKey(l, "ArrowDown", false),
		listKey(l, "ArrowDown", false),
		listKey(l, "ArrowDown", false), // crosses the second caption
		listKey(l, "ArrowDown", false),
		listKey(l, "ArrowUp", false),
		listKey(l, "End", false),
		listKey(l, "Home", false),
		listClick(l, 40, false, false),
		listClick(l, 100, false, false),
		listClick(l, 2, false, false), // on a caption: nothing
		func() { l.Selected().Set(6) },
		func() { l.Selected().Set(-1) },
	})
}

// An arrow key repaints a fraction of the list, and the numbers are what the PR
// reports: pixels the incremental render touches per key, before (the whole list)
// and after (the two rows).
func TestListBoxArrowKeyRepaintsTwoRows(t *testing.T) {
	const w, h, rows = 200, 400, 20
	l := toolkit.NewListBox(listItems(rows))
	l.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	host := scene.NewHostRoot(l)
	host.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	p := painter.NewPixelPainter(make([]byte, 4*w*h), w, h)
	th := toolkit.DefaultLight()
	host.RenderDamaged(p, th)
	l.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"})
	host.RenderDamaged(p, th)
	rh := l.RowHeight // 18 at the default scale, the test never raises it
	if rh*rows > h {
		t.Fatalf("setup: %d rows of %d do not fit %d", rows, rh, h)
	}
	area := 0
	l.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"})
	for _, r := range host.RenderDamaged(p, th) {
		area += r.W * r.H
	}
	whole := w * h
	t.Logf("ArrowDown repaints %d px; the whole list is %d px (%.1f%%)", area, whole, 100*float64(area)/float64(whole))
	if want := 2 * w * rh; area != want {
		t.Fatalf("repainted %d px, want exactly the two rows (%d)", area, want)
	}
}
