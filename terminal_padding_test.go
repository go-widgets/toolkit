// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"testing"

	"github.com/go-widgets/toolkit/vt"
)

// The default gap is 8 logical pixels (16 device pixels at dpr 2).
func TestTerminalDefaultPaddingIsEight(t *testing.T) {
	if DefaultTerminalPadding != 8 {
		t.Fatalf("DefaultTerminalPadding = %d, want 8", DefaultTerminalPadding)
	}
}

// A Terminal keeps a gap between its frame and its cell grid: the grid is
// fitted inside it, drawn offset by it, and clicks are measured from it.
func TestTerminalPaddingScalesWithMetricScale(t *testing.T) {
	defer SetMetricScale(1)
	for _, scale := range []float64{1, 2, 3} {
		SetMetricScale(scale)
		term := NewTerminal(1, 1, 0)
		want := scaled(DefaultTerminalPadding)
		if got := term.padding(); got != want || want < 8 {
			t.Errorf("scale %v: padding = %d, want %d (>= 8)", scale, got, want)
		}
		term.SetPadding(3)
		if got := term.padding(); got != scaled(3) {
			t.Errorf("scale %v: SetPadding(3) -> %d, want %d", scale, got, scaled(3))
		}
		term.SetPadding(-1)
		if got := term.padding(); got != want {
			t.Errorf("scale %v: SetPadding(-1) -> %d, want the default %d", scale, got, want)
		}
	}
}

func TestTerminalPaddingFitsTheGridInside(t *testing.T) {
	defer SetMetricScale(1)
	for _, scale := range []float64{1, 2} {
		SetMetricScale(scale)
		term := NewTerminal(1, 1, 0)
		pad, cw, ch := term.padding(), GlyphAdvance(), GlyphHeight()
		term.SetBounds(Rect{W: 10*cw + 2*pad, H: 4*ch + 2*pad})
		if c, r := term.Screen().Size(); c != 10 || r != 4 {
			t.Errorf("scale %v: exact fit = %d x %d, want 10 x 4", scale, c, r)
		}
		term.SetBounds(Rect{W: 10*cw + 2*pad - 1, H: 4*ch + 2*pad - 1})
		if c, r := term.Screen().Size(); c != 9 || r != 3 {
			t.Errorf("scale %v: one pixel short = %d x %d, want 9 x 3", scale, c, r)
		}
		term.SetBounds(Rect{W: 2 * pad, H: 2 * pad}) // no room: still 1 x 1
		if c, r := term.Screen().Size(); c != 1 || r != 1 {
			t.Errorf("scale %v: no room = %d x %d, want 1 x 1", scale, c, r)
		}
	}
}

func TestTerminalSetPaddingRefitsAndFiresOnResize(t *testing.T) {
	term := NewTerminal(1, 1, 0)
	cw, ch := GlyphAdvance(), GlyphHeight()
	term.SetPadding(0)
	term.SetBounds(Rect{W: 10 * cw, H: 4 * ch})
	var sizes [][2]int
	term.OnResize = func(c, r int) { sizes = append(sizes, [2]int{c, r}) }
	term.SetPadding(-1) // the default eats at least one cell of 10 x 4
	if len(sizes) != 1 || sizes[0][0] > 10 || sizes[0][1] > 4 || sizes[0] == [2]int{10, 4} {
		t.Errorf("OnResize after SetPadding = %v", sizes)
	}
}

