// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

func TestLocalRowRectBounds(t *testing.T) {
	b := Rect{W: 100, H: 50}
	cases := []struct {
		name    string
		y, w, h int
		want    Rect
		wantOK  bool
	}{
		{"inside", 10, 100, 20, Rect{Y: 10, W: 100, H: 20}, true},
		{"top edge", 0, 100, 20, Rect{Y: 0, W: 100, H: 20}, true},
		{"above", -1, 100, 20, Rect{}, false},
		{"cut at bottom", 40, 100, 20, Rect{Y: 40, W: 100, H: 10}, true},
		{"one pixel left", 49, 100, 20, Rect{Y: 49, W: 100, H: 1}, true},
		{"at bottom edge", 50, 100, 20, Rect{}, false},
		{"below", 60, 100, 20, Rect{}, false},
		{"zero width", 10, 0, 20, Rect{}, false},
		{"negative width", 10, -5, 20, Rect{}, false},
		{"zero height", 10, 100, 0, Rect{}, false},
		{"narrower than bounds", 10, 60, 20, Rect{Y: 10, W: 60, H: 20}, true},
		{"wider than bounds", 10, 300, 20, Rect{Y: 10, W: 100, H: 20}, true},
	}
	for _, c := range cases {
		got, ok := localRowRect(b, c.y, c.w, c.h)
		if ok != c.wantOK || got != c.want {
			t.Errorf("%s: got %v,%v want %v,%v", c.name, got, ok, c.want, c.wantOK)
		}
	}
}

func TestTableRowRectGuards(t *testing.T) {
	tb, _ := damagedTable(5)
	if r, ok := tb.rowRect(0); !ok || r != tableRowAt(tb, 0) {
		t.Fatalf("row 0: %v %v", r, ok)
	}
	if r, ok := tb.rowRect(4); !ok || r != tableRowAt(tb, 4) {
		t.Fatalf("row 4: %v %v", r, ok)
	}
	for _, i := range []int{-1, 5, 6} {
		if _, ok := tb.rowRect(i); ok {
			t.Errorf("row %d out of range reported", i)
		}
	}
	// A row scrolled above the window is not on screen.
	long, _ := damagedTable(60)
	long.ScrollRow().Set(2)
	if _, ok := long.rowRect(1); ok {
		t.Error("a row scrolled off the top reported")
	}
	if _, ok := long.rowRect(2); !ok {
		t.Error("the first windowed row not reported")
	}
	if _, ok := long.rowRect(59); ok {
		t.Error("a row below the window reported")
	}
	// Unhosted: no rectangle is computed.
	tb.SetDamageSink(nil)
	tb.ScrollRow().Set(0)
	if _, ok := tb.rowRect(0); ok {
		t.Error("an unhosted table computed a rectangle")
	}
	if tb.snapshotRowSet() != nil {
		t.Error("an unhosted table snapshotted its selection")
	}
	tb.SetDamageSink(discardSink{})
	if tb.snapshotRowSet() == nil {
		t.Error("a hosted table did not snapshot its selection")
	}
}

func TestTreeViewGuards(t *testing.T) {
	tv, root, _ := damagedTree(3)
	tv.flatten()
	if _, ok := tv.rowRect(0); !ok {
		t.Fatal("hosted row 0 not reported")
	}
	if tv.snapshotSet() == nil {
		t.Error("a hosted tree did not snapshot its set")
	}
	tv.SetDamageSink(nil)
	if _, ok := tv.rowRect(0); ok {
		t.Error("an unhosted tree computed a rectangle")
	}
	if tv.snapshotSet() != nil {
		t.Error("an unhosted tree snapshotted its set")
	}
	// Unhosted markNodeRow must not even flatten.
	fresh := NewTreeView(&TreeNode{Label: "r", Expanded: true, Children: []*TreeNode{{Label: "c"}}})
	fresh.markNodeRow(root)
	if fresh.rows != nil {
		t.Error("an unhosted markNodeRow flattened the tree")
	}
	// Unhosted markSetDiff allocates nothing, even with a populated set.
	tv.selectionSet = map[*TreeNode]bool{root: true}
	if n := testing.AllocsPerRun(50, func() { tv.markSetDiff(nil) }); n != 0 {
		t.Errorf("an unhosted markSetDiff allocates %v", n)
	}
	tv.markNodeRow(nil)
}

func TestTreeViewSelectRangeNeedsBothVisible(t *testing.T) {
	tv, root, s := damagedTree(4)
	a, b := root.Children[0], root.Children[2]
	hidden := root.Children[1].Children[0] // under a collapsed parent
	s.got = nil
	// Without the guard the loop indexes row -1; report that as a failed
	// assertion, not a crash.
	noPanic := func(x, y *TreeNode) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("SelectRange of a hidden node panicked: %v", r)
			}
		}()
		tv.SelectRange(x, y)
	}
	noPanic(a, hidden)
	if len(tv.SelectedNodes()) != 0 || len(s.got) != 0 {
		t.Fatalf("a range ending on a hidden node selected %d nodes, reported %v", len(tv.SelectedNodes()), s.got)
	}
	noPanic(hidden, a)
	if len(tv.SelectedNodes()) != 0 || len(s.got) != 0 {
		t.Fatalf("a range starting on a hidden node selected %d nodes, reported %v", len(tv.SelectedNodes()), s.got)
	}
	tv.SelectRange(a, b)
	if n := len(tv.SelectedNodes()); n != 3 {
		t.Fatalf("a visible range selected %d nodes, want 3", n)
	}
	if len(s.got) != 3 {
		t.Fatalf("a visible range reported %v, want 3 rows", s.got)
	}
}

func TestTreeTableGuards(t *testing.T) {
	tt, kids, _ := damagedTreeTable(3)
	tt.flatten()
	if _, ok := tt.rowRect(0); !ok {
		t.Fatal("hosted row 0 not reported")
	}
	tt.SetDamageSink(nil)
	if _, ok := tt.rowRect(0); ok {
		t.Error("an unhosted tree table computed a rectangle")
	}
	fresh := NewTreeTable([]TreeTableColumn{{Title: "A", Width: 50}}, []*TreeTableNode{{Cells: []string{"a"}}})
	fresh.markNodeRow(kids[0])
	if fresh.rows != nil {
		t.Error("an unhosted markNodeRow flattened the tree table")
	}
	tt.markNodeRow(nil)
}
