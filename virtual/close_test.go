// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// modelRev is 0 for a nil model, without dereferencing it, and the model's own
// Revision otherwise. It comes first in this file so that, were the nil check
// lost, this assertion fails before a closed nil-model test panics the binary.
func TestVirtualListModelRev(t *testing.T) {
	v := &VirtualList[int]{}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("modelRev of a nil model panicked: %v", r)
			}
		}()
		if got := v.modelRev(); got != 0 {
			t.Fatalf("modelRev of a nil model = %d, want 0", got)
		}
	}()
	m := mvvm.NewObservableList(1, 2)
	m.Append(3)
	m.RemoveAt(0)
	v.Model = m
	if got := v.modelRev(); got != 2 {
		t.Fatalf("modelRev after two changes = %d, want 2", got)
	}
}

// A closed list's ensure builds the index when it has none, and rebuilds it when
// the model changed or was replaced: the index it leaves always describes the
// current model. It reads the index directly and recovers a panic, so a lost
// rebuild condition fails here by an assertion before a later read crashes.
func TestVirtualListClosedEnsureIndexMatchesModel(t *testing.T) {
	v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
		func(int) int { return 10 }, nil)
	v.Close()
	check := func(step string, wantN, wantTotal int) {
		t.Helper()
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%s: ensure panicked: %v", step, r)
				}
			}()
			v.ensure()
		}()
		if v.idx == nil {
			t.Fatalf("%s: a closed ensure left no index", step)
		}
		if v.idx.n != wantN || v.idx.total != wantTotal {
			t.Fatalf("%s: index n=%d total=%d, want n=%d total=%d",
				step, v.idx.n, v.idx.total, wantN, wantTotal)
		}
	}
	check("first read", 50, 500)
	v.Model.Append(0)
	check("after Append", 51, 510)
	v.Model = mvvm.NewObservableList(make([]int, 7)...)
	check("after a new model", 7, 70)
}

// After Close, no call subscribes again, not even after a Model is assigned:
// the model must keep no reference to a closed list.
func TestVirtualListCloseIsFinal(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(v *VirtualList[int])
	}{
		{"Draw", func(v *VirtualList[int]) { v.Draw(&recPainter{}, theme()) }},
		{"ScrollTo", func(v *VirtualList[int]) { v.ScrollTo(30) }},
		{"ScrollBy", func(v *VirtualList[int]) { v.ScrollBy(10) }},
		{"ScrollByRows", func(v *VirtualList[int]) { v.ScrollByRows(1) }},
		{"SetBounds", func(v *VirtualList[int]) { v.SetBounds(toolkit.Rect{W: 40, H: 60}) }},
		{"VisibleRange", func(v *VirtualList[int]) { v.VisibleRange() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
				func(int) int { return 10 }, nil)
			v.SetBounds(toolkit.Rect{W: 40, H: 100})
			v.Close()
			nm := mvvm.NewObservableList(make([]int, 50)...)
			v.Model = nm
			tc.call(v)
			if v.unsub != nil || v.subscribed != nil {
				t.Fatalf("%s subscribed a closed list again", tc.name)
			}
			off := v.ScrollOffset
			insertTop(nm, 3)
			if v.ScrollOffset != off {
				t.Fatalf("a closed list heard its model: offset %d → %d", off, v.ScrollOffset)
			}
		})
	}
}

// A closed list hears no removal, so it must not draw rows the model no longer
// has: Draw reads every visible item, and a stale index would ask for one past
// the end.
func TestVirtualListClosedDrawsAShrunkModel(t *testing.T) {
	m := mvvm.NewObservableList(make([]int, 50)...)
	drawn := 0
	v := NewVirtualList(m, func(int) int { return 10 },
		func(_ painter.Painter, _ *toolkit.Theme, _ toolkit.Rect, i int, _ int) {
			if i >= m.Len() {
				t.Fatalf("drew row %d of a %d-item model", i, m.Len())
			}
			drawn++
		})
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Draw(&recPainter{}, theme())
	v.Close()
	for m.Len() > 3 {
		m.RemoveAt(m.Len() - 1)
	}
	drawn = 0
	v.Draw(&recPainter{}, theme())
	if drawn != 3 {
		t.Fatalf("drew %d rows of a 3-item model, want 3", drawn)
	}
	if first, count := v.VisibleRange(); first != 0 || count != 3 {
		t.Fatalf("VisibleRange = %d, %d, want 0, 3", first, count)
	}
}

// closedReads runs every read that goes through ensure once.
func closedReads(v *VirtualList[int]) {
	v.Draw(&recPainter{}, theme())
	v.VisibleRange()
	v.RowRect(3)
	v.MarkRowDirty(3)
	v.ScrollBy(5)
	v.ScrollTo(0)
	v.ScrollByRows(1)
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
}

