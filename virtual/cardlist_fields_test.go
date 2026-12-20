// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

func cardFieldList(b toolkit.Rect) (*CardList[int], *rectSink) {
	c, _, _ := cardDamageList()
	c.SetBounds(b)
	s := &rectSink{}
	c.SetDamageSink(s)
	c.CheckFields() // baseline
	return c, s
}

// The first call only records; later calls report a change of each compared
// field once, and a call with nothing changed reports nothing.
func TestCardListCheckFieldsReportsEachField(t *testing.T) {
	render := func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int, CardState) {}
	cases := map[string]func(*CardList[int]){
		"Selected":       func(c *CardList[int]) { c.Selected = 3 },
		"FetchingTop":    func(c *CardList[int]) { c.FetchingTop = true },
		"FetchingBottom": func(c *CardList[int]) { c.FetchingBottom = true },
		"TopLabel":       func(c *CardList[int]) { c.TopLabel = "up" },
		"BottomLabel":    func(c *CardList[int]) { c.BottomLabel = "down" },
		"Dimmed":         func(c *CardList[int]) { c.Dimmed = func(int) bool { return true } },
		"CardRender":     func(c *CardList[int]) { c.CardRender = nil },
	}
	for name, mutate := range cases {
		c, s := cardFieldList(toolkit.Rect{W: 100, H: 100})
		if name == "CardRender" {
			// the list is built with a renderer; start from none so nil-ness flips
			c.CardRender = nil
			c.CheckFields()
			s.got = nil
			c.CardRender = render
		} else {
			mutate(c)
		}
		c.CheckFields()
		if len(s.got) == 0 {
			t.Errorf("%s: a change reported nothing", name)
		}
		s.got = nil
		c.CheckFields()
		if len(s.got) != 0 {
			t.Errorf("%s: the same value reported %v again", name, s.got)
		}
	}
}

// The first call is the baseline: whatever the fields hold, it reports nothing.
func TestCardListCheckFieldsFirstCallOnlyRecords(t *testing.T) {
	c, _, _ := cardDamageList()
	s := &rectSink{}
	c.SetDamageSink(s)
	c.FetchingTop, c.TopLabel, c.Selected = true, "x", 4
	c.CheckFields()
	if len(s.got) != 0 {
		t.Fatalf("the first call reported %v", s.got)
	}
}

// Idle polling allocates nothing.
func TestCardListCheckFieldsIdleAllocatesNothing(t *testing.T) {
	c, _ := cardFieldList(toolkit.Rect{W: 100, H: 100})
	if n := testing.AllocsPerRun(100, c.CheckFields); n != 0 {
		t.Fatalf("an idle CheckFields allocates %v times", n)
	}
}

// A click or a key that already reported the selection is not reported again.
func TestCardListCheckFieldsDoesNotDoubleReportGestures(t *testing.T) {
	c, s := cardFieldList(toolkit.Rect{W: 100, H: 100})
	for _, step := range []func(){
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, Y: 45}) },
		func() { c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"}) },
	} {
		s.got = nil
		step()
		n := len(s.got)
		if n == 0 {
			t.Fatal("the gesture reported nothing")
		}
		c.CheckFields()
		if len(s.got) != n {
			t.Fatalf("CheckFields reported the gesture again: %d -> %d", n, len(s.got))
		}
	}
}

// Tick reports the spinner of each strip that moved, in local coordinates, and
// nothing for a strip that is off, a phase that did not move, or empty bounds.
func TestCardListTickReportsTheSpinner(t *testing.T) {
	b := toolkit.Rect{X: 5, Y: 7, W: 100, H: 100}
	top := toolkit.Rect{X: 4, Y: 4, W: 20, H: 20}
	bot := toolkit.Rect{X: 4, Y: 100 - 28 + 4, W: 20, H: 20}
	cases := []struct {
		name     string
		top, bot bool
		dt       float64
		want     []toolkit.Rect
	}{
		{"none", false, false, 0.1, nil},
		{"top", true, false, 0.1, []toolkit.Rect{top}},
		{"bottom", false, true, 0.1, []toolkit.Rect{bot}},
		{"both", true, true, 0.1, []toolkit.Rect{top, bot}},
		{"a whole turn", true, true, 1, nil},
	}
	for _, tc := range cases {
		c, s := cardFieldList(b)
		c.FetchingTop, c.FetchingBottom = tc.top, tc.bot
		c.CheckFields()
		s.got = nil
		c.Tick(tc.dt)
		if len(s.got) != len(tc.want) {
			t.Errorf("%s: reported %v, want %v", tc.name, s.got, tc.want)
			continue
		}
		for i, r := range s.got {
			if r != tc.want[i] {
				t.Errorf("%s: rect %d = %v, want %v", tc.name, i, r, tc.want[i])
			}
		}
	}
	c, s := cardFieldList(toolkit.Rect{})
	c.FetchingTop = true
	c.Tick(0.1)
	if len(s.got) != 0 {
		t.Errorf("empty bounds reported %v", s.got)
	}
}

// In a list so small that the strip shrinks to the list, the dots reach past the
// spinner square; the damage grows by that margin on every side. The rectangle
// always contains the spinner square, which is not clipped to the list.
func TestCardListTickDamageAtTinySizes(t *testing.T) {
	for _, b := range []toolkit.Rect{{W: 10, H: 10}, {X: 3, Y: 3, W: 10, H: 12}, {W: 12, H: 40}, {W: 100, H: 100}} {
		for _, top := range []bool{true, false} {
			c, s := cardFieldList(b)
			c.FetchingTop, c.FetchingBottom = top, !top
			c.CheckFields()
			s.got = nil
			c.Tick(0.1)
			if len(s.got) != 1 {
				t.Fatalf("%v top=%v: reported %v", b, top, s.got)
			}
			r := s.got[0]
			sq := stripGeom(b, top).spin
			sq.X, sq.Y = sq.X-b.X, sq.Y-b.Y
			if r.X > sq.X || r.Y > sq.Y || r.X+r.W < sq.X+sq.W || r.Y+r.H < sq.Y+sq.H {
				t.Errorf("%v top=%v: %v does not contain the spinner square %v", b, top, r, sq)
			}
			margin := sq.X - r.X
			if want := map[bool]int{true: 1, false: 0}[sq.W < 20]; margin != want {
				t.Errorf("%v top=%v: margin %d around a square of %d, want %d", b, top, margin, sq.W, want)
			}
		}
	}
}
