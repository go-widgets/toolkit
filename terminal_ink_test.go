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

// Every background of a row is painted before its glyphs: a coloured cell to
// the right does not erase the lean of the W.
func TestTerminalNeighbourBackgroundKeepsTheInk(t *testing.T) {
	v, w, h := inkTerm(italic(t, newTTFace(t, testFontTTF, 32)))
	v.Write([]byte("\x1b[?25l W\x1b[48;2;255;0;0m "))
	buf := make([]byte, w*h*4)
	th := DefaultLight()
	v.Draw(painter.NewPixelPainter(buf, w, h), th)
	ink := 0
	for x := 2 * v.CellWidth(); x < w; x++ {
		for y := range h {
			if i := (y*w + x) * 4; buf[i] != 255 || buf[i+1] != 0 || buf[i+2] != 0 {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Error("the coloured cell to the right erased the lean of the W")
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
