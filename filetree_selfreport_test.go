// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit_test

import (
	"fmt"
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

func selfReportEntries() []toolkit.FileEntry {
	entries := []toolkit.FileEntry{{Path: "d/x"}, {Path: "e/y"}, {Path: "a"}, {Path: "b"}}
	for i := range 40 {
		entries = append(entries, toolkit.FileEntry{Path: fmt.Sprintf("f%02d", i)})
	}
	return entries
}

type fileTreeDriver struct{ f *toolkit.FileTree }

func (d fileTreeDriver) key(code string) func() {
	return func() { d.f.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
}

func (d fileTreeDriver) char(code string) func() {
	return func() { d.f.OnEvent(toolkit.Event{Kind: toolkit.EventChar, Code: code}) }
}

func (d fileTreeDriver) at(kind toolkit.EventKind, x, y int) func() {
	return func() { d.f.OnEvent(toolkit.Event{Kind: kind, X: x, Y: y, Code: "n"}) }
}

func (d fileTreeDriver) click(y int) func() {
	return func() {
		d.at(toolkit.EventClick, 40, y)()
		d.at(toolkit.EventMouseUp, 40, y)()
	}
}

// A hosted FileTree reports what a change of its selection repaints, however
// the selection moves (toolkit#730).
func TestFileTreeSelectionSelfReport(t *testing.T) {
	f := toolkit.NewFileTree(selfReportEntries())
	d := fileTreeDriver{f}
	quiet := scenetest.SelfReportOracle(t, f, 200, 160, nil, []func(){
		func() { f.Selected().Set("b") },
		d.click(4),  // the folder d, open from the start, closes
		d.click(30), // the row under it
		d.key("ArrowDown"),
		d.key("End"),
		d.key("Home"),
		func() { f.Selected().Set("f30") },
		func() { f.Reveal("d/x") },
		func() { f.Selected().Set("") },
	})
	if quiet != 0 {
		t.Errorf("%d steps reported nothing", quiet)
	}
}

// The rest of what a FileTree shows is reported too: folders opening by key,
// the footer, the context menu, the drop outline, new entries and marks.
func TestFileTreeStateSelfReport(t *testing.T) {
	f := toolkit.NewFileTree(selfReportEntries())
	d := fileTreeDriver{f}
	scenetest.SelfReportOracle(t, f, 200, 160, nil, []func(){
		d.key("Home"),
		d.key("Enter"), // d, open from the start, closes
		d.key("Enter"), // d opens again
		d.key("ArrowRight"),
		d.key("ArrowLeft"),
		d.char("*"), // every folder at this level is opened
		d.key("Delete"),
		d.key("Escape"),
		func() { f.AskDelete("a") },
		f.Dismiss,
		func() { f.Context(40, 4) },
		d.at(toolkit.EventMouseMove, 60, 20),
		d.key("Escape"),
		func() { f.BeginRename("a") },
		d.char("/"),
		d.key("Escape"),
		d.at(toolkit.EventDragMove, 40, 4),
		d.at(toolkit.EventDragMove, 40, 100),
		d.at(toolkit.EventDragLeave, 0, 0),
		d.at(toolkit.EventClick, 40, 60),
		d.at(toolkit.EventMouseDrag, 40, 4),
		d.at(toolkit.EventMouseUp, 40, 4),
		func() { f.Entries().Set([]toolkit.FileEntry{{Path: "z"}}) },
		func() { f.Marks().Set(map[string]toolkit.FileStatus{"z": toolkit.FileModified}) },
		func() { f.SetFocused(true) },
		func() { f.SetFocused(true) },
		func() { f.SetFocused(false) },
	})
}

type countSink struct{ n int }

func (s *countSink) Damage(toolkit.Rect) { s.n++ }

// Focus is recorded and reported once per change: the focus ring is drawn by
// the FileTree itself.
func TestFileTreeFocusReportsOnce(t *testing.T) {
	f := toolkit.NewFileTree(selfReportEntries())
	f.SetBounds(toolkit.Rect{W: 200, H: 160})
	s := &countSink{}
	f.SetDamageSink(s)
	for _, step := range []struct {
		focused bool
		reports int
	}{{true, 1}, {true, 0}, {false, 1}, {false, 0}} {
		s.n = 0
		f.SetFocused(step.focused)
		if f.Focused() != step.focused || s.n != step.reports {
			t.Fatalf("SetFocused(%v): focused %v, %d reports, want %d", step.focused, f.Focused(), s.n, step.reports)
		}
	}
}

// Reveal and "*" open closed folders, which moves every row below them.
func TestFileTreeOpeningFoldersSelfReport(t *testing.T) {
	f := toolkit.NewFileTree(selfReportEntries())
	d := fileTreeDriver{f}
	quiet := scenetest.SelfReportOracle(t, f, 200, 160, nil, []func(){
		d.click(4), // the folders start open: d closes
		func() { f.Reveal("d/x") },
		d.click(4), // d closes again
		func() { f.Selected().Set("a") },
		d.char("*"), // every sibling of a opens, d included
	})
	if quiet != 0 {
		t.Fatalf("%d steps reached the scene with no damage", quiet)
	}
}

// A host may select a path under a folder the tree does not hold.
func TestFileTreeExpandSiblingsOfAnUnknownFolder(t *testing.T) {
	f := toolkit.NewFileTree(selfReportEntries())
	f.SetBounds(toolkit.Rect{W: 200, H: 160})
	f.Selected().Set("ghost/x")
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("opening the siblings of a path the tree does not hold panicked: %v", p)
		}
	}()
	fileTreeDriver{f}.char("*")()
}
