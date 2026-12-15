// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"testing"

	"github.com/go-widgets/painter"
)

const ceCaretOffX = 5

// ceCaretSrc has brackets, uneven lengths and an empty line, so the moves below
// cross lines of different widths.
const ceCaretSrc = "func f(a []int) {\n\tif (a[0] > 1) {\n\n\t\treturn\n\t}\n}\nlonger last line here"

type ceCaretView struct {
	c      *CodeEditor
	s      *recSink
	buf    []byte
	p      painter.Painter
	cw, ch int
}

// newCECaretView builds a focused, drawn CodeEditor of cols x rows cells (no
// scrolling needed for the 7-line source), with a recording sink attached.
func newCECaretView(hl, numbers bool, cols, rows int) *ceCaretView {
	c := NewCodeEditor(ceCaretSrc)
	c.HighlightCurrentLine = hl
	c.ShowLineNumbers = numbers
	w := c.textLeftInset() + cols*c.glyphAdvance() + scaled(2)
	h := 2*textInset() + rows*(c.glyphHeight()+lineGap()) + scaled(2)
	if c.ShowScrollbars {
		w += 1 + scrollbarTrack()
		h += 1 + scrollbarTrack()
	}
	c.SetBounds(Rect{X: ceCaretOffX, Y: 0, W: w, H: h})
	c.SetFocused(true)
	v := &ceCaretView{c: c, cw: w + 2*ceCaretOffX, ch: h}
	v.buf = make([]byte, 4*v.cw*v.ch)
	v.p = painter.NewPixelPainter(v.buf, v.cw, v.ch)
	c.Draw(v.p, DefaultLight())
	v.s = &recSink{}
	c.SetDamageSink(v.s)
	return v
}

func ceKey(code string) Event { return Event{Kind: EventKeyDown, Code: code} }

// clamped is r cut to the view's own rectangle (what a scene repaints).
func (v *ceCaretView) clamped(r Rect) Rect {
	if r == (Rect{}) {
		r = Rect{W: v.c.Bounds().W, H: v.c.Bounds().H}
	}
	b := v.c.Bounds()
	x0, y0, x1, y1 := max(r.X, 0), max(r.Y, 0), min(r.X+r.W, b.W), min(r.Y+r.H, b.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// area is the number of pixels the reported rects cover once repainted: rects
// that overlap count once.
func (v *ceCaretView) area(rs []Rect) int {
	b := v.c.Bounds()
	seen := make([]bool, b.W*b.H)
	n := 0
	for _, r := range rs {
		r = v.clamped(r)
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if !seen[y*b.W+x] {
					seen[y*b.W+x] = true
					n++
				}
			}
		}
	}
	return n
}

// Moving the caret without scrolling reports the bands it left and reached
// (when they are drawn), then the two caret cells, and nothing else.
func TestCodeEditorCaretMoveReportsBandsAndCells(t *testing.T) {
	for _, hl := range []bool{true, false} {
		v := newCECaretView(hl, true, 80, 40)
		c := v.c
		bandRects := func(from, to int) []Rect {
			if !hl {
				return nil
			}
			return []Rect{c.rowBandRect(from), c.rowBandRect(to)}
		}
		cells := func(l0, c0, l1, c1 int) []Rect { return []Rect{c.caretRect(l0, c0), c.caretRect(l1, c1)} }
		join := func(a, b []Rect) []Rect { return append(append([]Rect(nil), a...), b...) }
		steps := []struct {
			name string
			do   func()
			want []Rect
		}{
			{"down", func() { c.OnEvent(ceKey("ArrowDown")) }, join(bandRects(0, 1), cells(0, 0, 1, 0))},
			{"right", func() { c.OnEvent(ceKey("ArrowRight")) }, cells(1, 0, 1, 1)},
			{"end", func() { c.OnEvent(ceKey("End")) }, cells(1, 1, 1, len([]rune("\tif (a[0] > 1) {")))},
		}
		for _, st := range steps {
			v.s.got = nil
			st.do()
			if len(v.s.got) != len(st.want) {
				t.Fatalf("hl=%v %s: reported %v, want %v", hl, st.name, v.s.got, st.want)
			}
			for i := range st.want {
				if v.s.got[i] != st.want[i] {
					t.Fatalf("hl=%v %s: reported %v, want %v", hl, st.name, v.s.got, st.want)
				}
			}
			for _, r := range v.s.got {
				if r == (Rect{}) || r.H > c.Bounds().H/2 {
					t.Fatalf("hl=%v %s: %v is (close to) the whole view", hl, st.name, r)
				}
			}
		}
	}
}

