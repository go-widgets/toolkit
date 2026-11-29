// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"testing"
)

func TestRangeMapCellsSortClipAndFindGaps(t *testing.T) {
	m := NewRangeMap([]RangeSpan{
		{Start: 0x300, Size: 0x100, Label: "c"},
		{Start: 0x100, Size: 0x100, Label: "a"},
		{Start: 0x180, Size: 0x40}, // inside a: dropped
		{Start: 0x1c0, Size: 0x80}, // overlaps a's end: clipped to start at 0x200
		{Start: 0x10, Size: 0},     // empty: skipped
	})
	c := m.cells()
	want := []rangeCell{
		{lo: 0x100, hi: 0x200, span: 1},
		{lo: 0x200, hi: 0x240, span: 3},
		{lo: 0x240, hi: 0x300, span: -1, gap: true},
		{lo: 0x300, hi: 0x400, span: 0},
	}
	if len(c) != len(want) {
		t.Fatalf("cells %+v", c)
	}
	for i := range want {
		if c[i] != want[i] {
			t.Fatalf("cell %d = %+v, want %+v", i, c[i], want[i])
		}
	}
	if lo, hi := m.Extent(); lo != 0x100 || hi != 0x400 {
		t.Fatalf("extent %x..%x", lo, hi)
	}
	if lo, hi := NewRangeMap(nil).Extent(); lo != 0 || hi != 0 {
		t.Fatal("empty extent")
	}
}

func TestRangeMapOverflowAndGapBound(t *testing.T) {
	m := NewRangeMap([]RangeSpan{{Start: math.MaxUint64 - 1, Size: 10}, {Start: 0, Size: 100}})
	c := m.cells()
	if len(c) != 3 || !c[1].gap || c[2].hi != math.MaxUint64 {
		t.Fatalf("cells %+v", c)
	}
	w := rangeWidths(c, 600, 3)
	// The gap is astronomically wide but is bounded to a sixth of the bytes.
	if w[1] > 600/2 {
		t.Fatalf("gap not bounded: %v", w)
	}
	// A negative group still maps to a colour.
	if m.layerColor(-1) == (RGBA{}) {
		t.Fatal("negative group colour")
	}
	m.Colors = []RGBA{{R: 1, A: 255}}
	if m.layerColor(-3).R != 1 {
		t.Fatal("custom colours")
	}
}

func TestRangeMapDrawsCellsGapsLabelsAndAxis(t *testing.T) {
	red, blue := RGBA{R: 255, A: 255}, RGBA{B: 255, A: 255}
	hatch := RGBA{G: 255, A: 255}
	m := NewRangeMap([]RangeSpan{
		{Start: 0x1000, Size: 0x1000, Label: "text", Group: 0},
		{Start: 0x4000, Size: 0x1000, Label: "a very long label that cannot fit", Group: 1},
	})
	m.Colors = []RGBA{red, blue}
	m.GapColor = hatch
	m.SetBounds(Rect{W: 300, H: 80})
	surf := makeSurface(300, 80)
	m.Draw(newP(surf, 300), DefaultLight())
	bar := m.barRect()
	if got := pixelAt(surf, 300, bar.X+2, bar.Y+1); got != red {
		t.Fatalf("first cell = %v", got)
	}
	if got := pixelAt(surf, 300, bar.X+bar.W-3, bar.Y+1); got != blue {
		t.Fatalf("last cell = %v", got)
	}
	if countInk(surf, 300, 80, hatch) == 0 {
		t.Fatal("gap not hatched")
	}
	m.FormatAddr = func(a uint64) string { return "@" }
	if m.formatAddr(1) != "@" {
		t.Fatal("custom format")
	}
	m.FormatAddr = nil
	if m.formatAddr(0x10) != "0x10" {
		t.Fatal("default format")
	}
	if v := m.A11y().Value; v != "2 spans, 1 gaps" {
		t.Fatal(v)
	}
}

func TestRangeMapEdgeCases(t *testing.T) {
	m := NewRangeMap([]RangeSpan{{Start: 0, Size: 10}})
	m.SetBounds(Rect{W: 0, H: 0})
	m.Draw(newP(makeSurface(10, 10), 10), DefaultLight()) // no panic
	e := NewRangeMap(nil)
	e.SetBounds(Rect{W: 100, H: 60})
	es := makeSurface(100, 60)
	e.Draw(newP(es, 100), DefaultDark())
	if countPainted(es, 100, 60) != 0 {
		t.Fatal("an empty map painted something")
	}
	// A bar with no height (bounds shorter than the axis labels) paints nothing.
	flat := NewRangeMap([]RangeSpan{{Start: 0, Size: 10}})
	flat.SetBounds(Rect{W: 100, H: 4})
	fs := makeSurface(100, 4)
	flat.Draw(newP(fs, 100), DefaultDark())
	if countPainted(fs, 100, 4) != 0 {
		t.Fatal("a flat map painted something")
	}
	// A map that does draw, for contrast.
	flat.SetBounds(Rect{W: 100, H: 60})
	fs = makeSurface(100, 60)
	flat.Draw(newP(fs, 100), DefaultDark())
	if countPainted(fs, 100, 60) == 0 {
		t.Fatal("a tall map painted nothing")
	}
	// Cells wider than the bar are clipped at its right edge.
	n := NewRangeMap([]RangeSpan{{Start: 0, Size: 1}, {Start: 2, Size: 1}, {Start: 4, Size: 1}, {Start: 6, Size: 1}})
	n.SetBounds(Rect{W: 12, H: 40})
	n.Draw(newP(makeSurface(12, 40), 12), DefaultLight())
	if inkOn(RGBA{R: 255, G: 255, B: 255, A: 255}).R != 0x10 || inkOn(RGBA{A: 255}).R != 0xFF {
		t.Fatal("label ink contrast")
	}
}
