// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"testing"

	"github.com/go-widgets/painter"
)

// basePainter forwards the base Painter -- and NOTHING else -- to a real
// PixelPainter. Embedding the PixelPainter would promote its optional
// capabilities and defeat the point, so every method is spelled out. The three
// doubles below add back exactly one capability each, which is how a back-end
// that predates the image primitive, or that clips but cannot blit, is
// reproduced faithfully.
type basePainter struct{ p *painter.PixelPainter }

func (n *basePainter) FillRect(r Rect, c RGBA)               { n.p.FillRect(r, c) }
func (n *basePainter) StrokeRect(r Rect, c RGBA, w int)      { n.p.StrokeRect(r, c, w) }
func (n *basePainter) FillRoundRect(r Rect, rad int, c RGBA) { n.p.FillRoundRect(r, rad, c) }
func (n *basePainter) StrokeRoundRect(r Rect, rad int, c RGBA, w int) {
	n.p.StrokeRoundRect(r, rad, c, w)
}
func (n *basePainter) PutPixel(x, y int, c RGBA)       { n.p.PutPixel(x, y, c) }
func (n *basePainter) Text(x, y int, s string, c RGBA) { n.p.Text(x, y, s, c) }
func (n *basePainter) Size() (int, int)                { return n.p.Size() }

// noImage clips but has no image primitive: the reference every other path is
// compared against, since it is the loop the widgets used to carry themselves.
type noImage struct{ basePainter }

func (n *noImage) PushClip(r Rect) { n.p.PushClip(r) }
func (n *noImage) PopClip()        { n.p.PopClip() }

// noImageNoClip has neither: the most limited back-end the contract allows.
type noImageNoClip struct{ basePainter }

// imageNoClip carries the image primitive but NOT the Clipper: a back-end that
// can blit a block yet cannot restrict where it lands. blitImage may use the
// primitive only when the clip cannot bite, and must fall back otherwise.
type imageNoClip struct{ basePainter }

func (n *imageNoClip) DrawImage(dst Rect, src []byte, srcW, srcH int) {
	n.p.DrawImage(dst, src, srcW, srcH)
}

func surface(w, h int) *painter.PixelPainter {
	return &painter.PixelPainter{Buf: make([]byte, w*h*4), Width: w, Height: h}
}

// gradient builds a w*h RGBA block with a distinct value per pixel, so a
// misplaced sample shows up as a byte difference rather than blending in.
func gradient(w, h int) []byte {
	b := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			b[o], b[o+1], b[o+2], b[o+3] = uint8(x*7), uint8(y*11), uint8(x+y), 0xFF
		}
	}
	return b
}

func sameBytes(t *testing.T, what string, a, b *painter.PixelPainter) {
	t.Helper()
	for i := range a.Buf {
		if a.Buf[i] != b.Buf[i] {
			px := i / 4
			t.Fatalf("%s: pixel %d,%d byte %d differs: primitive %d, per-pixel %d",
				what, px%a.Width, px/a.Width, i%4, a.Buf[i], b.Buf[i])
		}
	}
}

// The claim the helper's doc makes: a back-end with the primitive and one
// without it produce IDENTICAL surfaces. Speed that changes the picture is not
// an optimisation.
func TestBlitImageMatchesThePerPixelLoop(t *testing.T) {
	src := gradient(6, 5)
	cases := []struct {
		name      string
		dst, clip Rect
	}{
		{"1:1", Rect{X: 2, Y: 2, W: 6, H: 5}, Rect{X: 0, Y: 0, W: 20, H: 20}},
		{"upscaled", Rect{X: 0, Y: 0, W: 18, H: 15}, Rect{X: 0, Y: 0, W: 20, H: 20}},
		{"downscaled", Rect{X: 1, Y: 1, W: 3, H: 2}, Rect{X: 0, Y: 0, W: 20, H: 20}},
		{"clipped", Rect{X: 0, Y: 0, W: 18, H: 15}, Rect{X: 4, Y: 3, W: 5, H: 6}},
		{"clip cuts the whole blit", Rect{X: 0, Y: 0, W: 6, H: 5}, Rect{X: 15, Y: 15, W: 2, H: 2}},
		{"off the left and top edges", Rect{X: -3, Y: -2, W: 6, H: 5}, Rect{X: -5, Y: -5, W: 30, H: 30}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fast := surface(20, 20)
			refuses(t, tc.name, func() { blitImage(fast, tc.dst, tc.clip, src, 6, 5) })

			ref := surface(20, 20)
			refuses(t, tc.name, func() { blitImage(&noImage{basePainter{p: ref}}, tc.dst, tc.clip, src, 6, 5) })

			sameBytes(t, tc.name, fast, ref)
		})
	}
}

