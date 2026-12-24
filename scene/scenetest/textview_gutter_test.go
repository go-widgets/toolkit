// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"os"
	"strings"
	"testing"

	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// wideEight is a font whose digit 8 is wider than its other glyphs, as digits
// are in Georgia.
type wideEight struct{ toolkit.Font }

func (f wideEight) Measure(s string) int { return f.Font.Measure(s) + 4*strings.Count(s, "8") }

func TestTextViewEditsReportAGutterThatWidens(t *testing.T) {
	data, err := os.ReadFile("../../testdata/goregular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := toolkit.NewTrueTypeFont(data, 14)
	if err != nil {
		t.Fatal(err)
	}
	v := toolkit.NewTextView(strings.Repeat("abc\n", 6) + "abc")
	v.ShowLineNumbers = true
	v.Font = wideEight{f}
	v.SetBounds(toolkit.Rect{X: 5, Y: 5, W: 400, H: 300})
	root := newBox(toolkit.Rect{X: 0, Y: 0, W: 410, H: 310}, grey, v)
	key := func(code string) func() {
		return func() { v.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code}) }
	}
	scenetest.SelfReportOracle(t, root, 410, 310, nil, []func(){
		func() { v.CursorLine().Set(6); v.CursorCol().Set(3) },
		key("Enter"),
		key("Backspace"),
	})
}
