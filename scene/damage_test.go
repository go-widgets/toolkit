// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

// Tests for self-reported damage (go-widgets/toolkit#662, PR 1): the Node sink,
// attach/detach, the two reconcile defects (index leak, unpainted new widget)
// and the scrolled-container coordinate mapping. Every pixel claim goes through
// the oracle, whose scripts never call Invalidate.
package scene

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// rep is a test-only widget that reports its own damage: it fills its bounds
// with col, and set/setRect change that and say so through the embedded Damager.
type rep struct {
	toolkit.Base
	toolkit.Damager
	col toolkit.RGBA
}

func newRep(r Rect, col toolkit.RGBA) *rep {
	w := &rep{col: col}
	w.SetBounds(r)
	return w
}

func (w *rep) Draw(p painter.Painter, _ *toolkit.Theme) { p.FillRect(w.Bounds(), w.col) }

func (w *rep) set(c toolkit.RGBA) { w.col = c; w.MarkDirty() }

// setRect recolours the widget and reports only r (in widget coordinates).
func (w *rep) setRect(c toolkit.RGBA, r Rect) { w.col = c; w.MarkDirtyRect(r) }

var _ toolkit.DamageReporter = (*rep)(nil)

// ---------------------------------------------------------------------------
// the oracle: scripts never call Invalidate
// ---------------------------------------------------------------------------

// defect (b): a node added by reconcile was never painted.
func TestAddedWidgetIsDamagedOnCreation(t *testing.T) {
	a := newCell(Rect{X: 0, Y: 0, W: 10, H: 10}, red)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, a)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	n := newCell(Rect{X: 40, Y: 30, W: 20, H: 10}, blue)
	root.kids = append(root.kids, n)
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 1 || got[0] != n.Bounds() {
		t.Fatalf("damage after adding a widget = %v, want exactly %v", got, n.Bounds())
	}
	if n.draws != 1 {
		t.Fatalf("new widget drawn %d times, want 1", n.draws)
	}
}

func TestRemovedWidgetVacatedRectIsDamaged(t *testing.T) {
	a := newCell(Rect{X: 0, Y: 0, W: 10, H: 10}, red)
	b := newCell(Rect{X: 40, Y: 30, W: 20, H: 10}, blue)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, a, b)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	root.kids = []toolkit.Widget{a}
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 1 || got[0] != b.Bounds() {
		t.Fatalf("damage after removing a widget = %v, want exactly %v", got, b.Bounds())
	}
}

// ---------------------------------------------------------------------------
// defect (a): reconcile never deleted a removed widget from s.index
// ---------------------------------------------------------------------------

func TestRemovedSubtreeLeavesIndexAndDetaches(t *testing.T) {
	leaf := newRep(Rect{X: 5, Y: 5, W: 10, H: 10}, red)
	mid := newGroup(Rect{X: 0, Y: 0, W: 50, H: 50}, toolkit.RGBA{}, leaf)
	keep := newRep(Rect{X: 60, Y: 5, W: 10, H: 10}, blue)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, mid, keep)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())
	if len(s.index) != 4 {
		t.Fatalf("index holds %d widgets, want 4", len(s.index))
	}
	leafNode := s.index[leaf]

	root.kids = []toolkit.Widget{keep}
	s.Render(p, th())
	if len(s.index) != 2 {
		t.Fatalf("index holds %d widgets after removing a subtree, want 2 (leak)", len(s.index))
	}
	if _, ok := s.index[leaf]; ok {
		t.Fatalf("removed leaf still indexed")
	}
	if _, ok := s.index[mid]; ok {
		t.Fatalf("removed container still indexed")
	}
	// The sink was detached: the removed widget reports into nothing, and the
	// node it used to be (still held here) records nothing either.
	leaf.set(blue)
	leafNode.Damage(Rect{})
	if reg := s.Render(p, th()); len(reg.Rects()) != 0 {
		t.Fatalf("a detached widget damaged the scene: %v", reg.Rects())
	}
	// Invalidating a removed widget is a no-op, as for any widget not in the tree.
	s.Invalidate(leaf)
	if reg := s.Render(p, th()); len(reg.Rects()) != 0 {
		t.Fatalf("Invalidate of a removed widget damaged the scene: %v", reg.Rects())
	}
}

func TestWidgetReportedThenRemovedBeforeRender(t *testing.T) {
	leaf := newRep(Rect{X: 5, Y: 5, W: 10, H: 10}, red)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, leaf)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	leaf.set(blue)  // queued on the dirty list...
	root.kids = nil // ...then removed before the frame
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 1 || got[0] != leaf.Bounds() {
		t.Fatalf("damage = %v, want only the vacated %v", got, leaf.Bounds())
	}
	if len(s.dirtyNodes) != 0 {
		t.Fatalf("dirty list not drained")
	}
}