// A back-end with the primitive but NO Clipper may only take the fast path when
// the clip cannot bite; otherwise it must fall back, or it would paint outside
// the area the caller reserved.
func TestBlitImageWithoutAClipperStillHonoursTheClip(t *testing.T) {
	src := gradient(6, 5)
	dst := Rect{X: 0, Y: 0, W: 6, H: 5}
	clip := Rect{X: 2, Y: 2, W: 2, H: 2}

	ref := surface(20, 20)
	blitImage(&noImage{basePainter{p: ref}}, dst, clip, src, 6, 5)

	got := surface(20, 20)
	blitImage(&noImageNoClip{basePainter{p: got}}, dst, clip, src, 6, 5)

	sameBytes(t, "no clipper", got, ref)
	// And the clip really did bite, or the case would prove nothing.
	if got.Buf[3] != 0 {
		t.Error("painted at 0,0, outside the clip")
	}
	if got.Buf[(2*20+2)*4+3] == 0 {
		t.Error("nothing painted inside the clip")
	}
}

// Nonsense arguments leave the surface alone rather than panicking: the same
// tolerance the painter itself offers.
func TestBlitImageRejectsNonsense(t *testing.T) {
	p := surface(8, 8)
	full := Rect{X: 0, Y: 0, W: 8, H: 8}
	blitImage(p, full, full, gradient(2, 2), 0, 2)   // no source width
	blitImage(p, full, full, gradient(2, 2), 2, 0)   // no source height
	blitImage(p, Rect{}, full, gradient(2, 2), 2, 2) // empty destination
	blitImage(p, full, full, []byte{1, 2, 3}, 2, 2)  // source too short
	for i := range p.Buf {
		if p.Buf[i] != 0 {
			t.Fatal("a malformed blit painted something")
		}
	}
}

// A back-end with the primitive and no Clipper: it takes the fast path when the
// clip encloses the destination, and the per-pixel path when it does not.
// Either way the pixels match the reference.
func TestBlitImageUsesThePrimitiveOnlyWhenTheClipCannotBite(t *testing.T) {
	src := gradient(6, 5)
	dst := Rect{X: 2, Y: 2, W: 6, H: 5}

	for _, tc := range []struct {
		name string
		clip Rect
	}{
		{"clip encloses the destination", Rect{X: 0, Y: 0, W: 20, H: 20}},
		{"clip cuts into the destination", Rect{X: 3, Y: 3, W: 2, H: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref := surface(20, 20)
			blitImage(&noImage{basePainter{p: ref}}, dst, tc.clip, src, 6, 5)

			got := surface(20, 20)
			blitImage(&imageNoClip{basePainter{p: got}}, dst, tc.clip, src, 6, 5)

			sameBytes(t, tc.name, got, ref)
		})
	}
}

