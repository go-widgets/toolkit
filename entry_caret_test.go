// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"testing"

	"github.com/go-widgets/painter"
)

const caretCanvasW, caretCanvasH = 240, 20

// caretEntry returns a focused Entry that has been drawn once (so it knows
// where its caret stands), with a recording sink attached.
func caretEntry(text string, w int) (*Entry, *recSink, []byte, painter.Painter) {
	e := NewEntry(text)
	e.SetBounds(Rect{X: 10, Y: 0, W: w, H: caretCanvasH})
	e.SetFocused(true)
	buf := make([]byte, 4*caretCanvasW*caretCanvasH)
	p := painter.NewPixelPainter(buf, caretCanvasW, caretCanvasH)
	e.Draw(p, DefaultLight())
	s := &recSink{}
	e.SetDamageSink(s)
	return e, s, buf, p
}

func caretKey(code string) Event { return Event{Kind: EventKeyDown, Code: code} }

// A caret move reports the stroke it left and the stroke it reached, nothing
// else: not the whole field (#672).
func TestEntryCaretMoveReportsTwoStrokes(t *testing.T) {
	e, s, _, _ := caretEntry("abcdef", 200)
	pad := scaled(entryPadX)
	from := e.caretStrokeRect(pad + e.textWidth("abcdef"))
	to := e.caretStrokeRect(pad + e.textWidth("abcde"))
	e.OnEvent(caretKey("ArrowLeft"))
	if len(s.got) != 2 || s.got[0] != from || s.got[1] != to {
		t.Fatalf("reported %v, want %v then %v", s.got, from, to)
	}
	if from.W != 1 || from.H != e.glyphHeight()+2 || to.X >= from.X {
		t.Fatalf("strokes %v %v do not match what Draw paints", from, to)
	}
	whole := Rect{X: 0, Y: 0, W: 200, H: caretCanvasH}
	for _, r := range s.got {
		if r == whole || r.W >= whole.W {
			t.Fatalf("report %v is the whole field", r)
		}
	}
}

// Blinking off reports the stroke to erase; blinking on reports it to paint.
func TestEntryCaretBlinkReportsTheStroke(t *testing.T) {
	e, s, _, _ := caretEntry("abc", 200)
	if !e.CaretVisible() {
		t.Fatal("the caret must be visible by default")
	}
	stroke := e.caretStrokeRect(scaled(entryPadX) + e.textWidth("abc"))
	e.SetCaretVisible(false)
	if len(s.got) != 1 || s.got[0] != stroke || e.CaretVisible() {
		t.Fatalf("hide: reported %v, want [%v]", s.got, stroke)
	}
	s.got = nil
	e.SetCaretVisible(false)
	if len(s.got) != 0 {
		t.Fatalf("repeating the state reported %v", s.got)
	}
	e.SetCaretVisible(true)
	if len(s.got) != 1 || s.got[0] != stroke || !e.CaretVisible() {
		t.Fatalf("show: reported %v, want [%v]", s.got, stroke)
	}
	// Showing a shown caret changes nothing on screen: the sink is not touched.
	s.got = nil
	e.SetCaretVisible(true)
	if len(s.got) != 0 {
		t.Fatalf("showing a shown caret reported %v", s.got)
	}
}

// Moving while the stroke is hidden, or while the field is not focused, paints
// nothing, so reports nothing.
func TestEntryCaretMoveReportsNothingWhenNothingIsDrawn(t *testing.T) {
	e, s, _, _ := caretEntry("abc", 200)
	e.SetCaretVisible(false)
	s.got = nil
	e.OnEvent(caretKey("ArrowLeft"))
	if len(s.got) != 0 {
		t.Fatalf("hidden caret move reported %v", s.got)
	}
	// Focus lost, not repainted yet: the whole field is already pending, and a
	// blink then must not report the stroke that is about to disappear.
	e3, s3, _, _ := caretEntry("abc", 200)
	e3.SetFocused(false)
	s3.got = nil
	e3.SetCaretVisible(false)
	if len(s3.got) != 0 {
		t.Fatalf("blink of an unfocused field reported %v", s3.got)
	}
	// The hidden state is kept while unfocused: focusing later paints no stroke.
	e3.SetFocused(true)
	if e3.CaretVisible() {
		t.Fatal("a caret hidden while unfocused became visible")
	}
	e2 := NewEntry("abc")
	e2.SetBounds(Rect{X: 10, Y: 0, W: 200, H: caretCanvasH})
	e2.Draw(painter.NewPixelPainter(make([]byte, 4*caretCanvasW*caretCanvasH), caretCanvasW, caretCanvasH), DefaultLight())
	s2 := &recSink{}
	e2.SetDamageSink(s2)
	e2.OnEvent(caretKey("ArrowLeft"))
	if len(s2.got) != 0 {
		t.Fatalf("unfocused move reported %v", s2.got)
	}
}

