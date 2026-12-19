// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
	"github.com/go-widgets/toolkit/virtual"
)

// assignedField runs the oracle over: nothing, an assignment that leaves the
// field as it is, the real assignment, nothing, the same value again. The
// incremental frame must equal a full repaint at every step (so the assignment
// was painted), and only the real assignment may produce damage.
func assignedField(t *testing.T, root toolkit.Widget, w, h int, same, change func()) {
	t.Helper()
	quiet := scenetest.SelfReportOracle(t, root, w, h, nil, []func(){func() {}, same, change, func() {}, same})
	if quiet != 4 {
		t.Errorf("%d of 5 steps were quiet, want 4: the assignment must report, the others must not", quiet)
	}
}

// keep returns an assignment that stores the field's current value back.
func keep[T any](p *T) func() {
	return func() {
		v := *p
		*p = v
	}
}

func entryIn(e *toolkit.Entry) toolkit.Widget {
	e.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 24})
	return newBox(Rect{X: 0, Y: 0, W: 100, H: 50}, grey, e)
}

func TestEntryFieldAssignmentReportsDamage(t *testing.T) {
	t.Run("Placeholder", func(t *testing.T) {
		e := toolkit.NewEntry("")
		assignedField(t, entryIn(e), 100, 50, keep(&e.Placeholder), func() { e.Placeholder = "hint" })
	})
	t.Run("Mask", func(t *testing.T) {
		e := toolkit.NewEntry("abc")
		assignedField(t, entryIn(e), 100, 50, keep(&e.Mask), func() { e.Mask = '*' })
	})
	t.Run("FocusRingRadius", func(t *testing.T) {
		e := toolkit.NewEntry("abc")
		e.SetFocused(true)
		assignedField(t, entryIn(e), 100, 50, keep(&e.FocusRingRadius), func() { e.FocusRingRadius = 8 })
	})
	t.Run("FocusRingWidth", func(t *testing.T) {
		e := toolkit.NewEntry("abc")
		e.SetFocused(true)
		e.FocusRingRadius = 8
		assignedField(t, entryIn(e), 100, 50, keep(&e.FocusRingWidth), func() { e.FocusRingWidth = 4 })
	})
}

func listIn(l *toolkit.ListBox) toolkit.Widget {
	l.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 60})
	return newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l)
}

func TestListBoxFieldAssignmentReportsDamage(t *testing.T) {
	items := func() []string { return []string{"one", "two", "three", "four"} }
	t.Run("Items replaced", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		assignedField(t, listIn(l), 100, 80, keep(&l.Items), func() { l.Items = []string{"x", "y"} })
	})
	t.Run("Items appended", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		assignedField(t, listIn(l), 100, 80, func() { l.Items = l.Items[:len(l.Items)] }, func() { l.Items = append(l.Items, "five") })
	})
	t.Run("Items emptied", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		assignedField(t, listIn(l), 100, 80, keep(&l.Items), func() { l.Items = nil })
	})
	t.Run("Sections", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		secs := []toolkit.ListSection{{Title: "A", Items: []string{"a1", "a2"}}}
		assignedField(t, listIn(l), 100, 80, keep(&l.Sections), func() { l.Sections = secs })
	})
	t.Run("Sections cleared", func(t *testing.T) {
		l := toolkit.NewSectionedListBox(toolkit.ListSection{Title: "A", Items: []string{"a1", "a2"}})
		assignedField(t, listIn(l), 100, 80, keep(&l.Sections), func() { l.Sections = nil })
	})
	t.Run("RowHeight", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		assignedField(t, listIn(l), 100, 80, keep(&l.RowHeight), func() { l.RowHeight = 30 })
	})
	t.Run("MultiSelect", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		l.ToggleSelect(1)
		assignedField(t, listIn(l), 100, 80, keep(&l.MultiSelect), func() { l.MultiSelect = true })
	})
	t.Run("Reorderable", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		assignedField(t, listIn(l), 100, 80, keep(&l.Reorderable), func() { l.Reorderable = true })
	})
	t.Run("ItemRenderer", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		r := func(p painter.Painter, _ *toolkit.Theme, rc toolkit.Rect, _ int, _ string, _ bool, _ toolkit.RGBA) {
			p.FillRect(rc, red)
		}
		assignedField(t, listIn(l), 100, 80, keep(&l.ItemRenderer), func() { l.ItemRenderer = r })
	})
	t.Run("FocusRingRadius", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		l.SetFocused(true)
		assignedField(t, listIn(l), 100, 80, keep(&l.FocusRingRadius), func() { l.FocusRingRadius = 8 })
	})
	t.Run("FocusRingWidth", func(t *testing.T) {
		l := toolkit.NewListBox(items())
		l.SetFocused(true)
		l.FocusRingRadius = 8
		assignedField(t, listIn(l), 100, 80, keep(&l.FocusRingWidth), func() { l.FocusRingWidth = 4 })
	})
}

