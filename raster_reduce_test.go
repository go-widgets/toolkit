// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math/rand"
	"testing"

	"github.com/go-widgets/painter"
)

// randomSource builds a w*h RGBA block of random bytes. translucent draws the
// alpha at random too (including 0 and 255); otherwise every pixel is opaque.
func randomSource(rng *rand.Rand, w, h int, translucent bool) []byte {
	b := make([]byte, w*h*4)
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = byte(rng.Intn(256)), byte(rng.Intn(256)), byte(rng.Intn(256)), 0xFF
		if translucent {
			switch rng.Intn(4) {
			case 0:
				b[i+3] = 0
			case 1:
				b[i+3] = 0xFF
			default:
				b[i+3] = byte(rng.Intn(256))
			}
		}
	}
	return b
}

// grounded is a surface already painted opaque, so a translucent pixel has
// something to composite over and the result is comparable byte by byte.
func grounded(w, h int) *painter.PixelPainter {
	s := surface(w, h)
	for i := 0; i < len(s.Buf); i += 4 {
		s.Buf[i], s.Buf[i+1], s.Buf[i+2], s.Buf[i+3] = byte(i), byte(i>>3), byte(i>>5), 0xFF
	}
	return s
}

func maxByteDiff(a, b []byte) (d int) {
	for i := range a {
		x := int(a[i]) - int(b[i])
		if x < 0 {
			x = -x
		}
		d = max(d, x)
	}
	return d
}

// A back-end without the image primitive must give the picture the primitive
// gives, whichever axis is reduced, wherever the destination sits and whatever
// clips it. An opaque source is byte for byte; a translucent one is within the
// bound blitReduced states (2 on a composited channel).
func TestBlitReducedMatchesThePrimitive(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	const sz = 24
	worst := 0
	for _, translucent := range []bool{false, true} {
		for iter := 0; iter < 400; iter++ {
			sw, sh := 1+rng.Intn(17), 1+rng.Intn(17)
			dw, dh := 1+rng.Intn(19), 1+rng.Intn(19)
			if dw >= sw && dh >= sh {
				continue // nothing reduced: the nearest loop's own tests cover it
			}
			dst := Rect{X: rng.Intn(21) - 8, Y: rng.Intn(21) - 8, W: dw, H: dh}
			clip := Rect{X: rng.Intn(10) - 2, Y: rng.Intn(10) - 2, W: 1 + rng.Intn(30), H: 1 + rng.Intn(30)}
			src := randomSource(rng, sw, sh, translucent)

			fast := grounded(sz, sz)
			blitImage(fast, dst, clip, src, sw, sh)
			for name, mk := range map[string]func(*painter.PixelPainter) painter.Painter{
				"clipper, no primitive": func(p *painter.PixelPainter) painter.Painter { return &noImage{basePainter{p: p}} },
				"neither":               func(p *painter.PixelPainter) painter.Painter { return &noImageNoClip{basePainter{p: p}} },
				"primitive, no clipper": func(p *painter.PixelPainter) painter.Painter { return &imageNoClip{basePainter{p: p}} },
			} {
				ref := grounded(sz, sz)
				blitImage(mk(ref), dst, clip, src, sw, sh)
				d := maxByteDiff(fast.Buf, ref.Buf)
				worst = max(worst, d)
				bound := 0
				if translucent {
					bound = 2
				}
				if d > bound {
					t.Fatalf("%s: %dx%d -> %v clip %v translucent=%v: differs by %d (bound %d)",
						name, sw, sh, dst, clip, translucent, d, bound)
				}
			}
		}
	}
	t.Logf("largest difference over all cases: %d", worst)
}

