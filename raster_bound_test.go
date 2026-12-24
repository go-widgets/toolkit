// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"math/bits"
	"math/rand"
	"runtime"
	"testing"

	"github.com/go-widgets/painter"
)

// translating is a back-end that clips and TRANSLATES but has no image
// primitive, like the surface a ScrollView or a popover host draws on: what a
// widget calls "y = 100" lands wherever the pushed offsets say.
type translating struct{ noImage }

func (n *translating) PushTranslate(dx, dy int) { n.p.PushTranslate(dx, dy) }
func (n *translating) PopTranslate()            { n.p.PopTranslate() }

// countTranslating counts the pixels handed to PutPixel.
type countTranslating struct {
	translating
	n int
}

func (c *countTranslating) PutPixel(x, y int, ink RGBA) {
	c.n++
	c.translating.PutPixel(x, y, ink)
}

// lowerWalk makes the work bound small for the rest of the test.
func lowerWalk(t *testing.T, n int) {
	t.Helper()
	old := maxWalk
	maxWalk = n
	t.Cleanup(func() { maxWalk = old })
}

// A back-end that translates must get the picture the primitive draws under the
// same translation: the surface size says nothing about where the logical
// rectangle lands. Positive and negative offsets, a picture wholly on the
// surface and one half off it.
func TestBlitReducedFollowsTheTranslation(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for _, translucent := range []bool{false, true} {
		src := randomSource(rng, 60, 60, translucent)
		for _, tc := range []struct{ tx, ty, ax, ay int }{
			{-100, -100, 5, 3}, // y = 100 shown at 0
			{-10, -10, 5, 3},
			{50, 20, 5, 3}, // logical coordinates below zero
			{0, 0, 5, 3},
			{-35, 12, -10, 20}, // half off the left edge
			{8, -8, 25, 30},    // half off the bottom edge
		} {
			dst := Rect{X: -tc.tx + tc.ax, Y: -tc.ty + tc.ay, W: 30, H: 30}

			want := grounded(40, 40)
			want.PushTranslate(tc.tx, tc.ty)
			blitImage(want, dst, dst, src, 60, 60)

			got := grounded(40, 40)
			tr := &translating{noImage{basePainter{p: got}}}
			tr.PushTranslate(tc.tx, tc.ty)
			blitImage(tr, dst, dst, src, 60, 60)

			bound := 0
			if translucent {
				bound = 2
			}
			if d := maxByteDiff(got.Buf, want.Buf); d > bound {
				t.Fatalf("translate %d,%d dst %v translucent=%v: differs from the primitive by %d (bound %d)",
					tc.tx, tc.ty, dst, translucent, d, bound)
			}
		}
	}
}

// The enlarged path walks logical coordinates as well, and must not lean on the
// surface size either.
func TestBlitNearestFollowsTheTranslation(t *testing.T) {
	src := gradient(6, 5)
	dst := Rect{X: -95, Y: -95, W: 18, H: 15}
	want := grounded(40, 40)
	want.PushTranslate(-100, -100)
	blitImage(want, dst, dst, src, 6, 5)

	got := grounded(40, 40)
	tr := &translating{noImage{basePainter{p: got}}}
	tr.PushTranslate(-100, -100)
	blitImage(tr, dst, dst, src, 6, 5)
	sameBytes(t, "translated, enlarged", got, want)
}

// Without a translation the surface is the whole story, and the walk is cropped
// to it: a picture shown mostly off a small surface visits only what shows.
func TestBlitCropsToTheSurfaceOnlyWithoutTranslation(t *testing.T) {
	src := gradient(8, 8)
	big := Rect{X: -1 << 20, Y: -1 << 20, W: 1 << 21, H: 1 << 21}
	dst := Rect{X: -2, Y: -2, W: 4000, H: 3}

	plain := &countPixels{noImage: &noImage{basePainter{p: surface(10, 10)}}}
	blitImage(plain, dst, big, src, 8, 8)
	if plain.n > 10*3 {
		t.Fatalf("visited %d pixels on a 10x10 surface, want at most 30", plain.n)
	}

	tr := &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
	blitImage(tr, dst, big, src, 8, 8)
	if tr.n <= 10*3 {
		t.Fatalf("a translating back-end was cropped to its surface (%d pixels)", tr.n)
	}
}