func TestRectEncloses(t *testing.T) {
	outer := Rect{X: 0, Y: 0, W: 10, H: 10}
	if !rectEncloses(outer, Rect{X: 1, Y: 1, W: 8, H: 8}) {
		t.Error("an enclosed rect was reported outside")
	}
	if rectEncloses(outer, Rect{X: -1, Y: 0, W: 2, H: 2}) {
		t.Error("a rect past the left edge was reported inside")
	}
	if rectEncloses(outer, Rect{X: 0, Y: -1, W: 2, H: 2}) {
		t.Error("a rect past the top edge was reported inside")
	}
	if rectEncloses(outer, Rect{X: 5, Y: 0, W: 6, H: 2}) {
		t.Error("a rect past the right edge was reported inside")
	}
	if rectEncloses(outer, Rect{X: 0, Y: 5, W: 2, H: 6}) {
		t.Error("a rect past the bottom edge was reported inside")
	}
}

// The three widgets that moved onto the primitive must paint what they painted
// before, so each is rendered twice: once on a back-end with the primitive, once
// on one without.
func TestMigratedWidgetsPaintIdentically(t *testing.T) {
	src := gradient(6, 5)

	widgets := map[string]func() Widget{
		"Image fit": func() Widget {
			i := NewImage(src, 6, 5)
			i.Scale = ScaleFit
			i.SetBounds(Rect{X: 1, Y: 1, W: 17, H: 12})
			return i
		},
		"Image stretch": func() Widget {
			i := NewImage(src, 6, 5)
			i.SetBounds(Rect{X: 0, Y: 0, W: 20, H: 20})
			return i
		},
		"Wallpaper fill (cover)": func() Widget {
			w := NewWallpaper(src, 6, 5, WallpaperFill)
			w.SetBounds(Rect{X: 0, Y: 0, W: 20, H: 20})
			return w
		},
		"Wallpaper center": func() Widget {
			w := NewWallpaper(src, 6, 5, WallpaperCenter)
			w.SetBounds(Rect{X: 0, Y: 0, W: 20, H: 20})
			return w
		},
		"Wallpaper fit": func() Widget {
			w := NewWallpaper(src, 6, 5, WallpaperFit)
			w.SetBounds(Rect{X: 0, Y: 0, W: 20, H: 20})
			return w
		},
		"Wallpaper tile": func() Widget {
			w := NewWallpaper(src, 6, 5, WallpaperTile)
			w.SetBounds(Rect{X: 0, Y: 0, W: 20, H: 20})
			return w
		},
	}
	for name, build := range widgets {
		t.Run(name, func(t *testing.T) {
			theme := DefaultDark()

			fast := surface(20, 20)
			build().Draw(fast, theme)

			ref := surface(20, 20)
			build().Draw(&noImage{basePainter{p: ref}}, theme)

			sameBytes(t, name, fast, ref)
			// A blank surface would pass trivially.
			var painted bool
			for i := 3; i < len(fast.Buf); i += 4 {
				if fast.Buf[i] != 0 {
					painted = true
					break
				}
			}
			if !painted {
				t.Fatal("the widget painted nothing, so the comparison proves nothing")
			}
		})
	}
}

// The three Wallpaper paths did not just change back-end: their loops changed
// SHAPE. Cover now paints the scaled image whole and lets the clip crop it,
// and Tile issues one blit per tile instead of walking the destination. Testing
// the new code against itself would prove nothing about that, so the pre-
// migration implementations are reproduced here verbatim and compared against.

// samplePixel reads the RGBA at (x, y) from a w-wide RGBA byte buffer. It lived
// in wallpaper.go until every widget moved onto the painter's primitive; the
// pre-migration reference implementations below are now its only callers, so it
// belongs with them rather than in the library.
func samplePixel(buf []byte, w, x, y int) RGBA {
	o := (y*w + x) * 4
	return RGBA{R: buf[o], G: buf[o+1], B: buf[o+2], A: buf[o+3]}
}

