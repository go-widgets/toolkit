// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// A call is charged what of it fits the surface, so the pixel budget drops
// nothing that shows: four tiles, each larger than the whole budget, meet in
// the middle of the surface.
func TestWallpaperBoundedSurfaceKeepsItsTiles(t *testing.T) {
	oldPixels := maxRunPixels
	maxRunPixels = 1 << 16
	defer func() { maxRunPixels = oldPixels }()

	const side = 300 // 90000 pixels
	red := make([]byte, side*side*4)
	for i := 0; i < len(red); i += 4 {
		red[i], red[i+3] = 255, 255
	}
	// The charge does not depend on where the painter's origin is.
	for _, origin := range []int{0, 1000} {
		p := surface(64, 64)
		p.PushTranslate(-origin, -origin)
		drawWallpaper(p, NewWallpaper(red, side, side, WallpaperTile), Rect{X: origin + 32 - side, Y: origin + 32 - side, W: 2 * side, H: 2 * side})
		for _, at := range [][2]int{{0, 0}, {63, 0}, {0, 63}, {63, 63}} {
			if got := p.Buf[(at[1]*64+at[0])*4]; got != 255 {
				t.Errorf("origin %d, pixel %v: red %d, want the tile", origin, at, got)
			}
		}
	}
}
