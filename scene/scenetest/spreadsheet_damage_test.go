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

// A Spreadsheet reports its own damage: cell values and their dependents, the
// selection, the inline editor, scrolling, focus and resizes leave the
// incremental frame equal to a full repaint (#672).
func TestSpreadsheetSelfDamageMatchesFullRepaint(t *testing.T) {
	sp := toolkit.NewSpreadsheet(8, 30)
	sp.SetBounds(Rect{X: 10, Y: 10, W: 230, H: 130})
	root := newBox(Rect{X: 0, Y: 0, W: 250, H: 150}, grey, sp)
	key := func(code string) func() {
		return func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	char := func(c string) func() {
		return func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: c}) }
	}
	click := func(x, y int) func() {
		return func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: x, Y: y}) }
	}
	scenetest.SelfReportOracle(t, root, 250, 150, nil, []func(){
		func() { sp.SetCell(0, 0, "1") },
		func() { sp.SetCell(1, 0, "=A1*2") },
		func() { sp.SetCell(1, 1, "=B1+A1") },
		func() { sp.SetCell(0, 0, "5") }, // dependents change
		func() { sp.SetCell(2, 2, "a long text that overflows its cell") },
		func() { sp.SetCell(2, 3, "=1/0") }, // an error value
		func() { sp.SetCell(0, 28, "off screen") },
		func() { sp.SetFocused(true) },
		key("ArrowDown"), key("ArrowRight"), key("ArrowRight"), key("ArrowUp"),
		click(40+64*3, 25+20*4),
		click(5, 5),
		char("x"), char("y"), key("Backspace"), key("Enter"),
		key("F2"), key("Escape"),
		char("="), char("A"), char("1"), key("Tab"),
		func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 2}) },
		func() { sp.ScrollBy(0, 5) },
		key("ArrowDown"), key("ArrowDown"), key("ArrowDown"), key("ArrowDown"), key("ArrowDown"),
		func() { sp.ScrollBy(0, -99) },
		func() { sp.ScrollBy(3, 0) },
		func() { sp.SetCell(3, 3, "scrolled") },
		click(224, 60),
		click(228, 60),
		click(232, 60),
		click(234, 60),
		click(235, 60),
		click(237, 130),
		click(237, 40),
		func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventMouseDrag, X: 237, Y: 90}) },
		func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventMouseUp}) },
		click(224, 60),
		func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventMouseDrag, X: 237, Y: 90}) },
		func() { sp.OnEvent(toolkit.Event{Kind: toolkit.EventMouseUp}) },
		func() { sp.SetFocused(false) },
		func() { sp.SetBounds(Rect{X: 10, Y: 10, W: 180, H: 100}) },
		func() { sp.SetCell(0, 0, "after resize") },
	})
}

// Changing one cell's value repaints that cell, not the sheet.
func TestSpreadsheetSetCellRepaintsOnlyThatCell(t *testing.T) {
	const w, h = 250, 150
	sp := toolkit.NewSpreadsheet(8, 30)
	sp.SetBounds(Rect{X: 10, Y: 10, W: 230, H: 130})
	host := scene.NewHostRoot(sp)
	host.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	p := painter.NewPixelPainter(make([]byte, 4*w*h), w, h)
	th := toolkit.DefaultLight()
	host.RenderDamaged(p, th)
	sp.SetCell(2, 2, "hi")
	rects := host.RenderDamaged(p, th)
	if len(rects) != 1 {
		t.Fatalf("repainted %v, want one rectangle", rects)
	}
	// The host root lays the sheet out at the origin.
	want := Rect{X: 36 + 2*64, Y: 20 + 2*20, W: 64, H: 20}
	if rects[0] != want {
		t.Fatalf("repainted %v, want %v", rects[0], want)
	}
}