func TestVirtualListFieldAssignmentReportsDamage(t *testing.T) {
	seq := func(n int) []int {
		s := make([]int, n)
		for i := range s {
			s[i] = i
		}
		return s
	}
	t.Run("Model", func(t *testing.T) {
		l, _ := newVirtualList(seq(30))
		other := mvvm.NewObservableList(5, 9, 11)
		assignedField(t, newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l), 100, 80,
			keep(&l.Model), func() { l.Model = other })
	})
	t.Run("ScrollOffset", func(t *testing.T) {
		l, _ := newVirtualList(seq(30))
		assignedField(t, newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l), 100, 80,
			keep(&l.ScrollOffset), func() { l.ScrollOffset = 40 })
	})
	t.Run("CacheBackground", func(t *testing.T) {
		l, _ := newVirtualList(seq(30))
		l.CacheKey = func(i, _ int) string { return string(rune('a' + i)) }
		assignedField(t, newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l), 100, 80,
			keep(&l.CacheBackground), func() { l.CacheBackground = blue })
	})
	t.Run("CacheKey", func(t *testing.T) {
		l, _ := newVirtualList(seq(30))
		assignedField(t, newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l), 100, 80,
			keep(&l.CacheKey), func() { l.CacheKey = func(i, _ int) string { return string(rune('a' + i)) } })
	})
	t.Run("Render", func(t *testing.T) {
		l, _ := newVirtualList(seq(30))
		l.Render = nil // only nil <-> set is seen: replacing one func by another is the documented limit
		fill := func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, _ int, _ int) { p.FillRect(r, green) }
		assignedField(t, newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l), 100, 80,
			keep(&l.Render), func() { l.Render = fill })
	})
}

var _ = virtual.DefaultRowHeight

// A widget that leaves a scene, is changed while away and joins another scene
// (or the same one again), or is created with its fields already set, is painted
// correctly in every case.
func TestFieldAssignmentAcrossHosting(t *testing.T) {
	e := toolkit.NewEntry("abc")
	e.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 24})
	fresh := toolkit.NewEntry("new")
	fresh.Placeholder = "set before hosting"
	fresh.SetBounds(Rect{X: 10, Y: 40, W: 80, H: 24})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, e)
	scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { e.Placeholder = "hosted" },
		func() { root.kids = nil },                      // detached
		func() { e.Placeholder = "while detached" },     // nobody listens
		func() { root.kids = []toolkit.Widget{e} },      // re-hosted
		func() { e.Mask = '*' },                         // reports again
		func() { root.kids = append(root.kids, fresh) }, // fresh, fields already set
		func() { fresh.Mask = '#' },
	})
}

func TestFieldAssignmentAfterMovingToAnotherScene(t *testing.T) {
	th := toolkit.DefaultLight()
	buf := make([]byte, 4*100*50)
	p := painter.NewPixelPainter(buf, 100, 50)
	e := toolkit.NewEntry("")
	e.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 24})
	rootA := newBox(Rect{X: 0, Y: 0, W: 100, H: 50}, grey, e)
	a := scene.New(rootA)
	a.Render(p, th)

	rootB := newBox(Rect{X: 0, Y: 0, W: 100, H: 50}, grey)
	b := scene.New(rootB)
	b.Render(p, th)
	rootB.kids = []toolkit.Widget{e} // e now belongs to B too
	b.Render(p, th)
	rootA.kids = nil // and leaves A: A must not detach B's sink
	a.Render(p, th)

	e.Placeholder = "moved"
	if got := b.Render(p, th); len(got.Rects()) == 0 {
		t.Error("the new host did not see the assignment")
	}
	if got := a.Render(p, th); len(got.Rects()) != 0 {
		t.Errorf("the old host reported %v for a widget it no longer holds", got.Rects())
	}
}

