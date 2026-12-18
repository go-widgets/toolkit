// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"errors"
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

func clickAt(w toolkit.Widget, x, y int) func() {
	return func() { w.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: x, Y: y}) }
}

// A rejected edit paints the cell's error stroke; the row damage must carry it.
func TestTableRejectedEditMatchesFullRepaint(t *testing.T) {
	tb := tableOf(6)
	tb.Columns[0].Editable = true
	tb.Columns[0].Validate = func(s string) error {
		if s == "" {
			return errors.New("empty")
		}
		return nil
	}
	tb.SetBounds(Rect{X: 10, Y: 10, W: 120, H: 200})
	root := newBox(Rect{X: 0, Y: 0, W: 140, H: 220}, grey, tb)
	scenetest.SelfReportOracle(t, root, 140, 220, nil, []func(){
		func() { tb.SetFocused(true) },
		func() { tb.BeginEdit(2, 0) },
		key(tb, "Backspace", false),
		key(tb, "Backspace", false),
		key(tb, "Backspace", false),
		func() { tb.CommitEdit() }, // rejected: the error stroke appears
		func() { tb.CancelEdit() },
		func() { tb.BeginEdit(3, 0) },
		func() { tb.CommitEdit() }, // accepted
	})
}

// Folding a node with the chevron changes every row below it.
func TestTreeViewChevronMatchesFullRepaint(t *testing.T) {
	r := treeOf(6)
	tv := toolkit.NewTreeView(r)
	tv.SetBounds(Rect{X: 10, Y: 10, W: 100, H: 120})
	root := newBox(Rect{X: 0, Y: 0, W: 120, H: 140}, grey, tv)
	var steps []func()
	for _, x := range []int{3, 5, 5 + toolkit.TreeIndentW} {
		for _, y := range []int{4, 20, 36, 52} {
			steps = append(steps, clickAt(tv, x, y), clickAt(tv, x, y))
		}
	}
	scenetest.SelfReportOracle(t, root, 120, 140, nil, steps)
}

// A chevron click and the removal of a nested node change rows below them.
func TestTreeTableChevronAndNestedRemoveMatchFullRepaint(t *testing.T) {
	kids := ttOf(6)
	tt := toolkit.NewTreeTable([]toolkit.TreeTableColumn{{Title: "A", Width: 60}, {Title: "B", Width: 40}}, kids)
	tt.SetBounds(Rect{X: 10, Y: 10, W: 110, H: 130})
	root := newBox(Rect{X: 0, Y: 0, W: 130, H: 150}, grey, tt)
	var steps []func()
	for _, y := range []int{30, 50, 70, 90} {
		steps = append(steps, clickAt(tt, 5, y), clickAt(tt, 5, y))
	}
	steps = append(steps,
		func() {
			kids[1].Expanded = true
			tt.Remove(kids[1].Children[0])
		},
		func() { tt.Remove(kids[3].Children[0]) },
	)
	scenetest.SelfReportOracle(t, root, 130, 150, nil, steps)
}
