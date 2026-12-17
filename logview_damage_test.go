// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"fmt"
	"testing"
)

func hostedLog(w, h int) (*LogView, *recSink) {
	lv := NewLogView()
	lv.SetBounds(Rect{X: 7, Y: 5, W: w, H: h})
	s := &recSink{}
	lv.SetDamageSink(s)
	return lv, s
}

// An Append that lands in empty viewport space damages only the new row.
func TestLogViewAppendWithoutScrollDamagesTheNewRow(t *testing.T) {
	lv, s := hostedLog(300, 200)
	rh, vpW := lv.rowHeight(), 300-scrollGutter()
	lv.Append("t", LogInfo, "one")
	if want := (Rect{X: 0, Y: 0, W: vpW, H: rh}); len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("first row: got %v, want [%v]", s.got, want)
	}
	s.got = nil
	lv.Append("t", LogInfo, "two\nthree")
	if want := (Rect{X: 0, Y: rh, W: vpW, H: 2 * rh}); len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("two rows: got %v, want [%v]", s.got, want)
	}
}

// Once the history overflows, following the tail scrolls: the whole widget.
func TestLogViewAppendThatScrollsDamagesAll(t *testing.T) {
	lv, s := hostedLog(300, 100)
	for i := 0; i < 20; i++ {
		lv.Append("t", LogInfo, fmt.Sprint("line ", i))
	}
	s.got = nil
	lv.Append("t", LogInfo, "tail")
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("got %v, want the whole widget", s.got)
	}
}

// A reader scrolled up is not moved: the new row is below the window, so only
// the scrollbar thumb (its track strip) changes.
func TestLogViewAppendBelowTheWindowDamagesTheScrollbar(t *testing.T) {
	lv, s := hostedLog(300, 100)
	for i := 0; i < 20; i++ {
		lv.Append("t", LogInfo, "x")
	}
	lv.sv.Scroll(0, -scrollExtreme)
	s.got = nil
	lv.Append("t", LogInfo, "y")
	vp := lv.sv.localViewport()
	want := Rect{X: 300 - scrollbarTrack(), Y: 0, W: scrollbarTrack(), H: vp.H}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("got %v, want [%v]", s.got, want)
	}
}

// A longer line widens the content while a horizontal bar is already shown:
// the new row and the bar's track strip change, nothing else.
func TestLogViewWiderLineDamagesTheHorizontalScrollbar(t *testing.T) {
	lv, s := hostedLog(300, 200)
	long := func(n int) string { return fmt.Sprintf("%*s", n, "x") }
	lv.Append("t", LogInfo, long(100))
	s.got = nil
	lv.Append("t", LogInfo, long(200))
	vp := lv.sv.localViewport()
	rh, track := lv.rowHeight(), scrollbarTrack()
	want := []Rect{
		{X: 0, Y: rh, W: vp.W, H: rh},
		{X: 0, Y: 200 - track, W: vp.W, H: track},
	}
	if len(s.got) != 2 || s.got[0] != want[0] || s.got[1] != want[1] {
		t.Fatalf("got %v, want %v", s.got, want)
	}
}

func TestLogViewEvictionDamagesAll(t *testing.T) {
	lv, s := hostedLog(300, 200)
	lv.MaxEntries = 2
	lv.Append("t", LogInfo, "a")
	lv.Append("t", LogInfo, "b")
	s.got = nil
	lv.Append("t", LogInfo, "c")
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("got %v, want the whole widget", s.got)
	}
}

func TestLogViewClearAndResizeDamageAll(t *testing.T) {
	lv, s := hostedLog(300, 200)
	lv.Clear() // nothing to clear
	if len(s.got) != 0 {
		t.Fatalf("empty Clear reported %v", s.got)
	}
	lv.Append("t", LogInfo, "a")
	s.got = nil
	lv.Clear()
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("Clear: got %v", s.got)
	}
	s.got = nil
	lv.SetBounds(Rect{X: 50, Y: 50, W: 300, H: 200}) // a pure move
	if len(s.got) != 0 {
		t.Fatalf("a move reported %v", s.got)
	}
	lv.SetBounds(Rect{X: 50, Y: 50, W: 310, H: 200})
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("resize: got %v", s.got)
	}
}

func TestLogViewScrollEventDamagesAll(t *testing.T) {
	lv, s := hostedLog(300, 100)
	for i := 0; i < 20; i++ {
		lv.Append("t", LogInfo, "x")
	}
	s.got = nil
	lv.OnEvent(Event{Kind: EventScroll, X: 20, Y: 20, Delta: -1})
	if len(s.got) != 1 || s.got[0] != (Rect{}) {
		t.Fatalf("wheel: got %v", s.got)
	}
	s.got = nil
	lv.OnEvent(Event{Kind: EventMouseMove, X: 20, Y: 20}) // moves nothing
	if len(s.got) != 0 {
		t.Fatalf("a move reported %v", s.got)
	}
}

// Not hosted: the reporting costs nothing on the paths that allocate nothing.
func TestLogViewUnhostedReportsWithoutAllocating(t *testing.T) {
	lv := NewLogView()
	lv.SetBounds(Rect{W: 300, H: 100})
	for i := 0; i < 20; i++ {
		lv.Append("t", LogInfo, "x")
	}
	wheel := Event{Kind: EventScroll, X: 20, Y: 20, Delta: -1}
	if n := testing.AllocsPerRun(100, func() {
		lv.OnEvent(wheel)
		lv.SetBounds(Rect{W: 300, H: 100})
	}); n != 0 {
		t.Fatalf("allocates %v", n)
	}
	empty := NewLogView()
	if n := testing.AllocsPerRun(100, func() { empty.Clear() }); n != 0 {
		t.Fatalf("Clear allocates %v", n)
	}
}
