// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// rowList is 30 items in a 50x50 viewport; rowH gives each row's height from
// the item (so a Set can change a height) and the rows are uniform when every
// item is equal.
func rowList(rowH func(item int) int) (*VirtualList[int], *mvvm.ObservableList[int], *rectSink) {
	items := make([]int, 30)
	for i := range items {
		items[i] = 10
	}
	m := mvvm.NewObservableList(items...)
	l := NewVirtualList(m, func(i int) int { return rowH(m.At(i)) },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	l.SetBounds(toolkit.Rect{X: 3, Y: 4, W: 50, H: 50})
	s := &rectSink{}
	l.SetDamageSink(s)
	return l, m, s
}

func identity(item int) int { return item }

func TestVirtualListReplaceReportsExactlyItsRow(t *testing.T) {
	l, m, s := rowList(identity)
	m.Set(2, 10) // row 2: y 20..30
	want := toolkit.Rect{X: 0, Y: 20, W: 50, H: 10}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set reported %v, want exactly [%v]", s.got, want)
	}
	s.got = nil
	m.Set(4, 10) // row 4: y 40..50, flush with the bottom
	want = toolkit.Rect{X: 0, Y: 40, W: 50, H: 10}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set reported %v, want exactly [%v]", s.got, want)
	}
	s.got = nil
	m.Set(20, 10) // far below the viewport
	if len(s.got) != 0 {
		t.Fatalf("Set out of view reported %v", s.got)
	}
	l.ScrollTo(15)
	s.got = nil
	m.Set(1, 10) // y 10..20, cut at the top by the offset: 10-15 = -5..5
	want = toolkit.Rect{X: 0, Y: 0, W: 50, H: 5}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set on the cut top row reported %v, want exactly [%v]", s.got, want)
	}
	s.got = nil
	m.Set(6, 10) // y 60..70 - 15 = 45..55, cut at the bottom
	want = toolkit.Rect{X: 0, Y: 45, W: 50, H: 5}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set on the cut bottom row reported %v, want exactly [%v]", s.got, want)
	}
}

// Replacing a row of a variable-height list keeps the Fenwick index and offset.
func TestVirtualListReplaceVariableHeights(t *testing.T) {
	l, m, s := rowList(identity)
	m.Set(0, 10)
	m.Set(1, 20) // height change: full damage path
	m.Set(2, 30)
	l.ScrollTo(25)
	s.got = nil
	// rows: 0:10 1:20 2:30 3..: 10; offsets 0,10,30,60. Row 2 spans 30..60.
	m.Set(2, 30)
	want := toolkit.Rect{X: 0, Y: 5, W: 50, H: 30}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("Set reported %v, want exactly [%v]", s.got, want)
	}
	if l.ScrollOffset != 25 {
		t.Fatalf("ScrollOffset = %d, want 25", l.ScrollOffset)
	}
	s.got = nil
	m.Set(0, 10) // above the viewport (0..10 < 25)
	if len(s.got) != 0 {
		t.Fatalf("Set above the viewport reported %v", s.got)
	}
}

// A replace that changes the row's height rebuilds the index and damages the
// whole widget, with the offset re-anchored.
func TestVirtualListReplaceChangingHeightDamagesAll(t *testing.T) {
	l, m, s := rowList(identity)
	l.ScrollTo(40)
	s.got = nil
	m.Set(0, 25)                                         // a taller row above the viewport: total grows, anchor holds
	if len(s.got) != 1 || s.got[0] != (toolkit.Rect{}) { // the zero rect is the whole widget
		t.Fatalf("height change reported %v, want the whole widget", s.got)
	}
	if first, _ := l.VisibleRange(); first != 4 {
		t.Fatalf("after the height change the first row is %d, want 4", first)
	}
	if want := 40 + 15; l.ScrollOffset != want {
		t.Fatalf("ScrollOffset = %d, want %d", l.ScrollOffset, want)
	}
}

func TestVirtualListRowRect(t *testing.T) {
	l, _, s := rowList(identity)
	l.ScrollTo(5)
	for _, c := range []struct {
		i    int
		want toolkit.Rect
		ok   bool
	}{
		{0, toolkit.Rect{X: 0, Y: 0, W: 50, H: 5}, true},
		{3, toolkit.Rect{X: 0, Y: 25, W: 50, H: 10}, true},
		{5, toolkit.Rect{X: 0, Y: 45, W: 50, H: 5}, true},
		{6, toolkit.Rect{}, false},
		{-1, toolkit.Rect{}, false},
		{30, toolkit.Rect{}, false},
	} {
		r, ok := l.RowRect(c.i)
		if ok != c.ok || (ok && r != c.want) {
			t.Errorf("RowRect(%d) = %v, %v; want %v, %v", c.i, r, ok, c.want, c.ok)
		}
	}
	s.got = nil
	l.MarkRowDirty(-1)
	l.MarkRowDirty(29)
	if len(s.got) != 0 {
		t.Fatalf("reported %v", s.got)
	}
	l.MarkRowDirty(1)
	if len(s.got) != 1 {
		t.Fatalf("a visible row reported %v", s.got)
	}
}

