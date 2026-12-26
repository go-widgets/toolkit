// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"

	"github.com/go-widgets/toolkit/vt"
)

// Terminal damage (#672). A Terminal reports what it paints that changed, as
// [TerminalView] does, but its model ([vt.Screen]) keeps no per-row dirty
// state, so a Write compares the cells on display before and after it:
//
//   - changed cells: one rectangle per changed row, spanning its first to its
//     last changed column (the cursor's old and new cell included), widened by
//     what a glyph may paint beside its cell (nothing for the bitmap font);
//   - every row changed (a scroll), a different grid size, a scrollback shift
//     under a selection: the whole widget;
//   - a selection move: the cells whose highlight flipped, per row;
//   - scrolling the view, focus, a resize, a font or cell-size change: the
//     whole widget.
//
// Rectangles are in the terminal's own coordinates, clipped to its bounds. The
// comparison costs one pass over the grid per Write and runs only while the
// terminal is hosted; unhosted, it costs nothing.

// termSnap is the cells a Terminal shows at one moment, with what else decides
// how they are painted.
type termSnap struct {
	cols, rows int
	cells      []vt.Cell
	sb, off    int
	cx, cy     int
	cur        bool // the cursor is drawn
}

// capture copies what the terminal currently shows into dst.
func (t *Terminal) capture(dst *termSnap) {
	s := t.Screen()
	dst.cols, dst.rows = s.Size()
	dst.sb, dst.off = s.ScrollbackLen(), t.ScrollOffset().Get()
	var vis bool
	dst.cx, dst.cy, vis = s.Cursor()
	dst.cur = vis && dst.off == 0
	dst.cells = dst.cells[:0]
	first := dst.sb - dst.off
	for row := 0; row < dst.rows; row++ {
		line := s.Line(first + row)
		if len(line) > dst.cols {
			line = line[:dst.cols]
		}
		dst.cells = append(dst.cells, line...)
		for pad := dst.cols - len(line); pad > 0; pad-- {
			dst.cells = append(dst.cells, vt.Cell{})
		}
	}
}

// markBand damages columns lo..hi of one visible row.
func (t *Terminal) markBand(row, lo, hi int) {
	if t.cellW <= 0 || t.cellH <= 0 {
		t.MarkDirty()
		return
	}
	b := t.Bounds()
	// A box without area shows nothing. Asked here: for a width near MinInt the
	// subtraction below would wrap and report a band.
	if b.Empty() {
		return
	}
	// The cells, widened by what their glyphs may paint beside them.
	m := t.glyphMargin()
	// A band ending past the int range (a pinned cell near MaxInt) cannot be
	// written as a rectangle: the whole widget is reported instead.
	if hi+1 > (math.MaxInt-t.padDev-m)/t.cellW || row+1 > (math.MaxInt-t.padDev)/t.cellH {
		t.MarkDirty()
		return
	}
	x := max(t.padDev+lo*t.cellW-m, 0)
	r := Rect{X: x, Y: t.padDev + row*t.cellH, W: t.padDev + (hi+1)*t.cellW + m - x, H: t.cellH}
	r.W, r.H = min(r.W, b.W-r.X), min(r.H, b.H-r.Y)
	if r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 {
		return // outside the widget: nothing visible
	}
	t.MarkDirtyRect(r)
}

// markWritten reports what a Write changed, given t.snap taken before it.
func (t *Terminal) markWritten() {
	a, b := &t.snap, &t.snapNext
	t.capture(b)
	if a.cols != b.cols || a.rows != b.rows || t.cellW <= 0 || t.cellH <= 0 ||
		(t.hasSel && (a.sb != b.sb || a.off != b.off)) {
		t.MarkDirty()
		return
	}
	if cap(t.dmgLo) < b.rows {
		t.dmgLo, t.dmgHi = make([]int, b.rows), make([]int, b.rows)
	}
	lo, hi := t.dmgLo[:b.rows], t.dmgHi[:b.rows]
	for row := range lo {
		lo[row], hi[row] = b.cols, -1
		x, y := a.cells[row*a.cols:(row+1)*a.cols], b.cells[row*b.cols:(row+1)*b.cols]
		for col := range x {
			if x[col] != y[col] {
				lo[row], hi[row] = min(lo[row], col), col
			}
		}
	}
	cell := func(cx, cy int) {
		if cx >= 0 && cx < b.cols && cy >= 0 && cy < b.rows {
			lo[cy], hi[cy] = min(lo[cy], cx), max(hi[cy], cx)
		}
	}
	if a.cur != b.cur || a.cx != b.cx || a.cy != b.cy {
		if a.cur {
			cell(a.cx, a.cy)
		}
		if b.cur {
			cell(b.cx, b.cy)
		}
	}
	changed := 0
	for row := range lo {
		if hi[row] >= 0 {
			changed++
		}
	}
	if changed == b.rows {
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

func (t *Terminal) selState() termSel {
	if !t.hasSel {
		return termSel{}
	}
	return termSel{has: true, a: t.selA, b: t.selB}
}

// cols is the selection's column span on one line of a grid cols wide.
func (s termSel) cols(line, cols int) (lo, hi int, ok bool) {
	if !s.has {
		return 0, 0, false
	}
	a, b := s.a, s.b
	if b.Before(a) {
		a, b = b, a
	}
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

// markSelection damages the cells whose highlight differs from old, the
// selection before a change.
func (t *Terminal) markSelection(old termSel) {
	cur := t.selState()
	s := t.Screen()
	cols, rows := s.Size()
	first := s.ScrollbackLen() - t.ScrollOffset().Get()
	for row := 0; row < rows; row++ {
		lo0, hi0, ok0 := old.cols(first+row, cols)
		lo1, hi1, ok1 := cur.cols(first+row, cols)
		switch {
		case !ok0 && !ok1, ok0 && ok1 && lo0 == lo1 && hi0 == hi1:
		case !ok0:
			t.markBand(row, lo1, hi1)
		case !ok1:
			t.markBand(row, lo0, hi0)
		default:
			t.markBand(row, min(lo0, lo1), max(hi0, hi1))
		}
	}
}
