// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
	"github.com/go-widgets/toolkit/virtual"
)

func cardsIn(cached bool) (*virtual.CardList[int], toolkit.Widget) {
	m := mvvm.NewObservableList[int](0, 1, 2, 3, 4, 5, 6, 7)
	c := virtual.NewCardList(m, nil, func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, _ int, st virtual.CardState) {
		p.FillRect(toolkit.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, []toolkit.RGBA{blue, green, red}[i%3])
	})
	if cached {
		// The key covers the selection, as the CacheKey contract requires.
		c.CacheKey = func(i int, _ int) string { return "card" + strconv.Itoa(i) + strconv.FormatBool(i == c.Selected) }
	}
	c.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 160})
	return c, newBox(Rect{X: 0, Y: 0, W: 100, H: 180}, grey, c)
}

func cardClick(c *virtual.CardList[int], y int) func() {
	return func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: y}) }
}

func cardKey(c *virtual.CardList[int], code string) func() {
	return func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
}

// Selecting a card by click or key repaints the old and the new ring, with or
// without the raster cache, and the frame equals a full repaint and a widget
// built cold with the same selection. A click on the selected card and a key
// that leaves the cursor where it is stay quiet.
func TestCardListSelectionReportsDamage(t *testing.T) {
	for _, cached := range []bool{false, true} {
		c, root := cardsIn(cached)
		quiet := scenetest.SelfReportOracle(t, root, 100, 180, nil, []func(){
			func() {},
			cardClick(c, 50),        // row 2
			cardClick(c, 50),        // same row: quiet
			cardKey(c, "ArrowDown"), // row 3
			cardKey(c, "ArrowUp"),   // row 2
			cardKey(c, "Home"),      // row 0
			cardKey(c, "Home"),      // quiet
			cardKey(c, "ArrowUp"),   // quiet, already first
			cardKey(c, "End"),       // row 7
			cardKey(c, "End"),       // quiet
		})
		if quiet != 5 {
			t.Errorf("cached=%v: %d of 10 steps were quiet, want 5", cached, quiet)
		}
		if c.Selected != 7 {
			t.Fatalf("cached=%v: Selected = %d, want 7", cached, c.Selected)
		}
		cold, coldRoot := cardsIn(cached)
		cold.Selected = 7
		if !bytes.Equal(frameOf(root, 100, 180), frameOf(coldRoot, 100, 180)) {
			t.Errorf("cached=%v: the list that was driven draws another frame than a cold one with the same selection", cached)
		}
	}
}

// Through a HostRoot the same click owes a repaint of exactly the damaged rows,
// not nothing (the stale 464 pixels of the review) and not the whole list.
func TestCardListClickRepaintsThroughHostRoot(t *testing.T) {
	const w, h = 100, 180
	c, _ := cardsIn(false)
	host := scene.NewHostRoot(c)
	host.SetBounds(Rect{X: 0, Y: 0, W: w, H: h})
	p := painter.NewPixelPainter(make([]byte, 4*w*h), w, h)
	th := toolkit.DefaultLight()
	host.RenderDamaged(p, th)
	c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: 50})
	if rs := host.RenderDamaged(p, th); len(rs) == 0 {
		t.Fatal("a click that selects a card repainted nothing")
	}
	c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: 50})
	if rs := host.RenderDamaged(p, th); len(rs) != 0 {
		t.Fatalf("a click on the selected card repainted %v", rs)
	}
}
