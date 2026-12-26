// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// The bound on the calls of one Draw counts from the first row or tile that
// shows, not from the start of the rectangle: a wallpaper scrolled far past
// its top or left edge still covers the surface (toolkit#725).
func TestWallpaperBoundCountsFromTheFirstShownRow(t *testing.T) {
	oldPixels := maxRunPixels
	maxRunPixels = 1 << 16
	defer func() { maxRunPixels = oldPixels }()

	const side, far = 64, 5000
	red := make([]byte, 8*8*4)
	for i := 0; i < len(red); i += 4 {
		red[i], red[i+3] = 255, 255
	}
	gradient := NewWallpaper(nil, 0, 0, WallpaperFill)
	gradient.Top, gradient.Bottom = RGBA{R: 255, A: 255}, RGBA{R: 255, G: 255, A: 255}
	for name, w := range map[string]*Wallpaper{
		"gradient": gradient,
		"tile":     NewWallpaper(red, 8, 8, WallpaperTile),
	} {
		p := surface(side, side)
		p.PushTranslate(-far, -far)
		drawWallpaper(p, w, Rect{W: 2 * far, H: 2 * far})
		for _, at := range [][2]int{{0, 0}, {side - 1, 0}, {0, side - 1}, {side - 1, side - 1}} {
			if got := p.Buf[(at[1]*side+at[0])*4]; got != 255 {
				t.Errorf("%s, pixel %v: red %d, want the wallpaper", name, at, got)
			}
		}
	}
}

// A clip and a surface that do not meet leave nothing to show, even where each
// of them alone shows part of r.
func TestWallpaperClipOffTheSurfaceAsksForNothing(t *testing.T) {
	p := surface(64, 64)
	p.PushClip(Rect{X: 100, W: 10, H: 10})
	if xlo, xhi, ylo, yhi := wallpaperSpans(p, Rect{W: 200, H: 64}); xlo != 0 || xhi != 0 || ylo != 0 || yhi != 0 {
		t.Errorf("spans %d %d %d %d, want none", xlo, xhi, ylo, yhi)
	}
}

// A rectangle that lies wholly off the surface asks for nothing, whichever
// axis it misses on.
func TestWallpaperOffTheSurfaceAsksForNothing(t *testing.T) {
	p := surface(64, 64)
	p.PushTranslate(-1000, -1000)
	for _, r := range []Rect{
		{X: 1000, Y: 0, W: 64, H: 64},
		{X: 0, Y: 1000, W: 64, H: 64},
		{X: 0, Y: 0, W: 64, H: 64},
	} {
		if xlo, xhi, ylo, yhi := wallpaperSpans(p, r); xlo != 0 || xhi != 0 || ylo != 0 || yhi != 0 {
			t.Errorf("%v: spans %d %d %d %d, want none", r, xlo, xhi, ylo, yhi)
		}
	}
}
