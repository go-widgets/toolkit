// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// iconInkBox paints draw into box r on a canvas of cw x ch device pixels and returns
// the bounding box of the pixels it touched (w, h = 0 when nothing was drawn).
func iconInkBox(draw func(painter.Painter, Rect, RGBA), cw, ch int, r Rect) (x, y, w, h int) {
	buf := make([]byte, cw*ch*4)
	draw(painter.NewPixelPainter(buf, cw, ch), r, RGBA{A: 255})
	x0, y0, x1, y1 := cw, ch, -1, -1
	for py := 0; py < ch; py++ {
		for px := 0; px < cw; px++ {
			if buf[(py*cw+px)*4+3] > 127 {
				x0, y0 = min(x0, px), min(y0, py)
				x1, y1 = max(x1, px), max(y1, py)
			}
		}
	}
	if x1 < 0 {
		return 0, 0, 0, 0
	}
	return x0, y0, x1 - x0 + 1, y1 - y0 + 1
}

// TestSVGIconKeepsAspectAndLogicalSize: an icon is fitted (SVG 2 §8.7, meet) and
// centred in the box it is handed, never stretched, and a HiDPI host that
// hands the same LOGICAL box scaled by its pixel ratio gets the same logical
// glyph (twice the device pixels at ratio 2). The solid square fills its
// viewBox, so its ink box is the glyph's box.
func TestSVGIconKeepsAspectAndLogicalSize(t *testing.T) {
	for _, tc := range []struct {
		name       string
		boxW, boxH int // logical
		wantSide   int // logical side of the square glyph
	}{
		{"square 18", 18, 18, 18},
		{"wide slot 40x18 (search field)", 40, 18, 18},
		{"tall slot 18x40", 18, 40, 18},
		{"row-high square 32", 32, 32, 32},
	} {
		for _, ratio := range []int{1, 2} {
			cw, ch := (tc.boxW+8)*ratio, (tc.boxH+8)*ratio
			r := Rect{X: 4 * ratio, Y: 4 * ratio, W: tc.boxW * ratio, H: tc.boxH * ratio}
			x, y, w, h := iconInkBox(SVGIcon(redSquareSVG), cw, ch, r)
			if w != h {
				t.Errorf("%s @%dx: glyph is %dx%d device px, want square (aspect lost)", tc.name, ratio, w, h)
			}
			if w/ratio != tc.wantSide {
				t.Errorf("%s @%dx: glyph is %d logical px, want %d", tc.name, ratio, w/ratio, tc.wantSide)
			}
			if cx, cy := x*2+w, y*2+h; cx != (r.X*2+r.W) || cy != (r.Y*2+r.H) {
				t.Errorf("%s @%dx: glyph not centred in its box (centre %d,%d vs %d,%d, doubled)", tc.name, ratio, cx, cy, r.X*2+r.W, r.Y*2+r.H)
			}
		}
	}
}

// TestSVGIconWithoutViewBoxIsNotStretched: a document with no viewBox is
// rasterised at the rasteriser's default size; drawn into a non-square box it
// is fitted, not stretched over the box.
func TestSVGIconWithoutViewBoxIsNotStretched(t *testing.T) {
	const doc = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#f00"/></svg>`
	for _, box := range []Rect{{W: 48, H: 8}, {W: 8, H: 48}} { // wide, then tall
		_, _, w, h := iconInkBox(SVGIcon(doc), 48, 48, box)
		if w == 0 || w != h {
			t.Errorf("no-viewBox glyph in a %dx%d box is %dx%d, want square", box.W, box.H, w, h)
		}
	}
}
