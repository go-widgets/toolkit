// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// inkTerm is a 3 x 1 terminal fitted to f, without padding.
func inkTerm(f Font) (*Terminal, int, int) {
	v := NewTerminal(3, 1, 10)
	v.SetPadding(0)
	v.SetFont(f)
	w, h := 3*gridCellAdvance(f), gridCellHeight(f)
	v.SetBounds(Rect{W: w, H: h})
	return v, w, h
}

// drawnBeside draws v and returns how many pixel columns left and right of the
// middle cell differ from bg.
func drawnBeside(v *Terminal, w, h int) (left, right int) {
	th := DefaultLight()
	bg := th.Surface
	buf := make([]byte, w*h*4)
	v.Draw(painter.NewPixelPainter(buf, w, h), th)
	for x := range w {
		if x >= v.CellWidth() && x < 2*v.CellWidth() {
			continue
		}
		for y := range h {
			if i := (y*w + x) * 4; buf[i] != bg.R || buf[i+1] != bg.G || buf[i+2] != bg.B {
				if x < v.CellWidth() {
					left++
				} else {
					right++
				}
				break
			}
		}
	}
	return left, right
}

// Ink reaching past the advance is drawn into the neighbouring cells, under the
// block cursor and the selection as elsewhere (toolkit#727).
func TestTerminalDrawsInkPastTheCell(t *testing.T) {
	face := newTTFace(t, testFontTTF, 32)
	for _, state := range []string{"plain", "cursor", "selection"} {
		for _, c := range []struct {
			text string
			font Font
		}{{" j", face}, {" W", italic(t, face)}} {
			v, w, h := inkTerm(c.font)
			// Leave the cursor on the glyph's cell, or hide it.
			if state == "cursor" {
				v.Write([]byte(c.text + "\x1b[1;2H"))
			} else {
				v.Write([]byte(c.text + "\x1b[?25l"))
			}
			if state == "selection" {
				v.selA, v.selB, v.hasSel = tpos(0, 1), tpos(0, 1), true
			}
			left, right := drawnBeside(v, w, h)
			if c.text == " j" && left == 0 {
				t.Errorf("%s: the left hook of j is clipped at the cell", state)
			}
			if c.text == " W" && right == 0 {
				t.Errorf("%s: the lean of an italic W is clipped at the cell", state)
			}
		}
	}
}

// Every pixel of a selected or cursor glyph is inked once. Over a selected run
// the whole glyph takes the selection's ink, the lean into its neighbours too;
// beside an unselected cell the lean keeps the cell's own ink.
func TestTerminalSelectedInkIsPaintedOnce(t *testing.T) {
	face := newTTFace(t, testFontTTF, 32)
	th := DefaultLight()
	for _, f := range []Font{face, italic(t, face)} {
		for _, text := range []string{"j", "W"} {
			for col := range 3 {
				for _, span := range [][2]int{{col, col}, {0, 2}, {0, col}, {col, 2}} {
					v, w, h := inkTerm(f)
					v.Write([]byte("\x1b[?25l\x1b[1;" + itoa(col+1) + "H" + text))
					v.selA, v.selB, v.hasSel = tpos(0, span[0]), tpos(0, span[1]), true
					got := make([]byte, w*h*4)
					v.Draw(painter.NewPixelPainter(got, w, h), th)

					cw := v.cellW
					want := make([]byte, w*h*4)
					p := painter.NewPixelPainter(want, w, h)
					p.FillRect(painter.Rect{W: w, H: h}, th.Surface)
					p.FillRect(painter.Rect{X: span[0] * cw, W: (span[1] - span[0] + 1) * cw, H: h}, th.Accent)
					m := v.glyphMargin()
					ink := func(x0, x1 int, fg RGBA) {
						x0, x1 = max(x0, 0), min(x1, w)
						p.PushClip(painter.Rect{X: x0, W: x1 - x0, H: h})
						v.drawText(p, col*cw, 0, text, fg)
						p.PopClip()
					}
					ink(col*cw, (col+1)*cw, th.Surface)
					left, right := th.OnSurface, th.OnSurface
					if col > span[0] {
						left = th.Surface
					}
					if col < span[1] {
						right = th.Surface
					}
					ink(col*cw-m, col*cw, left)
					ink((col+1)*cw, (col+1)*cw+m, right)
					v.drawFocusRing(p, th, v.Bounds())
					if string(got) != string(want) {
						t.Errorf("%T %q col %d, selection %v: not inked once", f, text, col, span)
					}
				}
			}
		}
	}
}

// runFont counts the runs it is asked to draw.
type runFont struct {
	Font
	runs *int
}

func (f runFont) Draw(p painter.Painter, x, y int, s string, ink RGBA) {
	*f.runs++
	f.Font.Draw(p, x, y, s, ink)
}

