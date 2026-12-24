// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"testing"

	"github.com/go-widgets/painter"
)

// benchRowDamage repaints the band of one row of a tall view holding rows
// 10 000 lines, the way a host repaints the damage of a keystroke there.
func benchRowDamage(b *testing.B, w Widget, tv *TextView, row int) {
	band := tv.rowBandRect(row)
	p := painter.NewPixelPainter(make([]byte, 4*800*100), 800, 100)
	p.PushTranslate(0, -band.Y)
	p.PushClip(Rect{Y: band.Y, W: 800, H: band.H})
	theme := DefaultLight()
	b.ReportAllocs()
	for b.Loop() {
		w.Draw(p, theme)
	}
}

func benchTallText() string {
	return strings.Repeat(strings.Repeat("line07 ", 12)+"\n", 10000)
}

func BenchmarkRowDamageTextView(b *testing.B) {
	for name, row := range map[string]int{"top": 5, "bottom": 9990} {
		b.Run(name, func(b *testing.B) {
			tv := NewTextView(benchTallText())
			tv.NoVerticalScroll = true
			tv.SetBounds(Rect{W: 800, H: 300000})
			benchRowDamage(b, tv, tv, row)
		})
	}
}

func BenchmarkRowDamageCodeEditor(b *testing.B) {
	for name, row := range map[string]int{"top": 5, "bottom": 9990} {
		b.Run(name, func(b *testing.B) {
			c := NewCodeEditor(benchTallText())
			c.NoVerticalScroll = true
			c.ShowLineNumbers = true
			c.ShowMinimap = true
			c.SetBounds(Rect{W: 800, H: 300000})
			benchRowDamage(b, c, c.TextView, row)
		})
	}
}