// An extreme destination or clip costs a bounded amount of work and memory, and
// does not panic, on every kind of back-end.
func TestBlitOfExtremeRectsIsBounded(t *testing.T) {
	lowerWalk(t, 1000)
	hi, lo := maxIntValue, -maxIntValue-1
	src := gradient(8, 8)
	everything := Rect{X: lo, Y: lo, W: hi, H: hi}
	cases := map[string]struct{ dst, clip Rect }{
		"reduced, huge on one axis":    {Rect{X: 0, Y: 0, W: 4, H: 1 << 20}, everything},
		"reduced, past the int range":  {Rect{X: hi - 3, Y: 0, W: 2, H: 4}, everything},
		"reduced, at the low end":      {Rect{X: lo, Y: lo, W: 4, H: 4}, everything},
		"reduced, longer than allowed": {Rect{X: lo, Y: lo, W: 4, H: hi}, everything},
		"enlarged, huge":               {Rect{X: lo / 2, Y: lo / 2, W: hi, H: hi}, everything},
		"enlarged, clip at the end":    {Rect{X: 0, Y: 0, W: hi, H: hi}, Rect{X: hi - 5, Y: hi - 5, W: hi, H: hi}},
		"empty clip":                   {Rect{X: 0, Y: 0, W: 4, H: 4}, Rect{X: 0, Y: 0, W: -3, H: 5}},
		"clip wraps":                   {Rect{X: 0, Y: 0, W: 4, H: 4}, Rect{X: hi, Y: hi, W: hi, H: hi}},
	}
	for name, tc := range cases {
		for kind, mk := range map[string]func() *countTranslating{
			"translating": func() *countTranslating {
				return &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
			},
		} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			c := mk()
			refuses(t, name, func() { blitImage(c, tc.dst, tc.clip, src, 8, 8) })
			runtime.ReadMemStats(&after)
			if c.n > 1000 {
				t.Errorf("%s/%s: %d pixels visited, bound 1000", name, kind, c.n)
			}
			if got := after.TotalAlloc - before.TotalAlloc; got > 2<<20 {
				t.Errorf("%s/%s: allocated %d bytes", name, kind, got)
			}
		}
		// A back-end that cannot translate is cropped to its surface as well.
		refuses(t, name, func() { blitImage(&noImage{basePainter{p: surface(10, 10)}}, tc.dst, tc.clip, src, 8, 8) })
		refuses(t, name, func() { blitImage(&noImageNoClip{basePainter{p: surface(10, 10)}}, tc.dst, tc.clip, src, 8, 8) })
	}
}

// The work bound draws the top of what shows and leaves the rest: it is a bound,
// not a refusal.
func TestBlitWorkBoundKeepsTheTop(t *testing.T) {
	lowerWalk(t, 40)
	src := gradient(8, 8)
	dst := Rect{X: 0, Y: 0, W: 10, H: 1 << 20}
	c := &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
	blitImage(c, dst, dst, src, 8, 8)
	if c.n != 40 {
		t.Fatalf("%d pixels drawn, want the top 4 rows of 10 = 40", c.n)
	}
	// A row wider than the bound is cut at the bound, not drawn whole.
	lowerWalk(t, 3)
	c = &countTranslating{translating: translating{noImage{basePainter{p: surface(10, 10)}}}}
	blitImage(c, Rect{W: 10, H: 1 << 20}, Rect{W: 10, H: 1 << 20}, src, 8, 8)
	if c.n != 3 {
		t.Fatalf("%d pixels drawn, want the first 3 of the first row", c.n)
	}
}

