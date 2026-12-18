// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"fmt"
	"testing"
)

func damagedTable(rows int) (*Table, *recSink) {
	data := make([][]string, rows)
	for i := range data {
		data[i] = []string{fmt.Sprint("a", i), fmt.Sprint("b", i)}
	}
	t := NewTable([]TableColumn{{Title: "A", Width: 80}, {Title: "B", Width: 80}}, data)
	t.SetBounds(Rect{W: 200, H: scaled(TableHeaderHeight) + 400})
	s := &recSink{}
	t.SetDamageSink(s)
	return t, s
}

func tableRowAt(t *Table, v int) Rect {
	return Rect{X: 0, Y: scaled(TableHeaderHeight) + v*t.rowH(), W: t.Bounds().W, H: t.rowH()}
}

func isWhole(got []Rect) bool {
	for _, r := range got {
		if r == (Rect{}) {
			return true
		}
	}
	return false
}

func TestTableSelectionMoveReportsTwoRows(t *testing.T) {
	tb, s := damagedTable(5)
	tb.Selected().Set(1)
	s.got = nil
	tb.Selected().Set(3)
	if want := []Rect{tableRowAt(tb, 1), tableRowAt(tb, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("reported %v, want %v", s.got, want)
	}
	s.got = nil
	tb.Selected().Set(3)
	if len(s.got) != 0 {
		t.Fatalf("an unchanged selection reported %v", s.got)
	}
	s.got = nil
	tb.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowUp"})
	if want := []Rect{tableRowAt(tb, 3), tableRowAt(tb, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("ArrowUp reported %v, want %v", s.got, want)
	}
}

func TestTableMultiSelectAndThreshold(t *testing.T) {
	tb, s := damagedTable(30)
	tb.MultiSelect = true
	tb.SetBounds(Rect{W: 200, H: scaled(TableHeaderHeight) + 30*tb.rowH()})
	s.got = nil
	tb.ToggleRowSelect(2)
	if want := []Rect{tableRowAt(tb, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("ToggleRowSelect reported %v, want %v", s.got, want)
	}
	s.got = nil
	tb.SetRowSelection(2, 3)
	if want := []Rect{tableRowAt(tb, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("SetRowSelection reported %v, want %v", s.got, want)
	}
	s.got = nil
	tb.ClearRowSelection()
	if want := []Rect{tableRowAt(tb, 2), tableRowAt(tb, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("ClearRowSelection reported %v, want %v", s.got, want)
	}
	s.got = nil
	tb.SelectRowRange(0, maxRowReports) // one more than the threshold
	if !isWhole(s.got) {
		t.Fatalf("a big range reported %v, want the whole widget", s.got)
	}
}

func TestTableOtherEventsReportWholeWidget(t *testing.T) {
	cases := map[string]func(*Table){
		"scroll":    func(tb *Table) { tb.ScrollRow().Set(2) },
		"scrollX":   func(tb *Table) { tb.ScrollX().Set(3) },
		"sortcol":   func(tb *Table) { tb.SortColumn().Set(1) },
		"sortasc":   func(tb *Table) { tb.SortAsc().Set(true) },
		"colresize": func(tb *Table) { tb.SetColumnWidth(0, 120) },
		"focus":     func(tb *Table) { tb.SetFocused(true) },
		"reorder":   func(tb *Table) { tb.reorderRow(0, 3) },
		"dropmove": func(tb *Table) {
			tb.Reorderable = true
			tb.OnEvent(Event{Kind: EventDragMove, Y: scaled(TableHeaderHeight) + 3*tb.rowH()})
		},
	}
	for name, do := range cases {
		tb, s := damagedTable(20)
		tb.SetBounds(Rect{W: 200, H: scaled(TableHeaderHeight) + 5*tb.rowH()})
		s.got = nil
		do(tb)
		if !isWhole(s.got) {
			t.Errorf("%s reported %v, want the whole widget", name, s.got)
		}
	}
}

func TestTableOffscreenAndClipping(t *testing.T) {
	tb, s := damagedTable(40)
	rh := tb.rowH()
	tb.SetBounds(Rect{W: 100, H: scaled(TableHeaderHeight) + 2*rh + rh/2})
	if r, ok := tb.rowRect(2); !ok || r.H != rh/2 || r.W != 100 {
		t.Fatalf("partial row: %v %v", r, ok)
	}
	s.got = nil
	tb.markDataRow(30)
	tb.markDataRow(-1)
	tb.markDataRow(99)
	if len(s.got) != 0 {
		t.Fatalf("off-screen rows reported %v", s.got)
	}
}

func TestTableEditReportsItsRow(t *testing.T) {
	tb, s := damagedTable(5)
	tb.Columns[0].Editable = true
	s.got = nil
	tb.BeginEdit(2, 0)
	if want := []Rect{tableRowAt(tb, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("BeginEdit reported %v, want %v", s.got, want)
	}
	s.got = nil
	tb.OnEvent(Event{Kind: EventChar, Code: "x"})
	// The editor forwards its own (here unlaid, empty) rects; the table adds
	// the row, and nothing else.
	var typed []Rect
	for _, r := range s.got {
		if r != (Rect{}) {
			typed = append(typed, r)
		}
	}
	if want := []Rect{tableRowAt(tb, 2)}; !rectsMatch(typed, want) {
		t.Fatalf("typing reported %v, want %v", s.got, want)
	}
	s.got = nil
	tb.CommitEdit()
	if want := []Rect{tableRowAt(tb, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("CommitEdit reported %v, want %v", s.got, want)
	}
	tb.BeginEdit(1, 0)
	s.got = nil
	tb.CancelEdit()
	if want := []Rect{tableRowAt(tb, 1)}; !rectsMatch(s.got, want) {
		t.Fatalf("CancelEdit reported %v, want %v", s.got, want)
	}
}

func TestTableLineModelEditCommitReportsWholeWidget(t *testing.T) {
	tb, s := damagedTable(5)
	tb.Columns[0].Editable = true
	tb.ShowSummary = true // a summary line makes it a line-model table
	tb.BeginEdit(2, 0)
	s.got = nil
	tb.CommitEdit()
	if !isWhole(s.got) || len(s.got) == 0 {
		t.Fatalf("a line-model commit reported %v, want the whole widget", s.got)
	}
}

func TestTableDamageUnhostedZeroAlloc(t *testing.T) {
	tb := NewTable([]TableColumn{{Title: "A", Width: 80}}, [][]string{{"a"}, {"b"}, {"c"}})
	tb.SetBounds(Rect{W: 200, H: 300})
	tb.MultiSelect = true
	i := 0
	if n := testing.AllocsPerRun(100, func() {
		i++
		tb.Selected().Set(i % 3)
		tb.ToggleRowSelect(i % 3)
		tb.ScrollRow().Set(0)
	}); n != 0 {
		t.Fatalf("an unhosted table allocates %v", n)
	}
}

// --- TreeView ---

func damagedTree(children int) (*TreeView, *TreeNode, *recSink) {
	root := &TreeNode{Label: "root", Expanded: true}
	for i := 0; i < children; i++ {
		root.Children = append(root.Children, &TreeNode{Label: fmt.Sprint("n", i), Children: []*TreeNode{{Label: "leaf"}}})
	}
	tv := NewTreeView(root)
	tv.SetBounds(Rect{W: 200, H: 400})
	s := &recSink{}
	tv.SetDamageSink(s)
	return tv, root, s
}

func treeRowAt(tv *TreeView, v int) Rect {
	return Rect{X: 0, Y: v * tv.rowHeight(), W: tv.Bounds().W, H: tv.rowHeight()}
}

func TestTreeViewSelectionMoveReportsTwoRows(t *testing.T) {
	tv, root, s := damagedTree(5)
	tv.Selected().Set(root.Children[1])
	s.got = nil
	tv.Selected().Set(root.Children[3]) // flattened rows: root, n0..n4
	if want := []Rect{treeRowAt(tv, 2), treeRowAt(tv, 4)}; !rectsMatch(s.got, want) {
		t.Fatalf("reported %v, want %v", s.got, want)
	}
	s.got = nil
	tv.Selected().Set(nil)
	if want := []Rect{treeRowAt(tv, 4)}; !rectsMatch(s.got, want) {
		t.Fatalf("deselect reported %v, want %v", s.got, want)
	}
}

func TestTreeViewMultiSelectReportsChangedRows(t *testing.T) {
	tv, root, s := damagedTree(5)
	c := root.Children
	s.got = nil
	tv.ToggleSelect(c[1])
	if want := []Rect{treeRowAt(tv, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("ToggleSelect reported %v, want %v", s.got, want)
	}
	s.got = nil
	tv.SetSelection(c[1], c[2])
	// Row 3 joins the set and becomes the anchor: reported once for each.
	if want := []Rect{treeRowAt(tv, 3), treeRowAt(tv, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("SetSelection reported %v, want %v", s.got, want)
	}
	s.got = nil
	tv.ClearSelection()
	if want := []Rect{treeRowAt(tv, 2), treeRowAt(tv, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("ClearSelection reported %v, want %v", s.got, want)
	}
	s.got = nil
	tv.ClearSelection()
	if len(s.got) != 0 {
		t.Fatalf("an empty edit reported %v", s.got)
	}
	big, _, bs := damagedTree(30)
	bs.got = nil
	big.SelectAll()
	if !isWhole(bs.got) {
		t.Fatalf("SelectAll over many rows reported %v, want the whole widget", bs.got)
	}
}

func TestTreeViewStructureChangesReportWholeWidget(t *testing.T) {
	cases := map[string]func(*TreeView, *TreeNode){
		"scroll": func(tv *TreeView, _ *TreeNode) { tv.ScrollRow().Set(1) },
		"focus":  func(tv *TreeView, _ *TreeNode) { tv.SetFocused(true) },
		"expand": func(tv *TreeView, r *TreeNode) {
			tv.Selected().Set(r.Children[0])
			tv.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowRight"})
		},
		"collapse": func(tv *TreeView, r *TreeNode) {
			r.Children[0].Expanded = true
			tv.Selected().Set(r.Children[0])
			tv.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowLeft"})
		},
		"remove": func(tv *TreeView, r *TreeNode) { tv.Remove(r.Children[1]) },
	}
	for name, do := range cases {
		tv, root, s := damagedTree(30)
		tv.SetBounds(Rect{W: 200, H: 5 * tv.rowHeight()})
		s.got = nil
		do(tv, root)
		if !isWhole(s.got) {
			t.Errorf("%s reported %v, want the whole widget", name, s.got)
		}
	}
}

func TestTreeViewRowRectClipsGutterAndOffscreen(t *testing.T) {
	tv, root, s := damagedTree(30)
	rh := tv.rowHeight()
	tv.SetBounds(Rect{W: 100, H: 2*rh + rh/2})
	tv.flatten()
	if r, ok := tv.rowRect(1); !ok || r.H != rh || r.W != 100-scrollGutter() || r.Y != rh {
		t.Fatalf("last whole row: %v %v", r, ok)
	}
	if _, ok := tv.rowRect(2); ok {
		t.Fatal("a row below the window has a rectangle")
	}
	s.got = nil
	tv.markNodeRow(root.Children[20])
	tv.markNodeRow(nil)
	tv.markNodeRow(&TreeNode{})
	if len(s.got) != 0 {
		t.Fatalf("off-screen rows reported %v", s.got)
	}
}

func TestTreeViewDamageUnhostedZeroAlloc(t *testing.T) {
	tv, root, _ := damagedTree(5)
	tv.SetDamageSink(nil)
	a, b := root.Children[0], root.Children[1]
	i := 0
	if n := testing.AllocsPerRun(100, func() {
		i++
		if i%2 == 0 {
			tv.Selected().Set(a)
		} else {
			tv.Selected().Set(b)
		}
		tv.ToggleSelect(a)
	}); n != 0 {
		t.Fatalf("an unhosted tree allocates %v", n)
	}
	tv.SetDamageSink(discardSink{})
	tv.Selected().Set(a)
	if n := testing.AllocsPerRun(100, func() {
		tv.Selected().Set(b)
		tv.Selected().Set(a)
	}); n != 0 {
		t.Fatalf("a hosted selection move allocates %v", n)
	}
}

// --- TreeTable ---

func damagedTreeTable(children int) (*TreeTable, []*TreeTableNode, *recSink) {
	var kids []*TreeTableNode
	for i := 0; i < children; i++ {
		kids = append(kids, &TreeTableNode{Cells: []string{fmt.Sprint("n", i), "x"}, Children: []*TreeTableNode{{Cells: []string{"leaf"}}}})
	}
	tt := NewTreeTable([]TreeTableColumn{{Title: "A", Width: 100}, {Title: "B", Width: 100}}, kids)
	tt.SetBounds(Rect{W: 200, H: scaled(TreeTableHeaderHeight) + 400})
	s := &recSink{}
	tt.SetDamageSink(s)
	return tt, kids, s
}

func ttRowAt(tt *TreeTable, v int) Rect {
	return Rect{X: 0, Y: scaled(TreeTableHeaderHeight) + v*tt.rowH(), W: tt.Bounds().W, H: tt.rowH()}
}

func TestTreeTableSelectionMoveReportsTwoRows(t *testing.T) {
	tt, kids, s := damagedTreeTable(5)
	tt.Selected().Set(kids[1])
	s.got = nil
	tt.Selected().Set(kids[3])
	if want := []Rect{ttRowAt(tt, 1), ttRowAt(tt, 3)}; !rectsMatch(s.got, want) {
		t.Fatalf("reported %v, want %v", s.got, want)
	}
	s.got = nil
	tt.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowUp"})
	if want := []Rect{ttRowAt(tt, 3), ttRowAt(tt, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("ArrowUp reported %v, want %v", s.got, want)
	}
}

func TestTreeTableStructureChangesReportWholeWidget(t *testing.T) {
	cases := map[string]func(*TreeTable, []*TreeTableNode){
		"scroll": func(tt *TreeTable, _ []*TreeTableNode) { tt.ScrollRow().Set(1) },
		"focus":  func(tt *TreeTable, _ []*TreeTableNode) { tt.SetFocused(true) },
		"expand": func(tt *TreeTable, k []*TreeTableNode) {
			tt.Selected().Set(k[0])
			tt.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowRight"})
		},
		"collapse": func(tt *TreeTable, k []*TreeTableNode) {
			k[0].Expanded = true
			tt.Selected().Set(k[0])
			tt.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowLeft"})
		},
		"remove": func(tt *TreeTable, k []*TreeTableNode) { tt.Remove(k[1]) },
	}
	for name, do := range cases {
		tt, kids, s := damagedTreeTable(30)
		tt.SetBounds(Rect{W: 200, H: scaled(TreeTableHeaderHeight) + 5*tt.rowH()})
		s.got = nil
		do(tt, kids)
		if !isWhole(s.got) {
			t.Errorf("%s reported %v, want the whole widget", name, s.got)
		}
	}
}

func TestTreeTableRowRectClipsTrackAndOffscreen(t *testing.T) {
	tt, kids, s := damagedTreeTable(30)
	rh := tt.rowH()
	tt.SetBounds(Rect{W: 100, H: scaled(TreeTableHeaderHeight) + 2*rh + rh/2})
	tt.flatten()
	if r, ok := tt.rowRect(1); !ok || r.H != rh || r.W != 100-scrollbarTrack() || r.Y != scaled(TreeTableHeaderHeight)+rh {
		t.Fatalf("last whole row: %v %v", r, ok)
	}
	if _, ok := tt.rowRect(2); ok {
		t.Fatal("a row below the window has a rectangle")
	}
	s.got = nil
	tt.markNodeRow(kids[20])
	tt.markNodeRow(nil)
	if len(s.got) != 0 {
		t.Fatalf("off-screen rows reported %v", s.got)
	}
}

func TestTreeTableDamageUnhostedZeroAlloc(t *testing.T) {
	tt, kids, _ := damagedTreeTable(5)
	tt.SetDamageSink(nil)
	i := 0
	if n := testing.AllocsPerRun(100, func() {
		i++
		tt.Selected().Set(kids[i%2])
	}); n != 0 {
		t.Fatalf("an unhosted tree table allocates %v", n)
	}
	tt.SetDamageSink(discardSink{})
	tt.Selected().Set(kids[0])
	if n := testing.AllocsPerRun(100, func() {
		tt.Selected().Set(kids[1])
		tt.Selected().Set(kids[0])
	}); n != 0 {
		t.Fatalf("a hosted selection move allocates %v", n)
	}
}
