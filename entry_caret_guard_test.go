// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"testing"

	"github.com/go-widgets/painter"
)

// With an IME preview pending the caret is not the only thing that moves, so a
// no-op SetCaretVisible must not be turned into a report: the state guard
// answers before anything is computed.
func TestEntryCaretShownCaretReportsNothingWithAPreviewPending(t *testing.T) {
	e, s, _, _ := caretEntry("abc", 200)
	e.SetPreedit(Preedit{Text: "ni"})
	s.got = nil
	e.SetCaretVisible(true) // already shown
	if len(s.got) != 0 {
		t.Fatalf("reported %v", s.got)
	}
	// Never drawn: nothing is remembered, so nothing may be reported either.
	e2 := NewEntry("abc")
	e2.SetBounds(Rect{X: 10, Y: 0, W: 200, H: caretCanvasH})
	e2.SetFocused(true)
	s2 := &recSink{}
	e2.SetDamageSink(s2)
	e2.SetCaretVisible(true)
	if len(s2.got) != 0 {
		t.Fatalf("never drawn: reported %v", s2.got)
	}
}

// zwFont measures like a font with a zero-width combining mark: U+0301 adds no
// advance, so a caret move across it moves the cursor but not the stroke.
type zwFont struct{}

func (zwFont) Advance() int { return 6 }
func (zwFont) Height() int  { return 10 }
func (zwFont) Measure(s string) int {
	n := 0
	for _, r := range s {
		if r != 0x301 {
			n += 6
		}
	}
	return n
}
func (zwFont) Draw(painter.Painter, int, int, string, RGBA) {}

// A cursor move that leaves the stroke where it was changes nothing on screen.
func TestEntryCaretMoveAcrossAZeroWidthMarkReportsNothing(t *testing.T) {
	e := NewEntry("é")
	e.SetFont(zwFont{})
	e.SetBounds(Rect{X: 10, Y: 0, W: 200, H: caretCanvasH})
	e.SetFocused(true)
	buf := make([]byte, 4*caretCanvasW*caretCanvasH)
	e.Draw(painter.NewPixelPainter(buf, caretCanvasW, caretCanvasH), DefaultLight())
	s := &recSink{}
	e.SetDamageSink(s)
	e.OnEvent(caretKey("ArrowLeft"))
	if e.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", e.cursor)
	}
	if len(s.got) != 0 {
		t.Fatalf("reported %v", s.got)
	}
}

// noClip hides the painter's Clipper, as a backend without clipping does.
type noClip struct{ painter.Painter }

// At the scrolled end of a long value the caret stays inside the text area: it
// is reported, and hiding it repaints to the pixels of a full repaint, with a
// clipping painter and without one.
func TestEntryCaretAtScrolledEndBlinksToTheSamePixels(t *testing.T) {
	long := "https://sources.mesocentre.plateau-de-saclay.net/go-tex/examples.git"
	for name, wrap := range map[string]func(painter.Painter) painter.Painter{
		"clipping":     func(p painter.Painter) painter.Painter { return p },
		"not clipping": func(p painter.Painter) painter.Painter { return noClip{p} },
	} {
		t.Run(name, func(t *testing.T) {
			e := NewEntry(long)
			e.SetBounds(Rect{X: 10, Y: 0, W: 120, H: caretCanvasH})
			e.SetFocused(true)
			buf := make([]byte, 4*caretCanvasW*caretCanvasH)
			p := wrap(painter.NewPixelPainter(buf, caretCanvasW, caretCanvasH))
			th := DefaultLight()
			e.Draw(p, th)
			if e.scrollX <= 0 {
				t.Fatalf("scrollX = %d, the value must have scrolled", e.scrollX)
			}
			pad := scaled(entryPadX)
			if e.caret == (Rect{}) || e.caret.X >= e.Bounds().W-pad {
				t.Fatalf("caret stroke %v not inside the text area", e.caret)
			}
			s := &recSink{}
			e.SetDamageSink(s)
			before := append([]byte(nil), buf...)
			e.SetCaretVisible(false)
			if len(s.got) == 0 {
				t.Fatal("hiding the caret reported nothing")
			}
			clear(buf)
			e.Draw(p, th)
			after := append([]byte(nil), buf...)
			b := e.Bounds()
			for _, r := range s.got {
				for y := b.Y + r.Y; y < b.Y+r.Y+r.H; y++ {
					for x := b.X + r.X; x < b.X+r.X+r.W; x++ {
						i := 4 * (y*caretCanvasW + x)
						copy(before[i:i+4], after[i:i+4])
					}
				}
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("repainting only %v differs from a full repaint", s.got)
			}
		})
	}
}
