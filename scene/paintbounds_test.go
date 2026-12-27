// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scene

import (
	"math"
	"slices"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// popup is an opaque cell with a damage sink that may paint beyond its Bounds.
type popup struct {
	cell
	toolkit.Damager
	paint Rect
}

func (p *popup) PaintBounds() Rect { return p.paint }

func newPopup(r Rect) *popup {
	p := &popup{cell: cell{col: red}}
	p.SetBounds(r)
	return p
}

// popupBox shows its children translated and may paint beyond its Bounds.
type popupBox struct {
	offsetBox
	paint Rect
}

func (b *popupBox) PaintBounds() Rect { return b.paint }

func paintRects(s *Scene) []Rect {
	return renderRects(s, painter.NewPixelPainter(make([]byte, 4*100*100), 100, 100))
}

func wantRects(t *testing.T, step string, got []Rect, want ...Rect) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: damage %v, want %v", step, got, want)
	}
}

// What a widget may paint is repainted when it changes, where it was and where
// it is, and reports are clipped to it instead of the Bounds.
func TestPaintBoundsDamage(t *testing.T) {
	p := newPopup(Rect{X: 10, Y: 10, W: 20, H: 20})
	root := newGroup(Rect{W: 100, H: 100}, grey, p)
	s := New(root)
	paintRects(s)

	p.paint = Rect{X: 50, Y: 50, W: 10, H: 10}
	wantRects(t, "opening", paintRects(s), Rect{X: 10, Y: 10, W: 50, H: 50})
	wantRects(t, "idle", paintRects(s))

	p.MarkDirtyRect(Rect{X: 40, Y: 40, W: 5, H: 5})
	wantRects(t, "report outside the bounds", paintRects(s), Rect{X: 50, Y: 50, W: 5, H: 5})
	p.MarkDirtyRect(Rect{X: 45, Y: 45, W: 20, H: 20})
	wantRects(t, "report past the paint bounds", paintRects(s), Rect{X: 55, Y: 55, W: 5, H: 5})
	p.MarkDirty()
	wantRects(t, "whole widget", paintRects(s), Rect{X: 10, Y: 10, W: 50, H: 50})

	s.Invalidate(p)
	wantRects(t, "invalidate", paintRects(s), Rect{X: 10, Y: 10, W: 50, H: 50})
	p.paint = Rect{X: 10, Y: 10, W: 70, H: 30}
	s.Invalidate(p)
	wantRects(t, "invalidate after a change", s.damage.Rects(),
		Rect{X: 10, Y: 10, W: 50, H: 50}, Rect{X: 10, Y: 10, W: 70, H: 30})
	paintRects(s)

	p.paint = Rect{}
	wantRects(t, "closing", paintRects(s), Rect{X: 10, Y: 10, W: 70, H: 30})

	p.paint = Rect{X: 10, Y: 10, W: 70, H: 30}
	paintRects(s)
	p.paint = Rect{} // not yet rendered: removal repaints what was painted
	root.kids = nil
	wantRects(t, "removal", paintRects(s), Rect{X: 10, Y: 10, W: 70, H: 30})
}

// The Bounds are always repainted, whatever PaintBounds says.
func TestPaintBoundsOdd(t *testing.T) {
	bounds := Rect{X: 10, Y: 10, W: 20, H: 20}
	const l = reportLimit
	for name, c := range map[string]struct{ paint, want Rect }{
		"empty":          {Rect{}, bounds},
		"negative":       {Rect{X: 50, Y: 50, W: -3, H: 4}, bounds},
		"elsewhere":      {Rect{X: 100, Y: 0, W: 5, H: 5}, Rect{X: 10, Y: 0, W: 95, H: 30}},
		"huge":           {Rect{W: math.MaxInt, H: math.MaxInt}, Rect{W: l, H: l}},
		"from far left":  {Rect{X: math.MinInt, Y: math.MinInt, W: math.MaxInt, H: math.MaxInt}, Rect{X: -l, Y: -l, W: l + 30, H: l + 30}},
		"beyond the end": {Rect{X: math.MaxInt, Y: math.MaxInt, W: math.MaxInt, H: math.MaxInt}, bounds},
	} {
		p := newPopup(bounds)
		p.paint = c.paint
		s := New(newGroup(Rect{W: 100, H: 100}, grey, p))
		paintRects(s)
		p.MarkDirty()
		if got := paintRects(s); !slices.Equal(got, []Rect{c.want}) {
			t.Errorf("%s: damage %v, want %v", name, got, c.want)
		}
	}
}

// PaintBounds says where a widget may paint, not where it is opaque: what lies
// under the part outside the Bounds is still drawn.
func TestPaintBoundsIsNotOpaque(t *testing.T) {
	under := newGhost(Rect{X: 50, Y: 50, W: 10, H: 10}, blue)
	p := newPopup(Rect{X: 10, Y: 10, W: 20, H: 20})
	p.paint = Rect{X: 40, Y: 40, W: 30, H: 30}
	root := newGroup(Rect{W: 100, H: 100}, grey, under, p)
	s := New(root)
	paintRects(s)
	under.draws, root.selfDraw = 0, 0
	s.Invalidate(under)
	paintRects(s)
	if under.draws != 1 || root.selfDraw != 1 {
		t.Errorf("under drawn %d times, background %d times, want 1 and 1", under.draws, root.selfDraw)
	}
}

// Moving to another container vacates all the widget painted, and a scroll of a
// widget's children repaints all it may paint.
func TestPaintBoundsMoveAndScroll(t *testing.T) {
	p := newPopup(Rect{X: 10, Y: 10, W: 20, H: 20})
	p.paint = Rect{X: 10, Y: 10, W: 40, H: 20}
	left := newGroup(Rect{W: 100, H: 50}, grey, p)
	box := &popupBox{}
	box.SetBounds(Rect{Y: 50, W: 20, H: 20})
	box.paint = Rect{Y: 50, W: 80, H: 20}
	s := New(newGroup(Rect{W: 100, H: 100}, grey, left, box))
	paintRects(s)

	box.dy = 3
	wantRects(t, "scroll", paintRects(s), Rect{Y: 50, W: 80, H: 20})

	left.kids = nil
	box.kids = []toolkit.Widget{p}
	p.paint = Rect{}
	got := paintRects(s)
	if !slices.Contains(got, Rect{X: 10, Y: 10, W: 40, H: 20}) {
		t.Errorf("move: damage %v does not cover where the widget was", got)
	}
}