// Everything that changes more than the stroke still reports the whole field.
func TestEntryCaretFallsBackToTheWholeField(t *testing.T) {
	long := "https://sources.mesocentre.plateau-de-saclay.net/go-tex/examples.git"
	cases := []struct {
		name string
		make func() (*Entry, *recSink)
		do   func(e *Entry)
	}{
		{"focus", func() (*Entry, *recSink) {
			e, s, _, _ := caretEntry("abc", 200)
			e.focused = false
			return e, s
		}, func(e *Entry) { e.SetFocused(true) }},
		{"scroll change", func() (*Entry, *recSink) {
			e, s, _, p := caretEntry(long, 120)
			e.OnEvent(caretKey("Home"))
			e.Draw(p, DefaultLight())
			s.got = nil
			return e, s
		}, func(e *Entry) { e.OnEvent(caretKey("End")) }},
		{"never drawn", func() (*Entry, *recSink) {
			e := NewEntry("abc")
			e.SetBounds(Rect{X: 10, Y: 0, W: 200, H: caretCanvasH})
			e.SetFocused(true)
			s := &recSink{}
			e.SetDamageSink(s)
			return e, s
		}, func(e *Entry) { e.OnEvent(caretKey("ArrowLeft")) }},
		{"composition", func() (*Entry, *recSink) {
			e, s, _, _ := caretEntry("abc", 200)
			return e, s
		}, func(e *Entry) { e.SetPreedit(Preedit{Text: "ni"}) }},
		{"blink during composition", func() (*Entry, *recSink) {
			e, s, _, _ := caretEntry("abc", 200)
			e.SetPreedit(Preedit{Text: "ni"}) // not drawn yet: the old stroke is still remembered
			return e, s
		}, func(e *Entry) { e.SetCaretVisible(false) }},
		{"typing", func() (*Entry, *recSink) {
			e, s, _, _ := caretEntry("abc", 200)
			return e, s
		}, func(e *Entry) { e.OnEvent(Event{Kind: EventChar, Code: "x"}) }},
	}
	for _, c := range cases {
		e, s := c.make()
		s.got = nil
		c.do(e)
		whole := false
		for _, r := range s.got {
			if r == (Rect{}) {
				whole = true
			}
		}
		if !whole {
			t.Errorf("%s: reported %v, want the whole field", c.name, s.got)
		}
	}
}

// Repainting only what a caret move or blink reported must give the pixels of a
// full repaint: nothing of the old stroke stays behind.
func TestEntryCaretDamageRepaintsToTheSamePixels(t *testing.T) {
	steps := []struct {
		name string
		do   func(e *Entry)
	}{
		{"left", func(e *Entry) { e.OnEvent(caretKey("ArrowLeft")) }},
		{"home", func(e *Entry) { e.OnEvent(caretKey("Home")) }},
		{"hide", func(e *Entry) { e.SetCaretVisible(false) }},
		{"show", func(e *Entry) { e.SetCaretVisible(true) }},
	}
	e, s, buf, p := caretEntry("abcdef", 200)
	th := DefaultLight()
	for _, st := range steps {
		s.got = nil
		st.do(e)
		if len(s.got) == 0 {
			t.Fatalf("%s: nothing reported", st.name)
		}
		before := append([]byte(nil), buf...)
		clear(buf) // a scene repaints the background first; Draw blends
		e.Draw(p, th)
		after := append([]byte(nil), buf...)
		// Start from the previous frame and copy only the damaged rects.
		got := before
		b := e.Bounds()
		for _, r := range s.got {
			for y := b.Y + r.Y; y < b.Y+r.Y+r.H; y++ {
				for x := b.X + r.X; x < b.X+r.X+r.W; x++ {
					i := 4 * (y*caretCanvasW + x)
					copy(got[i:i+4], after[i:i+4])
				}
			}
		}
		for i := 0; i < len(got); i += 4 {
			if !bytes.Equal(got[i:i+4], after[i:i+4]) {
				t.Logf("%s: first differing pixel x=%d y=%d", st.name, (i/4)%caretCanvasW, (i/4)/caretCanvasW)
				break
			}
		}
		if !bytes.Equal(got, after) {
			t.Fatalf("%s: repainting only %v differs from a full repaint", st.name, s.got)
		}
	}
}

// Moving the caret and reporting it allocates nothing beyond the report.
func TestEntryCaretMoveAllocs(t *testing.T) {
	e, _, _, _ := caretEntry("abcdef", 200)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			e.OnEvent(caretKey("ArrowLeft"))
		} else {
			e.OnEvent(caretKey("ArrowRight"))
		}
	})
	if got != 0 {
		t.Fatalf("caret move: %.1f allocs/op, want 0", got)
	}
}