// Rendering in tiles must give what one big scratch gives: cut the picture in
// pieces of a few pixels and compare it with the default tiling.
func TestBlitReducedTilesJoinSeamlessly(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	oldW, oldPix := reducedTileW, reducedTilePixels
	t.Cleanup(func() { reducedTileW, reducedTilePixels = oldW, oldPix })
	for _, translucent := range []bool{false, true} {
		src := randomSource(rng, 31, 23, translucent)
		for _, dst := range []Rect{{X: 1, Y: 2, W: 17, H: 11}, {X: -3, Y: -2, W: 30, H: 7}, {X: 0, Y: 0, W: 5, H: 40}} {
			reducedTileW, reducedTilePixels = oldW, oldPix
			want := grounded(24, 24)
			blitImage(&noImage{basePainter{p: want}}, dst, dst, src, 31, 23)
			for _, tile := range [][2]int{{3, 7}, {1, 1}, {4, 2}, {100, 5}} {
				reducedTileW, reducedTilePixels = tile[0], tile[1]
				got := grounded(24, 24)
				blitImage(&noImage{basePainter{p: got}}, dst, dst, src, 31, 23)
				sameBytes(t, "tiled", got, want)
			}
		}
	}
}

// The scratch is a bounded, reused buffer: a draw over a large surface costs a
// few kilobytes, not a buffer the size of the surface.
func TestBlitReducedDoesNotAllocateTheSurface(t *testing.T) {
	src := gradient(300, 200)
	dst := Rect{X: 0, Y: 0, W: 900, H: 150}
	s := surface(1000, 700)
	p := &noImage{basePainter{p: s}}
	blitImage(p, dst, dst, src, 300, 200) // warm the pool
	const runs = 20
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < runs; i++ {
		blitImage(p, dst, dst, src, 300, 200)
	}
	runtime.ReadMemStats(&after)
	// A few KiB when the pool keeps its buffer; under -race a Pool drops some
	// puts at random, so a draw may cost a scratch (256 KiB) and the instrumented
	// copies around it, measured a little above two. Either way it stays below the
	// 2.8 MB the surface would cost.
	if per := (after.TotalAlloc - before.TotalAlloc) / runs; per > 4*4*uint64(reducedTilePixels) {
		t.Fatalf("%d bytes allocated per draw, want at most four scratches", per)
	}
}

func TestImageBytesAndPixelsFit(t *testing.T) {
	half := 1 << (bits.UintSize/2 - 1)
	for _, tc := range []struct {
		w, h int
		n    int
		ok   bool
	}{
		{3, 2, 24, true},
		{0, 2, 0, false},
		{2, 0, 0, false},
		{-1, 5, 0, false},
		{half, half, 0, false}, // half*half*4 wraps to 0
		{half, half - 1, 0, false},
		{1, maxIntValue/4 + 1, 0, false},
		{maxIntValue / 4, 1, maxIntValue / 4 * 4, true},
	} {
		n, ok := imageBytes(tc.w, tc.h)
		if ok != tc.ok || (ok && n != tc.n) {
			t.Errorf("imageBytes(%d, %d) = %d, %v; want %d, %v", tc.w, tc.h, n, ok, tc.n, tc.ok)
		}
	}
	if !pixelsFit(make([]byte, 24), 3, 2) || pixelsFit(make([]byte, 23), 3, 2) {
		t.Error("pixelsFit does not compare the length with w*h*4")
	}
	if pixelsFit(nil, half, half) {
		t.Error("nil pixels fit a picture whose size wraps")
	}
}

