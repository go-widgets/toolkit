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
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// A LogView reports its own damage; the incremental frame equals a full repaint
// after every append (with and without scrolling, eviction, a long line that
// brings the horizontal bar), a wheel step, a clear and a resize (#672).
func TestLogViewSelfDamageMatchesFullRepaint(t *testing.T) {
	lv := toolkit.NewLogView()
	lv.MaxEntries = 40
	lv.SetBounds(Rect{X: 10, Y: 10, W: 180, H: 120})
	root := newBox(Rect{X: 0, Y: 0, W: 200, H: 140}, grey, lv)
	script := []func(){}
	add := func(msg string) {
		script = append(script, func() { lv.Append("12:00", toolkit.LogWarn, msg) })
	}
	for i := 0; i < 4; i++ {
		add(fmt.Sprint("short ", i))
	}
	add("two\nlines")
	add("a very long line that is certainly wider than the viewport of this small panel")
	for i := 0; i < 14; i++ {
		add(fmt.Sprint("tail ", i))
	}
	for i := 0; i < 30; i++ { // eviction
		add(fmt.Sprint("more ", i))
	}
	wheel := func(d int) func() {
		return func() { lv.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, X: 40, Y: 40, Delta: d}) }
	}
	script = append(script,
		wheel(-3), wheel(-2),
		func() { lv.Append("12:01", toolkit.LogError, "while scrolled up") },
		wheel(5),
		func() { lv.SetBounds(Rect{X: 10, Y: 10, W: 150, H: 100}) },
		func() { lv.Clear() },
		func() { lv.Append("12:02", toolkit.LogInfo, "after clear") },
	)
	scenetest.SelfReportOracle(t, root, 200, 140, nil, script)
}

// Appending to a panel with room left repaints the new row only, not the panel.
func TestLogViewAppendRepaintsOnlyTheNewRow(t *testing.T) {
	const w, h = 240, 300
	lv := toolkit.NewLogView()
	lv.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	host := scene.NewHostRoot(lv)
	host.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	p := painter.NewPixelPainter(make([]byte, 4*w*h), w, h)
	th := toolkit.DefaultLight()
	lv.Append("12:00", toolkit.LogInfo, "first")
	host.RenderDamaged(p, th)
	lv.Append("12:00", toolkit.LogInfo, "second")
	rects := host.RenderDamaged(p, th)
	if len(rects) != 1 {
		t.Fatalf("repainted %v, want one rectangle", rects)
	}
	// One row: it starts below the first row, so its top equals its height.
	r := rects[0]
	if r.X != 0 || r.W != w-toolkit.ScrollGutter() || r.H <= 0 || r.Y != r.H {
		t.Fatalf("repainted %v, want exactly the second row", r)
	}
	area := r.W * r.H
	t.Logf("an Append repaints %d px of %d (%.1f%%)", area, w*h, 100*float64(area)/float64(w*h))
}
