// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/virtual"
)

// Timing of self-reported damage (#672): for each widget that reports its own
// damage, ONE small mutation per frame, then a frame, drawn two ways on two
// identical fixtures: a full immediate Draw of the tree, and an incremental
// scene.Render that learns what changed only from the widget's own report (no
// Invalidate). The two arms are interleaved in chunks of damageChunk frames
// inside one benchmark, so a drift in machine load hits both alike.
//
// Reported metrics (the default ns/op is the whole loop and means nothing):
//
//	imm-ns/op, scene-ns/op        median chunk, per frame
//	speedup-x                     imm / scene
//	imm-spread%, scene-spread%    (p90-p10)/median over the chunks of that arm
//	imm-B/op, scene-B/op, imm-allocs/op, scene-allocs/op

const damageChunk = 4

const (
	benchW = 800
	benchH = 600
)

// frameFixture is one drawable tree plus the mutation that precedes each frame.
type frameFixture struct {
	root   toolkit.Widget
	mutate func(i int)
}

func newFrame(root toolkit.Widget, mutate func(i int)) *frameFixture {
	return &frameFixture{root: root, mutate: mutate}
}

func benchSurface() (*painter.PixelPainter, *toolkit.Theme) {
	return painter.NewPixelPainter(make([]byte, 4*benchW*benchH), benchW, benchH), toolkit.DefaultLight()
}

type armStats struct {
	ns, bytes, allocs []float64 // one entry per chunk, per frame
}

func (a *armStats) add(d time.Duration, b0, b1 runtime.MemStats) {
	a.ns = append(a.ns, float64(d.Nanoseconds())/damageChunk)
	a.bytes = append(a.bytes, float64(b1.TotalAlloc-b0.TotalAlloc)/damageChunk)
	a.allocs = append(a.allocs, float64(b1.Mallocs-b0.Mallocs)/damageChunk)
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

func spreadPct(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	m := s[len(s)/2]
	if m == 0 {
		return 0
	}
	return 100 * (s[len(s)*9/10] - s[len(s)/10]) / m
}

// runPair benchmarks mk()'s two fixtures, immediate and scene, interleaved.
func runPair(b *testing.B, mk func() *frameFixture) {
	imm, inc := mk(), mk()
	p1, theme := benchSurface()
	p2, _ := benchSurface()
	s := scene.New(inc.root)
	s.Render(p2, theme) // consume the initial full-surface damage
	imm.root.Draw(p1, theme)

	var ia, sa armStats
	var m0, m1 runtime.MemStats
	n := 0
	b.ResetTimer()
	for i := 0; i < b.N; i += damageChunk {
		runtime.ReadMemStats(&m0)
		t0 := time.Now()
		for k := 0; k < damageChunk; k++ {
			imm.mutate(n + k)
			imm.root.Draw(p1, theme)
		}
		d := time.Since(t0)
		runtime.ReadMemStats(&m1)
		ia.add(d, m0, m1)

		runtime.ReadMemStats(&m0)
		t0 = time.Now()
		for k := 0; k < damageChunk; k++ {
			inc.mutate(n + k)
			s.Render(p2, theme)
		}
		d = time.Since(t0)
		runtime.ReadMemStats(&m1)
		sa.add(d, m0, m1)
		n += damageChunk
	}
	b.StopTimer()
	b.ReportMetric(median(ia.ns), "imm-ns/op")
	b.ReportMetric(median(sa.ns), "scene-ns/op")
	b.ReportMetric(median(ia.ns)/median(sa.ns), "speedup-x")
	b.ReportMetric(spreadPct(ia.ns), "imm-spread%")
	b.ReportMetric(spreadPct(sa.ns), "scene-spread%")
	b.ReportMetric(median(ia.bytes), "imm-B/op")
	b.ReportMetric(median(sa.bytes), "scene-B/op")
	b.ReportMetric(median(ia.allocs), "imm-allocs/op")
	b.ReportMetric(median(sa.allocs), "scene-allocs/op")
}

func benchText(lines, cols int) string {
	var sb strings.Builder
	for i := 0; i < lines; i++ {
		sb.WriteString(strings.Repeat(fmt.Sprintf("line%02d ", i%100), cols/7))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func keystroke(w interface{ OnEvent(toolkit.Event) }, i int) {
	if i%2 == 0 {
		w.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "x"})
	} else {
		w.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Backspace"})
	}
}

func BenchmarkSelfDamageTextView(b *testing.B) {
	runPair(b, func() *frameFixture {
		v := toolkit.NewTextView(benchText(40, 90))
		v.SetBounds(Rect{X: 0, Y: 0, W: benchW, H: benchH})
		v.SetFocused(true)
		return newFrame(newBox(Rect{W: benchW, H: benchH}, grey, v), func(i int) { keystroke(v, i) })
	})
}

func BenchmarkSelfDamageCodeEditor(b *testing.B) {
	runPair(b, func() *frameFixture {
		c := toolkit.NewCodeEditor(benchText(40, 90))
		c.SetBounds(Rect{X: 0, Y: 0, W: benchW, H: benchH})
		c.SetFocused(true)
		return newFrame(newBox(Rect{W: benchW, H: benchH}, grey, c), func(i int) { keystroke(c, i) })
	})
}

func BenchmarkSelfDamageVirtualList(b *testing.B) {
	runPair(b, func() *frameFixture {
		items := make([]int, 1000)
		m := mvvm.NewObservableList(items...)
		l := virtual.NewVirtualList(m, func(int) int { return 24 },
			func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, item int) {
				p.FillRect(r, toolkit.RGB(uint8(30+i*5%200), uint8(item*40%255), 120))
				p.StrokeRect(r, toolkit.RGB(0, 0, 0), 1)
			})
		l.SetBounds(Rect{X: 0, Y: 0, W: benchW, H: benchH})
		return newFrame(newBox(Rect{W: benchW, H: benchH}, grey, l), func(i int) { m.Set(10, i+1) })
	})
}

