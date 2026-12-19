// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "github.com/go-widgets/vt"

// Terminal damage (#672, #688, #562). A Terminal reports what it paints that
// changed, as [TerminalView] does. Its model ([vt.Term]) keeps the damage of
// what a Write touched (Damage, DirtyRows, DirtySpan), so a Write reads it
// instead of comparing the cells on display before and after:
//
//   - written cells: one rectangle per changed row, spanning its first to its
//     last written column, a wide character's two cells and the cursor's old
//     and new cell included;
//   - Full damage from the model (a scroll of the whole screen, a resize, a
//     reset, a screen switch, any change while the view is scrolled back
//     into the history), or every row damaged: the whole widget;
//   - a selection the output cleared or moved: the cells whose highlight
//     flipped, per row, in the same rectangle as the row's written cells;
//   - a selection move by the user: the cells whose highlight flipped, per row;
//   - scrolling the view, focus, a resize, a font or cell-size change: the
//     whole widget.
//
// The model reports the cells a write touched, not the ones whose value
// changed: rewriting a cell with its own value damages it. Rectangles are in
// the terminal's own coordinates, clipped to its bounds. Reading the damage
// costs one pass over the damaged rows per Write and runs only while the
// terminal is hosted; unhosted, it costs nothing.

// termCursor is the cursor as it was drawn at one moment: the first column of
// the cell it covers and how many columns that is (2 over a wide character).
type termCursor struct {
	x, y, w int
	shown   bool
}

// cursorState reads the cursor as Draw paints it.
func (t *Terminal) cursorState() termCursor {
	s := t.Screen()
	x, y, vis := s.Cursor()
	c := termCursor{x: x, y: y, w: 1, shown: vis && s.ViewOffset() == 0}
	switch s.Cell(y, x).Wide {
	case 2:
		c.x, c.w = x-1, 2
	case 1:
		c.w = 2
	}
	return c
}

// markBand damages columns lo..hi of one visible row, widened to hold the
// wide characters the band cuts in two.
func (t *Terminal) markBand(row, lo, hi int) {
	if t.cellW <= 0 || t.cellH <= 0 {
		t.MarkDirty()
		return
	}
	s := t.Screen()
	if s.ViewCell(row, lo).Wide == 2 {
		lo--
	}
	if s.ViewCell(row, hi).Wide == 1 {
		hi++
	}
	b := t.Bounds()
	r := Rect{X: t.padDev + lo*t.cellW, Y: t.padDev + row*t.cellH, W: (hi - lo + 1) * t.cellW, H: t.cellH}
	r.W, r.H = min(r.W, b.W-r.X), min(r.H, b.H-r.Y)
	if r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 {
		return // outside the widget: nothing visible
	}
	t.MarkDirtyRect(r)
}

// markWritten reports what a Write changed, given the cursor, the selection and
// the eviction count taken before it (with the model's damage cleared).
func (t *Terminal) markWritten(cur0 termCursor, sel0 termSel, ev0 uint64) {
	s := t.Screen()
	cols, rows := s.Cols(), s.Rows()
	if t.cellW <= 0 || t.cellH <= 0 || s.Damage() == vt.DamageFull ||
		(sel0.has && ev0 != s.Evicted()) { // the lines a selection holds were renumbered
		t.MarkDirty()
		return
	}
	if cap(t.dmgLo) < rows {
		t.dmgLo, t.dmgHi = make([]int, rows), make([]int, rows)
	}
	lo, hi := t.dmgLo[:rows], t.dmgHi[:rows]
	for row := range lo {
		lo[row], hi[row] = cols, -1
	}
	t.dmgRows = s.DirtyRows(t.dmgRows)
	for _, row := range t.dmgRows {
		x0, x1 := s.DirtySpan(row)
		lo[row], hi[row] = x0, x1-1
	}
	cell := func(c termCursor) {
		lo[c.y], hi[c.y] = min(lo[c.y], c.x), max(hi[c.y], c.x+c.w-1)
	}
	if cur1 := t.cursorState(); cur0 != cur1 {
		if cur0.shown {
			cell(cur0)
		}
		if cur1.shown {
			cell(cur1)
		}
	}
	if sel1 := t.selState(); sel0 != sel1 {
		first := s.ViewPos(0, 0).Line
		for row := range lo {
			if l, h, ok := selDelta(sel0, sel1, first+row, cols); ok {
				lo[row], hi[row] = min(lo[row], l), max(hi[row], h)
			}
		}
	}
	changed := 0
	for row := range lo {
		if hi[row] >= 0 {
			changed++
		}
	}
	if changed == rows {
		t.MarkDirty() // a scroll moves every row
		return
	}
	for row := range lo {
		if hi[row] >= 0 {
			t.markBand(row, lo[row], hi[row])
		}
	}
}

// termSel is a selection as it was at one moment.
type termSel struct {
	has  bool
	a, b vt.Pos
}

// selState is the model's selection, which owns it.
func (t *Terminal) selState() termSel {
	a, b, ok := t.Screen().Selection()
	if !ok {
		return termSel{}
	}
	return termSel{has: true, a: a, b: b}
}

// cols is the selection's column span on one line of a grid cols wide (the
// model gives it first to last).
func (s termSel) cols(line, cols int) (lo, hi int, ok bool) {
	if !s.has {
		return 0, 0, false
	}
	a, b := s.a, s.b
	if line < a.Line || line > b.Line {
		return 0, 0, false
	}
	lo, hi = 0, cols-1
	if line == a.Line {
		lo = max(a.Col, 0)
	}
	if line == b.Line {
		hi = min(b.Col, cols-1)
	}
	return lo, hi, lo <= hi
}

// selDelta is the columns of one line whose highlight differs between two
// selections.
func selDelta(old, cur termSel, line, cols int) (lo, hi int, ok bool) {
	lo0, hi0, ok0 := old.cols(line, cols)
	lo1, hi1, ok1 := cur.cols(line, cols)
	switch {
	case !ok0 && !ok1, ok0 && ok1 && lo0 == lo1 && hi0 == hi1:
		return 0, 0, false
	case !ok0:
		return lo1, hi1, true
	case !ok1:
		return lo0, hi0, true
	}
	return min(lo0, lo1), max(hi0, hi1), true
}

// markSelection damages the cells whose highlight differs from old, the
// selection before a change.
func (t *Terminal) markSelection(old termSel) {
	cur := t.selState()
	s := t.Screen()
	cols, rows := s.Cols(), s.Rows()
	first := s.ViewPos(0, 0).Line
	for row := 0; row < rows; row++ {
		if lo, hi, ok := selDelta(old, cur, first+row, cols); ok {
			t.markBand(row, lo, hi)
		}
	}
}
