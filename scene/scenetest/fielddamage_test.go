// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"bytes"
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
	"github.com/go-widgets/toolkit/virtual"
)

type virtualInt = virtual.VirtualList[int]

// frameOf draws root once, on a cleared buffer, with nothing cached by the caller.
func frameOf(root toolkit.Widget, w, h int) []byte {
	th := toolkit.DefaultLight()
	full := scene.Rect{X: 0, Y: 0, W: w, H: h}
	root.SetBounds(full)
	buf := make([]byte, 4*w*h)
	p := painter.NewPixelPainter(buf, w, h)
	p.FillRect(full, th.Background)
	root.Draw(p, th)
	return buf
}

// assignedField runs the oracle over: nothing, an assignment that leaves the
// field as it is, the real assignment, nothing, the same value again. The
// incremental frame must equal a full repaint at every step (so the assignment
// was painted), and only the real assignment may produce damage.
//
// The oracle redraws the SAME widget, so a cache that outlives the assignment
// answers both sides alike and cannot be seen. A second widget is therefore
// built from scratch (cold caches), given the assigned value, and must draw the
// same frame as the widget that went through the whole script.
func assignedField[W toolkit.Widget](t *testing.T, mk func() W, host func(W) toolkit.Widget, w, h int, same, change func(W)) {
	t.Helper()
	x := mk()
	root := host(x)
	quiet := scenetest.SelfReportOracle(t, root, w, h, nil, []func(){func() {}, func() { same(x) }, func() { change(x) }, func() {}, func() { same(x) }})
	if quiet != 4 {
		t.Errorf("%d of 5 steps were quiet, want 4: the assignment must report, the others must not", quiet)
	}
	y := mk()
	change(y)
	if !bytes.Equal(frameOf(root, w, h), frameOf(host(y), w, h)) {
		t.Error("the widget that went through the script draws another frame than a new widget holding the same value")
	}
}

// keep returns an assignment that stores the field's current value back.
func keep[W, T any](field func(W) *T) func(W) {
	return func(x W) {
		p := field(x)
		v := *p
		*p = v
	}
}

func entryIn(e *toolkit.Entry) toolkit.Widget {
	e.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 24})
	return newBox(Rect{X: 0, Y: 0, W: 100, H: 50}, grey, e)
}

func TestEntryFieldAssignmentReportsDamage(t *testing.T) {
	entry := func(text string, mod func(*toolkit.Entry)) func() *toolkit.Entry {
		return func() *toolkit.Entry {
			e := toolkit.NewEntry(text)
			mod(e)
			return e
		}
	}
	none := func(*toolkit.Entry) {}
	focused := func(e *toolkit.Entry) { e.SetFocused(true) }
	ringed := func(e *toolkit.Entry) { e.SetFocused(true); e.FocusRingRadius = 8 }
	t.Run("Placeholder", func(t *testing.T) {
		assignedField(t, entry("", none), entryIn, 100, 50,
			keep(func(e *toolkit.Entry) *string { return &e.Placeholder }), func(e *toolkit.Entry) { e.Placeholder = "hint" })
	})
	t.Run("Mask", func(t *testing.T) {
		assignedField(t, entry("abc", none), entryIn, 100, 50,
			keep(func(e *toolkit.Entry) *rune { return &e.Mask }), func(e *toolkit.Entry) { e.Mask = '*' })
	})
	t.Run("FocusRingRadius", func(t *testing.T) {
		assignedField(t, entry("abc", focused), entryIn, 100, 50,
			keep(func(e *toolkit.Entry) *int { return &e.FocusRingRadius }), func(e *toolkit.Entry) { e.FocusRingRadius = 8 })
	})
	t.Run("FocusRingWidth", func(t *testing.T) {
		assignedField(t, entry("abc", ringed), entryIn, 100, 50,
			keep(func(e *toolkit.Entry) *int { return &e.FocusRingWidth }), func(e *toolkit.Entry) { e.FocusRingWidth = 4 })
	})
}

func listIn(l *toolkit.ListBox) toolkit.Widget {
	l.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 60})
	return newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l)
}

