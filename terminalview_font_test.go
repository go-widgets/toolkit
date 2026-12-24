// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// A font set after the layout re-tiles the grid at once (#720).
func TestTerminalViewSetFontResizesTheCell(t *testing.T) {
	v := NewTerminalView(4, 2)
	s := &recSink{}
	v.SetBounds(Rect{W: 200, H: 100})
	v.SetDamageSink(s)
	f := NewBitmapFont(3)
	v.SetFont(f)
	if w, h := v.CellWidth(), v.CellHeight(); w != f.Advance() || h != f.Height() {
		t.Fatalf("cell = %dx%d, want %dx%d", w, h, f.Advance(), f.Height())
	}
	if len(s.got) == 0 {
		t.Fatal("the re-tiled view reports no damage")
	}
}

// Pinned axes survive a font change, and before the layout there is no cell.
func TestTerminalViewSetFontKeepsPinsAndWaitsForBounds(t *testing.T) {
	v := NewTerminalView(4, 2)
	v.SetFont(NewBitmapFont(3))
	if w, h := v.CellWidth(), v.CellHeight(); w != 0 || h != 0 {
		t.Fatalf("cell before SetBounds = %dx%d, want 0x0", w, h)
	}
	v.SetCellSize(11, 0)
	v.SetBounds(Rect{W: 200, H: 100})
	f := NewBitmapFont(4)
	v.SetFont(f)
	if w, h := v.CellWidth(), v.CellHeight(); w != 11 || h != f.Height() {
		t.Fatalf("cell = %dx%d, want 11x%d", w, h, f.Height())
	}
}
