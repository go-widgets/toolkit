// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strconv"
	"testing"
)

func damageItems() []CompletionItem {
	var out []CompletionItem
	for i := 0; i < CompletionMaxRows+5; i++ {
		out = append(out, CompletionItem{Label: "w" + strconv.Itoa(i)})
	}
	return out
}

// Each case changes one thing a CodeEditor draws on top of its TextView.
func TestCodeEditorReportsEachKindOfChange(t *testing.T) {
	sel := Selection{StartLine: 0, StartCol: 0, EndLine: 0, EndCol: 1}
	cases := []struct {
		name string
		make func() *CodeEditor
		do   func(c *CodeEditor)
	}{
		{"match highlights", func() *CodeEditor { return NewCodeEditor("abc") },
			func(c *CodeEditor) { c.SetMatchHighlights([]Selection{sel}) }},
		{"current match", func() *CodeEditor { return NewCodeEditor("abc") },
			func(c *CodeEditor) { c.SetCurrentMatch(sel) }},
		{"clear matches", func() *CodeEditor { return NewCodeEditor("abc") },
			func(c *CodeEditor) { c.ClearMatchHighlights() }},
		{"popup opens", func() *CodeEditor { c, _ := newCompletionEditor(); return c },
			func(c *CodeEditor) { typeString(c, "\\s") }},
		{"popup closes", func() *CodeEditor {
			c, _ := newCompletionEditor()
			typeString(c, "\\s")
			return c
		}, func(c *CodeEditor) { c.OnEvent(Event{Kind: EventKeyDown, Code: "Escape"}) }},
		{"popup selection moves", func() *CodeEditor {
			c, _ := newCompletionEditor()
			typeString(c, "\\s")
			return c
		}, func(c *CodeEditor) { c.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"}) }},
		{"popup list refreshed while open", func() *CodeEditor {
			c, _ := newCompletionEditor()
			typeString(c, "\\s")
			return c
		}, func(c *CodeEditor) { typeString(c, "e") }},
		{"popup scrolls", func() *CodeEditor {
			c := NewCodeEditor("")
			c.CompletionSource = func([]string, int, int) []CompletionItem { return damageItems() }
			c.SetBounds(Rect{X: 0, Y: 0, W: 260, H: 300})
			typeString(c, "w")
			return c
		}, func(c *CodeEditor) { c.OnEvent(Event{Kind: EventScroll, Delta: 2}) }},
		{"popup accepted", func() *CodeEditor {
			c, _ := newCompletionEditor()
			typeString(c, "\\sub")
			return c
		}, func(c *CodeEditor) { c.OnEvent(Event{Kind: EventKeyDown, Code: "Enter"}) }},
		{"caret move under the current-line band", func() *CodeEditor {
			c := NewCodeEditor("a\nb")
			c.SetFocused(true)
			return c
		}, func(c *CodeEditor) { c.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"}) }},
		{"bound popup flag", func() *CodeEditor { return NewCodeEditor("abc") },
			func(c *CodeEditor) { c.CompletionOpen().Set(true) }},
		{"bound popup row", func() *CodeEditor { return NewCodeEditor("abc") },
			func(c *CodeEditor) { c.CompletionSelection().Set(3) }},
	}
	for _, k := range cases {
		c := k.make()
		c.SetBounds(c.Bounds())
		s := &recSink{}
		c.SetDamageSink(s)
		k.do(c)
		if len(s.got) == 0 {
			t.Errorf("%s: nothing was reported", k.name)
		}
	}
}

// A caret move under the current-line band repaints the whole view, because the
// band moves with it; a TextView's two-cell report would leave the old band.
func TestCodeEditorCaretMoveDamagesWholeView(t *testing.T) {
	c := NewCodeEditor("a\nb")
	c.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 60})
	c.SetFocused(true)
	s := &recSink{}
	c.SetDamageSink(s)
	c.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"})
	whole := false
	for _, r := range s.got {
		if r == (Rect{}) {
			whole = true
		}
	}
	if !whole {
		t.Fatalf("reported %v, want the whole view", s.got)
	}
}

// Closing a popup that is not open, and typing with no source, report nothing.
func TestCodeEditorQuietReportsNothing(t *testing.T) {
	c := NewCodeEditor("")
	c.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 60})
	s := &recSink{}
	c.SetDamageSink(s)
	c.closeCompletion()
	c.OnEvent(Event{Kind: EventMouseUp})
	if len(s.got) != 0 {
		t.Fatalf("reported %v for nothing", s.got)
	}
}
