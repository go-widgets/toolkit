// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"math"
	"testing"

	"github.com/go-widgets/painter"
)

const hostSide = 128

// hostPaint draws v on a marked canvas through wrap and returns the canvas.
func hostPaint(v *Terminal, wrap func(*painter.PixelPainter) painter.Painter) []byte {
	buf := bytes.Repeat([]byte{7}, hostSide*hostSide*4)
	v.Draw(wrap(painter.NewPixelPainter(buf, hostSide, hostSide)), DefaultLight())
	return buf
}

func clipping(p *painter.PixelPainter) painter.Painter    { return p }
func notClipping(p *painter.PixelPainter) painter.Painter { return noClip{p} }

// outsideBox counts the painted pixels of a hostPaint canvas outside r.
func outsideBox(buf []byte, r Rect) (n int) {
	for y := range hostSide {
		for x := range hostSide {
			if !r.Contains(x, y) && buf[(y*hostSide+x)*4] != 7 {
				n++
			}
		}
	}
	return n
}

// hostInked reports whether anything but the ground was painted in r.
func hostInked(buf []byte, r Rect) bool {
	s := DefaultLight().Surface
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if buf[(y*hostSide+x)*4] != s.R {
				return true
			}
		}
	}
	return false
}

// A host that resizes the screen itself gets a grid larger than the box while
// each cell still fits: nothing of it is painted outside the widget.
func TestTerminalGridLargerThanTheBoxStaysInside(t *testing.T) {
	for name, size := range map[string]struct{ cols, rows int }{
		"cols": {8, 1}, "rows": {1, 8}, "both": {8, 8},
	} {
		for wname, wrap := range map[string]func(*painter.PixelPainter) painter.Painter{"clip": clipping, "noclip": notClipping} {
			v := NewTerminal(1, 1, 10)
			v.SetPadding(0)
			v.SetCellSize(8, 12)
			box := Rect{X: 16, Y: 16, W: 20, H: 28}
			v.SetBounds(box)
			v.Screen().Resize(size.cols, size.rows)
			for range size.rows {
				v.Write([]byte("\x1b[41;4;9mMMMMMMMM"))
			}
			buf := hostPaint(v, wrap)
			if n := outsideBox(buf, box); n != 0 {
				t.Errorf("%s, %s: %d pixels painted outside the widget", name, wname, n)
			}
			if !hostInked(buf, box) {
				t.Errorf("%s, %s: nothing painted", name, wname)
			}
		}
	}
}

// A painter that cannot clip is handed nothing that leaves the widget.
func TestTerminalWithoutClipperStaysInside(t *testing.T) {
	for name, text := range map[string]string{
		"cursor":     "M\x1b[1;1H",
		"background": "\x1b[41m \x1b[?25l",
		"underline":  "\x1b[4mM\x1b[?25l",
		"strike":     "\x1b[9mM\x1b[?25l",
		"glyph":      "M\x1b[?25l",
	} {
		for _, cell := range []struct{ w, h int }{{32, 32}, {32, 8}, {8, 32}, {2, 2}, {math.MaxInt, math.MaxInt}} {
			v := NewTerminal(1, 1, 10)
			v.SetPadding(0)
			v.SetCellSize(cell.w, cell.h)
			box := Rect{X: 16, Y: 16, W: 8, H: 8}
			if cell.w == 2 {
				box.W, box.H = 2, 2 // smaller than the font's own glyph
			}
			v.SetBounds(box)
			v.SetFocused(true)
			v.Write([]byte(text))
			if n := outsideBox(hostPaint(v, notClipping), box); n != 0 {
				t.Errorf("%s, cell %dx%d: %d pixels painted outside the widget", name, cell.w, cell.h, n)
			}
		}
	}
}

// Without a Clipper a glyph whose box reaches exactly the widget's edge is
// still drawn: only one that would leave it is dropped.
func TestTerminalWithoutClipperDrawsTheGlyphsThatFit(t *testing.T) {
	v := NewTerminal(1, 1, 10)
	v.SetPadding(0)
	box := Rect{X: 16, Y: 16, W: gridCellAdvance(v.EffectiveFont()), H: gridCellHeight(v.EffectiveFont())}
	v.SetBounds(box)
	v.Write([]byte("M\x1b[?25l"))
	if !hostInked(hostPaint(v, notClipping), box) {
		t.Fatal("the glyph that fits was not drawn")
	}
}

