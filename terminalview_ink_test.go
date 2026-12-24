// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// inkColumns draws a 3x1 view with ru in the middle cell and returns how many
// pixel columns left and right of that cell differ from the background.
func inkColumns(t *testing.T, f Font, ru rune, cursor bool) (left, right int) {
	t.Helper()
	v := NewTerminalView(3, 1)
	v.SetFont(f)
	w := 3 * gridCellAdvance(f)
	h := gridCellHeight(f)
	v.SetBounds(Rect{W: w, H: h})
	v.DefaultFG, v.DefaultBG = RGBA{A: 255}, RGBA{R: 255, G: 255, B: 255, A: 255}
	v.Put(1, 0, ru)
	if cursor {
		v.CursorCol().Set(1)
		v.CursorVisible().Set(true)
	}
	buf := make([]byte, w*h*4)
	v.Draw(painter.NewPixelPainter(buf, w, h), DefaultLight())
	for x := range w {
		if x >= v.CellWidth() && x < 2*v.CellWidth() {
			continue
		}
		for y := range h {
			if buf[(y*w+x)*4] != 255 {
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

// Ink reaching past the advance is drawn into the neighbouring cells: the hook
// of a j on the left, the lean of an italic W on the right, under the block
// cursor as elsewhere.
func TestTerminalViewDrawsInkPastTheAdvance(t *testing.T) {
	face := newTTFace(t, testFontTTF, 32)
	for _, cursor := range []bool{false, true} {
		if left, _ := inkColumns(t, face, 'j', cursor); left == 0 {
			t.Errorf("cursor=%v: the left hook of j is clipped at the cell", cursor)
		}
		if _, right := inkColumns(t, italic(t, face), 'W', cursor); right == 0 {
			t.Errorf("cursor=%v: the lean of an italic W is clipped at the cell", cursor)
		}
	}
}

// The damage of one cell takes in the margin its glyph may paint, without
// leaving the view.
func TestTerminalViewCellDamageTakesInTheMargin(t *testing.T) {
	face := newTTFace(t, testFontTTF, 32)
	v := NewTerminalView(20, 2)
	v.SetFont(face)
	cw, ch := gridCellAdvance(face), gridCellHeight(face)
	v.SetBounds(Rect{X: 7, Y: 7, W: 20 * cw, H: 2 * ch})
	sink := &recSink{}
	v.SetDamageSink(sink)
	v.Draw(painter.NewPixelPainter(make([]byte, 20*cw*2*ch*4), 20*cw, 2*ch), DefaultLight())
	m, _ := inkOverhang(face)
	for col, want := range map[int]Rect{
		0:  {X: 0, Y: ch, W: cw + m, H: ch},
		10: {X: 10*cw - m, Y: ch, W: cw + 2*m, H: ch},
		19: {X: 19*cw - m, Y: ch, W: cw + m, H: ch},
	} {
		sink.got = nil
		v.Put(col, 1, 'j')
		if len(sink.got) != 1 || sink.got[0] != want {
			t.Errorf("col %d: damage %v, want %v", col, sink.got, want)
		}
	}
}

// Every background of a row is painted before its glyphs: a coloured cell to
// the right does not erase the lean of the W.
func TestTerminalViewNeighbourBackgroundKeepsTheInk(t *testing.T) {
	f := italic(t, newTTFace(t, testFontTTF, 32))
	v := NewTerminalView(3, 1)
	v.SetFont(f)
	w, h := 3*gridCellAdvance(f), gridCellHeight(f)
	v.SetBounds(Rect{W: w, H: h})
	v.DefaultFG, v.DefaultBG = RGBA{A: 255}, RGBA{R: 255, G: 255, B: 255, A: 255}
	v.Put(1, 0, 'W')
	v.SetCell(2, 0, ' ', v.DefaultFG, RGBA{R: 255, A: 255})
	buf := make([]byte, w*h*4)
	v.Draw(painter.NewPixelPainter(buf, w, h), DefaultLight())
	ink := 0
	for x := 2 * v.CellWidth(); x < w; x++ {
		for y := range h {
			if buf[(y*w+x)*4] != 255 {
				ink++
			}
		}
	}
	if ink == 0 {
		t.Error("the coloured cell to the right erased the lean of the W")
	}
}
