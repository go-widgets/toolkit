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
	maxRuns, maxRunPixels = 64, 1<<16
	defer func() { maxRuns, maxRunPixels = oldRuns, oldPixels }()

	p := &translatingBlits{PixelPainter: surface(8, 8)}
	drawWallpaper(p, NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile), Rect{W: 1 << 30, H: 1 << 30})
	// A 1x1 picture is drawn as a 128x128 block, so four fill the budget.
	if p.blits != 4 {
		t.Errorf("%d blits, want 4", p.blits)
	}

	q := &translatingFills{translatingBlits: &translatingBlits{PixelPainter: surface(8, 64)}}
	drawWallpaper(q, NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}), Rect{W: 1 << 14, H: 64})
	if q.fills != 4 {
		t.Errorf("%d gradient bands, want 4", q.fills)
	}

	// A clip beside the wallpaper leaves no width to divide the budget by.
	s := surface(8, 8)
	s.PushClip(Rect{X: 100, W: 4, H: 8})
	drawWallpaper(s, NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}), Rect{W: 8, H: 8})
}