// An empty box paints nothing, whatever its width wraps to.
func TestTerminalEmptyBoxPaintsNothing(t *testing.T) {
	for _, b := range []Rect{
		{X: 16, Y: 16, W: math.MinInt, H: 40},
		{X: 16, Y: 16, W: 40, H: math.MinInt},
		{X: 16, Y: 16},
	} {
		for _, radius := range []int{0, 3} {
			v := NewTerminal(1, 1, 10)
			v.SetBounds(b)
			v.SetFocused(true)
			v.FocusRingRadius = radius
			v.Write([]byte("M"))
			for _, wrap := range []func(*painter.PixelPainter) painter.Painter{clipping, notClipping} {
				if n := outsideBox(hostPaint(v, wrap), Rect{}); n != 0 {
					t.Errorf("%v radius %d: %d pixels painted", b, radius, n)
				}
			}
		}
	}
}

// An empty box reports no band, though b.W minus the band's left edge wraps.
func TestTerminalEmptyBoxReportsNoBand(t *testing.T) {
	for _, b := range []Rect{{W: math.MinInt, H: 48}, {W: 64, H: math.MinInt}} {
		tm, s := hostedTerm()
		tm.SetBounds(b)
		s.got = nil
		tm.markBand(0, 1, 1)
		if len(s.got) != 0 {
			t.Errorf("%v: reported %v", b, s.got)
		}
	}
}

// A cell size near MaxInt does not wrap a band away: a write that changes
// pixels still reports them.
func TestTerminalHugeCellStillReportsTheChange(t *testing.T) {
	for name, c := range map[string]struct {
		w, h, cols, rows int
		text             string
	}{
		"width, one column":    {math.MaxInt, 12, 1, 4, "M"},
		"width, two columns":   {math.MaxInt, 12, 2, 4, "MM"},
		"width, near the top":  {math.MaxInt - 1, 12, 3, 4, "\x1b[1;3HM"},
		"height, several rows": {8, math.MaxInt, 4, 4, "\x1b[3;1HM"},
		"height, second row":   {8, math.MaxInt/2 + 1, 4, 4, "\x1b[2;1HM"},
	} {
		for _, padding := range []int{0, 4} {
			tm := NewTerminal(1, 1, 10)
			tm.SetPadding(padding)
			tm.SetCellSize(c.w, c.h)
			tm.SetFont(newTTFace(t, testFontTTF, 16)) // ink that leans past its cell
			box := Rect{X: 16, Y: 16, W: 64, H: 48}
			tm.SetBounds(box)
			tm.Screen().Resize(c.cols, c.rows)
			s := &recSink{}
			tm.SetDamageSink(s)
			tm.Write([]byte("\x1b[?25l"))
			before := hostPaint(tm, clipping)
			s.got = nil
			tm.Write([]byte(c.text))
			after := hostPaint(tm, clipping)
			if len(s.got) == 0 {
				t.Errorf("%s, padding %d: nothing reported", name, padding)
			}
			for y := range hostSide {
				for x := range hostSide {
					i := (y*hostSide + x) * 4
					if !bytes.Equal(before[i:i+4], after[i:i+4]) && !damaged(s.got, x-box.X, y-box.Y) {
						t.Fatalf("%s, padding %d: pixel %d,%d changed outside the reports %v", name, padding, x, y, s.got)
					}
				}
			}
			for _, r := range s.got {
				if r != (Rect{}) && (r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.W > box.W || r.H > box.H) {
					t.Errorf("%s, padding %d: report %v leaves the box", name, padding, r)
				}
			}
		}
	}
}

// damaged reports whether a report covers the local point; an empty one is the
// whole widget.
func damaged(rects []Rect, x, y int) bool {
	for _, r := range rects {
		if r == (Rect{}) || r.Contains(x, y) {
			return true
		}
	}
	return false
}
