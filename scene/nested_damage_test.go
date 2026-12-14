// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

// Nested composites (go-widgets/toolkit#672): a container holding a container
// holding a self-damaging widget. Every pixel claim is checked against a full
// repaint, and no script calls Invalidate.
package scene

import (
	"reflect"
	"sort"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// nested builds root > outer > inner > leaf, three levels of groups around one
// self-reporting leaf, all in surface coordinates (a group's children carry
// absolute bounds unless a ScrollView translates them).
func nested() (root, outer, inner *group, leaf *rep) {
	leaf = newRep(Rect{X: 40, Y: 50, W: 20, H: 10}, red)
	inner = newGroup(Rect{X: 30, Y: 40, W: 60, H: 40}, toolkit.RGB(1, 2, 3), leaf)
	outer = newGroup(Rect{X: 10, Y: 20, W: 150, H: 100}, toolkit.RGB(4, 5, 6), inner)
	root = newGroup(Rect{X: 0, Y: 0, W: 200, H: 160}, grey, outer)
	return
}

func sorted(rs []Rect) []Rect {
	out := append([]Rect(nil), rs...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	return out
}

// settled renders once so the first full paint is out of the way.
func settled(t *testing.T, root toolkit.Widget) (*Scene, func() []Rect) {
	t.Helper()
	s := New(root)
	_, p := newBuf(200, 160)
	s.Render(p, th())
	return s, func() []Rect { return renderRects(s, p) }
}

func renderRects(s *Scene, p painter.Painter) []Rect {
	reg := s.Render(p, th())
	return append([]Rect(nil), reg.Rects()...)
}

func TestNestedLeafReportDamagesOnlyItsOwnRect(t *testing.T) {
	root, _, _, leaf := nested()
	_, frame := settled(t, root)

	leaf.set(blue)
	if got, want := frame(), []Rect{leaf.Bounds()}; !reflect.DeepEqual(got, want) {
		t.Fatalf("whole-widget report damaged %v, want %v", got, want)
	}
	// a partial report is in the widget's coordinates and lands at its position
	leaf.setRect(green, Rect{X: 2, Y: 3, W: 4, H: 5})
	if got, want := frame(), []Rect{{X: 42, Y: 53, W: 4, H: 5}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("partial report damaged %v, want %v", got, want)
	}
	if got := frame(); len(got) != 0 {
		t.Fatalf("report was not consumed: %v", got)
	}
}

// A real Entry and TextView at the bottom of the nesting: whatever they report is
// inside their own bounds, and nothing outside them is touched.
func TestNestedEntryAndTextViewDamageStaysInsideThem(t *testing.T) {
	e := toolkit.NewEntry("")
	e.SetBounds(Rect{X: 40, Y: 50, W: 100, H: 20})
	tv := toolkit.NewTextView("")
	tv.SetBounds(Rect{X: 40, Y: 80, W: 100, H: 30})
	inner := newGroup(Rect{X: 30, Y: 40, W: 120, H: 80}, toolkit.RGB(1, 2, 3), e, tv)
	outer := newGroup(Rect{X: 10, Y: 20, W: 160, H: 120}, toolkit.RGB(4, 5, 6), inner)
	root := newGroup(Rect{X: 0, Y: 0, W: 200, H: 160}, grey, outer)
	_, frame := settled(t, root)

	if got := frame(); len(got) != 0 {
		t.Fatalf("idle nested tree damaged %v", got)
	}
	e.SetText("hello")
	got := frame()
	if len(got) == 0 {
		t.Fatalf("Entry.SetText reported no damage through two containers")
	}
	for _, r := range got {
		if !contains(e.Bounds(), r) {
			t.Fatalf("Entry damage %v escapes the Entry %v (all: %v)", r, e.Bounds(), got)
		}
	}
	tv.SetText("x")
	got = frame()
	if len(got) == 0 {
		t.Fatalf("TextView.SetText reported no damage through two containers")
	}
	for _, r := range got {
		if !contains(tv.Bounds(), r) {
			t.Fatalf("TextView damage %v escapes the TextView %v (all: %v)", r, tv.Bounds(), got)
		}
	}
}

// nestedScrolls: root > outer ScrollView (200x100, content 200x600) > content
// group > inner ScrollView at content (0,300) 150x80 (content 150x400, scrolled
// 30) > inner content > leaf. Two levels translate the leaf's reports.
func nestedScrolls(outerDY, innerDY int) (root *group, outer, inner *toolkit.ScrollView, leaf *rep) {
	leaf = newRep(Rect{X: 10, Y: 330, W: 20, H: 10}, red)
	innerContent := newGroup(Rect{X: 0, Y: 300, W: 150, H: 400}, toolkit.RGBA{}, leaf)
	inner = toolkit.NewScrollView(innerContent)
	inner.SetBounds(Rect{X: 0, Y: 300, W: 150, H: 80})
	inner.SetContentSize(150, 400)
	outerContent := newGroup(Rect{X: 0, Y: 0, W: 200, H: 600}, toolkit.RGBA{}, inner)
	outer = toolkit.NewScrollView(outerContent)
	outer.SetBounds(Rect{X: 0, Y: 0, W: 200, H: 100})
	outer.SetContentSize(200, 600)
	outer.OffsetY().Set(outerDY)
	inner.OffsetY().Set(innerDY)
	root = newGroup(Rect{X: 0, Y: 0, W: 200, H: 160}, grey, outer)
	return
}

func TestNestedScrollViewsTranslateThroughEveryLevel(t *testing.T) {
	root, outer, inner, leaf := nestedScrolls(260, 20)
	_, frame := settled(t, root)
	odx, ody := outer.ChildOffset()
	idx, idy := inner.ChildOffset()
	if ody != -260 || idy != -20 || odx != 0 || idx != 0 {
		t.Fatalf("setup: offsets outer (%d,%d) inner (%d,%d)", odx, ody, idx, idy)
	}

	// leaf at inner-content y=330, minus inner scroll 20, minus outer scroll 260
	want := Rect{X: 10, Y: 330 - 20 - 260, W: 20, H: 10}
	leaf.set(blue)
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("damage = %v, want %v (translated through both ScrollViews)", got, want)
	}
	leaf.setRect(green, Rect{X: 1, Y: 2, W: 3, H: 4})
	want = Rect{X: 11, Y: 52, W: 3, H: 4}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("partial damage = %v, want %v", got, want)
	}
}

