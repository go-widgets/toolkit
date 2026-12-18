// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "github.com/go-widgets/toolkit/internal/formula"

// Spreadsheet damage (#672). A Spreadsheet reports what it paints that changed,
// the way a VirtualGrid does with MarkCellDirty:
//
//   - a cell whose computed value changed (SetCell, a committed edit and every
//     dependent a recalculation reached): that cell, when it is in view;
//   - a selection move: the old and the new cell, with their column-letter and
//     row-number header cells (the active ones are inked in Accent);
//   - opening, typing in, committing or cancelling the inline editor: the edited
//     cell;
//   - any scroll (the cells, the headers and the scrollbar thumb all move), a
//     resize, a font change, focus: the whole widget.
//
// The inline [Entry] editor's own damage (a caret blink, a keystroke) is
// forwarded by SetDamageSink, in the sheet's coordinates; the editor is sized to
// its cell when it opens, so that damage is the cell too.
//
// Rectangles are in the sheet's own coordinates, clipped to what is on screen:
// a cell scrolled out of view reports nothing.

// maxCellReports is how many changed cells a recalculation reports one by one;
// past it the whole widget is reported instead of a swarm of rectangles.
const maxCellReports = 8

// markCell damages cell (col,row): its visible part, if any.
func (s *Spreadsheet) markCell(col, row int) {
	b, g := s.Bounds(), s.gridRect()
	c := s.cellRect(col, row)
	s.markClipped(c, g, b)
}

// markClipped damages c clipped to clip, both in surface coordinates.
func (s *Spreadsheet) markClipped(c, clip, bounds Rect) {
	r := intersectRect(c, clip)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	s.MarkDirtyRect(Rect{X: r.X - bounds.X, Y: r.Y - bounds.Y, W: r.W, H: r.H})
}

// markHeaders damages the column-letter and the row-number header cells of
// (col,row).
func (s *Spreadsheet) markHeaders(col, row int) {
	b, g := s.Bounds(), s.gridRect()
	c := s.cellRect(col, row)
	s.markClipped(Rect{X: c.X, Y: b.Y, W: c.W, H: spHeaderH()}, Rect{X: g.X, Y: b.Y, W: g.W, H: spHeaderH()}, b)
	s.markClipped(Rect{X: b.X, Y: c.Y, W: spRowHdrW(), H: c.H}, Rect{X: b.X, Y: g.Y, W: spRowHdrW(), H: g.H}, b)
}

// markCursorMoved damages what a selection move from old to the current cell
// changed.
func (s *Spreadsheet) markCursorMoved(old formula.Ref) {
	if old == s.cur {
		return
	}
	s.markCell(old.Col, old.Row)
	s.markCell(s.cur.Col, s.cur.Row)
	s.markHeaders(old.Col, old.Row)
	s.markHeaders(s.cur.Col, s.cur.Row)
}

// setCursor makes ref the active cell, scrolling it into view, and reports the
// move: the two cells and their headers, or the whole widget if it scrolled.
func (s *Spreadsheet) setCursor(ref formula.Ref) {
	old, c0, r0 := s.cur, s.scrollCol, s.scrollRow
	s.cur = ref
	s.ensureVisible()
	if s.scrollCol != c0 || s.scrollRow != r0 {
		s.MarkDirty()
		return
	}
	s.markCursorMoved(old)
}

// markScrolled reports the whole widget when the scroll offsets are not c0, r0.
func (s *Spreadsheet) markScrolled(c0, r0 int) {
	if s.scrollCol != c0 || s.scrollRow != r0 {
		s.MarkDirty()
	}
}

// markEditor damages the cell the inline editor covers.
func (s *Spreadsheet) markEditor() { s.markCell(s.cur.Col, s.cur.Row) }

// setModelCell stores raw in ref and reports every visible cell whose computed
// value changed (the cell itself and its dependents). Unhosted it only stores.
// It reports whether ref's cell (or the whole widget) was reported.
func (s *Spreadsheet) setModelCell(ref formula.Ref, raw string) (reported bool) {
	if s.DamageSink() == nil {
		s.model.SetCell(ref, raw)
		return true
	}
	c0, r0 := s.scrollCol, s.scrollRow
	nc, nr := s.visibleCols(), s.visibleRows()
	s.vals = s.vals[:0]
	for ri := 0; ri < nr; ri++ {
		for ci := 0; ci < nc; ci++ {
			s.vals = append(s.vals, s.model.Get(formula.Ref{Col: c0 + ci, Row: r0 + ri}))
		}
	}
	s.model.SetCell(ref, raw)
	changed := 0
	for i, v := range s.vals {
		if v != s.model.Get(formula.Ref{Col: c0 + i%max(nc, 1), Row: r0 + i/max(nc, 1)}) {
			if changed++; changed > maxCellReports {
				s.MarkDirty()
				return true
			}
		}
	}
	for i, v := range s.vals {
		col, row := c0+i%nc, r0+i/nc
		if v != s.model.Get(formula.Ref{Col: col, Row: row}) {
			s.markCell(col, row)
			reported = reported || ref == formula.Ref{Col: col, Row: row}
		}
	}
	return reported
}

// SetBounds places the sheet, reporting the whole widget when its size changes
// (a pure move is tracked by the scene).
func (s *Spreadsheet) SetBounds(r Rect) {
	old := s.Bounds()
	s.Base.SetBounds(r)
	if old.W != r.W || old.H != r.H {
		s.MarkDirty()
	}
}

// SetFont sets the sheet's own font and reports the whole widget; it returns
// the Base like [Base.SetFont].
func (s *Spreadsheet) SetFont(f Font) *Base {
	s.Base.SetFont(f)
	s.MarkDirty()
	return &s.Base
}

// SetFocused records focus and, when it changed, reports the whole widget (the
// focus ring).
func (s *Spreadsheet) SetFocused(focused bool) {
	if s.focused != focused {
		s.focusState.SetFocused(focused)
		s.MarkDirty()
	}
}
