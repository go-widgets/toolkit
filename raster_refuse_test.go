// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// refuses runs f and reports a panic as a failure of the assertion, so a guard
// that is removed fails the test by what it was for and not by a crash. The
// test stops there: what follows a refusal that did not hold is not meaningful.
func refuses(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s: the refusal did not hold, the call failed with: %v", name, r)
		}
	}()
	f()
}

// A picture or a destination with no area, or pixels shorter than the declared
// size, draws nothing and does not fail.
func TestBlitImageRefusesWhatCannotBeDrawn(t *testing.T) {
	ok := Rect{W: 4, H: 4}
	cases := map[string]struct {
		dst        Rect
		src        []byte
		srcW, srcH int
		wantSome   bool
	}{
		"no source width":    {ok, gradient(8, 8), 0, 8, false},
		"no source height":   {ok, gradient(8, 8), 8, 0, false},
		"negative width":     {ok, gradient(8, 8), -8, 8, false},
		"no destination w":   {Rect{W: 0, H: 4}, gradient(8, 8), 8, 8, false},
		"no destination h":   {Rect{W: 4, H: 0}, gradient(8, 8), 8, 8, false},
		"negative dest w":    {Rect{W: -4, H: 4}, gradient(8, 8), 8, 8, false},
		"negative dest h":    {Rect{W: 4, H: -4}, gradient(8, 8), 8, 8, false},
		"short pixels":       {ok, gradient(8, 8)[:100], 8, 8, false},
		"an ordinary reduce": {ok, gradient(8, 8), 8, 8, true},
	}
	for name, tc := range cases {
		c := &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
		refuses(t, name, func() { blitImage(c, tc.dst, tc.dst, tc.src, tc.srcW, tc.srcH) })
		if (c.n > 0) != tc.wantSome {
			t.Errorf("%s: %d pixels drawn, drawn at all = %v want %v", name, c.n, c.n > 0, tc.wantSome)
		}
	}
}

// Nothing shows when the destination lies wholly outside the clip, whichever
// side, and nothing is drawn.
func TestBlitReducedOfAnInvisibleRectDrawsNothing(t *testing.T) {
	src := gradient(8, 8)
	clip := Rect{X: 0, Y: 0, W: 10, H: 10}
	for name, dst := range map[string]Rect{
		"right":   {X: 20, Y: 0, W: 4, H: 4},
		"below":   {X: 0, Y: 20, W: 4, H: 4},
		"left":    {X: -20, Y: 0, W: 4, H: 4},
		"above":   {X: 0, Y: -20, W: 4, H: 4},
		"touch x": {X: 10, Y: 0, W: 4, H: 4},
		"touch y": {X: 0, Y: 10, W: 4, H: 4},
	} {
		c := &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
		refuses(t, name, func() { blitReduced(c, dst, clip, src, 8, 8) })
		if c.n != 0 {
			t.Errorf("%s: %d pixels drawn outside the clip", name, c.n)
		}
		xlo, xhi, ylo, yhi := visibleSpans(c, dst, clip)
		if xlo != 0 || xhi != 0 || ylo != 0 || yhi != 0 {
			t.Errorf("%s: visibleSpans = %d,%d,%d,%d, want empty", name, xlo, xhi, ylo, yhi)
		}
	}
}

// A destination longer than maxSpan on an axis is not drawn, and one of exactly
// maxSpan is.
func TestBlitReducedSpanLimit(t *testing.T) {
	src := gradient(8, 8)
	for name, tc := range map[string]struct {
		dst  Rect
		want int
	}{
		"wide, at the limit": {Rect{W: maxSpan, H: 1}, 10},
		"wide, past it":      {Rect{W: maxSpan + 1, H: 1}, 0},
		"tall, at the limit": {Rect{W: 1, H: maxSpan}, 10},
		"tall, past it":      {Rect{W: 1, H: maxSpan + 1}, 0},
	} {
		c := &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
		blitReduced(c, tc.dst, Rect{W: 10, H: 10}, src, 8, 8)
		if c.n != tc.want {
			t.Errorf("%s: %d pixels drawn, want %d", name, c.n, tc.want)
		}
	}
}

// A thumbnail cell that cannot hold a sampled copy leaves no buffer behind and
// does not fail, whatever way it is unfit.
func TestThumbnailNearestRefusesEveryUnfitCell(t *testing.T) {
	for name, dst := range map[string]Rect{
		"no width":   {W: 0, H: 4},
		"negative h": {W: 4, H: -1},
		"long":       {W: 4, H: 1 << 24},
		"large":      {W: 1 << 14, H: 1 << 14},
	} {
		th := NewThumbnail(gradient(8, 8), 8, 8)
		refuses(t, name, func() { th.drawNearest(surface(10, 10), dst) })
		if len(th.nearBuf) != 0 {
			t.Errorf("%s: a buffer of %d bytes was made", name, len(th.nearBuf))
		}
	}
}
