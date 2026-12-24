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

// rowInk is how far a text row can paint above and below its line's glyph top.
// Below: the row band and the search-match band, neither of which reaches past
// one line pitch. Above: those bands again (the match band starts 2 px up).
//
// A TrueType mask is not clipped to the line box, so any font but the built-in
// bitmap gets one more glyph height on both sides, the margin editDamage uses.
func (t *TextView) rowInk() (above, below int) {
	above = max(lineGap()/2, 2)
	below = t.glyphHeight() + lineGap()
	if _, ok := t.EffectiveFont().(*bitmapFont); !ok {
		above, below = above+t.glyphHeight(), below+t.glyphHeight()
	}
	return above, below
}
