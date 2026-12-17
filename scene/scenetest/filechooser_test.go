// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// A FileChooser is one scene node; its path entry is a private field, not a
// node. Typing in it must still reach the scene's damage for the frame, through
// the composite's OffsetSink, so the incremental frame equals a full repaint
// with nothing calling Scene.Invalidate.
func TestFileChooserForwardsChildDamageToScene(t *testing.T) {
	root0 := &toolkit.TreeNode{Label: "root"}
	fc := toolkit.NewFileChooser(root0, func(*toolkit.TreeNode) []string { return []string{"a.txt", "b.txt"} })
	fc.SetBounds(Rect{X: 10, Y: 10, W: 400, H: 300})
	root := newBox(Rect{X: 0, Y: 0, W: 420, H: 320}, grey, fc)
	pathY := 300 - toolkit.FileChooserButtonStripH - toolkit.FileChooserPathH/2
	quiet := scenetest.SelfReportOracle(t, root, 420, 320, nil, []func(){
		func() { fc.OnEvent(toolkit.Event{Kind: toolkit.EventClick, X: 20, Y: pathY}) },
		func() { fc.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "x", X: 20, Y: pathY}) },
		func() { fc.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: "yz", X: 20, Y: pathY}) },
		func() { fc.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Backspace", X: 20, Y: pathY}) },
	})
	if got := fc.Path(); got == "" {
		t.Fatalf("the events did not reach the path entry (Path=%q)", got)
	}
	if quiet != 0 {
		t.Fatalf("%d steps reached the scene with no damage", quiet)
	}
}
