// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"testing"
)

func damagedTextView(text string, focused bool) *TextView {
	t := NewTextView(text)
	t.SetBounds(Rect{X: 0, Y: 0, W: 200, H: 100})
	t.SetFocused(focused)
	return t
}

// Each case changes exactly one thing the view draws, so the report can only
// come from the line that notices that change.
func TestTextViewReportsEachKindOfChange(t *testing.T) {
	cases := []struct {
		name string
		make func() *TextView
		do   func(v *TextView)
	}{
		{"text set from outside", func() *TextView { return damagedTextView("a\nb", false) },
			func(v *TextView) { v.Text().Set("other") }},
		{"SetText", func() *TextView { return damagedTextView("a\nb", false) },
			func(v *TextView) { v.SetText("other") }},
		{"lazy text observable", func() *TextView { return &TextView{} },
			func(v *TextView) { v.Text().Set("other") }},
		{"typing", func() *TextView { return damagedTextView("ab", true) },
			func(v *TextView) { v.OnEvent(Event{Kind: EventChar, Code: "x"}) }},
		{"scroll line", func() *TextView { return damagedTextView("a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl", false) },
			func(v *TextView) { v.ScrollLine().Set(2) }},
		{"horizontal scroll", func() *TextView { return damagedTextView("a", false) },
			func(v *TextView) { v.ScrollX().Set(4) }},
		{"selection", func() *TextView { return damagedTextView("abc", false) },
			func(v *TextView) { v.Selection().Set(SelectionRange(0, 0, 0, 2)) }},
		{"focus", func() *TextView { return damagedTextView("abc", false) },
			func(v *TextView) { v.SetFocused(true) }},
		{"caret move under a row band", func() *TextView {
			v := damagedTextView("a\nb", true)
			v.RowBackground = func(int) (RGBA, bool) { return RGBA{A: 255}, true }
			return v
		}, func(v *TextView) { v.CursorLine().Set(1) }},
		{"caret move under a preview", func() *TextView {
			v := damagedTextView("ab", true)
			v.composition = "ni"
			return v
		}, func(v *TextView) { v.CursorCol().Set(1) }},
		{"SetPreedit", func() *TextView { return damagedTextView("ab", true) },
			func(v *TextView) { v.SetPreedit(Preedit{Text: "ni"}) }},
		{"CommitText of nothing", func() *TextView {
			v := damagedTextView("ab", true)
			v.SetPreedit(Preedit{Text: "ni"})
			return v
		}, func(v *TextView) { v.CommitText("") }},
		{"CancelPreedit", func() *TextView {
			v := damagedTextView("ab", true)
			v.SetPreedit(Preedit{Text: "ni"})
			return v
		}, func(v *TextView) { v.CancelPreedit() }},
		{"composition start event", func() *TextView { return damagedTextView("ab", true) },
			func(v *TextView) { v.OnEvent(Event{Kind: EventCompositionStart, Code: "n"}) }},
		{"annotations switched on", func() *TextView { return damagedTextView("ab", false) },
			func(v *TextView) { v.EnableAnnotations(true) }},
		{"annotation added", func() *TextView { return damagedTextView("ab", false) },
			func(v *TextView) { v.SetAnnotation(0, "note") }},
		{"annotation panel opened", func() *TextView {
			v := damagedTextView("ab", false)
			v.EnableAnnotations(true)
			return v
		}, func(v *TextView) { v.OpenAnnotation(0) }},
		{"annotation panel closed by a key", func() *TextView {
			v := damagedTextView("ab", false)
			v.EnableAnnotations(true)
			v.OpenAnnotation(0)
			return v
		}, func(v *TextView) { v.OnEvent(Event{Kind: EventKeyDown, Code: "Escape"}) }},
		{"annotation panel closed", func() *TextView {
			v := damagedTextView("ab", false)
			v.EnableAnnotations(true)
			v.OpenAnnotation(0)
			return v
		}, func(v *TextView) { v.CloseAnnotation() }},
		{"annotation draft typed", func() *TextView {
			v := damagedTextView("ab", false)
			v.EnableAnnotations(true)
			v.OpenAnnotation(0)
			return v
		}, func(v *TextView) { v.OnEvent(Event{Kind: EventChar, Code: "n"}) }},
		{"minimap marks", func() *TextView { return damagedTextView("ab", false) },
			func(v *TextView) { v.SetMinimapMarks([]MinimapMark{{Line: 0, Kind: MarkError}}) }},
		{"font", func() *TextView { return damagedTextView("ab", false) },
			func(v *TextView) { v.SetFont(heightTallFont{CurrentFont()}) }},
	}
	for _, c := range cases {
		v := c.make()
		s := &recSink{}
		v.SetDamageSink(s)
		c.do(v)
		if len(s.got) == 0 {
			t.Errorf("%s: nothing was reported", c.name)
		}
	}
}