// A picture whose declared size wraps to a small number must be refused by
// every widget that holds one, not read as an empty-looking valid image.
func TestWrappingPictureSizesAreRefused(t *testing.T) {
	half := 1 << (bits.UintSize/2 - 1)
	s := surface(20, 20)
	area := Rect{X: 0, Y: 0, W: 20, H: 20}

	im := &Image{W: half, H: half}
	im.SetBounds(area)
	refuses(t, "Image.Draw", func() { im.Draw(s, DefaultDark()) })

	for _, useArea := range []bool{false, true} {
		th := &Thumbnail{IW: half, IH: half, Area: useArea}
		th.SetBounds(area)
		if th.hasImage() {
			t.Fatal("a thumbnail with wrapping dimensions has an image")
		}
		refuses(t, "Thumbnail.Draw", func() { th.Draw(s, DefaultDark()) })
	}
	if (&Toast{IW: half, IH: half}).hasImage() {
		t.Fatal("a toast with wrapping dimensions has an image")
	}
	if (&Wallpaper{IW: half, IH: half}).hasImage() {
		t.Fatal("a wallpaper with wrapping dimensions has an image")
	}
	blank := surface(20, 20)
	refuses(t, "blitImage", func() { blitImage(&noImage{basePainter{p: blank}}, area, area, nil, half, half) })
	for i, b := range blank.Buf {
		if b != 0 {
			t.Fatalf("byte %d painted from a picture with no pixels", i)
		}
	}
}

// A thumbnail cell too large to hold a sampled copy draws no picture instead of
// asking for the memory; a cell that wraps is refused too.
func TestThumbnailRefusesAHugeCell(t *testing.T) {
	th := NewThumbnail(gradient(8, 8), 8, 8)
	s := surface(10, 10)
	huge := Rect{W: 1 << 14, H: 1 << 14}
	refuses(t, "drawNearest, tall", func() { th.drawNearest(s, Rect{W: 4, H: 1 << 24}) })
	refuses(t, "drawNearest, huge", func() { th.drawNearest(s, huge) })
	refuses(t, "drawArea, huge", func() { th.drawArea(s, huge) })
	if th.nearBuf != nil || th.areaCache != nil {
		t.Fatal("a buffer was made for a destination past the bound")
	}
	for _, r := range []Rect{{W: 0, H: 4}, {W: 4, H: -1}} {
		if _, ok := thumbBytes(r); ok {
			t.Fatalf("thumbBytes accepted %v", r)
		}
	}
	if n, ok := thumbBytes(Rect{W: 4, H: 3}); !ok || n != 48 {
		t.Fatalf("thumbBytes(4x3) = %d, %v", n, ok)
	}
}

// On a 32-bit int the sampling index y*srcH wraps for a tall source in a tall
// cell; it is held to the exact value on every word size.
func TestSampleNearestOfLongSourcesIsExact(t *testing.T) {
	for _, tc := range []struct{ sw, sh, dw, dh int }{
		{1, 50000, 10, 43000},
		{50000, 1, 43000, 10},
	} {
		src := make([]byte, tc.sw*tc.sh*4)
		for i := 0; i < tc.sw*tc.sh; i++ {
			src[i*4], src[i*4+1], src[i*4+2], src[i*4+3] = byte(i), byte(i>>8), byte(i>>16), 0xFF
		}
		buf := make([]byte, tc.dw*tc.dh*4)
		sampleNearest(buf, tc.dw, tc.dh, src, tc.sw, tc.sh)
		for y := 0; y < tc.dh; y++ {
			for x := 0; x < tc.dw; x++ {
				sy := int(int64(y) * int64(tc.sh) / int64(tc.dh))
				sx := int(int64(x) * int64(tc.sw) / int64(tc.dw))
				s := (sy*tc.sw + sx) * 4
				d := (y*tc.dw + x) * 4
				if buf[d] != src[s] || buf[d+1] != src[s+1] || buf[d+2] != src[s+2] {
					t.Fatalf("%dx%d -> %dx%d: pixel %d,%d is not source pixel %d,%d", tc.sw, tc.sh, tc.dw, tc.dh, x, y, sx, sy)
				}
			}
		}
	}
	if got := mulDiv(43000, 50000, 43001); got != 49998 {
		t.Fatalf("mulDiv(43000, 50000, 43001) = %d, want 49998", got)
	}
}

