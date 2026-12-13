// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"strings"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

func longText() string {
	var b strings.Builder
	for i := 0; i < 40; i++ {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", 3*i))
		b.WriteString("\n")
	}
	return b.String()
}

// A TextView reports its own changes: editing, caret movement, selection,
// scrolling, blinking, IME preview, undo, annotations and the minimap leave
// the incremental frame equal to a full repaint, with nothing calling
// Scene.Invalidate.
func TestTextViewReportsItsOwnDamage(t *testing.T) {
	v := toolkit.NewTextView(longText())
	v.SetBounds(Rect{X: 5, Y: 5, W: 150, H: 90})
	v.ShowScrollbars = true
	v.ShowMinimap = true
	bare := &toolkit.TextView{} // lazily created observables
	bare.SetBounds(Rect{X: 5, Y: 100, W: 150, H: 40})
	root := newBox(Rect{X: 0, Y: 0, W: 160, H: 145}, grey, v, bare)
	key := func(code string) func() {
		return func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	scenetest.SelfReportOracle(t, root, 160, 145, nil, []func(){
		func() { v.SetFocused(true) },
		func() { v.SetFocused(true) }, // unchanged
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "x"}) },
		key("ArrowRight"),
		key("ArrowDown"),
		key("ArrowLeft"),
		key("ArrowUp"),
		key("End"),
		key("Home"),
		key("Backspace"),
		func() { v.SetCaretVisible(false) },
		func() { v.SetCaretVisible(false) }, // unchanged
		func() { v.SetCaretVisible(true) },
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 40, Y: 30}) },
		func() { v.Selection().Set(toolkit.SelectionRange(0, 1, 2, 3)) },
		func() { v.ScrollLine().Set(5) },
		func() { v.ScrollX().Set(30) },
		func() { v.CursorLine().Set(30) },
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Ctrl+Z"}) },
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Ctrl+Y"}) },
		func() { v.SetPreedit(toolkit.Preedit{Text: "ni"}) },
		func() { v.CancelPreedit() },
		func() { v.SetPreedit(toolkit.Preedit{Text: "zz"}) },
		func() { v.CommitText("ok") },
		func() { v.EnableAnnotations(true) },
		func() { v.SetAnnotation(2, "note") },
		func() { v.OpenAnnotation(2) },
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "d"}) },
		key("Escape"),
		func() { v.SetMinimapMarks([]toolkit.MinimapMark{{Line: 3, Kind: toolkit.MarkError}}) },
		func() { v.Text().Set("bound\nvalue") },
		func() { v.SetText("set") },
		func() { bare.Text().Set("lazy") },
		func() { bare.SetFocused(true) },
		func() { bare.CursorCol().Set(2) },
		func() { v.SetFocused(false) },
	})
}

// The entry points an input method or a program uses (not the key and char
// events) report their own damage too, the open annotation panel included.
func TestTextViewInputPathsReportTheirOwnDamage(t *testing.T) {
	v := toolkit.NewTextView("alpha\nbeta\ngamma")
	v.SetBounds(Rect{X: 5, Y: 5, W: 300, H: 90})
	root := newBox(Rect{X: 0, Y: 0, W: 310, H: 100}, grey, v)
	scenetest.SelfReportOracle(t, root, 310, 100, nil, []func(){
		func() { v.SetFocused(true) },
		func() { v.ReplaceInput(-1, -1, "ab") },
		func() { v.SetMarkedInput("ni", 0, 2, -1, -1) },
		func() { v.SetMarkedInput("nih", 0, 3, -1, -1) },
		func() { v.UnmarkInput() },
		func() { v.ReplaceInput(0, 2, "") },
		func() { v.Undo() },
		func() { v.Redo() },
		func() { v.ReplaceText("fresh\ntext") },
		func() { v.SetHistory(toolkit.TextHistory{}) },
		func() { v.ClearHistory() },
		func() { v.EnableAnnotations(true) },
		func() { v.OpenAnnotation(1) },
		func() { v.ReplaceInput(-1, -1, "xyzxyz") },
		func() { v.ReplaceInput(-1, -1, "\n") },
		func() { v.CloseAnnotation() },
		func() { v.SetFocused(false) },
	})
}