// The band is the caret line's alone, painted whether or not the view has focus:
// an unfocused move reports the bands and no caret cells; without the band an
// unfocused move reports nothing.
func TestCodeEditorCaretMoveUnfocused(t *testing.T) {
	v := newCECaretView(true, true, 80, 40)
	v.c.SetFocused(false)
	v.s.got = nil
	v.c.OnEvent(ceKey("ArrowDown"))
	want := []Rect{v.c.rowBandRect(0), v.c.rowBandRect(1)}
	if len(v.s.got) != 2 || v.s.got[0] != want[0] || v.s.got[1] != want[1] {
		t.Fatalf("reported %v, want the two bands %v", v.s.got, want)
	}
	v.c.HighlightCurrentLine = false
	v.s.got = nil
	v.c.OnEvent(ceKey("ArrowDown"))
	if len(v.s.got) != 0 {
		t.Fatalf("no band and no caret drawn, yet reported %v", v.s.got)
	}
}

// A RowBackground the view knows nothing about, or an IME preview, still
// repaints the whole view.
func TestCodeEditorCaretMoveFallsBackToTheWholeView(t *testing.T) {
	whole := func(rs []Rect) bool {
		for _, r := range rs {
			if r == (Rect{}) {
				return true
			}
		}
		return false
	}
	tv := NewTextView("a\nb")
	tv.SetBounds(Rect{W: 100, H: 60})
	tv.SetFocused(true)
	tv.RowBackground = func(int) (RGBA, bool) { return RGBA{}, false }
	s := &recSink{}
	tv.SetDamageSink(s)
	tv.OnEvent(ceKey("ArrowDown"))
	if !whole(s.got) {
		t.Fatalf("custom RowBackground: reported %v, want the whole view", s.got)
	}
	v := newCECaretView(true, true, 80, 40)
	v.c.OnEvent(Event{Kind: EventCompositionUpdate, Code: "ni"})
	v.s.got = nil
	v.c.OnEvent(ceKey("ArrowDown"))
	if !whole(v.s.got) {
		t.Fatalf("IME preview: reported %v, want the whole view", v.s.got)
	}
}

// The completion popup is placed from the caret line. Moving the caret from
// code (the popup stays open) must repaint where the popup was.
func TestCodeEditorCaretMoveWithCompletionOpenRepaints(t *testing.T) {
	v := newCECaretView(true, true, 80, 40)
	c := v.c
	src := &staticSource{items: latexItems()}
	c.CompletionSource = src.fn
	c.CompletionWordChar = backslashWord
	typeString(c, "\\s")
	if !c.CompletionActive() {
		t.Fatal("fixture: the popup did not open")
	}
	th := DefaultLight()
	clear(v.buf)
	c.Draw(v.p, th)
	v.s.got = nil
	c.CursorLine().Set(5)
	before := append([]byte(nil), v.buf...)
	clear(v.buf)
	c.Draw(v.p, th)
	after := append([]byte(nil), v.buf...)
	got := before
	b := c.Bounds()
	for _, r := range v.s.got {
		r = v.clamped(r)
		for y := b.Y + r.Y; y < b.Y+r.Y+r.H; y++ {
			for x := b.X + r.X; x < b.X+r.X+r.W; x++ {
				i := 4 * (y*v.cw + x)
				copy(got[i:i+4], after[i:i+4])
			}
		}
	}
	if !bytes.Equal(got, after) {
		t.Fatalf("damaged-only repaint differs from a full repaint (reported %v)", v.s.got)
	}
}

// A host that installs its own RowBackground on a CodeEditor (a diff view that
// shades the row after the caret) is opaque to the view: a caret move must
// repaint everything it may shade, so damaged-only pixels equal a full repaint.
func TestCodeEditorHostRowBackgroundCaretMoveRepaints(t *testing.T) {
	v := newCECaretView(true, true, 80, 40)
	c := v.c
	c.RowBackground = func(i int) (RGBA, bool) {
		return RGBA{R: 200, G: 40, B: 40, A: 255}, i == c.CursorLine().Get()+1
	}
	th := DefaultLight()
	render := func() {
		clear(v.buf)
		c.Draw(v.p, th)
	}
	render()
	for n := 0; n < 4; n++ {
		v.s.got = nil
		c.OnEvent(ceKey("ArrowDown"))
		before := append([]byte(nil), v.buf...)
		render()
		after := append([]byte(nil), v.buf...)
		got := before
		b := c.Bounds()
		for _, r := range v.s.got {
			r = v.clamped(r)
			for y := b.Y + r.Y; y < b.Y+r.Y+r.H; y++ {
				for x := b.X + r.X; x < b.X+r.X+r.W; x++ {
					i := 4 * (y*v.cw + x)
					copy(got[i:i+4], after[i:i+4])
				}
			}
		}
		if !bytes.Equal(got, after) {
			t.Fatalf("step %d: damaged-only repaint differs from a full repaint (reported %v)", n, v.s.got)
		}
	}
}