func TestWidgetMovedBetweenParentsKeepsItsNode(t *testing.T) {
	w := newRep(Rect{X: 5, Y: 5, W: 10, H: 10}, red)
	first := newGroup(Rect{X: 0, Y: 0, W: 50, H: 80}, toolkit.RGBA{}, w)
	second := newGroup(Rect{X: 50, Y: 0, W: 50, H: 80}, toolkit.RGBA{})
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, first, second)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())
	node := s.index[w]

	// The NEW parent is reconciled after the old one here (first, then second):
	// the old one drops w, the new one adopts it as a fresh node.
	first.kids, second.kids = nil, []toolkit.Widget{w}
	s.Render(p, th())
	if s.index[w] == nil {
		t.Fatalf("moved widget lost from the index")
	}
	w.set(blue)
	if reg := s.Render(p, th()); len(reg.Rects()) != 1 {
		t.Fatalf("moved widget no longer reports: %v", reg.Rects())
	}

	// Reverse order: the NEW parent (first) is reconciled BEFORE the old one
	// (second), claims the node, and the old parent must not delete it.
	node = s.index[w]
	second.kids, first.kids = nil, []toolkit.Widget{w}
	s.Render(p, th())
	if s.index[w] != node {
		t.Fatalf("a widget claimed by another container was removed from the index")
	}
	w.set(red)
	if reg := s.Render(p, th()); len(reg.Rects()) != 1 {
		t.Fatalf("moved widget stopped reporting: %v", reg.Rects())
	}

	// A container removed together with a child that moved elsewhere in the same
	// sync leaves that child alone.
	holder := newGroup(Rect{X: 0, Y: 0, W: 20, H: 20}, toolkit.RGBA{}, w)
	first.kids = []toolkit.Widget{holder}
	s.Render(p, th())
	node = s.index[w]
	first.kids, second.kids = nil, []toolkit.Widget{w}
	root.kids = []toolkit.Widget{second, first}
	s.Render(p, th())
	if s.index[w] == nil {
		t.Fatalf("child of a removed container lost although it moved")
	}
	_ = node
}

// ---------------------------------------------------------------------------
// the sink
// ---------------------------------------------------------------------------

func TestNodeIsTheWidgetsSink(t *testing.T) {
	w := newRep(Rect{X: 20, Y: 10, W: 30, H: 30}, red)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	n := s.index[w]
	if n.Dirty() {
		t.Fatalf("node dirty before any report")
	}
	w.set(blue)
	if !n.Dirty() || !s.Root().Dirty() {
		t.Fatalf("a report must mark the node and its ancestors dirty")
	}
	if len(s.damage.Rects()) != 0 {
		t.Fatalf("a report painted/damaged at report time: %v", s.damage.Rects())
	}
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 1 || got[0] != w.Bounds() {
		t.Fatalf("whole-widget report damaged %v, want %v", got, w.Bounds())
	}
	if n.Dirty() {
		t.Fatalf("dirty flag not cleared by Render")
	}
}

func TestPartialReportIsTranslatedClampedAndCoalesced(t *testing.T) {
	w := newRep(Rect{X: 20, Y: 10, W: 30, H: 30}, red)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	cases := []struct {
		name string
		do   func()
		want []Rect
	}{
		{"inside", func() { w.MarkDirtyRect(Rect{X: 2, Y: 3, W: 4, H: 5}) }, []Rect{{X: 22, Y: 13, W: 4, H: 5}}},
		{"clamped", func() { w.MarkDirtyRect(Rect{X: 25, Y: 25, W: 40, H: 40}) }, []Rect{{X: 45, Y: 35, W: 5, H: 5}}},
		{"outside", func() { w.MarkDirtyRect(Rect{X: 60, Y: 60, W: 4, H: 4}) }, nil},
		{"empty ignored", func() { w.MarkDirtyRect(Rect{X: 3, Y: 3, W: 0, H: 4}) }, nil},
		{"negative ignored", func() { w.MarkDirtyRect(Rect{X: 3, Y: 3, W: -2, H: 4}) }, nil},
		{"zero is whole", func() { w.MarkDirtyRect(Rect{}) }, []Rect{w.Bounds()}},
		{"coalesced", func() {
			w.MarkDirtyRect(Rect{X: 0, Y: 0, W: 2, H: 2})
			w.MarkDirtyRect(Rect{X: 8, Y: 8, W: 2, H: 2})
		}, []Rect{{X: 20, Y: 10, W: 10, H: 10}}},
		{"partial then whole", func() {
			w.MarkDirtyRect(Rect{X: 0, Y: 0, W: 2, H: 2})
			w.MarkDirty()
		}, []Rect{w.Bounds()}},
	}
	for _, c := range cases {
		c.do()
		reg := s.Render(p, th())
		got := reg.Rects()
		if len(got) != len(c.want) || (len(got) == 1 && got[0] != c.want[0]) {
			t.Errorf("%s: damage = %v, want %v", c.name, got, c.want)
		}
		if len(s.dirtyNodes) != 0 {
			t.Errorf("%s: dirty list not drained", c.name)
		}
	}
}

