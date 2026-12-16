// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

func damagedListBox(items int) (*ListBox, *recSink) {
	l := NewListBox(make([]string, items))
	l.Reorderable = true
	l.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 200})
	s := &recSink{}
	l.SetDamageSink(s)
	return l, s
}

// Each case changes one thing the list draws through one path, so the report
// can only come from that path.
func TestListBoxReportsEachKindOfChange(t *testing.T) {
	cases := []struct {
		name string
		do   func(l *ListBox)
	}{
		{"ToggleSelect on", func(l *ListBox) { l.ToggleSelect(1) }},
		{"ToggleSelect off", func(l *ListBox) { l.ToggleSelect(1); l.ToggleSelect(1) }},
		{"SelectRange", func(l *ListBox) { l.SelectRange(1, 2) }},
		{"SetSelection", func(l *ListBox) { l.SetSelection(1) }},
		{"SelectAll", func(l *ListBox) { l.SelectAll() }},
		{"ClearSelection", func(l *ListBox) { l.SelectAll(); l.ClearSelection() }},
		{"Selected observable", func(l *ListBox) { l.Selected().Set(2) }},
		{"ScrollRow observable", func(l *ListBox) { l.ScrollRow().Set(1) }},
		{"focus", func(l *ListBox) { l.SetFocused(true) }},
		{"drag over a row", func(l *ListBox) { l.OnEvent(Event{Kind: EventDragMove, Y: 40}) }},
		{"drop of a foreign payload clears the indicator", func(l *ListBox) {
			l.dropIndicator = 2
			l.OnEvent(Event{Kind: EventDrop, Code: "file:x", Y: 40})
		}},
		{"drop of a row without selection", func(l *ListBox) {
			l.OnEvent(Event{Kind: EventDrop, Code: ListRowDragPrefix + "0", Y: 100})
		}},
	}
	for _, c := range cases {
		l, s := damagedListBox(5)
		c.do(l)
		if len(s.got) == 0 {
			t.Errorf("%s: nothing was reported", c.name)
		}
	}
}

// The lazily created observables of a bare ListBox report too.
func TestBareListBoxObservablesReport(t *testing.T) {
	l := &ListBox{Items: make([]string, 5)}
	l.RowHeight = 20 // a bare list has no row height, so it draws no rows at all
	l.SetBounds(Rect{W: 100, H: 200})
	s := &recSink{}
	l.SetDamageSink(s)
	l.Selected().Set(2)
	if len(s.got) == 0 {
		t.Fatal("Selected().Set on a bare ListBox reported nothing")
	}
	s.got = nil
	l.ScrollRow().Set(1)
	if len(s.got) == 0 {
		t.Fatal("ScrollRow().Set on a bare ListBox reported nothing")
	}
}

// Events and calls that change nothing report nothing.
func TestListBoxQuietCallsReportNothing(t *testing.T) {
	l, s := damagedListBox(5)
	l.ToggleSelect(-1)
	l.ToggleSelect(9)
	l.SetFocused(false)
	l.OnEvent(Event{Kind: EventDragLeave}) // no indicator is showing
	l.OnEvent(Event{Kind: EventDragMove, Y: 40})
	n := len(s.got)
	l.OnEvent(Event{Kind: EventDragMove, Y: 41}) // same insertion boundary
	l.OnEvent(Event{Kind: EventDragMove, Y: 40})
	if len(s.got) != n {
		t.Fatalf("a drag that stays on the same boundary reported %d more times", len(s.got)-n)
	}
	l.OnEvent(Event{Kind: EventDragLeave})
	n = len(s.got)
	l.OnEvent(Event{Kind: EventDragLeave})
	if len(s.got) != n || n == 0 {
		t.Fatalf("leaving: %d reports, then %d", n, len(s.got))
	}

	plain, ps := damagedListBox(5)
	plain.Reorderable = false
	plain.OnEvent(Event{Kind: EventDragMove, Y: 40})
	plain.OnEvent(Event{Kind: EventDragLeave})
	plain.OnEvent(Event{Kind: EventDrop, Code: ListRowDragPrefix + "0", Y: 40})
	if len(ps.got) != 0 {
		t.Fatalf("a list that is not Reorderable reported %v", ps.got)
	}
}
