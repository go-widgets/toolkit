// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scene

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// offsetBox paints its children shifted by dy, like a scrolled container.
type offsetBox struct {
	toolkit.Base
	kids []toolkit.Widget
	dy   int
}

func (g *offsetBox) Children() []toolkit.Widget           { return g.kids }
func (g *offsetBox) ChildOffset() (int, int)              { return 0, g.dy }
func (g *offsetBox) Draw(painter.Painter, *toolkit.Theme) {}

// A widget that reports itself and is removed in the same frame must damage
// only its vacated rectangle, mapped through its old ancestors. This pins the
// invariant flushReports relies on: remove clears full and pending, so a node
// removed since it reported adds an empty rectangle, never its unmapped bounds
// (a removed node no longer has a parent to map through). Reviewer A of #663
// found it by mutation.
func TestReportThenRemoveSameFrameDamagesOnlyTheMappedVacatedRect(t *testing.T) {
	w := newRep(Rect{X: 10, Y: 250, W: 20, H: 20}, red)
	sc := &offsetBox{kids: []toolkit.Widget{w}, dy: -200}
	sc.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 400})
	s := New(sc)
	_, p := newBuf(100, 400)
	s.Render(p, th())
	w.set(blue)   // reports the whole widget
	sc.kids = nil // and leaves before the next frame
	reg := s.Render(p, th())
	got := reg.Rects()
	want := Rect{X: 10, Y: 50, W: 20, H: 20}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("damage = %v, want only the mapped vacated rectangle %v", got, want)
	}
}

// Same with a partial report, which takes the other branch of flushReports.
func TestPartialReportThenRemoveSameFrame(t *testing.T) {
	w := newRep(Rect{X: 10, Y: 250, W: 20, H: 20}, red)
	sc := &offsetBox{kids: []toolkit.Widget{w}, dy: -200}
	sc.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 400})
	s := New(sc)
	_, p := newBuf(100, 400)
	s.Render(p, th())
	w.MarkDirtyRect(Rect{X: 2, Y: 2, W: 4, H: 4})
	sc.kids = nil
	reg := s.Render(p, th())
	got := reg.Rects()
	want := Rect{X: 10, Y: 50, W: 20, H: 20}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("damage = %v, want only %v", got, want)
	}
}