// An empty report records nothing at all: no queue entry, no dirty flag.
func TestEmptyReportIsNotRecorded(t *testing.T) {
	w := newRep(Rect{X: 20, Y: 10, W: 30, H: 30}, red)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	n := s.index[w]
	w.MarkDirtyRect(Rect{X: 3, Y: 3, W: 0, H: 4})
	w.MarkDirtyRect(Rect{X: 3, Y: 3, W: 4, H: -1})
	if n.Dirty() || n.queued || len(s.dirtyNodes) != 0 {
		t.Fatalf("an empty report was recorded: dirty=%v queued=%v queue=%d", n.Dirty(), n.queued, len(s.dirtyNodes))
	}
}

func TestSelfReportOnMovedWidgetDamagesOldAndNew(t *testing.T) {
	w := newRep(Rect{X: 10, Y: 10, W: 10, H: 10}, red)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	s := New(root)
	_, p := newBuf(100, 80)
	s.Render(p, th())

	w.SetBounds(Rect{X: 60, Y: 40, W: 10, H: 10})
	w.MarkDirty()
	reg := s.Render(p, th())
	got := reg.Rects()
	if len(got) != 2 {
		t.Fatalf("damage = %v, want the old and the new rectangle", got)
	}
}

func TestSteadyStateSelfReportZeroAlloc(t *testing.T) {
	const W, H = 200, 200
	a := newRep(Rect{X: 10, Y: 10, W: 60, H: 60}, red)
	b := newRep(Rect{X: 100, Y: 100, W: 60, H: 60}, green)
	root := newGroup(Rect{X: 0, Y: 0, W: W, H: H}, grey, a, b)
	s := New(root)
	_, p := newBuf(W, H)
	theme := th()
	s.Render(p, theme)
	a.set(blue) // warm up the dirty list's backing array
	b.setRect(blue, Rect{X: 1, Y: 1, W: 5, H: 5})
	s.Render(p, theme)

	toggle := true
	got := testing.AllocsPerRun(200, func() {
		toggle = !toggle
		if toggle {
			a.set(red)
			b.setRect(red, Rect{X: 1, Y: 1, W: 5, H: 5})
		} else {
			a.set(green)
			b.setRect(green, Rect{X: 1, Y: 1, W: 5, H: 5})
		}
		s.Render(p, theme)
	})
	if got != 0 {
		t.Fatalf("steady-state MarkDirty+Render allocated %.1f objs/op, want 0", got)
	}
}

// ---------------------------------------------------------------------------
// coordinate mapping through a scrolled ScrollView (the issue's claim (c))
// ---------------------------------------------------------------------------

// scrolledView builds a 100x100 ScrollView over a 100x400 content group holding
// a red cell at content y=300 and scrolls it 250 down: the cell is PAINTED at
// y=50 although its Bounds() say y=300.
func scrolledView() (*group, *toolkit.ScrollView, *cell, *rep) {
	c := newCell(Rect{X: 10, Y: 300, W: 40, H: 40}, red)
	r := newRep(Rect{X: 60, Y: 320, W: 20, H: 20}, green)
	content := newGroup(Rect{X: 0, Y: 0, W: 100, H: 400}, toolkit.RGBA{}, c, r)
	sv := toolkit.NewScrollView(content)
	sv.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 100})
	content.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 400})
	sv.SetContentSize(100, 400)
	sv.OffsetY().Set(250)
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 100}, grey, sv)
	return root, sv, c, r
}

func TestInvalidateInsideScrolledScrollViewDamagesPaintedPosition(t *testing.T) {
	root, _, c, _ := scrolledView()
	host := NewHostRoot(root)
	full := Rect{X: 0, Y: 0, W: 100, H: 100}
	host.SetBounds(full)
	bufA, pa := newBuf(100, 100)
	bufB, pb := newBuf(100, 100)
	host.RenderDamaged(pa, th())
	fullRepaint(bufB, pb, root, full, th())
	if fnv1a(bufA) != fnv1a(bufB) {
		t.Fatalf("initial frame differs")
	}

	c.col = blue
	host.Invalidate(c)
	got := host.RenderDamaged(pa, th())
	want := Rect{X: 10, Y: 50, W: 40, H: 40}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("damage = %v, want the PAINTED rectangle %v", got, want)
	}
	fullRepaint(bufB, pb, root, full, th())
	if fnv1a(bufA) != fnv1a(bufB) {
		t.Fatalf("Invalidate inside a scrolled ScrollView left stale pixels")
	}
}

func TestReportScrolledOutOfViewIsEmpty(t *testing.T) {
	root, sv, c, _ := scrolledView()
	s := New(root)
	_, p := newBuf(100, 100)
	s.Render(p, th())
	sv.OffsetY().Set(0) // the cell (content y=300) is now far below the 100px view
	s.Invalidate(c)
	s.Render(p, th()) // consume
	s.Invalidate(c)
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 0 {
		t.Fatalf("a widget scrolled out of view damaged %v", got)
	}
}