// The fallback is also held to the float64 mean, not only to the primitive it
// copies: an equal pair of wrong pictures would pass the test above.
func TestBlitReducedIsTheAreaMean(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	for iter := 0; iter < 200; iter++ {
		sw, sh := 1+rng.Intn(17), 1+rng.Intn(17)
		dw, dh := 1+rng.Intn(17), 1+rng.Intn(17)
		if dw >= sw && dh >= sh {
			continue
		}
		src := randomSource(rng, sw, sh, false)
		dst := Rect{X: 0, Y: 0, W: dw, H: dh}
		got := surface(dw, dh)
		blitImage(&noImage{basePainter{p: got}}, dst, dst, src, sw, sh)
		compareToAreaOracle(t, got, dst, dst, src, sw, sh)
	}
}

// What cannot be seen is not rendered: a destination wholly outside the clip or
// the surface paints nothing, and a gigantic clip does not size the scratch.
func TestBlitReducedPaintsNothingOutside(t *testing.T) {
	src := gradient(8, 8)
	dst := Rect{X: 100, Y: 100, W: 4, H: 4}
	big := Rect{X: -1 << 20, Y: -1 << 20, W: 1 << 21, H: 1 << 21}
	for name, c := range map[string]Rect{
		"clip elsewhere": {X: 0, Y: 0, W: 5, H: 5},
		"clip enormous":  big,
	} {
		s := surface(10, 10)
		blitImage(&noImage{basePainter{p: s}}, dst, c, src, 8, 8)
		for i, b := range s.Buf {
			if b != 0 {
				t.Fatalf("%s: byte %d painted (%d) though the destination is off the surface", name, i, b)
			}
		}
	}
}

// A translucent pixel whose average alpha rounds to nothing is not drawn at
// all, as in the primitive, and one that stays opaque is drawn verbatim.
func TestBlitReducedSkipsInvisibleAndKeepsOpaque(t *testing.T) {
	src := make([]byte, 4*2*4) // 4x2, all transparent but one opaque column pair
	for i := 0; i < len(src); i += 4 {
		src[i], src[i+1], src[i+2] = 200, 100, 50
	}
	for _, x := range []int{2, 3} {
		for y := 0; y < 2; y++ {
			src[(y*4+x)*4+3] = 0xFF
		}
	}
	s := surface(2, 1)
	blitImage(&noImage{basePainter{p: s}}, Rect{W: 2, H: 1}, Rect{W: 2, H: 1}, src, 4, 2)
	if s.Buf[3] != 0 || s.Buf[0] != 0 {
		t.Fatalf("transparent area drew %v", s.Buf[:4])
	}
	if got := s.Buf[4:8]; got[0] != 200 || got[1] != 100 || got[2] != 50 || got[3] != 0xFF {
		t.Fatalf("opaque area drew %v, want 200 100 50 255", got)
	}
}

// countPixels counts the pixels handed to PutPixel, to tell "not drawn" from
// "drawn with nothing in it".
type countPixels struct {
	*noImage
	n int
}

func (c *countPixels) PutPixel(x, y int, ink RGBA) {
	c.n++
	c.noImage.PutPixel(x, y, ink)
}

// A fully transparent area reaches the painter as no pixel at all, and the
// division that un-premultiplies is never asked for a zero alpha.
func TestBlitReducedDrawsNoPixelForATransparentArea(t *testing.T) {
	src := make([]byte, 4*4*4)
	for i := 0; i < len(src); i += 4 {
		src[i], src[i+1], src[i+2] = 9, 9, 9
	}
	s := grounded(2, 2)
	want := append([]byte(nil), s.Buf...)
	c := &countPixels{noImage: &noImage{basePainter{p: s}}}
	blitImage(c, Rect{W: 2, H: 2}, Rect{W: 2, H: 2}, src, 4, 4)
	if c.n != 0 {
		t.Fatalf("%d pixels drawn from a transparent picture", c.n)
	}
	if maxByteDiff(s.Buf, want) != 0 {
		t.Fatal("a transparent picture changed the surface")
	}
}

