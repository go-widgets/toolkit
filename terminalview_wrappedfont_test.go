// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"testing"

	"github.com/go-opentype/fonts/notosansthai"
)

func cellWidthOf(f Font) int {
	v := NewTerminalView(4, 2)
	v.SetFont(f)
	v.SetBounds(Rect{W: 200, H: 100})
	return v.CellWidth()
}

func bold(t *testing.T, f Font) Font {
	t.Helper()
	b, err := NewSyntheticBoldFont(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func italic(t *testing.T, f Font) Font {
	t.Helper()
	i, err := NewSyntheticItalicFont(f)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// The synthetic wrappers must not hide that the face below has no metrics: the
// over-strike column alone is not a cell.
func TestTerminalViewWrappedZeroMetricFontFallsBack(t *testing.T) {
	cell := scaled(baseGlyphAdvance)
	for name, c := range map[string]struct {
		f    Font
		want int
	}{
		"bold":        {bold(t, zeroFont{}), cell + 1},
		"italic bold": {italic(t, bold(t, zeroFont{})), cell + 1},
		"bold italic": {bold(t, italic(t, zeroFont{})), cell + 1},
		"italic":      {italic(t, zeroFont{}), cell},
		// Over-striking paints one more column than a monospace advance.
		"bold monospace": {bold(t, metricFont{adv: 6, h: 7}), 7},
		// A width that cannot grow stays as it is instead of wrapping.
		"bold huge": {bold(t, metricFont{adv: math.MaxInt, h: 7}), math.MaxInt},
	} {
		if got := cellWidthOf(c.f); got != c.want {
			t.Errorf("%s: CellWidth = %d, want %d", name, got, c.want)
		}
	}
}

// A fallback chain is a TrueType face too: laying the view out again must not
// allocate, and the one-character shortcut must measure like the general path.
func TestTerminalViewFallbackFontSetBoundsDoesNotAllocate(t *testing.T) {
	chain, err := NewFallbackFont(newTTFace(t, testFontTTF, 16), newTTFace(t, notosansthai.TTF, 16))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range printableASCII + "ก" {
		s := string(r)
		want := 0
		for _, run := range chain.(*fallbackFont).runs(s) {
			want += run.font.Measure(run.text)
		}
		if got := chain.Measure(s); got != want {
			t.Fatalf("Measure(%q) = %d, the runs sum to %d", s, got, want)
		}
	}
	for name, f := range map[string]Font{"chain": chain, "bold italic chain": bold(t, italic(t, chain))} {
		v := NewTerminalView(4, 2)
		v.SetFont(f)
		v.SetBounds(Rect{W: 200, H: 100})
		if n := testing.AllocsPerRun(100, func() { v.SetBounds(Rect{W: 200, H: 100}) }); n != 0 {
			t.Errorf("%s: SetBounds allocates %v times", name, n)
		}
	}
}
