// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

// shownFrame is what the view painted last, as far as an edit needs it to tell
// which rows changed. It is kept only while a DamageSink is attached; ok is
// false whenever it may not be what is on screen.
type shownFrame struct {
	lines         []string
	ok            bool
	vbar, hbar    bool
	preedit       bool
	top, x, width int // clamped ScrollLine and ScrollX, widest line in runes
	gutter        int // pixel width of the line-number gutter
}

// noteFrame records the frame Draw is painting. The lines are copied only when
// the record was lost: every edit since keeps it in step (see editDamage).
func (t *TextView) noteFrame(vbar, hbar bool) {
	s := &t.shown
	if t.DamageSink() == nil {
		s.ok = false
		return
	}
	s.vbar, s.hbar, s.preedit = vbar, hbar, t.composition != ""
	s.top, s.x, s.width = t.clampedScrollLine(), t.clampedScrollX(), t.maxCols()
	s.gutter = t.gutterWidth()
	if !s.ok {
		s.lines, s.ok = append(s.lines[:0], t.lines...), true
	}
}

// editDamage reports an edit of the buffer: the rows that changed when what the
// edit can reach is known, the whole view otherwise. An edit that keeps the line
// count changes the rows from the first differing line to the last one; one
// that does not shifts every row below the first differing line.
func (t *TextView) editDamage() {
	s := &t.shown
	if t.DamageSink() == nil || !s.ok || !t.editBounded() {
		s.ok = false
		t.MarkDirty()
		return
	}
	was, now := s.lines, t.lines
	pre := 0
	for pre < len(was) && pre < len(now) && was[pre] == now[pre] {
		pre++
	}
	suf := 0
	for suf < len(was)-pre && suf < len(now)-pre && was[len(was)-1-suf] == now[len(now)-1-suf] {
		suf++
	}
	shifted := len(was) != len(now)
	s.lines = append(was[:0], now...)
	if !shifted && pre == len(now) {
		return // the same lines: nothing to repaint
	}
	b := t.Bounds()
	first := t.rowBandRect(pre).Y
	last := b.H
	if !shifted {
		// The search-match bands reach a little below their row band.
		last = t.rowBandRect(len(now)-suf).Y + max(0, lineGap()/2-2)
	}
	// A TrueType mask is not clipped to the line box (stacked accents rise above
	// it); only the built-in bitmap is known to stay inside its row.
	if _, ok := t.EffectiveFont().(*bitmapFont); !ok {
		h, _ := inkOverhang(t.EffectiveFont())
		first, last = first-h, last+h
	}
	first, last = max(first, 0), min(last, b.H)
	if last > first {
		// The full width: without scrollbars a long line paints over the border.
		t.MarkDirtyRect(Rect{Y: first, W: b.W, H: last - first})
	}
	if t.minimapW() > 0 {
		t.MarkDirtyRect(t.minimapRect())
	}
	if g, ok := t.vbarGeom(); ok && shifted {
		t.MarkDirtyRect(Rect{X: g.cross0, Y: g.trackStart, W: g.crossW, H: g.trackLen})
	}
	if g, ok := t.hbarGeom(); ok && t.maxCols() != s.width {
		t.MarkDirtyRect(Rect{X: g.trackStart, Y: g.cross0, W: g.trackLen, H: g.crossW})
	}
}

// editBounded reports whether an edit changes nothing on screen but the rows of
// the lines it changed (plus the minimap and the bars editDamage adds): no
// preedit, no hook whose output the view cannot predict, no overlay, and the
// same scroll offsets, bars and gutter width as the frame on screen.
func (t *TextView) editBounded() bool {
	s := &t.shown
	shifted := len(s.lines) != len(t.lines)
	switch {
	case t.composition != "" || s.preedit,
		t.RowBackground != nil,
		t.Highlighter != nil && (t.lineLocal == nil || !t.lineLocal()),
		t.overlayOnCaret != nil && t.overlayOnCaret(),
		t.ann.open,
		shifted && len(t.Decorations) > 0,
		// Digits differ in width in some fonts: the same count of them can
		// still move every row sideways.
		t.gutterWidth() != s.gutter:
		return false
	}
	vbar, hbar := t.bars()
	return vbar == s.vbar && hbar == s.hbar &&
		t.clampedScrollLine() == s.top && t.clampedScrollX() == s.x
}
