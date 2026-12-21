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

func TestVirtualListCheckFields(t *testing.T) {
	l, _, sink := damageList()
	other := mvvm.NewObservableList(1, 2)
	cases := []struct {
		name   string
		change func()
	}{
		{"Model", func() { l.Model = other }},
		{"ScrollOffset", func() { l.ScrollOffset = 5 }},
		{"CacheBackground", func() { l.CacheBackground = toolkit.RGB(1, 2, 3) }},
		{"Render cleared", func() { l.Render = nil }},
		{"Render set", func() { l.Render = func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {} }},
		{"CacheKey set", func() { l.CacheKey = func(int, int) string { return "k" } }},
		{"CacheKey cleared", func() { l.CacheKey = nil }},
	}
	for _, c := range cases {
		l.CheckFields() // baseline
		before := sink.n
		l.CheckFields()
		if sink.n != before {
			t.Errorf("%s: unchanged fields reported damage", c.name)
		}
		c.change()
		l.CheckFields()
		if sink.n != before+1 {
			t.Errorf("%s: assigned field reported %d times, want 1", c.name, sink.n-before)
		}
		l.CheckFields()
		if sink.n != before+1 {
			t.Errorf("%s: a second check re-reported", c.name)
		}
	}
}

func TestVirtualListCheckFieldsFirstCallRecordsBaseline(t *testing.T) {
	l, _, sink := damageList()
	l.ScrollOffset = 4
	l.CacheBackground = toolkit.RGB(9, 9, 9)
	l.CacheKey = func(int, int) string { return "k" }
	l.CheckFields()
	if sink.n != 0 {
		t.Fatalf("first call reported %d times", sink.n)
	}
}

// The documented limit: one func replaced by another is not seen, and RowHeight
// is not compared (InvalidateHeights reports it).
func TestVirtualListCheckFieldsLimits(t *testing.T) {
	l, _, sink := damageList()
	l.CacheKey = func(int, int) string { return "a" }
	l.CheckFields()
	l.CacheKey = func(int, int) string { return "b" }
	l.Render = func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {}
	l.RowHeight = func(int) int { return 99 }
	l.CheckFields()
	if sink.n != 0 {
		t.Fatalf("replaced funcs were reported (%d); the doc says they are not", sink.n)
	}
}
