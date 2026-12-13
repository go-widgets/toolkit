// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// Each case changes exactly one thing the Entry draws and leaves the others
// alone, so the report can only come from the check that notices that change.
func TestEntryReportsEachKindOfChange(t *testing.T) {
	cases := []struct {
		name string
		make func() *Entry
		do   func(e *Entry)
	}{
		{"focus by click, caret and composition unchanged",
			func() *Entry { return &Entry{} },
			func(e *Entry) { e.OnEvent(Event{Kind: EventClick}) }},
		{"composition start, caret and focus unchanged",
			func() *Entry { e := NewEntry("abc"); e.SetFocused(true); return e },
			func(e *Entry) { e.OnEvent(Event{Kind: EventCompositionStart, Code: "x"}) }},
		{"caret key",
			func() *Entry { e := NewEntry("abc"); e.SetFocused(true); return e },
			func(e *Entry) { e.OnEvent(Event{Kind: EventKeyDown, Code: "Home"}) }},
		{"SetText with the same text moves the caret",
			func() *Entry {
				e := NewEntry("abc")
				e.OnEvent(Event{Kind: EventKeyDown, Code: "Home"})
				return e
			},
			func(e *Entry) { e.SetText("abc") }},
		{"CommitText of nothing ends a composition",
			func() *Entry {
				e := NewEntry("abc")
				e.SetPreedit(Preedit{Text: "ni"})
				return e
			},
			func(e *Entry) { e.CommitText("") }},
		{"CancelPreedit",
			func() *Entry {
				e := NewEntry("abc")
				e.SetPreedit(Preedit{Text: "ni"})
				return e
			},
			func(e *Entry) { e.CancelPreedit() }},
		{"SetPreedit",
			func() *Entry { return NewEntry("abc") },
			func(e *Entry) { e.SetPreedit(Preedit{Text: "ni"}) }},
		{"text bound from outside",
			func() *Entry { return NewEntry("abc") },
			func(e *Entry) { e.Text().Set("other") }},
		{"lazy text observable",
			func() *Entry { return &Entry{} },
			func(e *Entry) { e.Text().Set("other") }},
	}
	for _, c := range cases {
		e := c.make()
		s := &recSink{}
		e.SetDamageSink(s)
		c.do(e)
		if len(s.got) == 0 {
			t.Errorf("%s: nothing was reported", c.name)
		}
	}
}

// An event that changes nothing visible reports nothing.
func TestEntryQuietEventReportsNothing(t *testing.T) {
	e := NewEntry("abc")
	e.SetFocused(true)
	e.OnEvent(Event{Kind: EventKeyDown, Code: "End"}) // caret already at the end
	s := &recSink{}
	e.SetDamageSink(s)
	e.OnEvent(Event{Kind: EventKeyDown, Code: "End"})
	e.SetFocused(true)
	if len(s.got) != 0 {
		t.Fatalf("reported %v for nothing", s.got)
	}
}
