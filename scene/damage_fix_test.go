// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scene

import (
	"math"
	"testing"

	"github.com/go-widgets/toolkit"
)

// A widget moved from scene 1 to scene 2 keeps scene 2's sink when scene 1
// later drops it: remove detaches only the sink it installed.
func TestMoveBetweenScenesKeepsTheNewSink(t *testing.T) {
	w := newRep(Rect{X: 10, Y: 10, W: 20, H: 20}, red)
	g1 := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	g2 := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey)
	s1, s2 := New(g1), New(g2)
	_, p1 := newBuf(100, 80)
	_, p2 := newBuf(100, 80)
	s1.Render(p1, th())
	s2.Render(p2, th())
	g1.kids, g2.kids = nil, []toolkit.Widget{w}
	s2.Render(p2, th()) // scene 2 takes the widget first
	s1.Render(p1, th()) // scene 1 drops it afterwards
	if w.DamageSink() != toolkit.DamageSink(s2.index[w]) {
		t.Fatalf("scene 1 detached scene 2's sink: %v", w.DamageSink())
	}
	w.set(blue)
	if reg := s2.Render(p2, th()); len(reg.Rects()) == 0 {
		t.Fatal("a widget hosted in scene 2 no longer reports")
	}
}

// A late report from a widget that left the scene records nothing.
func TestLateReportOnRemovedNodeRecordsNothing(t *testing.T) {
	w := newRep(Rect{X: 10, Y: 10, W: 20, H: 20}, red)
	g := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	s := New(g)
	_, p := newBuf(100, 80)
	s.Render(p, th())
	n := s.index[w]
	g.kids = nil
	s.Render(p, th())
	if w.DamageSink() != nil {
		t.Fatalf("a removed widget keeps its sink: %v", w.DamageSink())
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("a late report on a removed node panicked: %v", r)
			}
		}()
		n.Damage(Rect{}) // a stale holder of the node reports
		n.Damage(Rect{X: 1, Y: 1, W: 2, H: 2})
	}()
	if n.queued || n.full || len(s.dirtyNodes) != 0 {
		t.Fatalf("late report recorded: queued=%v full=%v dirtyNodes=%d", n.queued, n.full, len(s.dirtyNodes))
	}
}

// A report followed by the removal of the widget in the same frame damages the
// vacated rectangle once, not a second time through the stale report.
func TestReportThenRemoveDamagesTheVacatedAreaOnce(t *testing.T) {
	w := newRep(Rect{X: 40, Y: 30, W: 20, H: 20}, red)
	g := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, w)
	s := New(g)
	_, p := newBuf(100, 80)
	s.Render(p, th())
	w.MarkDirtyRect(Rect{X: 2, Y: 2, W: 3, H: 3})
	w.MarkDirty()
	g.kids = nil
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 1 || got[0] != (Rect{X: 40, Y: 30, W: 20, H: 20}) {
		t.Fatalf("damage = %v, want only the vacated rectangle", got)
	}
}

// Reports far outside any surface must not overflow the arithmetic and drop an
// earlier valid report.
func TestExtremeReportsKeepTheValidOne(t *testing.T) {
	w := newRep(Rect{X: 5, Y: 5, W: 10, H: 10}, red)
	g := newGroup(Rect{X: 0, Y: 0, W: 50, H: 50}, grey, w)
	s := New(g)
	_, p := newBuf(50, 50)
	s.Render(p, th())
	w.MarkDirtyRect(Rect{X: 1, Y: 1, W: 2, H: 2})
	w.MarkDirtyRect(Rect{X: math.MinInt / 2, Y: 0, W: 1, H: 1})
	w.MarkDirtyRect(Rect{X: math.MaxInt / 2, Y: 0, W: 10, H: 1})
	w.MarkDirtyRect(Rect{X: 0, Y: math.MaxInt - 3, W: 1, H: 100}) // Y+H overflows
	w.MarkDirtyRect(Rect{X: math.MaxInt - 3, Y: 0, W: 100, H: 1}) // X+W overflows
	if reg := s.Render(p, th()); len(reg.Rects()) == 0 {
		t.Fatal("valid partial report lost after extreme ones")
	}
	got := clampReport(Rect{X: math.MinInt, Y: math.MinInt, W: math.MaxInt, H: math.MaxInt})
	if got.W <= 0 || got.H <= 0 || got.X != -reportLimit || got.Y != -reportLimit {
		t.Fatalf("clampReport of a huge rectangle = %v", got)
	}
	// X+W and Y+H overflow, yet the rectangle still reaches the limit.
	if got := clampReport(Rect{X: 5, Y: 7, W: math.MaxInt, H: math.MaxInt}); got != (Rect{X: 5, Y: 7, W: reportLimit - 5, H: reportLimit - 7}) {
		t.Fatalf("clampReport of an overflowing sum = %v", got)
	}
}

// A node whose widget a layout pass moved or resized, without a report, is
// damaged at its old and its new place by sync alone.
func TestGeometryChangeIsDamagedBySync(t *testing.T) {
	c := newCell(Rect{X: 0, Y: 0, W: 20, H: 20}, red)
	g := newGroup(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, c)
	s := New(g)
	_, p := newBuf(100, 80)
	s.Render(p, th())
	c.SetBounds(Rect{X: 40, Y: 40, W: 20, H: 20})
	reg := s.Render(p, th())
	if got := reg.Rects(); len(got) != 2 {
		t.Fatalf("damage = %v, want the old and the new rectangle", got)
	}
}

// A scroll nobody invalidated damages the area the ScrollView shows.
func TestScrollOffsetChangeIsDamagedBySync(t *testing.T) {
	root, sv, _, _ := scrolledView()
	s := New(root)
	_, p := newBuf(100, 100)
	s.Render(p, th())
	if reg := s.Render(p, th()); len(reg.Rects()) != 0 {
		t.Fatalf("a quiet frame damaged %v", reg.Rects())
	}
	sv.OffsetY().Set(240)
	if reg := s.Render(p, th()); len(reg.Rects()) == 0 {
		t.Fatal("scrolling damaged nothing")
	}
}
