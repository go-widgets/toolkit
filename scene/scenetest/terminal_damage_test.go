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

func newTerminal(x, y, w, h int) *toolkit.Terminal {
	tm := toolkit.NewTerminal(8, 4, 20)
	tm.SetCellSize(8, 12)
	tm.SetBounds(Rect{X: x, Y: y, W: w, H: h})
	return tm
}

// A Terminal reports its own damage: output, colours, the cursor, a scroll, a
// selection, the scrollback view, focus and resizes leave the incremental frame
// equal to a full repaint (#672).
func TestTerminalSelfDamageMatchesFullRepaint(t *testing.T) {
	tm := newTerminal(10, 10, 90, 70)
	root := newBox(Rect{X: 0, Y: 0, W: 110, H: 90}, grey, tm)
	ev := func(k toolkit.EventKind, x, y int) func() {
		return func() { tm.OnEvent(toolkit.Event{Kind: k, X: x, Y: y}) }
	}
	w := func(s string) func() { return func() { tm.Write([]byte(s)) } }
	toolkit.SetClipboard(nil)
	scenetest.SelfReportOracle(t, root, 110, 90, nil, []func(){
		w("hello"),
		w("\x1b[31;44m red \x1b[0m"),
		w("\r\nsecond"),
		w("\x1b[1;1H\x1b[7mrev\x1b[0m"),
		w("\x1b[4;3Hx\x1b[2;2Hy"),
		w("\x1b[2J"),
		w("a\r\nb\r\nc\r\nd\r\ne\r\nf"), // scrolls
		func() { tm.ScrollBy(3) },
		w("\r\ng\r\nh"), // the view stays put
		func() { tm.ScrollBy(-2) },
		func() { tm.ScrollBy(-9) },
		func() { tm.SetFocused(true) },
		ev(toolkit.EventClick, 8+8, 8+0),
		ev(toolkit.EventMouseDrag, 8+30, 8+14),
		ev(toolkit.EventMouseDrag, 8+60, 8+40),
		ev(toolkit.EventMouseUp, 0, 0),
		w("\x1b[1;1Hzz"), // under the selection
		func() { tm.ClearSelection() },
		func() { tm.SetFocused(false) },
		func() { tm.SetBounds(Rect{X: 10, Y: 10, W: 74, H: 50}) },
		func() { tm.SetCellSize(10, 14) },
		func() { tm.SetPadding(2) },
		w("tail"),
	})
}

// Output that changes a few cells repaints those rows' spans, not the terminal.
func TestTerminalWriteRepaintsOnlyTheChangedCells(t *testing.T) {
	const w, h = 110, 90
	tm := newTerminal(10, 10, 90, 70)
	host := scene.NewHostRoot(tm)
	host.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	p := painter.NewPixelPainter(make([]byte, 4*w*h), w, h)
	th := toolkit.DefaultLight()
	host.RenderDamaged(p, th)
	tm.Write([]byte("ab"))
	rects := host.RenderDamaged(p, th)
	if len(rects) != 1 {
		t.Fatalf("repainted %v, want one rectangle", rects)
	}
	r := rects[0]
	if r.H != tm.CellHeight() || r.W != 3*tm.CellWidth() || r.X >= tm.CellWidth()+20 || r.W*r.H >= w*h/10 {
		t.Fatalf("repainted %v, want the first row's three cells (a, b and the cursor)", r)
	}
}
