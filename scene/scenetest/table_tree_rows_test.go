// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"fmt"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

func key(w toolkit.Widget, code string, shift bool) func() {
	return func() { w.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code, Shift: shift}) }
}

func click(w toolkit.Widget, y int) func() {
	return func() { w.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: y}) }
}

func tableOf(n int) *toolkit.Table {
	rows := make([][]string, n)
	for i := range rows {
		rows[i] = []string{fmt.Sprint("a", i), fmt.Sprint("b", i)}
	}
	return toolkit.NewTable([]toolkit.TableColumn{{Title: "A", Width: 60, Sortable: true}, {Title: "B", Width: 60}}, rows)
}

// A Table's own damage repaints to the same pixels as a full repaint (#672).
func TestTableRowDamageMatchesFullRepaint(t *testing.T) {
	for _, multi := range []bool{false, true} {
		fit := tableOf(6)
		fit.MultiSelect = multi
		fit.SetBounds(Rect{X: 10, Y: 10, W: 120, H: 200})
		root := newBox(Rect{X: 0, Y: 0, W: 140, H: 220}, grey, fit)
		scenetest.SelfReportOracle(t, root, 140, 220, nil, []func(){
			func() { fit.SetFocused(true) },
			key(fit, "ArrowDown", false),
			key(fit, "ArrowDown", false),
			key(fit, "ArrowUp", false),
			key(fit, "End", false),
			key(fit, "Home", false),
			click(fit, 50),
			click(fit, 90),
			func() { fit.Selected().Set(-1) },
			func() { fit.Selected().Set(3) },
			func() { fit.ToggleRowSelect(1) },
			func() { fit.SetRowSelection(2, 4) },
			func() { fit.SelectRowRange(0, 5) },
			func() { fit.ClearRowSelection() },
			func() { fit.SetColumnWidth(0, 90) },
			click(fit, 5), // header: sort
		})

		long := tableOf(40)
		long.MultiSelect = multi
		long.SetBounds(Rect{X: 10, Y: 10, W: 120, H: 100})
		root = newBox(Rect{X: 0, Y: 0, W: 140, H: 120}, grey, long)
		scenetest.SelfReportOracle(t, root, 140, 120, nil, []func(){
			key(long, "ArrowDown", false),
			key(long, "ArrowDown", false),
			key(long, "ArrowDown", false),
			key(long, "ArrowDown", false),
			key(long, "ArrowDown", false),
			key(long, "PageDown", false),
			key(long, "End", false),
			key(long, "Home", false),
			func() { long.ScrollTo(6) },
			func() { long.Selected().Set(30) },
			func() { long.ToggleRowSelect(30) },
			func() { long.SelectAllRows() },
		})
	}
}

func treeOf(n int) *toolkit.TreeNode {
	root := &toolkit.TreeNode{Label: "root", Expanded: true}
	for i := 0; i < n; i++ {
		root.Children = append(root.Children, &toolkit.TreeNode{
			Label: fmt.Sprint("n", i), Children: []*toolkit.TreeNode{{Label: "leaf"}, {Label: "leaf2"}},
		})
	}
	return root
}

func TestTreeViewRowDamageMatchesFullRepaint(t *testing.T) {
	for _, size := range []int{6, 40} {
		r := treeOf(size)
		tv := toolkit.NewTreeView(r)
		tv.SetBounds(Rect{X: 10, Y: 10, W: 100, H: 120})
		root := newBox(Rect{X: 0, Y: 0, W: 120, H: 140}, grey, tv)
		scenetest.SelfReportOracle(t, root, 120, 140, nil, []func(){
			func() { tv.SetFocused(true) },
			key(tv, "ArrowDown", false),
			key(tv, "ArrowDown", false),
			key(tv, "ArrowRight", false),
			key(tv, "ArrowDown", false),
			key(tv, "ArrowLeft", false),
			key(tv, "ArrowUp", false),
			key(tv, "End", false),
			key(tv, "Home", false),
			click(tv, 40),
			click(tv, 70),
			func() { tv.Selected().Set(r.Children[2]) },
			func() { tv.Selected().Set(nil) },
			func() { tv.ToggleSelect(r.Children[1]) },
			func() { tv.SetSelection(r.Children[0], r.Children[3]) },
			func() { tv.ClearSelection() },
			func() { tv.SelectAll() },
			func() { tv.ScrollTo(2) },
			func() { tv.Remove(r.Children[1]) },
		})
	}
}

func ttOf(n int) []*toolkit.TreeTableNode {
	var kids []*toolkit.TreeTableNode
	for i := 0; i < n; i++ {
		kids = append(kids, &toolkit.TreeTableNode{
			Cells:    []string{fmt.Sprint("n", i), "x"},
			Children: []*toolkit.TreeTableNode{{Cells: []string{"leaf", "y"}}},
		})
	}
	return kids
}

func TestTreeTableRowDamageMatchesFullRepaint(t *testing.T) {
	for _, size := range []int{5, 40} {
		kids := ttOf(size)
		tt := toolkit.NewTreeTable([]toolkit.TreeTableColumn{{Title: "A", Width: 60}, {Title: "B", Width: 40}}, kids)
		tt.SetBounds(Rect{X: 10, Y: 10, W: 110, H: 130})
		root := newBox(Rect{X: 0, Y: 0, W: 130, H: 150}, grey, tt)
		scenetest.SelfReportOracle(t, root, 130, 150, nil, []func(){
			func() { tt.SetFocused(true) },
			key(tt, "ArrowDown", false),
			key(tt, "ArrowDown", false),
			key(tt, "ArrowRight", false),
			key(tt, "ArrowDown", false),
			key(tt, "ArrowLeft", false),
			key(tt, "ArrowUp", false),
			key(tt, "End", false),
			key(tt, "Home", false),
			click(tt, 50),
			click(tt, 80),
			func() { tt.Selected().Set(kids[2]) },
			func() { tt.Selected().Set(nil) },
			func() { tt.ScrollTo(2) },
			func() { tt.Remove(kids[1]) },
		})
	}
}

// An arrow key repaints a fraction of each widget: the two rows involved.
func TestTableTreeArrowKeyRepaintsTwoRows(t *testing.T) {
	const w, h = 200, 400
	th := toolkit.DefaultLight()
	area := func(wd toolkit.Widget, b Rect) int {
		wd.SetBounds(b)
		host := scene.NewHostRoot(wd)
		host.SetBounds(b)
		p := painter.NewPixelPainter(make([]byte, 4*w*h), w, h)
		host.RenderDamaged(p, th)
		wd.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"})
		host.RenderDamaged(p, th)
		n := 0
		wd.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"})
		for _, r := range host.RenderDamaged(p, th) {
			n += r.W * r.H
		}
		return n
	}
	b := Rect{X: 0, Y: 0, W: w, H: h}
	for name, wd := range map[string]toolkit.Widget{
		"Table":     tableOf(10),
		"TreeView":  toolkit.NewTreeView(treeOf(8)),
		"TreeTable": toolkit.NewTreeTable([]toolkit.TreeTableColumn{{Title: "A", Width: 100}}, ttOf(8)),
	} {
		got := area(wd, b)
		t.Logf("%s ArrowDown repaints %d px of %d", name, got, w*h)
		if got <= 0 || got >= w*h/2 {
			t.Errorf("%s repainted %d px, want a small fraction of %d", name, got, w*h)
		}
	}
}
