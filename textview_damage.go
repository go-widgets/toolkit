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

// caretMoved reports a move of the caret. When nothing but the caret stroke
// depends on its position, only the cell it left and the cell it reached are
// damaged; a row band (the CodeEditor's current-line highlight) or an IME
// preview drawn at the caret makes the whole view change, and an unfocused view
// shows no caret at all. A scroll the move causes reports itself on its own.
func (t *TextView) caretMoved() {
	line, col := t.CursorLine().Get(), t.CursorCol().Get()
	switch {
	case t.RowBackground != nil || t.composition != "":
		t.MarkDirty()
	case t.Focused():
		t.MarkDirtyRect(t.caretRect(t.dmgLine, t.dmgCol))
		t.MarkDirtyRect(t.caretRect(line, col))
	}
	t.dmgLine, t.dmgCol = line, col
}