// A caret move that only the caret stroke depends on damages two cells: the one
// it left (to erase the stroke) and the one it reached.
func TestTextViewCaretMoveReportsTwoCells(t *testing.T) {
	v := damagedTextView("abc\ndef", true)
	s := &recSink{}
	v.SetDamageSink(s)
	from, to := v.caretRect(0, 0), v.caretRect(0, 1)
	v.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowRight"})
	if len(s.got) != 2 || s.got[0] != from || s.got[1] != to {
		t.Fatalf("reported %v, want %v then %v", s.got, from, to)
	}
	if from.W != 1 || to.X-from.X != v.glyphAdvance() || to.H != v.glyphHeight()+scaled(2) {
		t.Fatalf("caret cells %v %v do not match the stroke Draw paints", from, to)
	}
	s.got = nil
	v.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"})
	if len(s.got) < 2 || s.got[0] != to || s.got[len(s.got)-1] != v.caretRect(1, 1) {
		t.Fatalf("down: reported %v", s.got)
	}
}

// A row band (RowBackground) follows the caret line, so a caret move repaints
// the whole view: reporting only the two stroke cells would leave the band of the
// row the caret left on screen (#672).
func TestTextViewCaretMoveUnderRowBandReportsTheWholeView(t *testing.T) {
	v := damagedTextView("abc\ndef", true)
	v.RowBackground = func(i int) (RGBA, bool) { return RGBA{A: 255}, i == v.CursorLine().Get() }
	s := &recSink{}
	v.SetDamageSink(s)
	v.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"})
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("reported %v, want one whole-view report", s.got)
	}
}

// The caret rect follows the scroll offsets, not the buffer origin.
func TestTextViewCaretRectFollowsScroll(t *testing.T) {
	v := damagedTextView("a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl", true)
	top := v.caretRect(5, 0)
	v.ScrollLine().Set(2)
	lineH := v.glyphHeight() + lineGap()
	if got := v.caretRect(5, 0); got.Y != top.Y-2*lineH {
		t.Fatalf("scrolled two lines: Y %d, want %d", got.Y, top.Y-2*lineH)
	}
	v.ShowScrollbars = true
	v.SetText(strings.Repeat("x", 200))
	x := v.caretRect(0, 3).X
	v.ScrollX().Set(5)
	if got := v.caretRect(0, 3).X; got != x-v.clampedScrollX() || v.clampedScrollX() == 0 {
		t.Fatalf("scrolled sideways: X %d, was %d (scroll %d)", got, x, v.clampedScrollX())
	}
}

// A blink damages the one column the caret is drawn in, and only while the view
// is focused and the state really changes.
func TestTextViewBlinkReportsTheCaretColumn(t *testing.T) {
	v := damagedTextView("abc", true)
	v.CursorCol().Set(2)
	s := &recSink{}
	v.SetDamageSink(s)
	v.SetCaretVisible(false)
	want := v.caretRect(0, 2)
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("hide reported %v, want [%v]", s.got, want)
	}
	if v.CaretVisible() {
		t.Fatal("caret still visible")
	}
	s.got = nil
	v.SetCaretVisible(false) // unchanged
	if len(s.got) != 0 {
		t.Fatalf("an unchanged blink reported %v", s.got)
	}
	v.SetCaretVisible(true)
	if len(s.got) != 1 || s.got[0] != want || !v.CaretVisible() {
		t.Fatalf("show reported %v", s.got)
	}
	s.got = nil
	u := damagedTextView("abc", false)
	u.SetDamageSink(s)
	u.SetCaretVisible(false) // an unfocused view draws no caret
	u.OnEvent(Event{Kind: EventKeyDown, Code: "End"})
	if len(s.got) != 0 {
		t.Fatalf("an unfocused view reported %v", s.got)
	}
}

// Events and setters that change nothing visible report nothing.
func TestTextViewQuietReportsNothing(t *testing.T) {
	v := damagedTextView("abc", true)
	v.EnableAnnotations(false)
	v.OnEvent(Event{Kind: EventKeyDown, Code: "Home"}) // caret already there
	s := &recSink{}
	v.SetDamageSink(s)
	v.OnEvent(Event{Kind: EventKeyDown, Code: "Home"})
	v.SetFocused(true)
	v.EnableAnnotations(false)
	v.Text().Set("abc")
	v.OnEvent(Event{Kind: EventMouseUp})
	if len(s.got) != 0 {
		t.Fatalf("reported %v for nothing", s.got)
	}
}
