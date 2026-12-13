// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"os"
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// A TrueType font's advance is the width of a space, so glyphs such as W are
// far wider than a cell. Draw clips each glyph to its own cell, which keeps the
// one-cell damage of Put exact whatever the font's metrics.
func TestTerminalViewTrueTypeGlyphsStayInTheirCell(t *testing.T) {
	data, err := os.ReadFile("../../testdata/goregular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := toolkit.NewTrueTypeFont(data, 14)
	if err != nil {
		t.Fatal(err)
	}
	for _, ru := range []rune{'W', 'M', 'g', 'é', 'j', '漢'} {
		tv := toolkit.NewTerminalView(6, 3)
		tv.Font = f
		tv.SetBounds(Rect{X: 10, Y: 10, W: 60, H: 40})
		root := newBox(Rect{X: 0, Y: 0, W: 80, H: 60}, grey, tv)
		scenetest.SelfReportOracle(t, root, 80, 60, nil, []func(){
			func() { tv.Put(2, 1, ru) },
			func() { tv.Put(3, 1, ru) },
			func() { tv.Put(2, 1, ' ') },
			func() { tv.Put(3, 1, ' ') },
			func() { tv.Put(2, 1, ru) },
		})
	}
}