func TestNestedScrollViewsClipAtEachLevel(t *testing.T) {
	// inner scrolled so the leaf is out of the inner viewport: no damage, even
	// though the outer view would show that spot
	root, _, _, leaf := nestedScrolls(260, 60)
	_, frame := settled(t, root)
	leaf.set(blue)
	if got := frame(); len(got) != 0 {
		t.Fatalf("leaf outside the inner viewport damaged %v", got)
	}
	// outer scrolled so the whole inner view is out of sight
	root, _, _, leaf = nestedScrolls(0, 20)
	_, frame = settled(t, root)
	leaf.set(blue)
	if got := frame(); len(got) != 0 {
		t.Fatalf("leaf outside the outer viewport damaged %v", got)
	}
}

func TestIdleNestedTreesDamageNothing(t *testing.T) {
	root, _, _, _ := nested()
	_, frame := settled(t, root)
	for i := 0; i < 3; i++ {
		if got := frame(); len(got) != 0 {
			t.Fatalf("idle nested groups damaged %v (frame %d)", got, i)
		}
	}
	root2, _, _, _ := nestedScrolls(260, 20)
	_, frame2 := settled(t, root2)
	for i := 0; i < 3; i++ {
		if got := frame2(); len(got) != 0 {
			t.Fatalf("idle nested ScrollViews damaged %v (frame %d)", got, i)
		}
	}
}

// pixelsMatch renders damaged-only through host and compares with a full repaint.
func nestedHost(t *testing.T, root *group) (frame func() []Rect, same func() bool) {
	t.Helper()
	host := NewHostRoot(root)
	full := Rect{X: 0, Y: 0, W: 200, H: 160}
	host.SetBounds(full)
	bufA, pa := newBuf(200, 160)
	bufB, pb := newBuf(200, 160)
	host.RenderDamaged(pa, th())
	frame = func() []Rect { return append([]Rect(nil), host.RenderDamaged(pa, th())...) }
	same = func() bool {
		fullRepaint(bufB, pb, root, full, th())
		return fnv1a(bufA) == fnv1a(bufB)
	}
	return
}

