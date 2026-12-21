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

func TestVirtualGridCheckFields(t *testing.T) {
	g, _, s := damageGrid()
	other := mvvm.NewObservableList(1, 2)
	whole := toolkit.Rect{} // what MarkDirty sends for "the whole widget"
	cases := []struct {
		name   string
		change func()
	}{
		{"ScrollOffset", func() { g.ScrollOffset = 5 }},
		{"CellSize width", func() { g.CellSize.W = 40 }},
		{"CellSize height", func() { g.CellSize.H = 10 }},
		{"Model", func() { g.Model = other }},
		{"Render cleared", func() { g.Render = nil }},
		{"Render set", func() { g.Render = func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {} }},
		{"Model cleared", func() { g.Model = nil }},
	}
	for _, c := range cases {
		g.CheckFields() // baseline
		s.got = nil
		g.CheckFields()
		if len(s.got) != 0 {
			t.Errorf("%s: unchanged fields reported %v", c.name, s.got)
		}
		c.change()
		g.CheckFields()
		if len(s.got) != 1 || s.got[0] != whole {
			t.Errorf("%s: assigned field reported %v, want the whole grid once", c.name, s.got)
		}
		g.CheckFields()
		if len(s.got) != 1 {
			t.Errorf("%s: a second check re-reported: %v", c.name, s.got)
		}
	}
}

func TestVirtualGridCheckFieldsFirstCallRecordsBaseline(t *testing.T) {
	g, _, s := damageGrid()
	g.ScrollOffset = 4
	g.CellSize = toolkit.Size{W: 10, H: 10}
	g.CheckFields()
	if len(s.got) != 0 {
		t.Fatalf("the first call reported %v", s.got)
	}
}

// The documented limit: one Render replaced by another is not seen.
func TestVirtualGridCheckFieldsLimits(t *testing.T) {
	g, _, s := damageGrid()
	g.CheckFields()
	g.Render = func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {}
	g.CheckFields()
	if len(s.got) != 0 {
		t.Fatalf("a replaced Render was reported (%v); the doc says it is not", s.got)
	}
}

func TestVirtualGridCheckFieldsZeroAlloc(t *testing.T) {
	g, _, _ := damageGrid()
	g.CheckFields()
	if n := testing.AllocsPerRun(100, g.CheckFields); n != 0 {
		t.Fatalf("an idle check allocated %v times", n)
	}
}
