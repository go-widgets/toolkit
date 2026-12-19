// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

type painterT = painter.Painter

// reportCount is a sink that counts the reports it receives.
type reportCount struct{ n int }

func (c *reportCount) Damage(Rect) { c.n++ }

// checkCase drives one public field: change assigns it a new value.
type checkCase struct {
	name   string
	change func()
}

// runCases checks, for every case, that CheckFields stays silent while nothing
// changed, reports exactly once when the field changes, and is silent again
// afterwards. Each case starts from a fresh widget (mk) so a term of the
// comparison that is missing cannot hide behind another field's report.
func runCases(t *testing.T, check func(), sink *reportCount, cases []checkCase) {
	t.Helper()
	for _, c := range cases {
		check() // baseline
		before := sink.n
		check()
		if sink.n != before {
			t.Errorf("%s: unchanged fields reported damage", c.name)
		}
		c.change()
		check()
		if sink.n != before+1 {
			t.Errorf("%s: assigned field reported %d times, want 1", c.name, sink.n-before)
		}
		check()
		if sink.n != before+1 {
			t.Errorf("%s: a second check re-reported", c.name)
		}
	}
}

func TestEntryCheckFields(t *testing.T) {
	e := NewEntry("abc")
	sink := &reportCount{}
	e.SetDamageSink(sink)
	runCases(t, e.CheckFields, sink, []checkCase{
		{"Placeholder", func() { e.Placeholder = "hint" }},
		{"Mask", func() { e.Mask = '*' }},
		{"FocusRingRadius", func() { e.FocusRingRadius = 6 }},
		{"FocusRingWidth", func() { e.FocusRingWidth = 3 }},
	})
}

// The first call after the widget is hosted only records the baseline, however
// far the fields are from their zero values.
func TestEntryCheckFieldsFirstCallRecordsBaseline(t *testing.T) {
	e := NewEntry("abc")
	e.Placeholder, e.Mask, e.FocusRingRadius, e.FocusRingWidth = "p", 'x', 2, 2
	sink := &reportCount{}
	e.SetDamageSink(sink)
	e.CheckFields()
	if sink.n != 0 {
		t.Fatalf("first call reported %d times", sink.n)
	}
}

// An unhosted widget keeps its baseline current, so a change made while it was
// detached is not reported again when it is hosted.
func TestEntryCheckFieldsUnhosted(t *testing.T) {
	e := NewEntry("abc")
	e.CheckFields()
	e.Placeholder = "while detached"
	e.CheckFields() // no sink: nothing to report to, baseline moves on
	sink := &reportCount{}
	e.SetDamageSink(sink)
	e.CheckFields()
	if sink.n != 0 {
		t.Fatalf("a change made while unhosted was reported after hosting (%d)", sink.n)
	}
}

func TestListBoxCheckFields(t *testing.T) {
	l := NewListBox([]string{"a", "b", "c"})
	sink := &reportCount{}
	l.SetDamageSink(sink)
	runCases(t, l.CheckFields, sink, []checkCase{
		{"Items replaced", func() { l.Items = []string{"a", "b", "c"} }}, // same contents, new array
		{"Items grown", func() { l.Items = append(l.Items, "d") }},
		{"Items emptied", func() { l.Items = nil }},
		{"Items refilled", func() { l.Items = []string{"x"} }},
		{"Sections", func() { l.Sections = []ListSection{{Title: "s", Items: []string{"q"}}} }},
		{"Sections replaced", func() { l.Sections = []ListSection{{Title: "s", Items: []string{"q"}}} }},
		{"Sections cleared", func() { l.Sections = nil }},
		{"RowHeight", func() { l.RowHeight = 30 }},
		{"MultiSelect", func() { l.MultiSelect = true }},
		{"Reorderable", func() { l.Reorderable = true }},
		{"ItemRenderer set", func() { l.ItemRenderer = func(painterT, *Theme, Rect, int, string, bool, RGBA) {} }},
		{"ItemRenderer cleared", func() { l.ItemRenderer = nil }},
		{"FocusRingRadius", func() { l.FocusRingRadius = 4 }},
		{"FocusRingWidth", func() { l.FocusRingWidth = 2 }},
	})
}

// The documented limits: an element written in place, and one func replaced by
// another, are not seen.
func TestListBoxCheckFieldsLimits(t *testing.T) {
	l := NewListBox([]string{"a", "b"})
	l.ItemRenderer = func(painterT, *Theme, Rect, int, string, bool, RGBA) {}
	l.Sections = []ListSection{{Title: "s", Items: []string{"q"}}}
	sink := &reportCount{}
	l.SetDamageSink(sink)
	l.CheckFields()
	l.Items[0] = "changed in place"
	l.Sections[0].Items[0] = "changed in place"
	l.ItemRenderer = func(painterT, *Theme, Rect, int, string, bool, RGBA) {}
	l.CheckFields()
	if sink.n != 0 {
		t.Fatalf("in-place writes and a replaced func were reported (%d); the doc says they are not", sink.n)
	}
}

func TestListBoxCheckFieldsFirstCallRecordsBaseline(t *testing.T) {
	l := NewListBox([]string{"a"})
	l.MultiSelect, l.Reorderable, l.FocusRingRadius = true, true, 3
	l.ItemRenderer = func(painterT, *Theme, Rect, int, string, bool, RGBA) {}
	l.Sections = []ListSection{{Title: "s"}}
	sink := &reportCount{}
	l.SetDamageSink(sink)
	l.CheckFields()
	if sink.n != 0 {
		t.Fatalf("first call reported %d times", sink.n)
	}
}

// Replacing Items from inside the widget (a drag reorder) reports its own
// damage and records the new slice, so CheckFields adds nothing on top.
func TestListBoxNoteItems(t *testing.T) {
	l := NewListBox([]string{"a", "b", "c"})
	sink := &reportCount{}
	l.SetDamageSink(sink)
	l.CheckFields()
	l.moveItem(0, 3)
	l.CheckFields()
	if sink.n != 0 {
		t.Fatalf("moveItem's new Items slice was reported again (%d)", sink.n)
	}
	l.Items = nil
	l.noteItems()
	l.CheckFields()
	if sink.n != 0 {
		t.Fatalf("an emptied Items recorded by noteItems was reported (%d)", sink.n)
	}
}
