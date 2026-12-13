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

func newTerm(x, y int) *toolkit.TerminalView {
	tv := toolkit.NewTerminalView(8, 4)
	tv.SetCellSize(8, 12)
	tv.SetBounds(Rect{X: x, Y: y, W: 64, H: 48})
	return tv
}

// A TerminalView reports its own changes: cell writes, the block cursor, scroll,
// resize and cell-size changes leave the incremental frame equal to a full
// repaint, with nothing ever calling Scene.Invalidate.
func TestTerminalViewReportsItsOwnDamage(t *testing.T) {
	tv := newTerm(10, 10)
	fresh := toolkit.NewTerminalView(4, 2) // never bounded by hand: lazy cursor, no cell size yet
	fresh.SetCellSize(8, 12)               // pinned before SetBounds: no immediate resolve
	fresh.SetBounds(Rect{X: 10, Y: 70, W: 32, H: 24})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 100}, grey, tv, fresh)
	scenetest.SelfReportOracle(t, root, 100, 100, nil, []func(){
		func() { tv.Put(1, 1, 'a') },
		func() { tv.SetCell(2, 2, 'b', toolkit.RGBA{R: 255, A: 255}, toolkit.RGBA{B: 255, A: 255}) },
		func() { tv.Put(99, 99, 'x') }, // out of range: nothing
		func() { tv.CursorVisible().Set(true) },
		func() { tv.CursorCol().Set(3) },
		func() { tv.CursorRow().Set(2) },
		func() { tv.Write("hi\r\nyo") },
		func() { tv.Write("0123456789abcdefghijklmnopqrstuvwxyz") }, // wraps and scrolls
		func() { tv.ScrollUp(1) },
		func() { tv.ScrollUp(0) },
		func() { tv.ScrollUp(9) },
		func() { tv.CursorVisible().Set(false) },
		func() { tv.Write("zz") },
		func() { tv.Resize(6, 3) },
		func() { tv.CursorCol().Set(5) },
		func() { tv.SetCellSize(10, 14) },
		func() { tv.SetBounds(Rect{X: 10, Y: 10, W: 60, H: 42}) },
		func() { tv.SetBounds(Rect{X: 12, Y: 10, W: 60, H: 42}) }, // same cell size: moved only
		func() { fresh.Write("ok") },
		func() { fresh.CursorVisible().Set(true) },
		func() { fresh.CursorRow().Set(1) },
	})
}

// One cell written damages one cell, not the view.
func TestTerminalViewPutDamagesOneCell(t *testing.T) {
	tv := newTerm(10, 10)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 100}, grey, tv)
	s := scene.New(root)
	p := painter.NewPixelPainter(make([]byte, 4*100*100), 100, 100)
	theme := toolkit.DefaultLight()
	s.Render(p, theme)
	tv.Put(2, 1, 'q')
	reg := s.Render(p, theme)
	got := reg.Rects()
	want := Rect{X: 10 + 2*8, Y: 10 + 1*12, W: 8, H: 12}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("damage = %v, want exactly %v", got, want)
	}
}

// Writing output and moving the cursor adds no allocation beyond TerminalView.Draw.
func TestTerminalViewWriteAndRenderZeroAlloc(t *testing.T) {
	tv := newTerm(10, 10)
	tv.CursorVisible().Set(true)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 100}, grey, tv)
	s := scene.New(root)
	p := painter.NewPixelPainter(make([]byte, 4*100*100), 100, 100)
	theme := toolkit.DefaultLight()
	s.Render(p, theme)
	for i := 0; i < 3; i++ {
		tv.Put(1, 1, 'a')
		s.Render(p, theme)
		tv.Put(1, 1, 'b')
		s.Render(p, theme)
	}
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			tv.Put(1, 1, 'a')
		} else {
			tv.Put(1, 1, 'b')
		}
		tv.CursorCol().Set(tv.CursorCol().Get() ^ 1)
		s.Render(p, theme)
	})
	draw := testing.AllocsPerRun(200, func() { tv.Draw(p, theme) })
	if got > draw {
		t.Fatalf("TerminalView write + Render allocated %.1f objs/op, Draw alone %.1f: the damage path allocates", got, draw)
	}
}
