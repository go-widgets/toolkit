// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// A change of cell size re-tiles the grid: it must report, whether it comes
// from SetBounds (font metrics) or from SetCellSize.
func TestTerminalViewCellSizeChangesReport(t *testing.T) {
	tv := NewTerminalView(4, 2)
	tv.SetCellSize(8, 12)
	tv.SetBounds(Rect{X: 0, Y: 0, W: 32, H: 24})
	s := &recSink{}
	tv.SetDamageSink(s)

	tv.SetBounds(Rect{X: 5, Y: 5, W: 32, H: 24}) // same cells: a move only
	if len(s.got) != 0 {
		t.Fatalf("a move reported %v", s.got)
	}
	tv.CellW = 9 // a pinned width changes without SetCellSize
	tv.SetBounds(Rect{X: 5, Y: 5, W: 36, H: 24})
	if len(s.got) == 0 {
		t.Fatal("SetBounds with a new cell size reported nothing")
	}
	s.got = nil
	tv.SetCellSize(10, 14)
	if len(s.got) == 0 {
		t.Fatal("SetCellSize on a bounded view reported nothing")
	}
	s.got = nil
	unbounded := NewTerminalView(4, 2)
	unbounded.SetDamageSink(s)
	unbounded.SetCellSize(10, 14)
	if len(s.got) != 0 {
		t.Fatalf("SetCellSize before SetBounds reported %v", s.got)
	}
}

// A cell smaller than the glyph box reports the whole view; a cell at least as
// large reports one cell.
func TestTerminalViewMarkCellSmallerThanGlyph(t *testing.T) {
	tv := NewTerminalView(4, 2)
	tv.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 100})
	gw, gh := tv.glyphAdvance(), tv.glyphHeight()
	for _, c := range []struct {
		name  string
		w, h  int
		whole bool
	}{
		{"exact", gw, gh, false},
		{"larger", gw + 2, gh + 2, false},
		{"narrow", gw - 1, gh, true},
		{"short", gw, gh - 1, true},
	} {
		tv.SetCellSize(c.w, c.h)
		s := &recSink{}
		tv.SetDamageSink(s)
		tv.Put(1, 1, 'W')
		if len(s.got) != 1 {
			t.Fatalf("%s: %d reports", c.name, len(s.got))
		}
		if whole := s.got[0] == (Rect{}); whole != c.whole {
			t.Fatalf("%s: report %v, whole view = %v, want %v", c.name, s.got[0], whole, c.whole)
		}
	}
}
