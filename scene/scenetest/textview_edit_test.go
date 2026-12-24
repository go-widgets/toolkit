// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"os"
	"strings"
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// editScript types, joins, splits, pastes and undoes in the middle of v, then
// does the same near the bottom of its window and with the view scrolled.
func editScript(v *toolkit.TextView) []func() {
	key := func(code string) func() {
		return func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	char := func(s string) func() {
		return func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: s}) }
	}
	at := func(line, col int) func() {
		return func() { v.CursorLine().Set(line); v.CursorCol().Set(col) }
	}
	return []func(){
		func() { v.SetFocused(true) },
		at(1, 2),
		char("x"),
		char("y"),
		key("Backspace"),
		key("Delete"),
		key("Enter"),
		key("Backspace"), // joins the two halves again
		key("Enter"),
		key("Ctrl+Z"),
		key("Ctrl+Y"),
		func() { v.Paste("one\ntwo\nthree") },
		key("Ctrl+Z"),
		func() { v.Paste(" /* ") },
		func() { v.Paste(" */ ") },
		func() { v.SetSelection(toolkit.SelectionRange(1, 0, 3, 2)) },
		char("z"), // replaces the selection
		key("Ctrl+Z"),
		func() { v.ClearSelection() },
		at(4, 0),
		key("End"),
		char(strings.Repeat("w", 40)), // the widest line: the horizontal bar
		key("Backspace"),
		at(12, 1),
		char("q"),
		key("Enter"),
		key("Backspace"),
		func() { v.ReplaceInput(0, 1, "Z") }, // out of the window
		func() { v.ReplaceInput(0, 0, "\n") },
		at(12, 0),
		func() { v.Decorations = []toolkit.Decoration{{CursorLine: 12, CursorCol: 1}}; v.MarkDirty() },
		char("d"),
		key("Enter"),
	}
}

// Line-precise edit damage leaves the incremental frame equal to a full repaint,
// with and without gutter, bars and minimap.
func TestTextViewEditsReportTheirOwnDamage(t *testing.T) {
	for name, set := range map[string]func(v *toolkit.TextView){
		"bare":    func(*toolkit.TextView) {},
		"gutter":  func(v *toolkit.TextView) { v.ShowLineNumbers = true },
		"bars":    func(v *toolkit.TextView) { v.ShowScrollbars = true },
		"minimap": func(v *toolkit.TextView) { v.ShowScrollbars, v.ShowMinimap, v.ShowLineNumbers = true, true, true },
	} {
		t.Run(name, func(t *testing.T) {
			v := toolkit.NewTextView(longText())
			set(v)
			v.SetBounds(Rect{X: 5, Y: 5, W: 400, H: 100})
			root := newBox(Rect{X: 0, Y: 0, W: 410, H: 110}, grey, v)
			scenetest.SelfReportOracle(t, root, 410, 110, nil, editScript(v))
		})
	}
}

// blockComment colours everything from "/*" to "*/", across lines.
type blockComment struct{}

func (blockComment) Highlight(_ string, lines []string, _ *toolkit.Theme) [][]toolkit.TextSpan {
	out := make([][]toolkit.TextSpan, len(lines))
	in := false
	for i, l := range lines {
		from := 0
		if j := strings.Index(l, "/*"); j >= 0 && !in {
			in, from = true, j
		}
		if in {
			out[i] = []toolkit.TextSpan{{Start: from, End: len(l), Color: toolkit.RGBA{G: 150, A: 255}}}
			in = !strings.Contains(l, "*/")
		}
	}
	return out
}

// The same for a CodeEditor, with a lexer that recolours later lines and without.
func TestCodeEditorEditsReportTheirOwnDamage(t *testing.T) {
	for name, syntax := range map[string]toolkit.Highlighter{"plain": nil, "comments": blockComment{}} {
		t.Run(name, func(t *testing.T) {
			c := toolkit.NewCodeEditor(longText())
			c.Syntax = syntax
			c.SetBounds(Rect{X: 5, Y: 5, W: 400, H: 100})
			c.SetMatchHighlights([]toolkit.Selection{toolkit.SelectionRange(1, 0, 1, 4)})
			root := newBox(Rect{X: 0, Y: 0, W: 410, H: 110}, grey, c)
			scenetest.SelfReportOracle(t, root, 410, 110, nil, editScript(c.TextView))
		})
	}
}

// A TrueType mask is not clipped to the line box: stacked accents rise above
// the row band of their line, so the damage has to reach them.
func TestTextViewEditsReportGlyphsTallerThanTheirRow(t *testing.T) {
	data, err := os.ReadFile("../../testdata/goregular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := toolkit.NewTrueTypeFont(data, 40)
	if err != nil {
		t.Fatal(err)
	}
	v := toolkit.NewTextView("abc\nabc\nabc\nabc")
	v.Font = f
	v.SetBounds(Rect{X: 5, Y: 5, W: 400, H: 300})
	root := newBox(Rect{X: 0, Y: 0, W: 410, H: 310}, grey, v)
	key := func(code string) func() {
		return func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	scenetest.SelfReportOracle(t, root, 410, 310, nil, []func(){
		func() { v.CursorLine().Set(2); v.CursorCol().Set(1) },
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "Ǻ"}) },
		key("Backspace"),
		func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "Ǻ"}) },
		key("Enter"),
		key("Ctrl+Z"),
		key("Ctrl+Z"),
	})
}
