// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"reflect"
	"testing"
)

// countSink discards reports, so an allocation count sees only the widget's own.
type discardSink struct{}

func (discardSink) Damage(Rect) {}

// rowAt is the rectangle of visual row v of a list that does not overflow.
func rowAt(l *ListBox, v int) Rect {
	return Rect{X: 0, Y: v * l.rowHeight(), W: l.Bounds().W, H: l.rowHeight()}
}

func rectsMatch(got, want []Rect) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[Rect]int{}
	for _, r := range got {
		seen[r]++
	}
	for _, r := range want {
		seen[r]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

// A selection move that stays on screen reports the row it left and the row it
// reached, nothing else (#672).
func TestListBoxSelectionMoveReportsTwoRows(t *testing.T) {
	l, s := damagedListBox(5) // 5 rows fit 200 px
	l.Selected().Set(1)
	s.got = nil
	l.Selected().Set(3)
	if want := []Rect{rowAt(l, 1), rowAt(l, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("reported %v, want the old and new rows %v", s.got, want)
	}
	s.got = nil
	l.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowUp"})
	if want := []Rect{rowAt(l, 3), rowAt(l, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("ArrowUp reported %v, want %v", s.got, want)
	}
	s.got = nil
	l.Selected().Set(2) // unchanged value: the observable stays quiet
	if len(s.got) != 0 {
		t.Fatalf("an unchanged selection reported %v", s.got)
	}
}

// A move that scrolls keeps the whole-widget report.
func TestListBoxScrollingMoveReportsWholeWidget(t *testing.T) {
	l, s := damagedListBox(40)
	l.Selected().Set(0)
	s.got = nil
	l.Selected().Set(39)
	l.scrollToSelected()
	whole := false
	for _, r := range s.got {
		if r == (Rect{}) {
			whole = true
		}
	}
	if !whole {
		t.Fatalf("a scrolling move reported %v, want the whole widget", s.got)
	}
}

// While the list overflows, the scrollbar gutter is not part of a row.
func TestListBoxRowRectExcludesGutter(t *testing.T) {
	l, s := damagedListBox(40)
	l.Selected().Set(0)
	s.got = nil
	l.Selected().Set(1)
	w := l.Bounds().W - scrollGutter()
	want := []Rect{
		{X: 0, Y: 0, W: w, H: l.rowHeight()},
		{X: 0, Y: l.rowHeight(), W: w, H: l.rowHeight()},
	}
	if !rectsMatch(s.got, want) {
		t.Fatalf("reported %v, want %v", s.got, want)
	}
}

// The last, partly visible row is cut at the bottom edge, and a row outside the
// window reports nothing.
func TestListBoxRowRectClipsAndSkipsOffscreen(t *testing.T) {
	l, s := damagedListBox(40)
	rh := l.rowHeight()
	l.SetBounds(Rect{W: 100, H: 2*rh + rh/2})
	r, ok := l.rowRect(2)
	if !ok || r.H != rh/2 || r.Y != 2*rh {
		t.Fatalf("partial row: %v %v", r, ok)
	}
	if _, ok := l.rowRect(3); ok {
		t.Fatal("a row below the window has a rectangle")
	}
	if _, ok := l.rowRect(-1); ok {
		t.Fatal("row -1 has a rectangle")
	}
	l.ScrollRow().Set(10)
	if _, ok := l.rowRect(9); ok {
		t.Fatal("a row above the window has a rectangle")
	}
	s.got = nil
	l.markItemRow(0) // scrolled out
	l.markItemRow(-1)
	l.markItemRow(99)
	if len(s.got) != 0 {
		t.Fatalf("off-screen rows reported %v", s.got)
	}
	// An index past the items is not a row, even where the window has room.
	short, ss := damagedListBox(3)
	short.markItemRow(7)
	if len(ss.got) != 0 {
		t.Fatalf("an index past the items reported %v", ss.got)
	}
	// A list narrower than its scrollbar has no row to paint.
	narrow, ns := damagedListBox(40)
	narrow.SetBounds(Rect{W: scrollGutter(), H: 200})
	narrow.markItemRow(1)
	if len(ns.got) != 0 {
		t.Fatalf("a list as wide as its gutter reported %v", ns.got)
	}
	if _, ok := l.rowRect(10); !ok {
		t.Fatal("the first visible row has no rectangle")
	}
	l.SetBounds(Rect{})
	if _, ok := l.rowRect(10); ok {
		t.Fatal("an empty list has a row rectangle")
	}
}

// Multi-select edits report the rows whose membership changed.
func TestListBoxMultiSelectReportsChangedRows(t *testing.T) {
	l, s := damagedListBox(5)
	l.MultiSelect = true
	l.ToggleSelect(1)
	if want := []Rect{rowAt(l, 1)}; !rectsMatch(s.got, want) {
		t.Fatalf("ToggleSelect reported %v, want %v", s.got, want)
	}
	s.got = nil
	l.SetSelection(1, 2) // 1 stays, 2 joins
	if want := []Rect{rowAt(l, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("SetSelection reported %v, want %v", s.got, want)
	}
	s.got = nil
	l.SelectRange(0, 1) // {0,1}: 2 leaves, 0 joins
	if want := []Rect{rowAt(l, 0), rowAt(l, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("SelectRange reported %v, want %v", s.got, want)
	}
	s.got = nil
	l.ClearSelection()
	if want := []Rect{rowAt(l, 0), rowAt(l, 1)}; !rectsMatch(s.got, want) {
		t.Fatalf("ClearSelection reported %v, want %v", s.got, want)
	}
	s.got = nil
	l.ClearSelection() // already empty
	l.SetSelection()
	if len(s.got) != 0 {
		t.Fatalf("an empty edit reported %v", s.got)
	}
}

// Past maxRowReports changed rows the whole list is reported once.
func TestListBoxManyChangedRowsReportWholeWidget(t *testing.T) {
	l, s := damagedListBox(30)
	l.MultiSelect = true
	l.SetBounds(Rect{W: 100, H: 600})
	s.got = nil
	l.SelectRange(0, maxRowReports-1) // exactly maxRowReports rows: one by one
	if len(s.got) != maxRowReports {
		t.Fatalf("%d rows reported %d rectangles: %v", maxRowReports, len(s.got), s.got)
	}
	s.got = nil
	l.ClearSelection()
	l.SelectRange(0, maxRowReports) // one more
	if !reflect.DeepEqual(s.got[len(s.got)-1], Rect{}) {
		t.Fatalf("%d rows reported %v, want the whole widget", maxRowReports+1, s.got)
	}
	// Rows that only leave the selection count too.
	l.ClearSelection()
	l.SelectRange(0, maxRowReports)
	s.got = nil
	l.ClearSelection()
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("clearing %d rows reported %v, want the whole widget", maxRowReports+1, s.got)
	}
	s.got = nil
	l.SelectAll()
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("SelectAll reported %v, want the whole widget", s.got)
	}
}

// In sectioned mode a caption row shifts the visual row of the items below it.
func TestSectionedListBoxRowRectCountsCaptions(t *testing.T) {
	l := NewSectionedListBox(
		ListSection{Title: "A", Items: []string{"a0", "a1"}},
		ListSection{Items: []string{"b0"}}, // no caption
		ListSection{Title: "C", Items: []string{"c0", "c1"}},
	)
	l.SetBounds(Rect{W: 100, H: 300})
	s := &recSink{}
	l.SetDamageSink(s)
	// visual rows: A, a0, a1, b0, C, c0, c1
	for item, vis := range []int{1, 2, 3, 5, 6} {
		if got := l.itemVisualRow(item); got != vis {
			t.Fatalf("item %d: visual row %d, want %d", item, got, vis)
		}
	}
	if l.itemVisualRow(5) != -1 || l.itemVisualRow(-1) != -1 {
		t.Fatal("an unlisted item has a visual row")
	}
	l.Selected().Set(0)
	s.got = nil
	l.Selected().Set(2) // b0, the row after a1
	if want := []Rect{rowAt(l, 1), rowAt(l, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("reported %v, want %v", s.got, want)
	}
}

// A list nobody hosts has nobody to tell.
func TestListBoxRowDamageWithoutSinkIsQuiet(t *testing.T) {
	l := NewListBox(make([]string, 5))
	l.SetBounds(Rect{W: 100, H: 200})
	l.MultiSelect = true
	l.Selected().Set(2)
	l.ToggleSelect(1)
	l.SelectAll()
	l.ClearSelection()
	if _, ok := l.rowRect(0); ok {
		t.Fatal("an unhosted list computed a row rectangle")
	}
	two := map[int]bool{1: true, 2: true}
	if got := l.reportable(two); got != nil {
		t.Fatalf("an unhosted list offered %v to walk", got)
	}
	l.SetDamageSink(discardSink{})
	if got := l.reportable(two); len(got) != 2 {
		t.Fatalf("a hosted list offered %v, want its set", got)
	}
	if n := changedRows(two, map[int]bool{2: true, 3: true}); n != 2 {
		t.Fatalf("%d changed rows, want 2", n)
	}
	// The count stops one past the threshold, from either side.
	big := map[int]bool{}
	for i := 0; i < 50; i++ {
		big[i] = true
	}
	if n := changedRows(big, nil); n != maxRowReports+1 {
		t.Fatalf("removals counted %d, want %d", n, maxRowReports+1)
	}
	if n := changedRows(nil, big); n != maxRowReports+1 {
		t.Fatalf("additions counted %d, want %d", n, maxRowReports+1)
	}
	if _, ok := l.rowRect(0); !ok {
		t.Fatal("a hosted list has no rectangle for its first row")
	}
}

// An arrow key allocates nothing: the report is a plain rectangle.
func TestListBoxArrowKeyZeroAlloc(t *testing.T) {
	l, _ := damagedListBox(5)
	l.SetDamageSink(discardSink{})
	l.Selected().Set(0)
	down := Event{Kind: EventKeyDown, Code: "ArrowDown"}
	up := Event{Kind: EventKeyDown, Code: "ArrowUp"}
	if n := testing.AllocsPerRun(100, func() {
		l.OnEvent(down)
		l.OnEvent(up)
	}); n != 0 {
		t.Fatalf("an arrow key allocates %v", n)
	}
}
