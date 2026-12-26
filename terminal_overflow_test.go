// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"testing"

	"github.com/go-widgets/painter"
)

// A cell larger than the widget's box stays inside the box: its background, its
// glyph, its underline and its strike are cut at the edge, as the damage the
// terminal reports is.
func TestTerminalCellLargerThanTheBoxStaysInside(t *testing.T) {
	const side, at, box = 64, 16, 8
	th := DefaultLight()
	for name, text := range map[string]string{
		"cursor":     "M\x1b[1;1H",
		"background": "\x1b[41m \x1b[?25l",
		"underline":  "\x1b[4mM\x1b[?25l",
		"strike":     "\x1b[9mM\x1b[?25l",
		"glyph":      "M\x1b[?25l",
	} {
		// Too large on both axes, in width only, in height only.
		for _, cell := range []struct{ w, h int }{{32, 32}, {32, box}, {box, 32}} {
			v := NewTerminal(1, 1, 10)
			v.SetPadding(0)
			v.SetFont(newTTFace(t, testFontTTF, 32)) // a glyph larger than the box too
			v.SetCellSize(cell.w, cell.h)
			v.SetBounds(Rect{X: at, Y: at, W: box, H: box})
			v.Write([]byte(text))
			buf := bytes.Repeat([]byte{7}, side*side*4)
			p := painter.NewPixelPainter(buf, side, side)
			v.Draw(p, th)
			if n := testing.AllocsPerRun(5, func() { v.Draw(p, th) }); n != 0 {
				t.Errorf("%s, cell %dx%d: %v allocations per draw", name, cell.w, cell.h, n)
			}
			outside := 0
			for y := range side {
				for x := range side {
					if (x < at || x >= at+box || y < at || y >= at+box) && buf[(y*side+x)*4] != 7 {
						outside++
					}
				}
			}
			if outside != 0 {
				t.Errorf("%s, cell %dx%d: %d pixels painted outside the widget", name, cell.w, cell.h, outside)
			}
		}
	}
}