// A closed list whose model does not change keeps its height index: no read
// calls RowHeight again, however many there are.
func TestVirtualListClosedIdleKeepsTheIndex(t *testing.T) {
	calls := 0
	v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
		func(int) int { calls++; return 10 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Close()
	calls = 0
	for range 3 {
		closedReads(v)
	}
	if calls != 0 {
		t.Fatalf("reads of an idle closed list called RowHeight %d times, want 0", calls)
	}
}

// An idle closed list's reads allocate nothing, as an open list's do.
func TestVirtualListClosedIdleReadsAllocateNothing(t *testing.T) {
	v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
		func(i int) int { return 10 + i%3 }, nil)
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Close()
	v.VisibleRange()
	if a := testing.AllocsPerRun(100, func() {
		v.VisibleRange()
		v.RowRect(7)
		v.ScrollBy(1)
	}); a != 0 {
		t.Fatalf("idle closed reads allocate %v times per run, want 0", a)
	}
}

// Each change to the model, and only the first read after it, rebuilds the
// index once: one RowHeight call per row of the changed model.
func TestVirtualListClosedRebuildsOncePerChange(t *testing.T) {
	m := mvvm.NewObservableList(make([]int, 50)...)
	calls := 0
	v := NewVirtualList(m, func(int) int { calls++; return 10 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Close()
	for _, tc := range []struct {
		name   string
		change func()
		n      int
	}{
		{"Append", func() { m.Append(1) }, 51},
		{"RemoveAt", func() { m.RemoveAt(0) }, 50},
		{"Set", func() { m.Set(2, 9) }, 50},
		{"Move", func() { m.Move(0, 4) }, 50},
		{"Clear", func() { m.Clear() }, 0},
	} {
		tc.change()
		calls = 0
		closedReads(v)
		closedReads(v)
		if calls != tc.n {
			t.Fatalf("after %s, reads called RowHeight %d times, want %d (one rebuild)", tc.name, calls, tc.n)
		}
		if got := v.idx.n; got != m.Len() {
			t.Fatalf("after %s the index has %d rows, the model %d", tc.name, got, m.Len())
		}
	}
}

// A Model assigned after Close, or before Close with no read between, is a
// different list: the next read builds the index from it.
func TestVirtualListClosedFollowsAReassignedModel(t *testing.T) {
	for _, before := range []bool{false, true} {
		v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
			func(int) int { return 10 }, nil)
		v.SetBounds(toolkit.Rect{W: 40, H: 100})
		nm := mvvm.NewObservableList(make([]int, 4)...)
		if before {
			v.Model = nm
			v.Close()
		} else {
			v.Close()
			v.Model = nm
		}
		if first, count := v.VisibleRange(); first != 0 || count != 4 {
			t.Fatalf("before=%v: VisibleRange = %d, %d, want 0, 4", before, first, count)
		}
		v.Model = nil
		if first, count := v.VisibleRange(); first != 0 || count != 0 {
			t.Fatalf("before=%v: VisibleRange over a nil model = %d, %d, want 0, 0", before, first, count)
		}
	}
}

// A list closed before any model was set builds its index from the first
// Model it is given.
func TestVirtualListClosedWithNoModel(t *testing.T) {
	v := NewVirtualList[int](nil, func(int) int { return 10 }, nil)
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Close()
	v.Model = mvvm.NewObservableList(make([]int, 2)...)
	if first, count := v.VisibleRange(); first != 0 || count != 2 {
		t.Fatalf("VisibleRange = %d, %d, want 0, 2", first, count)
	}
}

// On a closed list, as on an open one, InvalidateHeights re-reads RowHeight
// after state other than the model changed, and later reads keep the result.
func TestVirtualListClosedInvalidateHeights(t *testing.T) {
	h := 10
	v := NewVirtualList(mvvm.NewObservableList(make([]int, 50)...),
		func(int) int { return h }, nil)
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Close()
	h = 20
	v.InvalidateHeights()
	v.Close() // a second Close changes nothing
	if r, _ := v.RowRect(1); r.Y != 20 || r.H != 20 {
		t.Fatalf("RowRect(1) = %+v after InvalidateHeights, want Y 20 H 20", r)
	}
	if first, count := v.VisibleRange(); first != 0 || count != 5 {
		t.Fatalf("VisibleRange = %d, %d, want 0, 5", first, count)
	}
}

// A list closed by another subscriber while the model is notifying a change,
// before its own onChange ran, still rebuilds from the changed model on its next
// read: Close stamps nothing, so the index it keeps is dated from before the
// change. Subscribers are called in no fixed order, so the closer runs before
// the list's onChange in some rounds and after it in others; both must hold.
func TestVirtualListClosedDuringEmit(t *testing.T) {
	for round := range 64 {
		m := mvvm.NewObservableList(make([]int, 50)...)
		var v *VirtualList[int]
		unsub := m.Subscribe(func(ev mvvm.ListEvent[int]) {
			if ev.Kind == mvvm.ListReset {
				v.Close()
			}
		})
		v = NewVirtualList(m, func(int) int { return 10 },
			func(_ painter.Painter, _ *toolkit.Theme, _ toolkit.Rect, i int, _ int) {
				if i >= m.Len() {
					t.Fatalf("round %d: drew row %d of a %d-item model", round, i, m.Len())
				}
			})
		v.SetBounds(toolkit.Rect{W: 40, H: 100})
		v.Draw(&recPainter{}, theme())
		m.Clear()
		unsub()
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("round %d: Draw after a Close during the change panicked: %v", round, r)
				}
			}()
			v.Draw(&recPainter{}, theme())
		}()
		if v.idx.n != 0 {
			t.Fatalf("round %d: the index has %d rows, the model 0", round, v.idx.n)
		}
	}
}