func refCover(p painter.Painter, r Rect, pix []byte, iw, ih int) {
	scaledW, scaledH := r.W, ih*r.W/iw
	if scaledH < r.H {
		scaledH, scaledW = r.H, iw*r.H/ih
	}
	ox := r.X + (r.W-scaledW)/2
	oy := r.Y + (r.H-scaledH)/2
	for dy := 0; dy < r.H; dy++ {
		sy := clampInt((r.Y+dy-oy)*ih/scaledH, 0, ih-1)
		for dx := 0; dx < r.W; dx++ {
			sx := clampInt((r.X+dx-ox)*iw/scaledW, 0, iw-1)
			p.PutPixel(r.X+dx, r.Y+dy, samplePixel(pix, iw, sx, sy))
		}
	}
}

func refCenter(p painter.Painter, r Rect, pix []byte, iw, ih int) {
	ox := r.X + (r.W-iw)/2
	oy := r.Y + (r.H-ih)/2
	for sy := 0; sy < ih; sy++ {
		dy := oy + sy
		if dy < r.Y || dy >= r.Y+r.H {
			continue
		}
		for sx := 0; sx < iw; sx++ {
			dx := ox + sx
			if dx < r.X || dx >= r.X+r.W {
				continue
			}
			p.PutPixel(dx, dy, samplePixel(pix, iw, sx, sy))
		}
	}
}

func refTile(p painter.Painter, r Rect, pix []byte, iw, ih int) {
	for dy := 0; dy < r.H; dy++ {
		sy := dy % ih
		for dx := 0; dx < r.W; dx++ {
			sx := dx % iw
			p.PutPixel(r.X+dx, r.Y+dy, samplePixel(pix, iw, sx, sy))
		}
	}
}

// axisSpan is the part of the source one destination index covers on one axis,
// as real numbers [lo, hi): a fraction of the source where the axis is shown
// smaller than it is, the one pixel nearest takes where it is enlarged or 1:1.
func axisSpan(d, dstN, srcN int) (lo, hi float64) {
	if dstN < srcN {
		return float64(d) * float64(srcN) / float64(dstN), float64(d+1) * float64(srcN) / float64(dstN)
	}
	i := d * srcN / dstN
	return float64(i), float64(i + 1)
}

// areaOracle is the picture DrawImage is documented to give, in float64 and
// written from that description alone: the straight-colour mean of the source
// under destination pixel (x, y), weighted by coverage AND by alpha
// (premultiplied), and the mean alpha. A pixel with no alpha at all has no
// colour; its channels are reported as 0.
func areaOracle(src []byte, sw, sh, dw, dh, x, y int) (c [4]float64) {
	x0, x1 := axisSpan(x, dw, sw)
	y0, y1 := axisSpan(y, dh, sh)
	var wa, area float64
	var rgb [3]float64
	for j := int(y0); float64(j) < y1; j++ {
		wy := min(y1, float64(j+1)) - max(y0, float64(j))
		for i := int(x0); float64(i) < x1; i++ {
			w := wy * (min(x1, float64(i+1)) - max(x0, float64(i)))
			o := (j*sw + i) * 4
			a := float64(src[o+3])
			for k := 0; k < 3; k++ {
				rgb[k] += w * a * float64(src[o+k])
			}
			wa += w * a
			area += w
		}
	}
	if wa > 0 {
		for k := 0; k < 3; k++ {
			c[k] = rgb[k] / wa
		}
	}
	c[3] = wa / area
	return c
}

// areaBound is how far a byte may sit from the real-number mean: the primitive
// does exact integer arithmetic and rounds once, half up.
const areaBound = 0.5 + 1e-9

// compareToAreaOracle checks, over a background the picture does not cover
// (the wallpaper's own), every pixel of got the scaled picture dst reaches
// inside r against the oracle. The source must be opaque, so a pixel IS the mean.
func compareToAreaOracle(t *testing.T, got *painter.PixelPainter, r, dst Rect, src []byte, sw, sh int) {
	t.Helper()
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c := areaOracle(src, sw, sh, dst.W, dst.H, x-dst.X, y-dst.Y)
			o := (y*got.Width + x) * 4
			for k := 0; k < 3; k++ {
				if d := math.Abs(float64(got.Buf[o+k]) - c[k]); d > areaBound {
					t.Fatalf("pixel %d,%d channel %d: got %d, mean %.4f (off by %.4f, bound %.1f)",
						x, y, k, got.Buf[o+k], c[k], d, 0.5)
				}
			}
		}
	}
}