func BenchmarkSelfDamageVirtualGrid(b *testing.B) {
	runPair(b, func() *frameFixture {
		items := make([]int, 2000)
		m := mvvm.NewObservableList(items...)
		g := virtual.NewVirtualGrid(m, toolkit.Size{W: 32, H: 32},
			func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, item int) {
				p.FillRect(r, toolkit.RGB(uint8(30+i*5%200), uint8(item*40%255), 120))
				p.StrokeRect(r, toolkit.RGB(0, 0, 0), 1)
			})
		g.SetBounds(Rect{X: 0, Y: 0, W: benchW, H: benchH})
		return newFrame(newBox(Rect{W: benchW, H: benchH}, grey, g), func(i int) { m.Set(30, i+1) })
	})
}

func BenchmarkSelfDamageListBox(b *testing.B) {
	runPair(b, func() *frameFixture {
		items := make([]string, 200)
		for i := range items {
			items[i] = fmt.Sprintf("item number %d", i)
		}
		l := toolkit.NewListBox(items)
		l.SetBounds(Rect{X: 0, Y: 0, W: benchW, H: benchH})
		l.Selected().Set(2)
		return newFrame(newBox(Rect{W: benchW, H: benchH}, grey, l), func(i int) { l.Selected().Set(3 + i%2) })
	})
}

func BenchmarkSelfDamageTerminalView(b *testing.B) {
	runPair(b, func() *frameFixture {
		t := toolkit.NewTerminalView(100, 37)
		t.SetBounds(Rect{X: 0, Y: 0, W: benchW, H: benchH})
		return newFrame(newBox(Rect{W: benchW, H: benchH}, grey, t),
			func(i int) { t.Put(10, 5, rune('a'+i%26)) })
	})
}