// Repainting only what a caret move reported must give the pixels of a full
// repaint: no old band, caret stroke or number is left behind.
func TestCodeEditorCaretDamageRepaintsToTheSamePixels(t *testing.T) {
	click := func(l, col int) func(c *CodeEditor) {
		return func(c *CodeEditor) {
			c.OnEvent(Event{
				Kind: EventClick,
				X:    c.textLeftInset() + col*c.glyphAdvance(),
				Y:    textInset() + l*(c.glyphHeight()+lineGap()) + 1,
			})
		}
	}
	key := func(code string) func(c *CodeEditor) { return func(c *CodeEditor) { c.OnEvent(ceKey(code)) } }
	steps := []struct {
		name string
		do   func(c *CodeEditor)
	}{
		{"down", key("ArrowDown")},
		{"right", key("ArrowRight")},
		{"right", key("ArrowRight")},
		{"end", key("End")},
		{"down to a shorter line", key("ArrowDown")},
		{"down to an empty line", key("ArrowDown")},
		{"left wraps up", key("ArrowLeft")},
		{"home", key("Home")},
		{"left wraps up", key("ArrowLeft")},
		{"up", key("ArrowUp")},
		{"right wraps down", key("ArrowRight")},
		{"click", click(3, 4)},
		{"click far right", click(6, 70)},
		{"click first line", click(0, 0)},
		{"hide caret", func(c *CodeEditor) { c.SetCaretVisible(false) }},
		{"move while hidden", key("ArrowDown")},
		{"show caret", func(c *CodeEditor) { c.SetCaretVisible(true) }},
		{"onto a bracket", click(0, 6)},
		{"off the bracket", key("ArrowRight")},
		{"onto the other one", click(0, 14)},
		{"unfocus", func(c *CodeEditor) { c.SetFocused(false) }},
		{"move unfocused", key("ArrowDown")},
		{"refocus", func(c *CodeEditor) { c.SetFocused(true) }},
	}
	for _, hl := range []bool{true, false} {
		for _, numbers := range []bool{true, false} {
			v := newCECaretView(hl, numbers, 80, 40)
			th := DefaultLight()
			for _, st := range steps {
				v.s.got = nil
				st.do(v.c)
				if v.c.ScrollLine().Get() != 0 || v.c.clampedScrollX() != 0 {
					t.Fatalf("%s: the view scrolled, the fixture is too small", st.name)
				}
				before := append([]byte(nil), v.buf...)
				clear(v.buf) // a scene repaints the background first; Draw blends
				v.c.Draw(v.p, th)
				after := append([]byte(nil), v.buf...)
				got := before
				b := v.c.Bounds()
				for _, r := range v.s.got {
					r = v.clamped(r)
					for y := b.Y + r.Y; y < b.Y+r.Y+r.H; y++ {
						for x := b.X + r.X; x < b.X+r.X+r.W; x++ {
							i := 4 * (y*v.cw + x)
							copy(got[i:i+4], after[i:i+4])
						}
					}
				}
				if !bytes.Equal(got, after) {
					for i := 0; i < len(got); i += 4 {
						if !bytes.Equal(got[i:i+4], after[i:i+4]) {
							t.Logf("first differing pixel x=%d y=%d", (i/4)%v.cw, (i/4)/v.cw)
							break
						}
					}
					t.Fatalf("hl=%v numbers=%v %s: repainting only %v differs from a full repaint", hl, numbers, st.name, v.s.got)
				}
			}
		}
	}
}

// On an 80x40 view one arrow key repaints a few bands instead of the view.
func TestCodeEditorCaretMovePixelsRepainted(t *testing.T) {
	v := newCECaretView(true, true, 80, 40)
	b := v.c.Bounds()
	whole := b.W * b.H
	v.s.got = nil
	v.c.OnEvent(ceKey("ArrowDown"))
	n := v.area(v.s.got)
	t.Logf("80x40 view %dx%d: one ArrowDown repaints %d of %d pixels (%.1f%%); before: %d (whole view)",
		b.W, b.H, n, whole, 100*float64(n)/float64(whole), whole)
	if n == 0 || n*10 > whole {
		t.Fatalf("repainted %d of %d pixels", n, whole)
	}
}

// Moving the caret and reporting it allocates nothing beyond the sink.
func TestCodeEditorCaretMoveAllocs(t *testing.T) {
	v := newCECaretView(true, true, 80, 40)
	s := &countSink{}
	v.c.SetDamageSink(s)
	flip := false
	got := testing.AllocsPerRun(200, func() {
		flip = !flip
		if flip {
			v.c.OnEvent(ceKey("ArrowDown"))
		} else {
			v.c.OnEvent(ceKey("ArrowUp"))
		}
	})
	if got != 0 || s.n == 0 {
		t.Fatalf("caret move: %.1f allocs/op (%d reports), want 0", got, s.n)
	}
}
