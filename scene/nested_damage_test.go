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
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}

	if got := frame(); len(got) != 0 {
		t.Fatalf("idle nested tree damaged %v", got)
	}
	// The contract: damage is non-empty, inside the widget, and the pixels match
	// a full repaint. Today both widgets mark their whole bounds dirty; that is an
	// upper bound, not the contract, so a narrower correct fix must stay green.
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
	if !same() {
		t.Fatalf("Entry.SetText left stale pixels")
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
	if !same() {
		t.Fatalf("TextView.SetText left stale pixels")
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

// nestedHost renders damaged-only frames through a host; same() compares the
// damaged-only buffer with a full repaint of the tree.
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
	if got := renderRects(s, p); len(got) != 0 {
		t.Fatalf("detached leaf damaged %v", got)
	}
	// a stale Node handle held from before the removal must not report either
	if leafNode.s != nil {
		t.Fatalf("removed leaf's node still belongs to the scene")
	}
	leafNode.Damage(Rect{})
	if got := renderRects(s, p); len(got) != 0 {
		t.Fatalf("stale node of the removed leaf damaged %v", got)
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
	root, _, inner, leaf := nested()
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
}

// Moving the inner composite to another container in the same frame keeps its
// sink: remove() must not detach a subtree another container has claimed.
//
// Two sibling orders matter: with the old parent first it is reconciled first
// and drops the child before the new parent claims it; with the new parent
// first the new parent claims it while the old parent still lists it, so the
// old parent's claim check (oc.parent == n) is what protects the subtree.
func TestReparentingAnInnerCompositeKeepsItsSinks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		newFirst bool
	}{{"old parent first", false}, {"new parent first", true}} {
		t.Run(tc.name, func(t *testing.T) {
			root, outer, inner, leaf := nested()
			other := newGroup(Rect{X: 0, Y: 130, W: 200, H: 30}, toolkit.RGB(7, 8, 9))
			if tc.newFirst {
				root.kids = []toolkit.Widget{other, outer}
			} else {
				root.kids = []toolkit.Widget{outer, other}
			}
			s, _ := settled(t, root)
			_, p := newBuf(200, 160)

			old := inner.Bounds()
			outer.kids = nil
			other.kids = []toolkit.Widget{inner}
			inner.SetBounds(Rect{X: 30, Y: 130, W: 60, H: 30})
			leaf.SetBounds(Rect{X: 40, Y: 135, W: 20, H: 10})
			got := renderRects(s, p)
			if want := sorted([]Rect{old, inner.Bounds()}); !reflect.DeepEqual(sorted(got), want) {
				t.Fatalf("damage after reparenting = %v, want old and new bounds %v", got, want)
			}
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
		})
	}
}

func findParentGroup(g *group, w toolkit.Widget) *group {
	for _, c := range g.Children() {
		if c == w {
			return g
		}
		if sub, ok := c.(*group); ok {
			if p := findParentGroup(sub, w); p != nil {
				return p
			}
		}
		if sv, ok := c.(*toolkit.ScrollView); ok {
			for _, k := range sv.Children() {
				if sub, ok := k.(*group); ok {
					if p := findParentGroup(sub, w); p != nil {
						return p
					}
				}
			}
		}
	}
	return nil
}

// A leaf moved out of two scrolled ScrollViews into a plain container of the
// same frame: the "moved from another container" branch of reconcile must
// damage the leaf's OLD on-screen spot (translated through both scrolls), or
// its pixels stay behind.
func TestMovingALeafOutOfNestedScrollViewsLeavesNoStalePixels(t *testing.T) {
	for _, tc := range []struct {
		name     string
		newFirst bool
	}{{"old parent first", false}, {"new parent first", true}} {
		t.Run(tc.name, func(t *testing.T) {
			root, outer, _, leaf := nestedScrolls(260, 20)
			frame, same := nestedHost(t, root)
			if !same() {
				t.Fatalf("initial frame differs")
			}
			ic := findParentGroup(root, leaf)
			if ic == nil {
				t.Fatalf("leaf parent not found")
			}
			ic.kids = nil
			leaf.SetBounds(Rect{X: 120, Y: 130, W: 20, H: 10})
			if tc.newFirst {
				root.kids = []toolkit.Widget{leaf, outer}
			} else {
				root.kids = []toolkit.Widget{outer, leaf}
			}
			got := frame()
			if len(got) == 0 {
				t.Fatalf("moving the leaf out damaged nothing")
			}
			if !same() {
				t.Fatalf("leaf moved out of two ScrollViews left stale pixels (damage %v)", got)
			}
		})
	}
}