// unPremul divides out the alpha, rounds half up and never leaves a byte.
func TestUnPremul(t *testing.T) {
	for _, tc := range []struct {
		v    uint8
		a    int
		want uint8
	}{
		{1, 2, 128},     // 255/2 = 127.5 rounds UP
		{100, 200, 128}, // exact
		{0, 255, 0},
		{255, 255, 255},
		{255, 128, 255}, // 508 capped, not wrapped to 252
		{200, 100, 255}, // 510 capped
		{5, 0, 255},     // a zero alpha is defined, and capped
		{1, 3, 85},      // 85.0
		{2, 3, 170},
		{1, 255, 1},
		{10, 254, 10}, // 10.04 rounds down
	} {
		if got := unPremul(tc.v, tc.a); got != tc.want {
			t.Errorf("unPremul(%d, %d) = %d, want %d", tc.v, tc.a, got, tc.want)
		}
	}
}

// visibleAxis: the offsets of an axis inside a window, whatever the extremes.
func TestVisibleAxis(t *testing.T) {
	hi, lo := maxIntValue, -maxIntValue-1
	for _, tc := range []struct {
		origin, n, c0, cn int
		lo, hi            int
	}{
		{10, 20, 0, 100, 0, 20},
		{10, 20, 15, 100, 5, 20},
		{10, 20, 0, 15, 0, 5},
		{10, 20, 12, 3, 2, 5},
		{10, 20, 40, 5, 0, 0},  // window beyond
		{10, 20, 0, 5, 0, 0},   // window before
		{10, 20, 12, 0, 0, 0},  // empty window
		{10, 20, 12, -4, 0, 0}, // reversed window
		{hi - 3, 10, 0, hi, 0, 3},
		{hi - 3, 10, lo, hi, 0, 0}, // that window ends at -1
		{hi - 3, 10, lo, 0, 0, 0},
		// The window's end is past the largest int: held to maxInt, which is
		// exact on a 32-bit int (4 coordinates) and saturated on a 64-bit one (3).
		{hi - 3, 10, hi - 5, hi, 0, 3 + (64-bits.UintSize)/32},
		{lo, 10, lo, hi, 0, 10},
		{0, 10, hi, hi, 0, 0},
	} {
		l, h := visibleAxis(tc.origin, tc.n, tc.c0, tc.cn)
		if l != tc.lo || h != tc.hi {
			t.Errorf("visibleAxis(%d, %d, %d, %d) = %d, %d; want %d, %d", tc.origin, tc.n, tc.c0, tc.cn, l, h, tc.lo, tc.hi)
		}
	}
}

func TestSaturatingArithmetic(t *testing.T) {
	const hi, lo = math.MaxInt64, math.MinInt64
	for _, tc := range []struct{ a, b, add, sub int64 }{
		{1, 2, 3, -1},
		{hi, 1, hi, hi - 1},
		{lo, -1, lo, lo + 1},
		{lo, 1, lo + 1, lo},
		{hi, -1, hi - 1, hi},
		{0, hi, hi, -hi},
		{-1, lo, lo, hi},
		{lo, lo, lo, 0},
		{hi, hi, hi, 0},
		{0, lo, lo, hi},
	} {
		if got := addSat(tc.a, tc.b); got != tc.add {
			t.Errorf("addSat(%d, %d) = %d, want %d", tc.a, tc.b, got, tc.add)
		}
		if got := subSat(tc.a, tc.b); got != tc.sub {
			t.Errorf("subSat(%d, %d) = %d, want %d", tc.a, tc.b, got, tc.sub)
		}
	}
}

