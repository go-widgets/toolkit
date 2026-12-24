// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// Terminal sizes its cells as TerminalView does: from the widest ASCII advance,
// not from the space, and with the bitmap cell for a font without metrics.
func TestTerminalCellHoldsTheFontsGlyphs(t *testing.T) {
	for name, c := range map[string]struct {
		font         Font
		wantW, wantH int
	}{
		"proportional": {propFont{}, 9, 10},
		"monospace":    {metricFont{adv: 7, h: 13}, 7, 13},
		"no metrics":   {zeroFont{}, scaled(baseGlyphAdvance), scaled(baseGlyphHeight)},
	} {
		tm := NewTerminal(80, 24, 0)
		tm.SetFont(c.font)
		tm.SetBounds(Rect{W: 200, H: 100})
		if tm.CellWidth() != c.wantW || tm.CellHeight() != c.wantH {
			t.Errorf("%s: cell = %dx%d, want %dx%d", name, tm.CellWidth(), tm.CellHeight(), c.wantW, c.wantH)
		}
		pad := tm.padDev
		cols, rows := tm.Screen().Size()
		if wantC, wantR := (200-2*pad)/c.wantW, (100-2*pad)/c.wantH; cols != wantC || rows != wantR {
			t.Errorf("%s: grid = %dx%d, want %dx%d", name, cols, rows, wantC, wantR)
		}
	}
}