func TestListBoxFieldAssignmentReportsDamage(t *testing.T) {
	list := func(mod func(*toolkit.ListBox)) func() *toolkit.ListBox {
		return func() *toolkit.ListBox {
			l := toolkit.NewListBox([]string{"one", "two", "three", "four"})
			mod(l)
			return l
		}
	}
	none := func(*toolkit.ListBox) {}
	run := func(t *testing.T, mk func() *toolkit.ListBox, same, change func(*toolkit.ListBox)) {
		t.Helper()
		assignedField(t, mk, listIn, 100, 80, same, change)
	}
	items := func(l *toolkit.ListBox) *[]string { return &l.Items }
	t.Run("Items replaced", func(t *testing.T) {
		run(t, list(none), keep(items), func(l *toolkit.ListBox) { l.Items = []string{"x", "y"} })
	})
	t.Run("Items appended", func(t *testing.T) {
		run(t, list(none), func(l *toolkit.ListBox) { l.Items = l.Items[:len(l.Items)] },
			func(l *toolkit.ListBox) { l.Items = append(l.Items, "five") })
	})
	t.Run("Items emptied", func(t *testing.T) {
		run(t, list(none), keep(items), func(l *toolkit.ListBox) { l.Items = nil })
	})
	t.Run("Sections", func(t *testing.T) {
		run(t, list(none), keep(func(l *toolkit.ListBox) *[]toolkit.ListSection { return &l.Sections }),
			func(l *toolkit.ListBox) {
				l.Sections = []toolkit.ListSection{{Title: "A", Items: []string{"a1", "a2"}}}
			})
	})
	t.Run("Sections cleared", func(t *testing.T) {
		mk := func() *toolkit.ListBox {
			return toolkit.NewSectionedListBox(toolkit.ListSection{Title: "A", Items: []string{"a1", "a2"}})
		}
		run(t, mk, keep(func(l *toolkit.ListBox) *[]toolkit.ListSection { return &l.Sections }),
			func(l *toolkit.ListBox) { l.Sections = nil })
	})
	t.Run("RowHeight", func(t *testing.T) {
		run(t, list(none), keep(func(l *toolkit.ListBox) *int { return &l.RowHeight }), func(l *toolkit.ListBox) { l.RowHeight = 30 })
	})
	t.Run("MultiSelect", func(t *testing.T) {
		run(t, list(func(l *toolkit.ListBox) { l.ToggleSelect(1) }),
			keep(func(l *toolkit.ListBox) *bool { return &l.MultiSelect }), func(l *toolkit.ListBox) { l.MultiSelect = true })
	})
	t.Run("Reorderable", func(t *testing.T) {
		run(t, list(none), keep(func(l *toolkit.ListBox) *bool { return &l.Reorderable }), func(l *toolkit.ListBox) { l.Reorderable = true })
	})
	t.Run("ItemRenderer", func(t *testing.T) {
		r := func(p painter.Painter, _ *toolkit.Theme, rc toolkit.Rect, _ int, _ string, _ bool, _ toolkit.RGBA) {
			p.FillRect(rc, red)
		}
		run(t, list(none), keep(func(l *toolkit.ListBox) *func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, string, bool, toolkit.RGBA) {
			return &l.ItemRenderer
		}), func(l *toolkit.ListBox) { l.ItemRenderer = r })
	})
	t.Run("FocusRingRadius", func(t *testing.T) {
		run(t, list(func(l *toolkit.ListBox) { l.SetFocused(true) }),
			keep(func(l *toolkit.ListBox) *int { return &l.FocusRingRadius }), func(l *toolkit.ListBox) { l.FocusRingRadius = 8 })
	})
	t.Run("FocusRingWidth", func(t *testing.T) {
		run(t, list(func(l *toolkit.ListBox) { l.SetFocused(true); l.FocusRingRadius = 8 }),
			keep(func(l *toolkit.ListBox) *int { return &l.FocusRingWidth }), func(l *toolkit.ListBox) { l.FocusRingWidth = 4 })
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
	type vl = *virtualInt
	list := func(mod func(vl)) func() vl {
		return func() vl {
			l, _ := newVirtualList(seq(30))
			mod(l)
			return l
		}
	}
	none := func(vl) {}
	hostIt := func(l vl) toolkit.Widget { return newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, l) }
	run := func(t *testing.T, mk func() vl, same, change func(vl)) {
		t.Helper()
		assignedField(t, mk, hostIt, 100, 80, same, change)
	}
	key := func(i, _ int) string { return string(rune('a' + i)) }
	t.Run("Model", func(t *testing.T) {
		other := mvvm.NewObservableList(5, 9, 11)
		run(t, list(none), keep(func(l vl) **mvvm.ObservableList[int] { return &l.Model }), func(l vl) { l.Model = other })
	})
	t.Run("ScrollOffset", func(t *testing.T) {
		run(t, list(none), keep(func(l vl) *int { return &l.ScrollOffset }), func(l vl) { l.ScrollOffset = 40 })
	})
	t.Run("CacheBackground", func(t *testing.T) {
		// A row that leaves a margin shows the colour the tiles were filled with.
		inset := func(l vl) {
			l.CacheKey = key
			l.Render = func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, _ int, _ int) {
				p.FillRect(toolkit.Rect{X: r.X + 20, Y: r.Y, W: r.W - 40, H: r.H}, green)
			}
		}
		run(t, list(inset), keep(func(l vl) *toolkit.RGBA { return &l.CacheBackground }), func(l vl) { l.CacheBackground = blue })
	})
	t.Run("CacheKey", func(t *testing.T) {
		run(t, list(none), keep(func(l vl) *func(int, int) string { return &l.CacheKey }), func(l vl) { l.CacheKey = key })
	})
	t.Run("Render", func(t *testing.T) {
		// only nil <-> set is seen: replacing one func by another is the documented limit
		fill := func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, _ int, _ int) { p.FillRect(r, green) }
		run(t, list(func(l vl) { l.Render = nil }),
			keep(func(l vl) *func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) { return &l.Render }),
			func(l vl) { l.Render = fill })
	})
}

