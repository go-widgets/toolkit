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

// redFirstWord paints the first word of every line red.
type redFirstWord struct{}

func (redFirstWord) Highlight(_ string, lines []string, _ *toolkit.Theme) [][]toolkit.TextSpan {
	out := make([][]toolkit.TextSpan, len(lines))
	for i, l := range lines {
		n := 0
		for n < len(l) && l[n] != ' ' {
			n++
		}
		out[i] = []toolkit.TextSpan{{Start: 0, End: n, Color: toolkit.RGBA{R: 200, A: 255}}}
	}
	return out
}

// A CodeEditor reports its own changes: editing under the current-line band,
// match highlights, and the completion popup (open, move, scroll, accept, close)
// leave the incremental frame equal to a full repaint, with no Invalidate.
func TestCodeEditorReportsItsOwnDamage(t *testing.T) {
	c := toolkit.NewCodeEditor("alpha beta\ngamma delta\nepsilon zeta\nw")
	c.Syntax = redFirstWord{}
	c.CompletionSource = func([]string, int, int) []toolkit.CompletionItem {
		var out []toolkit.CompletionItem
		for _, l := range []string{"wa", "wb", "wc", "wd", "we", "wf", "wg", "wh", "wi", "wj", "wk"} {
			out = append(out, toolkit.CompletionItem{Label: l})
		}
		return out
	}
	// Tall enough that the popup fits inside the editor: an overlay that spills
	// outside Bounds is not covered by widget-local damage (filed as a follow-up).
	c.SetBounds(Rect{X: 5, Y: 5, W: 200, H: 300})
	root := newBox(Rect{X: 0, Y: 0, W: 210, H: 310}, grey, c)
	key := func(code string) func() {
		return func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	sel := toolkit.SelectionRange(0, 0, 0, 5)
	scenetest.SelfReportOracle(t, root, 210, 310, nil, []func(){
		func() { c.SetFocused(true) },
		key("ArrowDown"),
		key("ArrowDown"),
		key("ArrowRight"),
		key("ArrowUp"),
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "x"}) },
		func() { c.SetMatchHighlights([]toolkit.Selection{sel, toolkit.SelectionRange(1, 0, 1, 5)}) },
		func() { c.SetCurrentMatch(sel) },
		func() { c.ClearMatchHighlights() },
		func() { c.CursorLine().Set(3) },
		func() { c.CursorCol().Set(1) },
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "w"}) },
		key("ArrowDown"),
		key("ArrowDown"),
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 2}) },
		key("PageDown"),
		key("Escape"),
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "w"}) },
		key("Enter"),
		func() {
			c.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "w"})
		},
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: " "}) },
		func() { c.SetFocused(false) },
	})
}

// The popup reports two changes that move no observable state: a wheel scroll
// inside a long list (only the scroll window changes), and an explicit
// Ctrl+Space against a source whose candidates changed while the popup stayed
// open (same selection, same open flag, different labels). Each is the only
// MarkDirty on its path, so each is guarded by this oracle alone.
func TestCodeEditorPopupScrollAndRefreshReportTheirOwnDamage(t *testing.T) {
	c := toolkit.NewCodeEditor("w")
	gen := "a"
	c.CompletionSource = func([]string, int, int) []toolkit.CompletionItem {
		var out []toolkit.CompletionItem
		for i := 0; i < 30; i++ {
			out = append(out, toolkit.CompletionItem{Label: fmt.Sprintf("w%s%02d", gen, i)})
		}
		return out
	}
	c.SetBounds(Rect{X: 5, Y: 5, W: 200, H: 300})
	root := newBox(Rect{X: 0, Y: 0, W: 210, H: 310}, grey, c)
	ctrlSpace := func() {
		c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Space", Ctrl: true})
	}
	scenetest.SelfReportOracle(t, root, 210, 310, nil, []func(){
		func() { c.SetFocused(true) },
		func() { c.CursorCol().Set(1) },
		ctrlSpace,
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 3}) },
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 4}) },
		func() { gen = "b" },
		ctrlSpace,
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: -2}) },
		func() { gen = "c" },
		ctrlSpace,
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Escape"}) },
	})
}

// A CodeEditor caret move repaints the whole view (the line band moves), and
// adds no allocation of its own to Draw once warm.
func TestCodeEditorCaretMoveAndRenderZeroAlloc(t *testing.T) {
	c := toolkit.NewCodeEditor("hello\nworld")
	c.SetBounds(Rect{X: 10, Y: 10, W: 100, H: 60})
	root := newBox(Rect{X: 0, Y: 0, W: 120, H: 80}, grey, c)
	s := scene.New(root)
	buf := make([]byte, 4*120*80)
	p := painter.NewPixelPainter(buf, 120, 80)
	theme := toolkit.DefaultLight()
	c.SetFocused(true)
	down := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"}
	up := toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowUp"}
	c.OnEvent(down)
	s.Render(p, theme)
	c.OnEvent(up)
	s.Render(p, theme)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			c.OnEvent(down)
		} else {
			c.OnEvent(up)
		}
		s.Render(p, theme)
	})
	draw := testing.AllocsPerRun(200, func() { c.Draw(p, theme) })
	t.Logf("caret move + Render: %.1f allocs/op, Draw alone: %.1f", got, draw)
	if got > draw {
		t.Fatalf("CodeEditor caret move + Render allocated %.1f objs/op, but Draw alone allocates %.1f", got, draw)
	}
}