// Moving the caret of a focused TextView and repainting adds no allocation of
// its own once warm.
func TestTextViewCaretMoveAndRenderZeroAlloc(t *testing.T) {
	v := toolkit.NewTextView("hello\nworld")
	v.SetBounds(Rect{X: 10, Y: 10, W: 100, H: 60})
	root := newBox(Rect{X: 0, Y: 0, W: 120, H: 80}, grey, v)
	s := scene.New(root)
	buf := make([]byte, 4*120*80)
	p := painter.NewPixelPainter(buf, 120, 80)
	theme := toolkit.DefaultLight()
	v.SetFocused(true)
	s.Render(p, theme)
	left := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowLeft"}
	right := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowRight"}
	v.OnEvent(left)
	s.Render(p, theme)
	v.OnEvent(right)
	s.Render(p, theme)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			v.OnEvent(left)
		} else {
			v.OnEvent(right)
		}
		s.Render(p, theme)
	})
	draw := testing.AllocsPerRun(200, func() { v.Draw(p, theme) })
	t.Logf("caret move + Render: %.1f allocs/op, Draw alone: %.1f", got, draw)
	if got > draw {
		t.Fatalf("TextView caret move + Render allocated %.1f objs/op, but Draw alone allocates %.1f", got, draw)
	}
}

// The caret is clipped to the window like the rows are (#672). A view without
// scrollbars whose cursor line is scrolled off-screen used to paint the caret
// above (or below) its own rect, where damage clamped to the widget rect never
// repaints it: the stroke stayed behind as a stale sliver once the view scrolled
// back. CodeEditor draws through the same TextView.Draw, so it is covered too.
func TestCaretScrolledOutOfViewLeavesNoStalePixels(t *testing.T) {
	const lines = "zero\none\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine"
	editor := toolkit.NewCodeEditor(lines)
	for name, c := range map[string]struct {
		w  toolkit.Widget
		tv *toolkit.TextView
	}{
		"TextView":   {nil, toolkit.NewTextView(lines)},
		"CodeEditor": {editor, editor.TextView},
	} {
		t.Run(name, func(t *testing.T) {
			if c.w == nil {
				c.w = c.tv
			}
			c.w.SetBounds(Rect{X: 5, Y: 30, W: 120, H: 40})
			c.tv.SetFocused(true)
			root := newBox(Rect{X: 0, Y: 0, W: 130, H: 100}, grey, c.w)
			scenetest.SelfReportOracle(t, root, 130, 100, nil, []func(){
				func() { c.tv.ScrollLine().Set(3) }, // the caret (line 0) is now above the view
				func() { c.tv.ScrollLine().Set(0) }, // back: no sliver may be left above it
				func() { c.tv.CursorLine().Set(9) }, // the caret is now below the view
				func() { c.tv.ScrollLine().Set(6) },
				func() { c.tv.ScrollLine().Set(0) },
			})
		})
	}
}

// A current-line band (the CodeEditor's RowBackground) makes a caret move change
// the whole row, not just the stroke: a TextView with the hook must repaint the
// row it left and the row it reached.
func TestTextViewRowBandFollowsTheCaret(t *testing.T) {
	v := toolkit.NewTextView("alpha\nbeta\ngamma\ndelta")
	v.SetBounds(Rect{X: 5, Y: 5, W: 150, H: 90})
	v.SetFocused(true)
	v.RowBackground = func(i int) (toolkit.RGBA, bool) {
		if i == v.CursorLine().Get() {
			return toolkit.RGBA{R: 255, G: 240, B: 160, A: 255}, true
		}
		return toolkit.RGBA{}, false
	}
	root := newBox(Rect{X: 0, Y: 0, W: 160, H: 100}, grey, v)
	down := func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"}) }
	up := func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowUp"}) }
	scenetest.SelfReportOracle(t, root, 160, 100, nil, []func(){down, down, up, func() { v.CursorLine().Set(3) }, up})
}
