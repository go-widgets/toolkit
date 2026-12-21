// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"fmt"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
)

// BenchmarkIdleRenderManyGrids measures a frame in which nothing changed over n
// VirtualGrid widgets: the cost of watching their fields.
func BenchmarkIdleRenderManyGrids(b *testing.B) {
	for _, n := range []int{20, 200} {
		b.Run(fmt.Sprintf("grids=%d", n), func(b *testing.B) {
			var kids []toolkit.Widget
			for i := 0; i < n; i++ {
				g, _ := newBigGrid(toolkit.Size{W: 18, H: 18}, Rect{X: 5, Y: 5 + i*19, W: 90, H: 18}, 10)
				kids = append(kids, g)
			}
			root := newBox(Rect{X: 0, Y: 0, W: 100, H: 5 + n*19}, grey, kids...)
			s := scene.New(root)
			buf := make([]byte, 4*100*(5+n*19))
			p := painter.NewPixelPainter(buf, 100, 5+n*19)
			th := toolkit.DefaultLight()
			s.Render(p, th)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.Render(p, th)
			}
		})
	}
}

// BenchmarkIdleRenderManyFields measures a frame in which nothing changed over
// a tree of n Entry and n ListBox widgets: the cost of watching their fields.
func BenchmarkIdleRenderManyFields(b *testing.B) {
	for _, n := range []int{20, 200} {
		b.Run(fmt.Sprintf("pairs=%d", n), func(b *testing.B) {
			var kids []toolkit.Widget
			for i := 0; i < n; i++ {
				e := toolkit.NewEntry("text")
				e.SetBounds(Rect{X: 5, Y: 5 + i*19, W: 90, H: 18})
				l := toolkit.NewListBox([]string{"a", "b", "c"})
				l.SetBounds(Rect{X: 105, Y: 5 + i*19, W: 90, H: 18})
				kids = append(kids, e, l)
			}
			root := newBox(Rect{X: 0, Y: 0, W: 400, H: 5 + n*19}, grey, kids...)
			s := scene.New(root)
			buf := make([]byte, 4*400*(5+n*19))
			p := painter.NewPixelPainter(buf, 400, 5+n*19)
			th := toolkit.DefaultLight()
			s.Render(p, th)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s.Render(p, th)
			}
		})
	}
}
