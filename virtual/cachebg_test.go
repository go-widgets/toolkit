// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

type painterT = painter.Painter

var otherBG = toolkit.RGBA{R: 200, G: 30, B: 30, A: 255}

func cachedList(bg toolkit.RGBA) *VirtualList[int] {
	v := newCacheList(gapRender, 5)
	v.CacheKey = func(_ int, item int) string { return strconv.Itoa(item) }
	v.CacheBackground = bg
	return v
}

// Assigning CacheBackground on a list whose tiles are warm must repaint with
// the new colour, exactly as a new list holding that colour does: the tile key
// does not name the colour, so the cache has to notice it by itself. This is
// immediate-mode drawing, with no scene and no damage report.
func TestCacheBackgroundAssignmentDropsWarmTiles(t *testing.T) {
	const w, h = 40, 100
	th := toolkit.DefaultDark()

	warm := cachedList(cacheBG)
	warm.Draw(filledSurface(w, h, cacheBG), th)
	warm.Draw(filledSurface(w, h, cacheBG), th) // hits: the tiles are warm
	warm.CacheBackground = otherBG

	got := filledSurface(w, h, otherBG)
	warm.Draw(got, th)
	want := filledSurface(w, h, otherBG)
	cachedList(otherBG).Draw(want, th) // cold cache, same colour from the start

	if !bytes.Equal(got.Buf, want.Buf) {
		t.Error("a warm list repainted after CacheBackground was assigned differs from a new list holding that colour")
	}

	// And the new tiles are cached again: the next frame is a hit, not a re-render.
	calls := 0
	warm.Render = func(p painterT, th *toolkit.Theme, r toolkit.Rect, i, item int) {
		calls++
		gapRender(p, th, r, i, item)
	}
	warm.Draw(filledSurface(w, h, otherBG), th)
	if calls != 0 {
		t.Errorf("tiles rebuilt with the new colour were not kept: %d re-renders on the next frame", calls)
	}
}

// With the colour unchanged the warm tiles are kept (no needless rebuild).
func TestCacheBackgroundUnchangedKeepsTiles(t *testing.T) {
	const w, h = 40, 100
	th := toolkit.DefaultDark()
	v := cachedList(cacheBG)
	v.Draw(filledSurface(w, h, cacheBG), th)
	calls := 0
	v.Render = func(p painterT, th *toolkit.Theme, r toolkit.Rect, i, item int) {
		calls++
		gapRender(p, th, r, i, item)
	}
	v.CacheBackground = cacheBG
	v.Draw(filledSurface(w, h, cacheBG), th)
	if calls != 0 {
		t.Errorf("assigning the same CacheBackground rebuilt %d tiles", calls)
	}
}