// FuzzBlitReducedExtreme throws extreme destinations, clips and translations at
// the fallback on a back-end that translates. It must neither panic nor hang,
// must stay within the work bound, and where the rectangles are ordinary it
// must paint what the primitive paints.
func FuzzBlitReducedExtreme(f *testing.F) {
	f.Add(int64(0), int64(0), int64(4), int64(4), int64(0), int64(0), int64(10), int64(10), int64(0), int64(0), int64(7), int64(6))
	f.Add(int64(100), int64(100), int64(30), int64(30), int64(100), int64(100), int64(30), int64(30), int64(-100), int64(-100), int64(7), int64(6))
	f.Add(int64(-1<<62), int64(1<<62), int64(1<<40), int64(3), int64(-1<<62), int64(-1<<62), int64(1<<63-1), int64(1<<63-1), int64(5), int64(1<<62), int64(1<<62), int64(1<<62))
	f.Add(int64(1<<31-2), int64(-1<<31), int64(2), int64(1<<30), int64(0), int64(0), int64(1<<31-1), int64(5), int64(1<<31-1), int64(-1<<31), int64(1<<31-1), int64(3))
	f.Add(int64(0), int64(0), int64(3), int64(3), int64(0), int64(0), int64(24), int64(24), int64(0), int64(0), int64(1<<63-1), int64(1))
	old := maxWalk
	maxWalk = 4096
	f.Cleanup(func() { maxWalk = old })
	src := randomSource(rand.New(rand.NewSource(9)), 7, 6, true)
	f.Fuzz(func(t *testing.T, dx, dy, dw, dh, cx, cy, cw, ch, tx, ty, sw, sh int64) {
		// A declared source size the buffer cannot hold is refused outright, and
		// one whose byte size does not fit an int is not read as a small one.
		if sw != 7 || sh != 6 {
			c := &countTranslating{translating: translating{noImage{basePainter{p: grounded(24, 24)}}}}
			refuses(t, "blitImage", func() {
				blitImage(c, Rect{X: int(dx), Y: int(dy), W: int(dw), H: int(dh)}, Rect{X: int(cx), Y: int(cy), W: int(cw), H: int(ch)}, src, int(sw), int(sh))
			})
			if c.n > 4096 {
				t.Fatalf("%d pixels visited for a declared source %d x %d, bound 4096", c.n, sw, sh)
			}
			if !pixelsFit(src, int(sw), int(sh)) && c.n != 0 {
				t.Fatalf("a declared source %d x %d the buffer cannot hold painted %d pixels", sw, sh, c.n)
			}
			return
		}
		dst := Rect{X: int(dx), Y: int(dy), W: int(dw), H: int(dh)}
		clip := Rect{X: int(cx), Y: int(cy), W: int(cw), H: int(ch)}
		s := grounded(24, 24)
		c := &countTranslating{translating: translating{noImage{basePainter{p: s}}}}
		c.PushTranslate(int(tx), int(ty))
		refuses(t, "blitImage", func() { blitImage(c, dst, clip, src, 7, 6) })
		if c.n > 4096 {
			t.Fatalf("%d pixels visited, bound 4096", c.n)
		}
		small := func(v int64) bool { return v > -200 && v < 200 }
		if !(small(dx) && small(dy) && small(cx) && small(cy) && small(tx) && small(ty) &&
			dw > 0 && dw < 200 && dh > 0 && dh < 200 && cw < 400 && ch < 400) {
			return
		}
		// Past the work bound only the top rows are drawn, by design: a larger
		// rectangle is a different property (the bound), checked above.
		if dw*dh > int64(maxWalk) {
			return
		}
		want := grounded(24, 24)
		want.PushTranslate(int(tx), int(ty))
		refuses(t, "blitImage", func() { blitImage(want, dst, clip, src, 7, 6) })
		if d := maxByteDiff(s.Buf, want.Buf); d > 2 {
			t.Fatalf("dst %v clip %v translate %d,%d: differs from the primitive by %d", dst, clip, tx, ty, d)
		}
	})
}

var _ painter.Translator = (*translating)(nil)