func TestTerminalSetPaddingZeroIsFlushAndHugeIsBounded(t *testing.T) {
	term := NewTerminal(1, 1, 0)
	cw, ch := GlyphAdvance(), GlyphHeight()
	term.SetPadding(0)
	term.SetBounds(Rect{W: 10 * cw, H: 4 * ch})
	if c, r := term.Screen().Size(); c != 10 || r != 4 {
		t.Errorf("flush = %d x %d, want 10 x 4", c, r)
	}
	term.SetPadding(math.MaxInt)
	if got := term.padding(); got != maxTerminalPadding {
		t.Errorf("huge padding = %d, want the bound %d", got, maxTerminalPadding)
	}
	if c, r := term.Screen().Size(); c*cw+2*term.padDev > 10*cw || r*ch+2*term.padDev > 4*ch {
		t.Errorf("grid %d x %d with gap %d spills out of the widget", c, r, term.padDev)
	}
	// The gap never pushes the grid outside the widget.
	if term.padDev < 0 || term.padDev > 3*ch/2 {
		t.Errorf("padDev = %d, want within [0, %d]", term.padDev, 3*ch/2)
	}
}

// The gap the grid was fitted with is the one it is drawn and hit-tested
// with, until the next SetBounds, even if the metric scale changed.
func TestTerminalPaddingStaysWithTheFitAcrossAScaleChange(t *testing.T) {
	defer SetMetricScale(1)
	term := NewTerminal(1, 1, 0)
	cw, ch := GlyphAdvance(), GlyphHeight()
	fitted := term.padding()
	term.SetBounds(Rect{W: 4*cw + 2*fitted, H: 2*ch + 2*fitted})
	SetMetricScale(3)
	if got := term.posAt(fitted, fitted); got != (vt.Pos{}) {
		t.Errorf("posAt at the fitted origin = %+v", got)
	}
	if got := term.posAt(fitted+cw, fitted); got.Col != 1 {
		t.Errorf("posAt one cell right = %+v, want col 1", got)
	}
}

func TestTerminalPaddingOffsetsDrawing(t *testing.T) {
	term := NewTerminal(1, 1, 0)
	pad, cw, ch := term.padding(), GlyphAdvance(), GlyphHeight()
	w, h := 4*cw+2*pad, 2*ch+2*pad
	term.SetBounds(Rect{W: w, H: h})
	term.Write([]byte("\x1b[41m \x1b[0m"))
	theme := DefaultLight()
	buf := makeSurface(w, h)
	term.Draw(newP(buf, w), theme)
	red := RGB(0xcd, 0, 0)
	if got := pixelAt(buf, w, pad, pad); got != red {
		t.Errorf("first cell's corner = %v, want red at (%d,%d)", got, pad, pad)
	}
	for _, p := range [][2]int{{0, 0}, {pad - 1, pad}, {pad, pad - 1}, {pad + cw, pad}} {
		if got := pixelAt(buf, w, p[0], p[1]); got == red {
			t.Errorf("pixel %v is red: the cell leaks into the padding or the next cell", p)
		}
	}
	if got := pixelAt(buf, w, 0, 0); got != theme.Surface {
		t.Errorf("the padding is %v, want the surface %v", got, theme.Surface)
	}
}

func TestTerminalPaddingOffsetsClicks(t *testing.T) {
	term := NewTerminal(1, 1, 0)
	pad, cw, ch := term.padding(), GlyphAdvance(), GlyphHeight()
	term.SetBounds(Rect{W: 6*cw + 2*pad, H: 3*ch + 2*pad})
	cases := []struct {
		x, y      int
		col, line int
	}{
		{0, 0, 0, 0},                           // in the padding: clamps to the first cell
		{pad, pad, 0, 0},                       // the grid's own origin
		{pad + cw - 1, pad + ch - 1, 0, 0},     // last pixel of cell (0,0)
		{pad + cw, pad + ch, 1, 1},             // first pixel of cell (1,1)
		{pad + 2*cw + 1, pad + 2*ch + 1, 2, 2}, //
		{6*cw + 2*pad, 3*ch + 2*pad, 5, 2},     // the far padding: clamps to the last
	}
	for _, c := range cases {
		if got := term.posAt(c.x, c.y); got != (vt.Pos{Line: c.line, Col: c.col}) {
			t.Errorf("posAt(%d,%d) = %+v, want line %d col %d", c.x, c.y, got, c.line, c.col)
		}
	}
}
