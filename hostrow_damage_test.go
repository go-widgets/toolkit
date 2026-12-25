// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// A host row renderer may paint anywhere it likes. What reaches the buffer must
// stay inside what a change of that row reports, or a partial repaint leaves it
// behind.
var spillInk = RGBA{R: 255, B: 255, A: 255}

func spill(p painter.Painter, rc Rect) {
	p.FillRect(Rect{X: rc.X - 40, Y: rc.Y - 40, W: rc.W + 80, H: rc.H + 80}, spillInk)
}

func hostRowPixels(t *testing.T, draw func(p painter.Painter)) Rect {
	t.Helper()
	const w, h = 200, 200
	buf := make([]byte, w*h*4)
	draw(painter.NewPixelPainter(buf, w, h))
	x0, y0, x1, y1 := w, h, 0, 0
	for y := range h {
		for x := range w {
			i := (y*w + x) * 4
			if buf[i] == 255 && buf[i+1] == 0 && buf[i+2] == 255 {
				x0, y0 = min(x0, x), min(y0, y)
				x1, y1 = max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x1 <= x0 {
		t.Fatal("the renderer painted nothing")
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// spillCase is one widget whose row 3 has a renderer that paints far outside it.
type spillCase struct {
	name string
	// build returns the widget, drawn at bounds, and a change of row 3.
	build func() (Widget, func())
}

func spillCases(rows int) []spillCase {
	bounds := Rect{X: 30, Y: 30, W: 120, H: 140}
	items := make([]string, rows)
	for i := range items {
		items[i] = "row"
	}
	list := func(sectioned bool) func() (Widget, func()) {
		return func() (Widget, func()) {
			l := NewListBox(items)
			if sectioned {
				l.Sections = []ListSection{{Title: "head", Items: items}}
			}
			l.ItemRenderer = func(p painter.Painter, _ *Theme, rc Rect, i int, _ string, _ bool, _ RGBA) {
				if i == 3 {
					spill(p, rc)
				}
			}
			l.SetBounds(bounds)
			return l, func() { l.Selected().Set(3) }
		}
	}
	tree := func() (Widget, func()) {
		root := &TreeNode{Label: "r", Expanded: true}
		for range rows {
			root.Children = append(root.Children, &TreeNode{Label: "row"})
		}
		v := NewTreeView(root)
		v.HideRoot = true
		v.RowRenderer = func(p painter.Painter, _ *Theme, rc Rect, n *TreeNode, _ bool, _ RGBA) {
			if n == root.Children[3] {
				spill(p, rc)
			}
		}
		v.SetBounds(bounds)
		return v, func() { v.Selected().Set(root.Children[3]) }
	}
	return []spillCase{
		{"list", list(false)},
		{"sectioned list", list(true)},
		{"tree", tree},
	}
}

func TestHostRowRendererStaysInsideTheRowDamage(t *testing.T) {
	for _, rows := range []int{5, 40} { // everything visible, and overflowing
		for _, c := range spillCases(rows) {
			w, change := c.build()
			s := &recSink{}
			w.(interface{ SetDamageSink(DamageSink) }).SetDamageSink(s)
			w.Draw(painter.NewPixelPainter(make([]byte, 200*200*4), 200, 200), DefaultLight())
			change()
			if len(s.got) == 0 {
				t.Fatalf("%s/%d: no damage", c.name, rows)
			}
			d := s.got[len(s.got)-1]
			d.X, d.Y = d.X+w.Bounds().X, d.Y+w.Bounds().Y
			got := hostRowPixels(t, func(p painter.Painter) { w.Draw(p, DefaultLight()) })
			if got.X < d.X || got.Y < d.Y || got.X+got.W > d.X+d.W || got.Y+got.H > d.Y+d.H {
				t.Errorf("%s/%d: renderer painted %v, the row change damages %v", c.name, rows, got, d)
			}
		}
	}
}

// The reach of a fallback chain is its tallest face's, and a synthetic style
// reaches at least as far as the face it is made from.
func TestInkOverhangOfFallbackAndSyntheticFonts(t *testing.T) {
	small, err := NewTrueTypeFont(testFontTTF, 10)
	if err != nil {
		t.Fatal(err)
	}
	big, err := NewTrueTypeFont(testFontTTF, 40)
	if err != nil {
		t.Fatal(err)
	}
	hs, _ := inkOverhang(small)
	hb, _ := inkOverhang(big)
	if hb <= hs {
		t.Fatalf("reach: big %d, small %d", hb, hs)
	}
	chain, err := NewFallbackFont(small, big)
	if err != nil {
		t.Fatal(err)
	}
	if h, known := inkOverhang(chain); !known || h != hb {
		t.Errorf("fallback chain: %d %v, want the tallest face's %d", h, known, hb)
	}
	bold, err := NewSyntheticBoldFont(big)
	if err != nil {
		t.Fatal(err)
	}
	italic, err := NewSyntheticItalicFont(big)
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]Font{"bold": bold, "italic": italic} {
		if h, known := inkOverhang(f); !known || h < hb {
			t.Errorf("synthetic %s: %d %v, want at least %d", name, h, known, hb)
		}
	}
}

// A font of the host's own may paint anywhere, so a change of a row costs the
// whole widget, and the renderer is clipped to the widget, not to the row.
func TestHostRowRendererWithAnUnknownFontIsClippedToTheWidget(t *testing.T) {
	bounds := Rect{X: 30, Y: 30, W: 120, H: 140}
	l := NewListBox([]string{"a", "b", "c", "d", "e"})
	l.Font = ownFont{NewBitmapFont(1)}
	var row Rect
	l.ItemRenderer = func(p painter.Painter, _ *Theme, rc Rect, i int, _ string, _ bool, _ RGBA) {
		if i == 3 {
			row = rc
			spill(p, rc)
		}
	}
	l.SetBounds(bounds)
	got := hostRowPixels(t, func(p painter.Painter) { l.Draw(p, DefaultLight()) })
	y0 := max(row.Y-40, bounds.Y)
	want := Rect{X: bounds.X, Y: y0, W: bounds.W, H: min(row.Y+row.H+40, bounds.Y+bounds.H) - y0}
	if got != want {
		t.Errorf("renderer painted %v, want %v", got, want)
	}
}
