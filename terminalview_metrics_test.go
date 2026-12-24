// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// propFont is a proportional font: a space is 3 px, 'W' is 9 px, every other
// glyph 5 px -- the shape of a TrueType face, whose Advance is a space.
type propFont struct{}

func (propFont) Advance() int { return 3 }
func (propFont) Height() int  { return 10 }
func (propFont) Measure(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n += 3
		case 'W':
			n += 9
		default:
			n += 5
		}
	}
	return n
}
func (propFont) Draw(painter.Painter, int, int, string, RGBA) {}

// A font that reports no width and no height must still give the view a
// non-empty cell: a zero cell made Draw a no-op and every damage the whole view.
func TestTerminalViewZeroMetricFontKeepsANonEmptyCell(t *testing.T) {
	v := NewTerminalView(4, 2)
	v.SetFont(zeroFont{})
	v.SetBounds(Rect{W: 100, H: 100})
	if v.CellWidth() <= 0 || v.CellHeight() <= 0 {
		t.Fatalf("cell = %dx%d, want a positive size", v.CellWidth(), v.CellHeight())
	}
	if v.CellWidth() != scaled(baseGlyphAdvance) || v.CellHeight() != scaled(baseGlyphHeight) {
		t.Fatalf("cell = %dx%d, want the default bitmap metrics", v.CellWidth(), v.CellHeight())
	}
	// Draw paints: the background clear and a coloured cell reach the surface.
	v.DefaultBG = RGBA{R: 10, G: 20, B: 30, A: 255}
	v.Cells[0] = TermCell{Rune: 'x', FG: RGBA{R: 255, A: 255}, BG: RGBA{G: 200, A: 255}}
	buf := makeSurface(100, 100)
	v.Draw(newP(buf, 100), DefaultLight())
	if buf[0] == 0 && buf[1] == 0 && buf[2] == 0 && buf[3] == 0 {
		t.Error("Draw painted nothing with a zero-metric font")
	}
}

// Only the zero-metric axes fall back: a font with a width and no height keeps
// its width.
func TestTerminalViewZeroHeightKeepsFontWidth(t *testing.T) {
	v := NewTerminalView(2, 2)
	v.SetFont(metricFont{adv: 7, h: 0})
	v.SetBounds(Rect{W: 100, H: 100})
	if v.CellWidth() != 7 || v.CellHeight() != scaled(baseGlyphHeight) {
		t.Fatalf("cell = %dx%d, want 7x%d", v.CellWidth(), v.CellHeight(), scaled(baseGlyphHeight))
	}
}

// A proportional font's cell must hold its widest glyph, not its space.
func TestTerminalViewCellIsTheWidestAdvance(t *testing.T) {
	v := NewTerminalView(4, 2)
	v.SetFont(propFont{})
	v.SetBounds(Rect{W: 100, H: 100})
	if v.CellWidth() != 9 {
		t.Fatalf("CellWidth = %d, want 9 (the widest glyph, 'W')", v.CellWidth())
	}
	v.SetCellSize(4, 0) // an explicit width still wins
	if v.CellWidth() != 4 {
		t.Fatalf("pinned CellWidth = %d, want 4", v.CellWidth())
	}
}

// A monospace font is unchanged: the widest advance is its Advance.
func TestTerminalViewMonospaceCellUnchanged(t *testing.T) {
	v := NewTerminalView(4, 2)
	v.SetFont(metricFont{adv: 7, h: 13})
	v.SetBounds(Rect{W: 100, H: 100})
	if v.CellWidth() != 7 || v.CellHeight() != 13 {
		t.Fatalf("cell = %dx%d, want 7x13", v.CellWidth(), v.CellHeight())
	}
}

// The real TrueType path: the cell is at least as wide as every printable ASCII
// glyph, and wider than a space for a proportional face.
func TestTerminalViewTrueTypeCellHoldsEveryASCIIGlyph(t *testing.T) {
	f, err := NewTrueTypeFont(testFontTTF, 16)
	if err != nil {
		t.Fatal(err)
	}
	v := NewTerminalView(4, 2)
	v.SetFont(f)
	v.SetBounds(Rect{W: 200, H: 100})
	if v.CellWidth() <= f.Advance() {
		t.Fatalf("CellWidth = %d, not wider than the space advance %d", v.CellWidth(), f.Advance())
	}
	for r := '!'; r <= '~'; r++ {
		if w := f.Measure(string(r)); w > v.CellWidth() {
			t.Fatalf("glyph %q is %d px wide, cut by a %d px cell", r, w, v.CellWidth())
		}
	}
}

// A host lays its widgets out again and again, so once the font has shaped the
// ASCII glyphs, sizing the grid must not allocate.
func TestTerminalViewSetBoundsDoesNotAllocate(t *testing.T) {
	f, err := NewTrueTypeFont(testFontTTF, 16)
	if err != nil {
		t.Fatal(err)
	}
	v := NewTerminalView(4, 2)
	v.SetFont(f)
	v.SetBounds(Rect{W: 200, H: 100})
	n := testing.AllocsPerRun(100, func() { v.SetBounds(Rect{W: 200, H: 100}) })
	if n != 0 {
		t.Fatalf("SetBounds allocates %v times", n)
	}
}
