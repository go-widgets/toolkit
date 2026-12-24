// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"testing"
)

// wideEight is a font whose digit 8 is wider than its other glyphs, as digits
// are in Georgia.
type wideEight struct{ Font }

func (f wideEight) Measure(s string) int { return f.Font.Measure(s) + 4*strings.Count(s, "8") }

// A gutter that widens without gaining a digit shifts the rows above the edit
// too.
func TestTextViewEditThatWidensTheGutterDamagesTheWholeView(t *testing.T) {
	v := NewTextView(edLines(7))
	v.ShowLineNumbers = true
	v.Font = wideEight{v.EffectiveFont()}
	s := editFixture(v, nil, func() { v.CursorLine().Set(6); v.CursorCol().Set(4) })
	press(v, "Enter")
	if !wholeReported(s) {
		t.Errorf("reported %v, want the whole view", s.got)
	}
}
