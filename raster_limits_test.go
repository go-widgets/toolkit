// SPDX-License-Identifier: BSD-3-Clause

package toolkit

import (
	"math"
	"math/rand"
	"sync"
	"testing"
)

// A cell too large for a thumbnail's own buffer still shows its picture: it is
// handed to the painter, which averages the reduced axis. Expected values come
// from areaOracle.
func TestThumbnailShowsItsPictureInACellTooLargeToBuffer(t *testing.T) {
	const iw, ih = 8, 8
	src := gradient(iw, ih)
	for name, tc := range map[string]struct{ dst, shown Rect }{
		"long":  {Rect{W: 4, H: 1 << 24}, Rect{W: 4, H: 10}},
		"large": {Rect{W: 1 << 14, H: 1 << 14}, Rect{W: 10, H: 10}},
	} {
		th := NewThumbnail(src, iw, ih)
		for draw, f := range map[string]func(*Thumbnail, Rect){
			"nearest": func(th *Thumbnail, dst Rect) {
				s := surface(10, 10)
				th.drawNearest(s, dst)
				compareToAreaOracle(t, s, tc.shown, dst, src, iw, ih)
			},
			"area": func(th *Thumbnail, dst Rect) {
				s := surface(10, 10)
				th.drawArea(s, dst)
				compareToAreaOracle(t, s, tc.shown, dst, src, iw, ih)
			},
		} {
			refuses(t, name+" "+draw, func() { f(th, tc.dst) })
		}
		if th.nearBuf != nil || th.areaCache != nil {
			t.Fatalf("%s: a buffer was made past the bound", name)
		}
	}
}

// A back-end that translates is not bounded by its surface, so a picture larger
// than 2^26 pixels must keep its bottom rows.
func TestVisibleSpansKeepsEveryRowOfALargePicture(t *testing.T) {
	tr := &translating{noImage{basePainter{p: surface(1, 1)}}}
	dst := Rect{W: 2000, H: 40000}
	if _, xhi, _, yhi := visibleSpans(tr, dst, dst); xhi != 2000 || yhi != 40000 {
		t.Fatalf("visible %d x %d, want 2000 x 40000", xhi, yhi)
	}
}

// The visible offsets of a destination that starts near the smallest coordinate
// lie next to the largest int, where bounding the walk must not wrap.
func TestVisibleSpansNextToTheLargestInt(t *testing.T) {
	const start = maxIntValue - 2000
	xlo, xhi, _, _ := visibleSpans(surface(1000, 1), Rect{X: -start, W: maxIntValue, H: 1}, Rect{W: 1000, H: 1})
	if xlo != start || xhi != start+1000 {
		t.Fatalf("visible [%d, %d), want [%d, %d)", xlo, xhi, start, start+1000)
	}
}

// The work bound keeps the top rows of a rectangle and leaves out the rest.
func TestVisibleSpansBoundsTheRows(t *testing.T) {
	lowerWalk(t, 100)
	tr := &translating{noImage{basePainter{p: surface(1, 1)}}}
	dst := Rect{W: 10, H: 1000}
	if _, xhi, _, yhi := visibleSpans(tr, dst, dst); xhi != 10 || yhi != 10 {
		t.Fatalf("visible %d x %d, want 10 x 10", xhi, yhi)
	}
}

// An enlarged picture whose buffer is short is refused, not indexed.
func TestBlitImageRefusesAShortEnlargedPicture(t *testing.T) {
	s := surface(8, 8)
	dst := Rect{W: 8, H: 8}
	refuses(t, "blitImage", func() { blitImage(&noImage{basePainter{p: s}}, dst, dst, make([]byte, 15), 2, 2) })
	for i, b := range s.Buf {
		if b != 0 {
			t.Fatalf("byte %d painted from a short buffer", i)
		}
	}
}

// A pooled scratch smaller than a tile is replaced, not sliced past its end.
func TestBlitReducedGrowsASmallScratch(t *testing.T) {
	small := func() any { b := []byte{}; return &b }
	full := func() any { b := make([]byte, 0, 4*reducedTilePixels); return &b }
	reducedScratch = sync.Pool{New: small}
	t.Cleanup(func() { reducedScratch = sync.Pool{New: full} })
	src := gradient(8, 8)
	dst := Rect{W: 4, H: 4}
	s := surface(4, 4)
	refuses(t, "blitImage", func() { blitImage(&noImage{basePainter{p: s}}, dst, dst, src, 8, 8) })
	compareToAreaOracle(t, s, dst, dst, src, 8, 8)
}

// inkRecorder keeps the ink handed to PutPixel, before any blending.
type inkRecorder struct {
	*noImage
	ink map[[2]int]RGBA
}

func (r *inkRecorder) PutPixel(x, y int, ink RGBA) { r.ink[[2]int{x, y}] = ink }

// The ink of a reduced translucent source, alpha included, is held to the
// float64 mean: the alpha is that mean rounded once, and the colour composited
// over black or white is within 2 of the mean composited the same way.
func TestBlitReducedTranslucentIsTheAreaMean(t *testing.T) {
	rng := rand.New(rand.NewSource(13))
	for iter := 0; iter < 200; iter++ {
		sw, sh := 2+rng.Intn(16), 2+rng.Intn(16)
		dw, dh := 1+rng.Intn(sw-1), 1+rng.Intn(sh+4)
		src := randomSource(rng, sw, sh, true)
		dst := Rect{W: dw, H: dh}
		rec := &inkRecorder{noImage: &noImage{basePainter{p: surface(dw, dh)}}, ink: map[[2]int]RGBA{}}
		blitImage(rec, dst, dst, src, sw, sh)
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				c := areaOracle(src, sw, sh, dw, dh, x, y)
				ink := rec.ink[[2]int{x, y}] // the zero ink where nothing is drawn
				a := float64(ink.A)
				if math.Abs(a-c[3]) > areaBound {
					t.Fatalf("case %d pixel %d,%d: alpha %d, mean %.4f", iter, x, y, ink.A, c[3])
				}
				for k, got := range []uint8{ink.R, ink.G, ink.B} {
					for _, under := range []float64{0, 255} {
						have := (float64(got)*a + under*(255-a)) / 255
						want := (c[k]*c[3] + under*(255-c[3])) / 255
						if math.Abs(have-want) > 2 {
							t.Fatalf("case %d pixel %d,%d channel %d over %.0f: %.3f, mean %.3f", iter, x, y, k, under, have, want)
						}
					}
				}
			}
		}
	}
}