func TestWallpaperPaintsWhatItPaintedBeforeTheMigration(t *testing.T) {
	// Sizes chosen so the image divides the bounds evenly in one case and not
	// at all in the others: rounding is where a rewritten loop drifts.
	//
	// cover is where Fill puts the scaled picture when that REDUCES an axis, written
	// out by hand from the rule (scale to cover the bounds, centre, round toward
	// zero) and not computed by the formula the widget uses, so a slip in that
	// formula cannot move the oracle with it. A zero cover marks a geometry that
	// reduces nothing.
	geoms := []struct {
		iw, ih, bw, bh int
		cover          Rect
	}{
		{6, 5, 20, 20, Rect{}}, {4, 4, 16, 16, Rect{}}, {7, 3, 20, 11, Rect{}},
		// 9x9 into 5x5: scale 5/9 either way, the picture IS the bounds.
		{9, 9, 5, 5, Rect{X: 0, Y: 0, W: 5, H: 5}},
		// 20x10 into 8x8: the height decides (8/10), the width becomes 16 and is
		// centred, 4 columns lost on each side.
		{20, 10, 8, 8, Rect{X: -4, Y: 0, W: 16, H: 8}},
		// 12x12 into 6x3: the width decides (6/12), the height becomes 6 and is
		// centred, (3-6)/2 = -1.5 rounded toward zero.
		{12, 12, 6, 3, Rect{X: 0, Y: -1, W: 6, H: 6}},
	}
	modes := []struct {
		name string
		mode WallpaperMode
		ref  func(painter.Painter, Rect, []byte, int, int)
	}{
		{"fill (cover)", WallpaperFill, refCover},
		{"center", WallpaperCenter, refCenter},
		{"tile", WallpaperTile, refTile},
	}
	for _, g := range geoms {
		for _, m := range modes {
			t.Run(m.name, func(t *testing.T) {
				src := gradient(g.iw, g.ih)
				r := Rect{X: 0, Y: 0, W: g.bw, H: g.bh}
				theme := DefaultDark()

				got := surface(g.bw, g.bh)
				w := NewWallpaper(src, g.iw, g.ih, m.mode)
				w.SetBounds(r)
				w.Draw(got, theme)

				// Cover scales the image to the bounds; where that REDUCES an
				// axis the picture is the area mean, not a sample, so it is
				// checked against the mean in float64 instead of a reference
				// that never averaged.
				if m.mode == WallpaperFill && g.cover.W > 0 {
					compareToAreaOracle(t, got, r, g.cover, src, g.iw, g.ih)
					return
				}

				// The reference covers the image only; the fallback beneath it
				// is untouched code, so it is painted the same way first.
				want := surface(g.bw, g.bh)
				wf := NewWallpaper(nil, 0, 0, m.mode)
				wf.SetBounds(r)
				wf.Draw(want, theme)
				m.ref(want, r, src, g.iw, g.ih)

				sameBytes(t, m.name, got, want)
			})
		}
	}
}

// What the migration is worth where a user sees it: a full-window wallpaper and
// a full-window image, drawn on a back-end with the primitive and on the
// per-pixel back-end they used before.
func benchWidget(b *testing.B, w Widget, primitive bool) {
	r := Rect{X: 0, Y: 0, W: 1000, H: 700}
	w.SetBounds(r)
	theme := DefaultDark()
	s := surface(1000, 700)
	var p painter.Painter = s
	if !primitive {
		p = &noImage{basePainter{p: s}}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Draw(p, theme)
	}
}

