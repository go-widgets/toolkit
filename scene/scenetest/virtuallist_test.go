// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
	"github.com/go-widgets/toolkit/virtual"
)

func newVirtualList(items []int) (*virtual.VirtualList[int], *mvvm.ObservableList[int]) {
	m := mvvm.NewObservableList(items...)
	l := virtual.NewVirtualList(m,
		func(i int) int { return 12 + i%3*4 },
		func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, item int) {
			p.FillRect(r, toolkit.RGB(uint8(40+item*7%200), uint8(i*29%255), 90))
		})
	l.SetBounds(Rect{X: 5, Y: 5, W: 90, H: 70})
	return l, m
}

// A VirtualList reports its own changes: wheel and programmatic scrolling and
// every model mutation leave the incremental frame equal to a full repaint,
// with no Invalidate.
func TestVirtualListReportsItsOwnDamage(t *testing.T) {
	items := make([]int, 30)
	for i := range items {
		items[i] = i
	}
	l, m := newVirtualList(items)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l)
	scroll := func(d int) func() {
		return func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: d}) }
	}
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		scroll(2),
		scroll(1),
		func() { l.ScrollBy(7) },
		func() { l.ScrollTo(3) },
		func() { l.ScrollTo(1 << 20) },
		scroll(-3),
		func() { m.Append(99) },
		func() { m.Insert(0, 55) },
		func() { m.RemoveAt(1) },
		func() { m.Move(2, 5) },
		func() { m.Set(3, 200) },
		func() { m.Clear() },
		func() { m.Append(items...) },
		scroll(4),
	})
}

// A VirtualList that does not move reports nothing, and a scroll tick adds no
// allocation of its own to Render once warm.
func TestVirtualListScrollRenderZeroAlloc(t *testing.T) {
	items := make([]int, 200)
	l, _ := newVirtualList(items)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l)
	s := scene.New(root)
	buf := make([]byte, 4*100*80)
	p := painter.NewPixelPainter(buf, 100, 80)
	theme := toolkit.DefaultLight()
	l.ScrollBy(10)
	s.Render(p, theme)
	l.ScrollBy(-10)
	s.Render(p, theme)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			l.ScrollBy(10)
		} else {
			l.ScrollBy(-10)
		}
		s.Render(p, theme)
	})
	draw := testing.AllocsPerRun(200, func() { l.Draw(p, theme) })
	idle := testing.AllocsPerRun(200, func() { s.Render(p, theme) })
	t.Logf("scroll + Render: %.1f allocs/op, Draw alone: %.1f, idle Render: %.1f", got, draw, idle)
	if got > draw {
		t.Fatalf("VirtualList scroll + Render allocated %.1f objs/op, but Draw alone allocates %.1f", got, draw)
	}
	if idle != 0 {
		t.Fatalf("an unchanged VirtualList allocated %.1f objs/op per frame, want 0", idle)
	}
}
