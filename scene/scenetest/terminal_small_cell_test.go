// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// Draw does not clip a glyph to its cell: with a pinned cell smaller than the
// glyph box the glyph spills into cells that were never damaged. markCell then
// reports the whole view, so the frame stays equal to a full repaint.
func TestTerminalViewSmallCellsReportEnoughDamage(t *testing.T) {
	for _, c := range []struct {
		name string
		w, h int
		ru   rune
	}{
		{"narrow cell", 3, 4, 'W'},
		{"narrow cell, 12 high", 3, 12, 'W'},
		{"short cell", 8, 3, 'g'},
	} {
		tv := toolkit.NewTerminalView(8, 4)
		tv.SetCellSize(c.w, c.h)
		tv.SetBounds(Rect{X: 10, Y: 10, W: 24, H: 16})
		root := newBox(Rect{X: 0, Y: 0, W: 60, H: 60}, grey, tv)
		scenetest.SelfReportOracle(t, root, 60, 60, nil, []func(){
			func() { tv.Put(1, 1, c.ru) },
			func() { tv.Put(1, 1, ' ') },
			func() { tv.Put(1, 1, c.ru) },
			func() { tv.CursorVisible().Set(true) },
			func() { tv.CursorCol().Set(2) },
		})
	}
}