func benchImage() Widget     { return NewImage(gradient(500, 350), 500, 350) }
func benchWallpaper() Widget { return NewWallpaper(gradient(500, 350), 500, 350, WallpaperFill) }

func BenchmarkImageWithPrimitive(b *testing.B)     { benchWidget(b, benchImage(), true) }
func BenchmarkImagePerPixel(b *testing.B)          { benchWidget(b, benchImage(), false) }
func BenchmarkWallpaperWithPrimitive(b *testing.B) { benchWidget(b, benchWallpaper(), true) }
func BenchmarkWallpaperPerPixel(b *testing.B)      { benchWidget(b, benchWallpaper(), false) }

// thumb builds a Thumbnail with an Area downscale over a gradient source.
func thumb(iw, ih, bw, bh int) *Thumbnail {
	t := NewThumbnail(gradient(iw, ih), iw, ih)
	t.Area = true
	t.SetBounds(Rect{X: 0, Y: 0, W: bw, H: bh})
	return t
}

func drawn(t *Thumbnail, w, h int) *painter.PixelPainter {
	s := surface(w, h)
	t.Draw(s, DefaultDark())
	return s
}

// Area=false is NEAREST sampling: one source pixel per destination pixel, the
// pixel the widget always took, on a back-end that averages a reduced axis and
// on one that cannot blit. The source is a checkerboard, which an average would
// turn grey, and the tile is drawn twice with the pixels rewritten in place in
// between: nearest keeps no cache, so the second frame must show them.
func TestThumbnailNearestIsRealNearestSampling(t *testing.T) {
	const iw, ih, bw, bh = 32, 24, 10, 7
	src := make([]byte, iw*ih*4)
	for i := 0; i < iw*ih; i++ {
		v := byte(0)
		if (i%iw+i/iw)%2 == 0 {
			v = 255
		}
		src[i*4], src[i*4+1], src[i*4+2], src[i*4+3] = v, v, v, 255
	}
	th := NewThumbnail(src, iw, ih)
	th.SetBounds(Rect{X: 0, Y: 0, W: bw, H: bh})
	dst := FitBounds(iw, ih, Rect{X: 0, Y: 0, W: bw, H: bh})

	check := func(what string, p painter.Painter, s *painter.PixelPainter) {
		t.Helper()
		th.Draw(p, DefaultDark())
		for dy := 1; dy < dst.H-1; dy++ { // inside the 1-px frame
			for dx := 1; dx < dst.W-1; dx++ {
				want := samplePixel(src, iw, dx*iw/dst.W, dy*ih/dst.H)
				got := samplePixel(s.Buf, s.Width, dst.X+dx, dst.Y+dy)
				if got != want {
					t.Fatalf("%s: pixel %d,%d is %v, nearest takes %v", what, dx, dy, got, want)
				}
			}
		}
	}
	a := surface(bw, bh)
	check("primitive", a, a)
	b := surface(bw, bh)
	check("per-pixel", &noImage{basePainter{p: b}}, b)

	for i := 0; i < len(src); i += 4 {
		src[i], src[i+1], src[i+2] = 255-src[i], 255-src[i+1], 255-src[i+2]
	}
	check("after an in-place rewrite", a, a)
}

// The scaled image depends only on the source and the target size, so it is
// computed once -- and the second frame must paint exactly what the first did.
func TestThumbnailAreaCacheRepaintsIdentically(t *testing.T) {
	th := thumb(32, 24, 16, 12)
	first := drawn(th, 16, 12)
	second := drawn(th, 16, 12)
	sameBytes(t, "second frame", second, first)
	if th.areaCache == nil {
		t.Fatal("nothing was cached, so the test proves nothing about a cache")
	}
}