// RowHeight reading state outside the item is picked up by InvalidateHeights,
// which keeps the top row where it was and reports the whole widget; until
// then the index holds the stale heights.
func TestVirtualListInvalidateHeights(t *testing.T) {
	rowH := 10
	m := mvvm.NewObservableList(make([]int, 30)...)
	l := NewVirtualList(m, func(int) int { return rowH },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	l.SetBounds(toolkit.Rect{W: 50, H: 50})
	s := &rectSink{}
	l.SetDamageSink(s)
	l.ScrollTo(73) // row 7, 3 px in

	rowH = 20
	if r, ok := l.RowRect(8); !ok || r.H != 10 {
		t.Fatalf("before InvalidateHeights, RowRect(8) = %v, %v; want the stale height 10", r, ok)
	}
	s.got = nil
	l.InvalidateHeights()
	if len(s.got) != 1 || s.got[0] != (toolkit.Rect{}) {
		t.Fatalf("damage = %v, want the whole widget", s.got)
	}
	if want := 7*20 + 3; l.ScrollOffset != want {
		t.Errorf("ScrollOffset = %d, want %d (row 7 still on top, 3 px in)", l.ScrollOffset, want)
	}
	if r, ok := l.RowRect(8); !ok || r.H != 20 || r.Y != 17 {
		t.Errorf("RowRect(8) = %v, %v; want Y 17, H 20", r, ok)
	}
	if first, count := l.VisibleRange(); first != 7 || count != 3 {
		t.Errorf("VisibleRange = %d, %d; want 7, 3", first, count)
	}

	// Rows shrinking under a deep scroll clamp the offset to the new content.
	rowH = 1
	l.InvalidateHeights()
	if l.ScrollOffset != 0 {
		t.Errorf("ScrollOffset = %d after the content fell short of the viewport, want 0", l.ScrollOffset)
	}
}

// The offset a taller viewport leaves out of range is clamped BEFORE the top
// row is located, so the row that was really on top stays on top.
func TestVirtualListInvalidateHeightsAfterTheViewportGrew(t *testing.T) {
	rowH := 10
	m := mvvm.NewObservableList(make([]int, 30)...)
	l := NewVirtualList(m, func(int) int { return rowH },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	l.SetBounds(toolkit.Rect{W: 50, H: 50})
	l.ScrollTo(250) // the bottom: row 25 on top
	l.ScrollOffset = 250
	l.SetBounds(toolkit.Rect{W: 50, H: 100}) // the bottom is now row 20
	rowH = 20
	l.InvalidateHeights()
	if want := 20 * 20; l.ScrollOffset != want {
		t.Errorf("ScrollOffset = %d, want %d (row 20, the one on top once clamped)", l.ScrollOffset, want)
	}
}

// Rows that shrink below the in-row offset must not push the view past the
// top row: row 7 stays on top, at the bottom of its new height.
func TestVirtualListInvalidateHeightsRowShrinks(t *testing.T) {
	rowH := 10
	m := mvvm.NewObservableList(make([]int, 30)...)
	l := NewVirtualList(m, func(int) int { return rowH },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	l.SetBounds(toolkit.Rect{W: 50, H: 50})
	l.ScrollOffset = 7*10 + 8 // row 7, 8 px into it
	rowH = 3
	l.InvalidateHeights()
	if want := 7*3 + 2; l.ScrollOffset != want {
		t.Errorf("ScrollOffset = %d, want %d (row 7 still on top)", l.ScrollOffset, want)
	}
}

// A row just past the end of a short list is not a row, even where the viewport
// has room for it; the same holds for a list of varying heights.
func TestVirtualListRowRectPastTheEnd(t *testing.T) {
	for name, rowH := range map[string]func(int) int{
		"uniform":  func(int) int { return 4 },
		"variable": func(item int) int { return 3 + item%2 },
	} {
		l, m, _ := rowList(rowH)
		for m.Len() > 3 {
			m.RemoveAt(m.Len() - 1)
		}
		m.Set(1, 11) // a different height for the variable list
		l.ScrollTo(0)
		if _, ok := l.RowRect(2); !ok {
			t.Errorf("%s: RowRect(2) of 3 rows = not ok", name)
		}
		for _, i := range []int{3, 4, -1} {
			if r, ok := l.RowRect(i); ok {
				t.Errorf("%s: RowRect(%d) of 3 rows = %v, true", name, i, r)
			}
		}
	}
}

// A zero-height row, or a list with no width, has no rectangle.
func TestVirtualListRowRectDegenerate(t *testing.T) {
	l, _, _ := rowList(func(int) int { return 0 })
	if r, ok := l.RowRect(0); ok {
		t.Errorf("zero-height row: RowRect(0) = %v, true", r)
	}
	l, _, _ = rowList(identity)
	l.SetBounds(toolkit.Rect{W: 0, H: 50})
	if r, ok := l.RowRect(0); ok {
		t.Errorf("zero width: RowRect(0) = %v, true", r)
	}
}
