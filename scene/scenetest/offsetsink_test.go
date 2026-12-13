// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// comp is a composite: one scene node that paints two self-reporting
// sub-widgets and gives each its own OffsetSink.
type comp struct {
	toolkit.Base
	toolkit.Damager
	a, b *rep
}

func newComp(r Rect, a, b *rep) *comp {
	c := &comp{a: a, b: b}
	c.SetBounds(r)
	a.SetDamageSink(toolkit.OffsetSink{Parent: c, Child: a})
	b.SetDamageSink(toolkit.OffsetSink{Parent: c, Child: b})
	return c
}

func (c *comp) Draw(p painter.Painter, th *toolkit.Theme) {
	p.FillRect(c.Bounds(), grey)
	c.a.Draw(p, th)
	c.b.Draw(p, th)
}

// A sub-widget's whole-widget report (the zero Rect) must become its full
// rectangle before the offset is added, or the scene drops it.
func TestOffsetSinkWholeWidgetReports(t *testing.T) {
	a := newRep(Rect{X: 30, Y: 30, W: 20, H: 10}, red)
	b := newRep(Rect{X: 60, Y: 45, W: 20, H: 10}, green)
	c := newComp(Rect{X: 20, Y: 20, W: 70, H: 50}, a, b)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, blue, c)
	quiet := scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { a.set(blue) },
		func() { b.set(red) },
		func() { a.set(green); b.set(blue) },
	})
	if quiet != 0 {
		t.Fatalf("%d steps reported nothing", quiet)
	}
}