// Resizing the tile invalidates by itself: the cache records the size it was
// built for.
func TestThumbnailAreaCacheFollowsTheBounds(t *testing.T) {
	th := thumb(32, 24, 16, 12)
	drawn(th, 20, 20)
	small := len(th.areaCache)

	th.SetBounds(Rect{X: 0, Y: 0, W: 20, H: 15})
	drawn(th, 20, 20)
	if len(th.areaCache) == small {
		t.Error("the cache was not rebuilt for the new size")
	}

	// And the picture matches a freshly built thumbnail of that size.
	fresh := thumb(32, 24, 20, 15)
	sameBytes(t, "after resize", drawn(th, 20, 20), drawn(fresh, 20, 20))
}

// A new source through SetPixels invalidates; overwriting Pixels in place needs
// Invalidate, which is the documented contract.
func TestThumbnailAreaCacheInvalidation(t *testing.T) {
	th := thumb(32, 24, 16, 12)
	before := drawn(th, 16, 12)

	other := gradient(32, 24)
	for i := range other {
		other[i] = 255 - other[i]
	}

	// In place, without Invalidate: the cache legitimately still stands.
	copy(th.Pixels, other)
	stale := drawn(th, 16, 12)
	sameBytes(t, "in place without Invalidate", stale, before)

	// Invalidate, and the new contents appear.
	th.Invalidate()
	after := drawn(th, 16, 12)
	var differs bool
	for i := range after.Buf {
		if after.Buf[i] != before.Buf[i] {
			differs = true
			break
		}
	}
	if !differs {
		t.Error("Invalidate did not rebuild from the new contents")
	}

	// SetPixels invalidates on the caller's behalf.
	th2 := thumb(32, 24, 16, 12)
	drawn(th2, 16, 12)
	th2.SetPixels(other, 32, 24)
	if th2.areaCache != nil {
		t.Error("SetPixels left a stale cache behind")
	}
	sameBytes(t, "SetPixels", drawn(th2, 16, 12), after)
}

// A destination the resize cannot serve leaves no cache rather than panicking.
func TestThumbnailAreaRejectsAnImpossibleSize(t *testing.T) {
	th := thumb(32, 24, 16, 12)
	th.buildArea(Rect{X: 0, Y: 0, W: 0, H: 4})
	if th.areaCache != nil {
		t.Error("an impossible size produced a cache")
	}
}

// Area must actually differ from nearest on a source that aliases, or the mode
// would be pointless.
func TestThumbnailAreaDiffersFromNearest(t *testing.T) {
	// Vertical one-pixel stripes: nearest lands on one phase, the average sees
	// both. The tile has to be big enough to have an interior -- the border
	// covers every pixel of a tile a few pixels tall, which would make any two
	// downscales agree.
	const sw, sh = 128, 32
	src := make([]byte, sw*sh*4)
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			v := byte(0)
			if x%2 == 0 {
				v = 255
			}
			o := (y*sw + x) * 4
			src[o], src[o+1], src[o+2], src[o+3] = v, v, v, 255
		}
	}
	mk := func(area bool) *painter.PixelPainter {
		t := NewThumbnail(src, sw, sh)
		t.Area = area
		t.SetBounds(Rect{X: 0, Y: 0, W: 32, H: 8})
		return drawn(t, 32, 8)
	}
	near, area := mk(false), mk(true)
	var differs bool
	for i := range near.Buf {
		if near.Buf[i] != area.Buf[i] {
			differs = true
			break
		}
	}
	if !differs {
		t.Error("the area downscale matched nearest on a source that aliases")
	}
}

// What the cache is worth: the same tile repainted, as an Exposé grid does.
func benchThumb(b *testing.B, area bool) {
	t := NewThumbnail(gradient(800, 600), 800, 600)
	t.Area = area
	t.SetBounds(Rect{X: 0, Y: 0, W: 200, H: 150})
	s := surface(200, 150)
	theme := DefaultDark()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t.Draw(s, theme)
	}
}

func BenchmarkThumbnailArea(b *testing.B)    { benchThumb(b, true) }
func BenchmarkThumbnailNearest(b *testing.B) { benchThumb(b, false) }

