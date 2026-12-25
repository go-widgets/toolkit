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

type damageLog struct{ got []toolkit.Rect }

func (l *damageLog) Damage(r toolkit.Rect) { l.got = append(l.got, r) }

// A host that paints far outside the rectangle it is given must not reach past
// what MarkRowDirty or MarkCellDirty reports, or a partial repaint leaves it.
func TestHostRenderStaysInsideTheRectangleItIsGiven(t *testing.T) {
	const w, h = 200, 200
	magenta := toolkit.RGBA{R: 255, B: 255, A: 255}
	bounds := toolkit.Rect{X: 30, Y: 30, W: 120, H: 140}
	render := func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, _ int) {
		if i == 3 {
			p.FillRect(toolkit.Rect{X: r.X - 90, Y: r.Y - 90, W: r.W + 180, H: r.H + 180}, magenta)
		}
	}
	check := func(name string, wd toolkit.Widget, rect func(int) (toolkit.Rect, bool), mark func(int)) {
		t.Helper()
		log := &damageLog{}
		wd.(interface{ SetDamageSink(toolkit.DamageSink) }).SetDamageSink(log)
		buf := make([]byte, w*h*4)
		wd.Draw(painter.NewPixelPainter(buf, w, h), toolkit.DefaultLight())
		log.got = nil
		mark(3)
		if len(log.got) != 1 {
			t.Fatalf("%s: damage %v, want one rectangle", name, log.got)
		}
		d := log.got[0]
		d.X, d.Y = d.X+bounds.X, d.Y+bounds.Y
		painted := 0
		for y := range h {
			for x := range w {
				o := (y*w + x) * 4
				if buf[o] != 255 || buf[o+1] != 0 || buf[o+2] != 255 {
					continue
				}
				painted++
				if x < d.X || y < d.Y || x >= d.X+d.W || y >= d.Y+d.H {
					t.Fatalf("%s: renderer reached (%d,%d), the change damages %v", name, x, y, d)
				}
			}
		}
		if painted == 0 {
			t.Fatalf("%s: the renderer painted nothing", name)
		}
		if _, ok := rect(3); !ok {
			t.Fatalf("%s: row 3 is not on screen", name)
		}
	}
	for _, n := range []int{5, 60} { // everything visible, and overflowing
		items := make([]int, n)
		model := mvvm.NewObservableList(items...)
		l := NewVirtualList(model, func(int) int { return 20 }, render)
		l.SetBounds(bounds)
		check("list", l, l.RowRect, l.MarkRowDirty)
		g := NewVirtualGrid(model, toolkit.Size{W: 40, H: 20}, render)
		g.SetBounds(bounds)
		check("grid", g, g.CellRect, g.MarkCellDirty)
	}
}
