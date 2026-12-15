// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "unicode/utf8"

// CaretVisible reports whether the insertion caret is currently drawn (when the
// field is focused). It is true by default.
func (e *Entry) CaretVisible() bool { return !e.caretHidden }

// SetCaretVisible shows or hides the insertion caret without disturbing focus,
// text or an IME preview. A host blinks the caret by toggling this on a timer;
// setting it back to true (e.g. on a keystroke) makes the caret solid again.
// A hidden caret stays hidden across focus changes: the host calls
// SetCaretVisible(true) when focus returns. Only the caret's own column is reported, as TextView does.
func (e *Entry) SetCaretVisible(v bool) {
	if e.caretHidden != v {
		return // already in that state: nothing to repaint
	}
	e.caretHidden = !v
	if !e.focused {
		return // an unfocused field draws no caret either way
	}
	e.reportCaretChange(false)
}

// caretStrokeRect is the rectangle Draw paints the caret stroke in for a caret
// whose x (in the field's local coordinates) is cx: 1 px wide, overhanging the
// glyph box by one pixel above and below, clipped to the inner content rect the
// text is clipped to (the border and padding are never painted over).
func (e *Entry) caretStrokeRect(cx int) Rect {
	r := e.Bounds()
	pad := scaled(entryPadX)
	return intersectRect(e.caretStrokeBox(cx), Rect{X: pad, Y: 0, W: r.W - 2*pad, H: r.H})
}

// caretStrokeBox is the unclipped caret stroke at local x cx.
func (e *Entry) caretStrokeBox(cx int) Rect {
	gh := e.glyphHeight()
	return Rect{X: cx, Y: (e.Bounds().H-gh)/2 - 1, W: 1, H: gh + 2}
}

// caretNow is where Draw would paint the caret stroke for the CURRENT state, in
// local coordinates (the zero Rect when none is painted: unfocused or hidden),
// and ok=false when the answer is not a caret-only change: an IME preview is
// involved (it is drawn at the caret and moves with it), or following the caret
// would scroll the text, which repaints the whole field.
func (e *Entry) caretNow() (rect Rect, ok bool) {
	if e.composition != "" {
		return Rect{}, false
	}
	shown := e.display()
	cur := min(e.cursor, utf8.RuneCountInString(shown))
	caretW := e.textWidth(runePrefix(shown, cur))
	pad := scaled(entryPadX)
	innerW := e.Bounds().W - 2*pad
	scroll := clampEntryScroll(e.scrollX, caretW, e.textWidth(shown), innerW, e.focused)
	if scroll != e.scrollX {
		return Rect{}, false
	}
	if !e.focused || e.caretHidden {
		return Rect{}, true
	}
	cx := pad - scroll + caretW
	st := e.caretStrokeRect(cx)
	if st != e.caretStrokeBox(cx) {
		// Part of the stroke falls outside the text area: a painter that does
		// not clip paints it there, where the clipped rect would not cover it.
		return Rect{}, false
	}
	return st, true
}

// reportCaretChange damages what a change that only touches the caret stroke
// (a move, a blink) can have repainted: the stroke Draw last left (or this
// method last reported) and the stroke it will paint next. Anything it cannot
// prove is only the stroke (never drawn yet, an IME preview, a scroll) falls
// back to the whole field. The caller has already updated the state.
func (e *Entry) reportCaretChange(whole bool) {
	next, ok := e.caretNow()
	if whole || !ok || !e.caretKnown {
		e.caretKnown = false
		e.MarkDirty()
		return
	}
	if next == e.caret {
		return // the same stroke (or none) stays: nothing changes on screen
	}
	if e.caret != (Rect{}) {
		e.MarkDirtyRect(e.caret)
	}
	if next != (Rect{}) {
		e.MarkDirtyRect(next)
	}
	e.caret = next
}

// runePrefix returns the first n runes of s without converting s to []rune.
func runePrefix(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