func TestRemovingAnInnerCompositeDamagesItsBoundsAndLeavesNothing(t *testing.T) {
	root, outer, inner, leaf := nested()
	s, _ := settled(t, root)
	_, p := newBuf(200, 160)
	leafNode := s.index[leaf]
	if len(s.index) != 4 {
		t.Fatalf("index = %d, want 4", len(s.index))
	}

	outer.kids = nil
	got := renderRects(s, p)
	if want := []Rect{inner.Bounds()}; !reflect.DeepEqual(got, want) {
		t.Fatalf("damage after removing the inner composite = %v, want %v", got, want)
	}
	if len(s.index) != 2 {
		t.Fatalf("index = %d after removal, want 2 (stale entries)", len(s.index))
	}
	if leaf.DamageSink() != nil {
		t.Fatalf("removed leaf still has a sink")
	}
	leaf.set(blue)
	leafNode.Damage(Rect{})
	if got := renderRects(s, p); len(got) != 0 {
		t.Fatalf("detached leaf damaged %v", got)
	}
}

// The same removal through a host: the damaged-only frame equals a full repaint.
func TestRemovingAnInnerCompositeLeavesNoStalePixels(t *testing.T) {
	root, outer, inner, _ := nested()
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}
	outer.kids = nil
	if got, want := frame(), []Rect{inner.Bounds()}; !reflect.DeepEqual(got, want) {
		t.Fatalf("damage = %v, want %v", got, want)
	}
	if !same() {
		t.Fatalf("removing the inner composite left stale pixels")
	}
}

func TestMovingAnInnerCompositeDamagesOldAndNew(t *testing.T) {
	root, outer, inner, leaf := nested()
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}

	old := inner.Bounds()
	inner.SetBounds(Rect{X: 90, Y: 70, W: 60, H: 40})
	leaf.SetBounds(Rect{X: 100, Y: 80, W: 20, H: 10})
	got := frame()
	want := sorted([]Rect{old, inner.Bounds()})
	if !reflect.DeepEqual(sorted(got), want) {
		t.Fatalf("damage after moving = %v, want the old and new bounds %v", got, want)
	}
	if !same() {
		t.Fatalf("moving the inner composite left stale pixels")
	}
	if got := frame(); len(got) != 0 {
		t.Fatalf("second frame after the move damaged %v", got)
	}

	// the leaf now reports at its NEW position, and only there
	leaf.set(blue)
	if got, want := frame(), []Rect{leaf.Bounds()}; !reflect.DeepEqual(got, want) {
		t.Fatalf("report after the move damaged %v, want %v", got, want)
	}
	if !same() {
		t.Fatalf("report after the move left stale pixels")
	}
	_ = outer
}

// Moving the inner composite to another container in the same frame keeps its
// sink: remove() must not detach a subtree another container has claimed.
func TestReparentingAnInnerCompositeKeepsItsSinks(t *testing.T) {
	root, outer, inner, leaf := nested()
	other := newGroup(Rect{X: 0, Y: 130, W: 200, H: 30}, toolkit.RGB(7, 8, 9))
	root.kids = []toolkit.Widget{outer, other}
	s, _ := settled(t, root)
	_, p := newBuf(200, 160)

	outer.kids = nil
	other.kids = []toolkit.Widget{inner}
	inner.SetBounds(Rect{X: 30, Y: 130, W: 60, H: 30})
	leaf.SetBounds(Rect{X: 40, Y: 135, W: 20, H: 10})
	s.Render(p, th())
	if leaf.DamageSink() == nil {
		t.Fatalf("reparenting detached the leaf's sink")
	}
	if len(s.index) != 5 {
		t.Fatalf("index = %d after reparenting, want 5", len(s.index))
	}
	leaf.set(blue)
	if got, want := renderRects(s, p), []Rect{leaf.Bounds()}; !reflect.DeepEqual(got, want) {
		t.Fatalf("report after reparenting damaged %v, want %v", got, want)
	}
}
