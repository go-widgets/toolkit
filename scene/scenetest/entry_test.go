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

// An Entry reports its own changes: every way of editing it, focusing it and
// previewing an IME composition leaves the incremental frame equal to a full
// repaint, with nothing ever calling Scene.Invalidate.
func TestEntryReportsItsOwnDamage(t *testing.T) {
	e := toolkit.NewEntry("hello")
	e.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 24})
	bare := &toolkit.Entry{} // lazily created text observable
	bare.SetBounds(Rect{X: 10, Y: 50, W: 80, H: 24})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 90}, grey, e, bare)
	key := func(code string) func() {
		return func() { e.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	scenetest.SelfReportOracle(t, root, 100, 90, nil, []func(){
		func() { e.SetFocused(true) },
		func() { e.SetFocused(true) }, // unchanged: no damage needed
		func() { e.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "x"}) },
		key("ArrowLeft"),
		key("Home"),
		key("End"),
		key("Backspace"),
		func() { e.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: 10}) },
		func() {
			e.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: " a long tail that scrolls the field sideways"})
		},
		key("Home"),
		func() { e.SetPreedit(toolkit.Preedit{Text: "ni"}) },
		func() { e.CancelPreedit() },
		func() { e.SetPreedit(toolkit.Preedit{Text: "zz"}) },
		func() { e.CommitText("ok") },
		func() { e.Text().Set("bound") }, // a two-way binding pushes a value
		func() { e.SetText("set") },
		func() { e.SetText("set") }, // same text, caret moved to the end
		func() { bare.Text().Set("lazy") },
		func() { e.SetFocused(false) },
	})
}

// Editing an Entry and repainting it adds no allocation of its own once warm.
func TestEntryEditAndRenderZeroAlloc(t *testing.T) {
	e := toolkit.NewEntry("hello")
	e.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 24})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 50}, grey, e)
	s := scene.New(root)
	buf := make([]byte, 4*100*50)
	p := painter.NewPixelPainter(buf, 100, 50)
	theme := toolkit.DefaultLight()
	e.SetFocused(true)
	s.Render(p, theme)
	left := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowLeft"}
	right := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowRight"}
	e.OnEvent(left)
	s.Render(p, theme)
	e.OnEvent(right)
	s.Render(p, theme)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			e.OnEvent(left)
		} else {
			e.OnEvent(right)
		}
		s.Render(p, theme)
	})
	// Entry.Draw itself allocates (it converts the text to runes); the damage
	// path, event handling and Render around it must add nothing to that.
	draw := testing.AllocsPerRun(200, func() { e.Draw(p, theme) })
	if got > draw {
		t.Fatalf("Entry caret move + Render allocated %.1f objs/op, but Draw alone allocates %.1f: the damage path allocates", got, draw)
	}
}