func TestVirtualGridFieldAssignmentReportsDamage(t *testing.T) {
	type vg = *virtual.VirtualGrid[int]
	// Each cell's shade depends on its index and item, and a margin is left
	// unpainted, so a moved, resized or rebound cell shows.
	shade := func(p painter.Painter, _ *toolkit.Theme, r toolkit.Rect, i int, item int) {
		p.FillRect(toolkit.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2},
			toolkit.RGB(uint8(40+i*5), uint8(item*7), 90))
	}
	grid := func(render func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int)) func() vg {
		return func() vg {
			items := make([]int, 30)
			for i := range items {
				items[i] = i
			}
			g := virtual.NewVirtualGrid(mvvm.NewObservableList(items...), toolkit.Size{W: 20, H: 20}, render)
			g.SetBounds(Rect{X: 10, Y: 10, W: 80, H: 50})
			return g
		}
	}
	hostIt := func(g vg) toolkit.Widget { return newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, g) }
	run := func(t *testing.T, mk func() vg, same, change func(vg)) {
		t.Helper()
		assignedField(t, mk, hostIt, 100, 80, same, change)
	}
	t.Run("Model", func(t *testing.T) {
		other := mvvm.NewObservableList(5, 9, 11)
		run(t, grid(shade), keep(func(g vg) **mvvm.ObservableList[int] { return &g.Model }), func(g vg) { g.Model = other })
	})
	t.Run("ScrollOffset", func(t *testing.T) {
		run(t, grid(shade), keep(func(g vg) *int { return &g.ScrollOffset }), func(g vg) { g.ScrollOffset = 33 })
	})
	t.Run("CellSize", func(t *testing.T) {
		run(t, grid(shade), keep(func(g vg) *toolkit.Size { return &g.CellSize }), func(g vg) { g.CellSize = toolkit.Size{W: 26, H: 14} })
	})
	t.Run("Render", func(t *testing.T) {
		// only nil <-> set is seen: replacing one func by another is the documented limit
		run(t, grid(nil), keep(func(g vg) *func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) { return &g.Render }),
			func(g vg) { g.Render = shade })
	})
}

// A grid rebound to another model follows that model from the next frame on,
// and no longer the one it left.
func TestVirtualGridReboundModelReportsItsChanges(t *testing.T) {
	f := newGridFixture()
	old, other := f.m, mvvm.NewObservableList(1, 2, 3)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f.g)
	quiet := scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { f.g.Model = other },
		func() { other.Append(4) },
		func() { old.Append(5) },
	})
	if quiet != 1 {
		t.Errorf("%d of 3 steps were quiet, want 1: only the abandoned model's change", quiet)
	}
}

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
