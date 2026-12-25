// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "github.com/go-widgets/painter"

// rowsInClip returns the range [first, end) of rows, out of n rows stacked
// every pitch pixels from y0, that can paint inside the clip p has in force.
// Row k paints within [y0+k*pitch-above, y0+k*pitch+below). A painter that
// cannot report a clip, or has none, gets every row.
//
// The clip must be read where the rows are painted, after any push of their own,
// so that the two have intersected. The cost is a few divisions, whatever n is.
func rowsInClip(p painter.Painter, y0, pitch, above, below, n int) (first, end int) {
	cb, ok := p.(painter.ClipBounder)
	if !ok {
		return 0, n
	}
	c, ok := cb.ClipBounds()
	if !ok {
		return 0, n
	}
	// Both edges are brought next to the rows first, so that nothing below can
	// overflow however far away the clip is.
	top := max(c.Y, y0-above)
	bottom := min(c.Y+c.H, y0+(n-1)*pitch+below)
	if bottom <= top {
		return 0, 0
	}
	if d := top - y0 - below; d >= 0 {
		first = d/pitch + 1
	}
	return first, min((bottom-1+above-y0)/pitch+1, n)
}

// rowInk is how far a text row can paint above and below its line's glyph top,
// and whether that can be known for the font in use. Below: the row band and the
// search-match band, neither of which reaches past one line pitch. Above: those
// bands again (the match band starts 2 px up). Both sides add the room the font's
// glyphs may take outside the line box.
func (t *TextView) rowInk() (above, below int, known bool) {
	h, known := inkOverhang(t.EffectiveFont())
	return max(lineGap()/2, 2) + h, t.glyphHeight() + lineGap() + h, known
}

// markRowInk reports damaged the row at r, local to a widget height pixels
// tall, padded by the room a glyph drawn with f may take outside its line box. A
// font whose reach is unknown costs the whole widget. rowH is the full row
// pitch: a line box taller than that, centred in its row, leaves it on both
// sides.
func markRowInk(d *Damager, f Font, r Rect, rowH, height int) {
	h, known := rowInkReach(f, rowH)
	if !known {
		d.MarkDirty()
		return
	}
	y0 := max(r.Y-h, 0)
	y1 := min(r.Y+r.H+h, height)
	d.MarkDirtyRect(Rect{X: r.X, Y: y0, W: r.W, H: y1 - y0})
}

// rowInkReach is how far above and below its rectangle a row of pitch rowH,
// drawn with f, is taken to paint.
func rowInkReach(f Font, rowH int) (h int, known bool) {
	h, known = inkOverhang(f)
	return h + max(f.Height()-rowH+1, 0)/2, known
}

// hostRowClip is the clip a host's row renderer draws under: the part of bounds
// that markRowInk reports when that row changes, so that nothing the host paints
// outlives a repaint of the row. A font whose reach is unknown costs the whole
// widget there, and bounds here.
func hostRowClip(f Font, row, bounds Rect) Rect {
	h, known := rowInkReach(f, row.H)
	if !known {
		return bounds
	}
	y0 := max(row.Y-h, bounds.Y)
	y1 := min(row.Y+row.H+h, bounds.Y+bounds.H)
	return Rect{X: row.X, Y: y0, W: row.W, H: max(y1-y0, 0)}
}

// inkOverhang is how far a glyph drawn with f may paint outside its line box,
// and whether that can be known.
//
// The built-in bitmap stays inside it. A TrueType mask may leave it (stacked
// accents rise above), by up to its reach (one line height, or the em size of a
// face with no line metrics): drawShaped cuts what would go further. A fallback
// chain gets the tallest face's: its faces may differ in size from the primary,
// whose metrics lay the lines out. A synthetic style paints where its base does.
// A Font of the host's own may paint anywhere.
func inkOverhang(f Font) (h int, known bool) {
	switch v := f.(type) {
	case *bitmapFont:
		return 0, true
	case *truetypeFont:
		return v.reach(), true
	case *fallbackFont:
		for _, tt := range v.fonts {
			h = max(h, tt.reach())
		}
		return h, true
	case *syntheticBoldFont:
		h, known = inkOverhang(v.base)
		return max(h, v.Height()), known
	case *syntheticItalicFont:
		h, known = inkOverhang(v.base)
		return max(h, v.Height()), known
	}
	return f.Height(), false
}

// rowInkFont is the font the rows are drawn with: the list's own, unless the
// widget that owns the list draws them in its font.
func (l *ListBox) rowInkFont() Font {
	if l.rowFont != nil {
		return l.rowFont()
	}
	return l.EffectiveFont()
}

// rowInkFont is ListBox.rowInkFont for a tree.
func (t *TreeView) rowInkFont() Font {
	if t.rowFont != nil {
		return t.rowFont()
	}
	return t.EffectiveFont()
}