// B: a clip that cuts the leaf partway at the inner viewport edge.
func TestNestedScrollViewsPartialClipAtInnerViewportEdge(t *testing.T) {
	root, _, _, leaf := nestedScrolls(260, 35)
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}
	leaf.set(blue)
	want := Rect{X: 10, Y: 40, W: 20, H: 5}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("damage = %v, want %v clipped by the inner viewport", got, want)
	}
	if !same() {
		t.Fatalf("partial clip at the inner edge left stale pixels")
	}
}

// ChildClip excludes the scrollbar gutter, so the outer viewport edge is y=90.
func TestNestedScrollViewsPartialClipAtOuterViewportEdge(t *testing.T) {
	root, _, _, leaf := nestedScrolls(245, 0)
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}
	leaf.set(blue)
	want := Rect{X: 10, Y: 85, W: 20, H: 5}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("damage = %v, want %v clipped by the outer viewport", got, want)
	}
	if !same() {
		t.Fatalf("partial clip at the outer edge left stale pixels")
	}
	leaf.setRect(green, Rect{X: 2, Y: 3, W: 4, H: 5})
	want = Rect{X: 12, Y: 88, W: 4, H: 2}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("partial report = %v, want %v", got, want)
	}
}

func TestNestedScrollViewsPixelsAcrossAnInnerScroll(t *testing.T) {
	root, _, inner, leaf := nestedScrolls(260, 20)
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}
	leaf.set(blue)
	frame()
	if !same() {
		t.Fatalf("report left stale pixels")
	}
	inner.OffsetY().Set(25)
	frame()
	if !same() {
		t.Fatalf("inner scroll left stale pixels")
	}
	leaf.set(green)
	want := Rect{X: 10, Y: 45, W: 20, H: 10}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("damage after the inner scroll = %v, want %v", got, want)
	}
	if !same() {
		t.Fatalf("report after the inner scroll left stale pixels")
	}
}

func TestThreeNestedScrollViewLevels(t *testing.T) {
	leaf := newRep(Rect{X: 5, Y: 520, W: 20, H: 10}, red)
	c3 := newGroup(Rect{X: 0, Y: 500, W: 100, H: 300}, toolkit.RGBA{}, leaf)
	sv3 := toolkit.NewScrollView(c3)
	sv3.SetBounds(Rect{X: 0, Y: 500, W: 100, H: 50})
	sv3.SetContentSize(100, 300)
	c2 := newGroup(Rect{X: 0, Y: 300, W: 150, H: 400}, toolkit.RGBA{}, sv3)
	sv2 := toolkit.NewScrollView(c2)
	sv2.SetBounds(Rect{X: 0, Y: 300, W: 150, H: 80})
	sv2.SetContentSize(150, 400)
	c1 := newGroup(Rect{X: 0, Y: 0, W: 200, H: 600}, toolkit.RGBA{}, sv2)
	sv1 := toolkit.NewScrollView(c1)
	sv1.SetBounds(Rect{X: 0, Y: 0, W: 200, H: 100})
	sv1.SetContentSize(200, 600)
	sv1.OffsetY().Set(260)
	sv2.OffsetY().Set(190)
	sv3.OffsetY().Set(10)
	root := newGroup(Rect{X: 0, Y: 0, W: 200, H: 160}, grey, sv1)
	frame, same := nestedHost(t, root)
	if !same() {
		t.Fatalf("initial frame differs")
	}

	leaf.set(blue)
	want := Rect{X: 5, Y: 520 - 10 - 190 - 260, W: 20, H: 10}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("damage = %v, want %v translated through three levels", got, want)
	}
	if !same() {
		t.Fatalf("report left stale pixels")
	}
	sv3.OffsetY().Set(25)
	frame()
	if !same() {
		t.Fatalf("innermost scroll left stale pixels")
	}
	leaf.set(green)
	want = Rect{X: 5, Y: 50, W: 20, H: 5}
	if got := frame(); !reflect.DeepEqual(got, []Rect{want}) {
		t.Fatalf("damage after the innermost scroll = %v, want %v", got, want)
	}
	if !same() {
		t.Fatalf("report after the innermost scroll left stale pixels")
	}
	for i := 0; i < 3; i++ {
		if got := frame(); len(got) != 0 {
			t.Fatalf("idle frame %d damaged %v", i, got)
		}
	}
}
