// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"fmt"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
	"github.com/go-widgets/toolkit/virtual"
)

func cardListIn(c *virtual.CardList[int]) toolkit.Widget {
	c.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 160})
	return newBox(Rect{X: 0, Y: 0, W: 100, H: 180}, grey, c)
}

// Each CardList field that changes what is painted reports itself when it is
// assigned, and the frame equals a full repaint and a widget built cold.
func TestCardListFieldAssignmentReportsDamage(t *testing.T) {
	mk := func() *virtual.CardList[int] { c, _ := cardsIn(false); return c }
	run := func(name string, mkc func() *virtual.CardList[int], same, change func(*virtual.CardList[int])) {
		t.Run(name, func(t *testing.T) { assignedField(t, mkc, cardListIn, 100, 180, same, change) })
	}
	fetching := func() *virtual.CardList[int] {
		c := mk()
		c.FetchingTop, c.FetchingBottom = true, true
		return c
	}
	noop := func(*virtual.CardList[int]) {}
	run("Selected", mk, keep(func(c *virtual.CardList[int]) *int { return &c.Selected }), func(c *virtual.CardList[int]) { c.Selected = 3 })
	run("FetchingTop", mk, keep(func(c *virtual.CardList[int]) *bool { return &c.FetchingTop }), func(c *virtual.CardList[int]) { c.FetchingTop = true })
	run("FetchingBottom", mk, keep(func(c *virtual.CardList[int]) *bool { return &c.FetchingBottom }), func(c *virtual.CardList[int]) { c.FetchingBottom = true })
	run("FetchingTopOff", fetching, noop, func(c *virtual.CardList[int]) { c.FetchingTop = false })
	run("TopLabel", func() *virtual.CardList[int] { c := fetching(); c.TopLabel = "a"; return c },
		keep(func(c *virtual.CardList[int]) *string { return &c.TopLabel }), func(c *virtual.CardList[int]) { c.TopLabel = "newer" })
	run("BottomLabel", func() *virtual.CardList[int] { c := fetching(); c.BottomLabel = "a"; return c },
		keep(func(c *virtual.CardList[int]) *string { return &c.BottomLabel }), func(c *virtual.CardList[int]) { c.BottomLabel = "older" })
	run("Dimmed", mk, noop, func(c *virtual.CardList[int]) { c.Dimmed = func(i int) bool { return i%2 == 0 } })
	run("CardRender", func() *virtual.CardList[int] { c := mk(); c.CardRender = nil; return c }, noop, func(c *virtual.CardList[int]) {
		c.CardRender = func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, _ int, st virtual.CardState) {
			p.FillRect(toolkit.Rect{X: r.X + 8, Y: r.Y + 8, W: r.W - 16, H: r.H - 16}, red)
		}
	})
}

// With a CacheKey that covers the selection, as documented, assigning Selected
// repaints the old and the new card.
func TestCardListSelectedAssignmentWithCacheKey(t *testing.T) {
	mk := func() *virtual.CardList[int] { c, _ := cardsIn(true); return c }
	assignedField(t, mk, cardListIn, 100, 180,
		keep(func(c *virtual.CardList[int]) *int { return &c.Selected }), func(c *virtual.CardList[int]) { c.Selected = 5 })
}

// A tick moves the spinner and repaints it: top, bottom, both, a tick that
// leaves the phase alone (a whole turn) and a list with no strip. A tick is
// quiet only when nothing moved.
func TestCardListTickRepaintsTheSpinner(t *testing.T) {
	cases := []struct {
		name      string
		top, bot  bool
		dt        float64
		wantQuiet int // of the three ticks, after the fetching flags took effect
	}{
		{"none", false, false, 0.1, 3},
		{"top", true, false, 0.1, 0},
		{"bottom", false, true, 0.1, 0},
		{"both", true, true, 0.1, 0},
		{"whole turn", true, true, 1, 3},
	}
	for _, tc := range cases {
		c, _ := cardsIn(false)
		root := cardListIn(c)
		scenetest.SelfReportOracle(t, root, 100, 180, nil, []func(){
			func() { c.FetchingTop, c.FetchingBottom = tc.top, tc.bot },
		})
		quiet := scenetest.SelfReportOracle(t, root, 100, 180, nil, []func(){
			func() { c.Tick(tc.dt) },
			func() { c.Tick(tc.dt) },
			func() { c.Tick(tc.dt) },
		})
		if quiet != tc.wantQuiet {
			t.Errorf("%s: %d of 3 ticks were quiet, want %d", tc.name, quiet, tc.wantQuiet)
		}
	}
}

// In lists narrower or shorter than a strip's spinner needs, every tick still
// leaves the frame equal to a full repaint.
func TestCardListTickAtTinySizes(t *testing.T) {
	for _, b := range []Rect{
		{X: 10, Y: 10, W: 10, H: 10}, {X: 10, Y: 10, W: 12, H: 40}, {X: 10, Y: 10, W: 40, H: 11},
		{X: 10, Y: 10, W: 20, H: 40}, {X: 10, Y: 10, W: 21, H: 40}, {X: 10, Y: 10, W: 22, H: 40}, {X: 10, Y: 10, W: 23, H: 40},
	} {
		for _, top := range []bool{true, false} {
			t.Run(fmt.Sprintf("%v/top=%v", b, top), func(t *testing.T) {
				c, _ := cardsIn(false)
				root := newBox(Rect{X: 0, Y: 0, W: 100, H: 180}, grey, c)
				c.SetBounds(b)
				c.FetchingTop, c.FetchingBottom = top, !top
				quiet := scenetest.SelfReportOracle(t, root, 100, 180, nil, []func(){
					func() { c.Tick(0.1) }, func() { c.Tick(0.2) }, func() { c.Tick(0.3) },
				})
				if quiet != 0 {
					t.Errorf("%d ticks were quiet, want 0", quiet)
				}
			})
		}
	}
}