// pollCount is a widget that counts CheckFields calls.
type pollCount struct {
	toolkit.Base
	n int
}

func (w *pollCount) CheckFields()                         { w.n++ }
func (w *pollCount) Draw(painter.Painter, *toolkit.Theme) {}

// pollReporter is a pollCount that also reports its own damage.
type pollReporter struct {
	pollCount
	toolkit.Damager
}

// The scene polls a hosted self-reporter once per frame, and only a
// self-reporter: a FieldChecker that cannot report has nothing to say.
func TestSceneChecksFieldsOncePerFrame(t *testing.T) {
	th := toolkit.DefaultLight()
	buf := make([]byte, 4*100*50)
	p := painter.NewPixelPainter(buf, 100, 50)
	rep, mute := &pollReporter{}, &pollCount{}
	rep.SetBounds(Rect{X: 0, Y: 0, W: 10, H: 10})
	mute.SetBounds(Rect{X: 20, Y: 0, W: 10, H: 10})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 50}, grey, rep, mute)
	s := scene.New(root)
	if rep.n != 1 {
		t.Fatalf("New polled %d times, want 1", rep.n)
	}
	s.Render(p, th)
	s.Render(p, th)
	if rep.n != 3 {
		t.Errorf("after 2 more frames the reporter was polled %d times, want 3", rep.n)
	}
	if mute.n != 0 {
		t.Errorf("a widget that cannot report was polled %d times", mute.n)
	}
}

// An idle frame over many hosted ListBox and Entry widgets allocates nothing,
// and neither does the frame that repaints an assigned field once warm.
func TestIdleRenderWithFieldCheckersZeroAlloc(t *testing.T) {
	root, kids := manyWidgets(20)
	s := scene.New(root)
	buf := make([]byte, 4*400*400)
	p := painter.NewPixelPainter(buf, 400, 400)
	th := toolkit.DefaultLight()
	s.Render(p, th)
	if got := testing.AllocsPerRun(100, func() { s.Render(p, th) }); got != 0 {
		t.Errorf("idle Render allocated %v times", got)
	}
	e := kids[0].(*toolkit.Entry)
	hint := [2]string{"one", "two"}
	i := 0
	s.Render(p, th)
	allocs := testing.AllocsPerRun(100, func() {
		i ^= 1
		e.Placeholder = hint[i]
		s.Render(p, th)
	})
	// Entry.Draw itself allocates (it converts the text to runes); the check and
	// the damage bookkeeping must add nothing, so compare with the same edit
	// made through a MarkDirty.
	base := testing.AllocsPerRun(100, func() {
		i ^= 1
		e.Placeholder = hint[i]
		e.MarkDirty()
		s.Render(p, th)
	})
	if allocs > base {
		t.Errorf("assigning a field allocated %v, a MarkDirty edit %v", allocs, base)
	}
}

// manyWidgets builds n ListBox/Entry pairs on a grid.
func manyWidgets(n int) (toolkit.Widget, []toolkit.Widget) {
	var kids []toolkit.Widget
	for i := 0; i < n; i++ {
		e := toolkit.NewEntry("text")
		e.SetBounds(Rect{X: 5, Y: 5 + i*19, W: 90, H: 18})
		l := toolkit.NewListBox([]string{"a", "b", "c"})
		l.SetBounds(Rect{X: 105, Y: 5 + i*19, W: 90, H: 18})
		kids = append(kids, e, l)
	}
	return newBox(Rect{X: 0, Y: 0, W: 400, H: 400}, grey, kids...), kids
}