// The one-row shortcut of onChange keeps the index and dates it from the new
// Revision, so a list closed after it does not rebuild on its next read.
func TestVirtualListReplaceShortcutKeepsTheIndexAfterClose(t *testing.T) {
	m := mvvm.NewObservableList(make([]int, 50)...)
	calls := 0
	v := NewVirtualList(m, func(int) int { calls++; return 10 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	v.SetBounds(toolkit.Rect{W: 40, H: 100})
	v.Draw(&recPainter{}, theme())
	m.Set(3, 7)
	v.Close()
	calls = 0
	v.Draw(&recPainter{}, theme())
	if calls != 0 {
		t.Fatalf("a closed list rebuilt after a same-height Set: RowHeight called %d times, want 0", calls)
	}
}

// A change made by another subscriber inside an outer change reaches the list
// before the outer one. If that subscriber then closes the list, the outer change
// never reaches it, so the one-row shortcut must not date the index from the
// Revision it sees: the next read has to rebuild and read row 9's new height.
// Subscribers are called in no fixed order, so the rounds cover both orders.
func TestVirtualListClosedAfterANestedReplace(t *testing.T) {
	for round := range 64 {
		m := mvvm.NewObservableList(make([]int, 10)...)
		var v *VirtualList[int]
		unsub := m.Subscribe(func(ev mvvm.ListEvent[int]) {
			if ev.Kind == mvvm.ListReplace && ev.Index == 9 {
				m.Set(0, 0) // row 0 keeps its height: the shortcut path
				v.Close()
			}
		})
		v = NewVirtualList(m, func(i int) int { return 10 + m.At(i) },
			func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
		v.SetBounds(toolkit.Rect{W: 40, H: 100})
		v.Draw(&recPainter{}, theme())
		m.Set(9, 100)
		unsub()
		v.ensure()
		if v.idx.n != 10 || v.idx.total != 200 {
			t.Fatalf("round %d: closed index n=%d total=%d, want n=10 total=200 (rev %d, builtRev %d)",
				round, v.idx.n, v.idx.total, m.Revision(), v.builtRev)
		}
	}
}

// After Close, no call subscribes the grid again, not even after a Model is
// assigned.
func TestVirtualGridCloseIsFinal(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(g *VirtualGrid[int])
	}{
		{"Draw", func(g *VirtualGrid[int]) { g.Draw(&recPainter{}, theme()) }},
		{"ScrollTo", func(g *VirtualGrid[int]) { g.ScrollTo(100) }},
		{"ScrollBy", func(g *VirtualGrid[int]) { g.ScrollBy(20) }},
		{"ScrollByRows", func(g *VirtualGrid[int]) { g.ScrollByRows(1) }},
		{"SetBounds", func(g *VirtualGrid[int]) { g.SetBounds(toolkit.Rect{W: 80, H: 40}) }},
		{"CheckFields", func(g *VirtualGrid[int]) { g.CheckFields() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, old := anchorGrid(40)
			g.Close()
			nm := mvvm.NewObservableList(make([]int, 40)...)
			g.Model = nm
			tc.call(g)
			if g.unsub != nil || g.subscribed != nil {
				t.Fatalf("%s subscribed a closed grid again", tc.name)
			}
			off := g.ScrollOffset
			insertTop(nm, 4)
			insertTop(old, 4)
			if g.ScrollOffset != off {
				t.Fatalf("a closed grid heard a model: offset %d → %d", off, g.ScrollOffset)
			}
		})
	}
}
