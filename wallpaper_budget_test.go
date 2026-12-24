// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

type translatingFills struct {
	*translatingBlits
	fills int
}

func (p *translatingFills) FillRect(r painter.Rect, ink RGBA) {
	p.fills++
	p.translatingBlits.FillRect(r, ink)
}

// With no clip to go by, the pixels a wallpaper asks a back-end to work on are
// bounded, not only the number of calls: a tile block or a gradient row may be
// very large.
func TestWallpaperPixelsAreBounded(t *testing.T) {
	oldRuns, oldPixels := maxRuns, maxRunPixels
	maxRuns, maxRunPixels = 1<<20, 1<<16
	defer func() { maxRuns, maxRunPixels = oldRuns, oldPixels }()

	p := &translatingBlits{PixelPainter: surface(8, 8)}
	drawWallpaper(p, NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile), Rect{W: 1 << 30, H: 1 << 30})
	// A 1x1 picture is drawn as a 128x128 block, of which the 8x8 surface can
	// hold 64 pixels.
	if p.blits != 1024 {
		t.Errorf("%d blits, want 1024", p.blits)
	}

	q := &translatingFills{translatingBlits: &translatingBlits{PixelPainter: surface(8, 64)}}
	drawWallpaper(q, NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}), Rect{W: 1 << 14, H: 1 << 20})
	// Each row can paint the 8 pixels of the surface's width.
	if q.fills != 1<<13 {
		t.Errorf("%d gradient bands, want %d", q.fills, 1<<13)
	}

	// A clip beside the wallpaper leaves no width to divide the budget by.
	s := surface(8, 8)
	s.PushClip(Rect{X: 100, W: 4, H: 8})
	drawWallpaper(s, NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}), Rect{W: 8, H: 8})
}