// An enlarged thumbnail goes straight to the painter and never touches the
// sample buffer; a reduced one is sampled through it.
func TestThumbnailNearestSamplesOnlyWhatIsReduced(t *testing.T) {
	src := gradient(8, 8)
	th := NewThumbnail(src, 8, 8)
	th.drawNearest(surface(12, 12), Rect{W: 12, H: 12})
	if th.nearBuf != nil {
		t.Fatal("an enlarged thumbnail went through the sample buffer")
	}
	th.drawNearest(surface(4, 4), Rect{W: 4, H: 4})
	if len(th.nearBuf) != 4*4*4 {
		t.Fatalf("a reduced thumbnail sampled %d bytes, want %d", len(th.nearBuf), 4*4*4)
	}
}

// A destination that shows nothing is not drawn, whether it lies off the
// surface, outside the clip or has no area, and a reversed span is not an
// allocation size.
func TestBlitReducedOfAnInvisibleDestinationDrawsNothing(t *testing.T) {
	src := gradient(8, 8)
	for name, tc := range map[string]struct{ dst, clip Rect }{
		"left of the clip":  {Rect{X: 0, Y: 0, W: 4, H: 4}, Rect{X: 6, Y: 0, W: 4, H: 4}},
		"above the clip":    {Rect{X: 0, Y: 0, W: 4, H: 4}, Rect{X: 0, Y: 6, W: 4, H: 4}},
		"right of surface":  {Rect{X: 20, Y: 0, W: 4, H: 4}, Rect{X: 0, Y: 0, W: 30, H: 30}},
		"below the surface": {Rect{X: 0, Y: 20, W: 4, H: 4}, Rect{X: 0, Y: 0, W: 30, H: 30}},
	} {
		s := grounded(10, 10)
		c := &countPixels{noImage: &noImage{basePainter{p: s}}}
		blitImage(c, tc.dst, tc.clip, src, 8, 8)
		if c.n != 0 {
			t.Fatalf("%s: %d pixels drawn", name, c.n)
		}
	}
}

// Reducing one axis while enlarging the other is still sampled, not averaged:
// the straight blit is only for a destination at least as big on both.
func TestThumbnailNearestOfAMixedReductionIsStillNearest(t *testing.T) {
	const iw, ih = 6, 6
	src := make([]byte, iw*ih*4)
	for i := 0; i < iw*ih; i++ {
		v := byte(0)
		if (i/iw)%2 == 0 {
			v = 255
		}
		src[i*4], src[i*4+1], src[i*4+2], src[i*4+3] = v, v, v, 255
	}
	for name, d := range map[string]Rect{
		"wider, shorter":   {W: 9, H: 3},
		"narrower, taller": {W: 3, H: 9},
	} {
		th := NewThumbnail(src, iw, ih)
		s := surface(d.W, d.H)
		th.drawNearest(s, d)
		for y := 0; y < d.H; y++ {
			for x := 0; x < d.W; x++ {
				want := samplePixel(src, iw, x*iw/d.W, y*ih/d.H)
				if got := samplePixel(s.Buf, s.Width, x, y); got != want {
					t.Fatalf("%s: pixel %d,%d is %v, nearest takes %v", name, x, y, got, want)
				}
			}
		}
	}
}

// The reused sample buffer grows with the destination and a smaller frame
// afterwards still paints from the right bytes.
func TestThumbnailNearestBufferGrowsAndShrinks(t *testing.T) {
	const iw, ih = 16, 16
	src := gradient(iw, ih)
	th := NewThumbnail(src, iw, ih)
	for _, d := range []Rect{{W: 4, H: 4}, {W: 12, H: 12}, {W: 5, H: 5}} {
		s := surface(d.W, d.H)
		th.drawNearest(s, d)
		for y := 0; y < d.H; y++ {
			for x := 0; x < d.W; x++ {
				want := samplePixel(src, iw, x*iw/d.W, y*ih/d.H)
				if got := samplePixel(s.Buf, s.Width, x, y); got != want {
					t.Fatalf("%v: pixel %d,%d is %v, nearest takes %v", d, x, y, got, want)
				}
			}
		}
	}
}