// refPage is the loop Browser.drawPage used to be: walk the zoomed page,
// subtract the scroll, and skip whatever falls outside the content rect. The
// blit changed shape -- the page is now placed once and cropped -- so the old
// code is reproduced here and compared against, not the new code against
// itself.
func refPage(p painter.Painter, cr Rect, pix []byte, imgW, imgH, dispW, dispH, scroll, scrollX int) {
	for vy := 0; vy < dispH; vy++ {
		sy := cr.Y + vy - scroll
		if sy < cr.Y || sy >= cr.Y+cr.H {
			continue
		}
		base := (vy * imgH / dispH) * imgW
		for vx := 0; vx < dispW; vx++ {
			sx := cr.X + vx - scrollX
			if sx < cr.X {
				continue
			}
			if sx >= cr.X+cr.W {
				break
			}
			off := (base + vx*imgW/dispW) * 4
			p.PutPixel(sx, sy, RGBA{R: pix[off], G: pix[off+1], B: pix[off+2], A: pix[off+3]})
		}
	}
}

func TestBrowserPaintsThePageItPaintedBeforeTheMigration(t *testing.T) {
	// Scroll positions chosen to exercise both axes, both ends, and the case
	// where the page is smaller than the viewport.
	for _, sc := range []struct{ y, x int }{{0, 0}, {40, 0}, {0, 25}, {37, 19}, {1000, 1000}} {
		t.Run("", func(t *testing.T) {
			mk := func() (*Browser, Rect, *browserTab, int, int) {
				b := NewBrowser()
				b.SetBounds(Rect{X: 0, Y: 0, W: 120, H: 100})
				b.Open("http://a", "")
				cr := b.contentRect()
				b.Deliver("http://a", gradient(64, 90), 64, 90, cr.W, nil, "")
				tab := b.activeTab()
				tab.scroll, tab.scrollX = sc.y, sc.x
				dispW, dispH := b.pageDisplaySize(tab, cr)
				return b, cr, tab, dispW, dispH
			}

			b, cr, tab, dispW, dispH := mk()
			got := surface(120, 100)
			b.drawPage(got, cr, tab)

			want := surface(120, 100)
			refPage(want, cr, tab.pixels, tab.imgW, tab.imgH, dispW, dispH, sc.y, sc.x)

			sameBytes(t, "page", got, want)
		})
	}
}

func BenchmarkBrowserPage(b *testing.B) {
	br := NewBrowser()
	br.SetBounds(Rect{X: 0, Y: 0, W: 1000, H: 700})
	br.Open("http://a", "")
	cr := br.contentRect()
	br.Deliver("http://a", gradient(900, 4000), 900, 4000, cr.W, nil, "")
	tab := br.activeTab()
	tab.scroll = 500
	s := surface(1000, 700)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		br.drawPage(s, cr, tab)
	}
}

// What a line of text costs today: every covered pixel goes through PutPixel,
// which shifts, bounds-tests, clip-tests and blends one pixel at a time.
func BenchmarkTruetypeLabel(b *testing.B) {
	tt, err := NewTrueTypeFont(testFontTTF, 16)
	if err != nil {
		b.Fatal(err)
	}
	s := surface(600, 40)
	const text = "The quick brown fox jumps over the lazy dog"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Draw(s, 4, 4, text, RGBA{R: 220, G: 220, B: 220, A: 255})
	}
}

// Measure shapes the same run without blitting a single pixel, so the gap
// between the two says how much of drawing a label is glyph coverage and how
// much is deciding which glyphs to draw.
func BenchmarkTruetypeShapeOnly(b *testing.B) {
	tt, err := NewTrueTypeFont(testFontTTF, 16)
	if err != nil {
		b.Fatal(err)
	}
	const text = "The quick brown fox jumps over the lazy dog"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Measure(text)
	}
}
