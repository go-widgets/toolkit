// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

// caretRect is the rectangle Draw paints the insertion caret in for the cell
// (line, col), in the view's local coordinates: the 1-px stroke, which overhangs
// the glyph box by scaled(1) above and below. It follows the current scroll
// offsets, so it is the caret's place now, not where an earlier frame drew it.
func (t *TextView) caretRect(line, col int) Rect {
	return Rect{
		X: t.textLeftInset() - t.clampedScrollX() + col*t.glyphAdvance(),
		Y: textInset() + (line-t.clampedScrollLine())*(t.glyphHeight()+lineGap()) - scaled(1),
		W: 1,
		H: t.glyphHeight() + scaled(2),
	}
}

// rowBandRect is the rectangle Draw fills the full-width row band of buffer
// line i in (the current-line highlight), in the view's local coordinates, at
// the current scroll offset.
func (t *TextView) rowBandRect(i int) Rect {
	lineH := t.glyphHeight() + lineGap()
	return Rect{
		X: 1,
		Y: textInset() + (i-t.clampedScrollLine())*lineH - lineGap()/2,
		W: t.Bounds().W - 2,
		H: lineH,
	}
}

// caretMoved reports a move of the caret. When nothing but the caret stroke
// depends on its position, only the cell it left and the cell it reached are
// damaged; an IME preview drawn at the caret makes the whole view change, and an
// unfocused view shows no caret at all. A row band that follows the caret (the
// CodeEditor's current-line highlight, see bandOnCaret) adds the band of the
// line it left and of the line it reached, whether or not the view has focus; any
// RowBackground set by the host is opaque to the view and repaints it whole. A scroll the
// move causes reports itself on its own.
func (t *TextView) caretMoved() {
	line, col := t.CursorLine().Get(), t.CursorCol().Get()
	switch {
	case t.composition != "" || t.RowBackground != nil ||
		(t.overlayOnCaret != nil && t.overlayOnCaret()):
		t.MarkDirty()
	default:
		if t.caretBand != nil && t.bandOnCaret() && line != t.dmgLine {
			t.MarkDirtyRect(t.rowBandRect(t.dmgLine))
			t.MarkDirtyRect(t.rowBandRect(line))
		}
		if t.Focused() {
			t.MarkDirtyRect(t.caretRect(t.dmgLine, t.dmgCol))
			t.MarkDirtyRect(t.caretRect(line, col))
		}
	}
	t.dmgLine, t.dmgCol = line, col
}
