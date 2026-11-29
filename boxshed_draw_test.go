// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// drawnBox draws w, laid out at r, into a padded surface and returns the bounding
// box of everything painted (maxX < 0 when nothing was).
func drawnBox(w Widget, r Rect) (minX, minY, maxX, maxY int) {
	const sw, sh = 320, 230
	buf := makeSurface(sw, sh)
	w.SetBounds(r)
	w.Draw(newP(buf, sw), DefaultLight())
	return nbPaintedBBox(buf, sw, sh)
}

// A column too short for its optional rows paints nothing for the rows it shed
// and nothing outside its own bounds: a label handed an empty Rect still centres
// its text on it, which left fragments at the top left of the surface.
func TestVBoxDrawSkipsShedChildren(t *testing.T) {
	r := Rect{X: 30, Y: 30, W: 240, H: 150}
	for _, h := range []int{150, 60, 30, 10} {
		v := NewVBox()
		for i := 0; i < 3; i++ {
			v.AddOptional(NewLabel("optional row"), 20, 40)
		}
		v.AddFlex(NewLabel("flexible"), 1)
		r.H = h
		minX, minY, maxX, maxY := drawnBox(v, r)
		if maxX < 0 {
			continue
		}
		if minX < r.X || minY < r.Y || maxX >= r.X+r.W || maxY >= r.Y+r.H {
			t.Errorf("h=%d paints outside %+v: X[%d..%d] Y[%d..%d]", h, r, minX, maxX, minY, maxY)
		}
	}
}

// The same for a row: a shed optional child must not paint.
func TestHBoxDrawSkipsShedChildren(t *testing.T) {
	r := Rect{X: 30, Y: 30, W: 240, H: 40}
	for _, w := range []int{240, 100, 40} {
		hb := NewHBox()
		for i := 0; i < 3; i++ {
			hb.AddOptional(NewLabel("Clear filters"), 80, 40)
		}
		hb.AddFlex(NewLabel("rest"), 1)
		r.W = w
		minX, minY, maxX, maxY := drawnBox(hb, r)
		if maxX < 0 {
			continue
		}
		if minX < r.X || minY < r.Y || maxX >= r.X+r.W || maxY >= r.Y+r.H {
			t.Errorf("w=%d paints outside %+v: X[%d..%d] Y[%d..%d]", w, r, minX, maxX, minY, maxY)
		}
	}
}

// A child with empty bounds is not drawn at all, whichever way it got them.
func TestBoxDrawSkipsEmptyBoundsChild(t *testing.T) {
	for _, vertical := range []bool{true, false} {
		spy := &drawSpy{}
		var w Widget
		if vertical {
			v := NewVBox()
			v.AddOptional(spy, 20, 1000) // never fits
			v.AddFlex(NewLabel("x"), 1)
			w = v
		} else {
			h := NewHBox()
			h.AddOptional(spy, 20, 1000)
			h.AddFlex(NewLabel("x"), 1)
			w = h
		}
		drawnBox(w, Rect{X: 30, Y: 30, W: 100, H: 60})
		if spy.draws != 0 {
			t.Errorf("vertical=%v: a shed child was drawn %d time(s)", vertical, spy.draws)
		}
		if b := spy.Bounds(); b != (Rect{}) {
			t.Errorf("vertical=%v: a shed child kept bounds %+v", vertical, b)
		}
		if spy.HitTest(35, 35) {
			t.Errorf("vertical=%v: a shed child can be hit", vertical)
		}
	}
}

// drawSpy counts Draw calls.
type drawSpy struct {
	Base
	draws int
}

func (s *drawSpy) Draw(p painter.Painter, theme *Theme) { s.draws++ }
