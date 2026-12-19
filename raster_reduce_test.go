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