// A selected run costs one more call at each of its two ends, not two more in
// every cell: a font that allocates per call must not do so per selected cell.
func TestTerminalSelectedRunInksItsInteriorOnce(t *testing.T) {
	runs := 0
	v, w, h := inkTerm(runFont{italic(t, newTTFace(t, testFontTTF, 32)), &runs})
	v.Write([]byte("\x1b[?25lWWW"))
	count := func() int {
		runs = 0
		v.Draw(painter.NewPixelPainter(make([]byte, w*h*4), w, h), DefaultLight())
		return runs
	}
	plain := count()
	v.selA, v.selB, v.hasSel = tpos(0, 0), tpos(0, 2), true
	if got := count(); got != plain+2 {
		t.Errorf("%d text calls with the row selected, want %d", got, plain+2)
	}
}

// Every background of a row is painted before its glyphs: a coloured cell to
// the right does not erase the lean of the W.
func TestTerminalNeighbourBackgroundKeepsTheInk(t *testing.T) {
	v, w, h := inkTerm(italic(t, newTTFace(t, testFontTTF, 32)))
	v.Write([]byte("\x1b[?25l W\x1b[48;2;255;0;0m "))
	buf := make([]byte, w*h*4)
	th := DefaultLight()
	v.Draw(painter.NewPixelPainter(buf, w, h), th)
	ink, red := 0, 0
	for x := 2 * v.CellWidth(); x < w; x++ {
		for y := range h {
			if i := (y*w + x) * 4; buf[i] != 255 || buf[i+1] != 0 || buf[i+2] != 0 {
				ink++
			} else {
				red++
			}
		}
	}
	if red == 0 {
		t.Error("the coloured cell lost its background")
	}
	if ink == 0 {
		t.Error("the coloured cell to the right erased the lean of the W")
	}
}

// fillCounter counts the fills a Draw asks for, on a painter that can clip.
type fillCounter struct {
	*painter.PixelPainter
	fills int
}

func (f *fillCounter) FillRect(r painter.Rect, c painter.RGBA) {
	f.fills++
	f.PixelPainter.FillRect(r, c)
}

// A background is filled once per cell that has its own, whether or not the
// rows take two passes, and a cell on the default ground is not filled.
func TestTerminalFillsEachBackgroundOnce(t *testing.T) {
	for _, f := range []Font{NewBitmapFont(1), italic(t, newTTFace(t, testFontTTF, 32))} {
		v, w, h := inkTerm(f)
		count := func() int {
			p := &fillCounter{PixelPainter: painter.NewPixelPainter(make([]byte, w*h*4), w, h)}
			v.Draw(p, DefaultLight())
			return p.fills
		}
		v.Write([]byte("\x1b[?25laaa"))
		plain := count()
		v.Write([]byte("\r\x1b[48;2;255;0;0ma"))
		if got := count(); got != plain+1 {
			t.Errorf("%T: %d fills for one coloured cell, want %d", f, got, plain+1)
		}
	}
}

// A line kept from a wider screen is drawn up to the last column only.
func TestTerminalDrawStopsAtTheLastColumn(t *testing.T) {
	v := NewTerminal(3, 1, 10)
	v.SetPadding(0)
	v.SetCellSize(8, 12)
	v.SetBounds(Rect{W: 64, H: 12})
	v.Write([]byte("\x1b[?25l\x1b[48;2;255;0;0m        \r\n"))
	v.SetBounds(Rect{W: 24, H: 12})
	v.ScrollOffset().Set(1)
	buf := make([]byte, 64*12*4)
	v.Draw(painter.NewPixelPainter(buf, 64, 12), DefaultLight())
	if i := 4 * 4; buf[i] != 255 || buf[i+1] != 0 {
		t.Fatal("the scrolled line was not drawn")
	}
	if i := 40 * 4; buf[i] == 255 && buf[i+1] == 0 {
		t.Error("a cell past the last column was drawn")
	}
}

// The damage of one cell takes in the margin its glyph may paint, without
// leaving the widget.
func TestTerminalCellDamageTakesInTheMargin(t *testing.T) {
	face := newTTFace(t, testFontTTF, 32)
	v := NewTerminal(20, 2, 10)
	v.SetPadding(0)
	v.SetFont(face)
	cw, ch := gridCellAdvance(face), gridCellHeight(face)
	v.SetBounds(Rect{X: 7, Y: 7, W: 20 * cw, H: 2 * ch})
	v.Write([]byte("\x1b[?25l"))
	sink := &recSink{}
	v.SetDamageSink(sink)
	m, _ := inkOverhang(face)
	for _, c := range []struct {
		col  int
		want Rect
	}{
		{0, Rect{X: 0, Y: ch, W: cw + m, H: ch}},
		{10, Rect{X: 10*cw - m, Y: ch, W: cw + 2*m, H: ch}},
		{19, Rect{X: 19*cw - m, Y: ch, W: cw + m, H: ch}},
	} {
		sink.got = nil
		v.Write([]byte("\x1b[2;" + itoa(c.col+1) + "Hj"))
		if len(sink.got) != 1 || sink.got[0] != c.want {
			t.Errorf("col %d: damage %v, want %v", c.col, sink.got, c.want)
		}
	}
}
