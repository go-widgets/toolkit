// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// twoLevels lists one folder and one file under every key.
type twoLevels struct{}

func (twoLevels) Children(key string) ([]toolkit.ColumnNode, bool) {
	return []toolkit.ColumnNode{{Key: key + "/d", Name: "dir", Container: true}, {Key: key + "/f", Name: "file"}}, true
}

func (twoLevels) Preview(node toolkit.ColumnNode) []string { return []string{node.Key} }

// Opening a folder adds a column, picking a file adds the preview pane and
// SetRoot drops both: each changes pixels outside the clicked list's row, so
// the browser itself has to report them.
func TestColumnBrowserReportsItsColumns(t *testing.T) {
	cv := toolkit.NewColumnBrowser(twoLevels{})
	cv.SetRoot("r")
	cv.SetBounds(Rect{X: 0, Y: 0, W: 400, H: 200})
	root := newBox(Rect{X: 0, Y: 0, W: 400, H: 200}, grey, cv)
	click := func(x, y int) func() {
		return func() { cv.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: x, Y: y}) }
	}
	quiet := scenetest.SelfReportOracle(t, root, 400, 200, nil, []func(){
		click(10, 5),                   // open the folder: a second column
		click(cv.ColumnWidth+10, 25),   // pick a file: the preview pane
		func() { cv.SetRoot("other") }, // back to one column
	})
	if quiet != 0 {
		t.Fatalf("%d steps reached the scene with no damage", quiet)
	}
}
