// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math/big"
	"testing"

	"github.com/go-widgets/painter"
)

func TestMulDivDoesNotWrap(t *testing.T) {
	m := maxIntValue
	for _, c := range [][3]int{
		{m - 1, 1 << 20, m},
		{m / 2, m / 3, m - 7},
		{m, m, 1},
		{m, 4, 2},
		{7, 9, 4},
		{0, m, 3},
	} {
		want := new(big.Int).Mul(big.NewInt(int64(c[0])), big.NewInt(int64(c[1])))
		want.Quo(want, big.NewInt(int64(c[2])))
		if want.Cmp(big.NewInt(int64(m))) > 0 {
			want.SetInt64(int64(m))
		}
		if got := mulDiv(c[0], c[1], c[2]); int64(got) != want.Int64() {
			t.Errorf("mulDiv(%d, %d, %d) = %d, want %v", c[0], c[1], c[2], got, want)
		}
	}
}

// An enlarged picture whose offset times its source size is past the int64
// range: each visible pixel takes the column exact arithmetic names.
func TestBlitEnlargedFarIntoAVastRectangle(t *testing.T) {
	src := gradient(4, 1)
	m := maxIntValue
	dst := Rect{X: -(m / 2), Y: 0, W: m, H: 1}
	got := grounded(4, 1)
	blitImage(&translating{noImage{basePainter{p: got}}}, dst, Rect{W: 4, H: 1}, src, 4, 1)
	for x := 0; x < 4; x++ {
		off := new(big.Int).Add(big.NewInt(int64(m/2)), big.NewInt(int64(x)))
		col := off.Mul(off, big.NewInt(4)).Quo(off, big.NewInt(int64(m))).Int64()
		for k := 0; k < 4; k++ {
			if got.Buf[x*4+k] != src[int(col)*4+k] {
				t.Fatalf("pixel %d byte %d = %d, want source column %d", x, k, got.Buf[x*4+k], col)
			}
		}
	}
}

func TestFitBoundsDoesNotWrap(t *testing.T) {
	// The product passes 32 bits.
	if got, want := FitBounds(60000, 50000, Rect{W: 60000, H: 60000}), (Rect{Y: 5000, W: 60000, H: 50000}); got != want {
		t.Errorf("FitBounds 60000x50000 = %v, want %v", got, want)
	}
	// The product passes the int range on every word size.
	if got, want := FitBounds(3, maxIntValue/2, Rect{W: 8, H: 10}), (Rect{X: 3, W: 1, H: 10}); got != want {
		t.Errorf("FitBounds 3x(max/2) = %v, want %v", got, want)
	}
	// Empty bounds still give the one-pixel rectangle they always did.
	for _, b := range []Rect{{W: -4, H: 10}, {W: -4, H: -10}, {W: 10, H: -4}, {}} {
		if got := FitBounds(3, 2, b); got.W != 1 || got.H != 1 {
			t.Errorf("FitBounds(3, 2, %v) = %v, want 1x1", b, got)
		}
	}
}

func TestRectEnclosesDoesNotWrap(t *testing.T) {
	m := maxIntValue
	small := Rect{W: 10, H: 10}
	for name, c := range map[string]struct {
		outer, inner Rect
		want         bool
	}{
		"inner right edge past the range":  {small, Rect{X: m - 5, W: 10, H: 1}, false},
		"inner bottom edge past the range": {small, Rect{Y: m - 5, W: 1, H: 10}, false},
		"outer right edge past the range":  {Rect{X: 10, W: m, H: 10}, Rect{X: 20, W: 5, H: 5}, true},
		"farther apart than the range":     {Rect{X: -m, W: 10, H: 10}, Rect{X: m, W: 1, H: 1}, false},
		"negative outer":                   {Rect{W: -1, H: 10}, Rect{W: 1, H: 1}, false},
	} {
		if got := rectEncloses(c.outer, c.inner); got != c.want {
			t.Errorf("%s: rectEncloses = %v, want %v", name, got, c.want)
		}
	}
}

// The walk bound holds whatever the rectangle measures: the work of a draw on a
// back-end that translates is at most this.
func TestWalkBound(t *testing.T) {
	p := &translating{noImage{basePainter{p: grounded(1, 1)}}}
	r := Rect{W: 1 << 20, H: 1 << 20}
	xlo, xhi, ylo, yhi := visibleSpans(p, r, r)
	if n := int64(xhi-xlo) * int64(yhi-ylo); n != 1<<28 {
		t.Fatalf("a translating back-end walks %d pixels, want %d", n, 1<<28)
	}
}

// countBlits counts the primitive calls a wallpaper makes. It does not
// translate, so what shows is bounded by its surface.
type countBlits struct {
	blitSurface
	px           *painter.PixelPainter
	blits, fills int
}

type blitSurface interface {
	painter.Painter
	DrawImage(dst Rect, src []byte, w, h int)
}

func countingSurface(w, h int) *countBlits {
	p := surface(w, h)
	return &countBlits{blitSurface: p, px: p}
}

func (c *countBlits) DrawImage(dst Rect, src []byte, w, h int) {
	c.blits++
	c.blitSurface.DrawImage(dst, src, w, h)
}

func (c *countBlits) FillRect(r painter.Rect, ink RGBA) {
	c.fills++
	c.blitSurface.FillRect(r, ink)
}

func drawWallpaper(p painter.Painter, w *Wallpaper, r Rect) {
	w.SetBounds(r)
	w.Draw(p, DefaultLight())
}

// Tiling costs what shows, not what the rectangle measures.
func TestTileWalksOnlyWhatShows(t *testing.T) {
	w := NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile)
	p := countingSurface(64, 64)
	drawWallpaper(p, w, Rect{X: -1000, Y: -1000, W: 4096, H: 4096})
	if p.blits != 4 {
		t.Fatalf("%d blits for a 64x64 surface, want 4", p.blits)
	}
}

// On a back-end that translates, the clip is what bounds a tiled wallpaper,
// however large its rectangle.
func TestTileOnATranslatingPainter(t *testing.T) {
	p := &translatingBlits{PixelPainter: surface(64, 64)}
	p.PushClip(Rect{W: 64, H: 64})
	drawWallpaper(p, NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile), Rect{W: 1 << 30, H: 1 << 30})
	if p.blits != 1 {
		t.Fatalf("%d blits for a 64x64 clip, want 1", p.blits)
	}
}

// With no clip to go by, the calls are still bounded.
func TestWallpaperRunsAreBounded(t *testing.T) {
	old := maxRuns
	maxRuns = 6
	defer func() { maxRuns = old }()
	for _, r := range []Rect{{W: 1 << 30, H: 1 << 30}, {W: 1, H: 1 << 30}, {W: 1 << 30, H: 1}} {
		p := &translatingBlits{PixelPainter: surface(8, 8)}
		drawWallpaper(p, NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile), r)
		if p.blits == 0 || p.blits > 6 {
			t.Fatalf("%v: %d blits, want 1 to 6", r, p.blits)
		}
	}
	q := countingSurface(8, 64)
	drawWallpaper(q, NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}), Rect{W: 8, H: 64})
	if q.fills != 6 {
		t.Fatalf("%d gradient bands, want 6", q.fills)
	}
}

// The walk bound of the pixel-by-pixel paths does not cut a wallpaper: its far
// rows are still painted on a back-end that translates.
func TestWallpaperKeepsItsFarRows(t *testing.T) {
	for _, w := range []*Wallpaper{
		NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile),
		NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}),
	} {
		r := Rect{W: 8, H: 64}
		want := surface(8, 64)
		drawWallpaper(want, w, r)
		old := maxWalk
		maxWalk = 16
		got := surface(8, 64)
		drawWallpaper(&translatingBlits{PixelPainter: got}, w, r)
		maxWalk = old
		sameBytes(t, "far rows", got, want)
	}
}

// A block holds no more than tileBlockPixels, or the picture itself.
func TestTileBlockIsBounded(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {1, 200}, {200, 1}, {1, 40000}, {1, 65536}, {65536, 1}, {100, 100}, {181, 181}} {
		out, w, h := tileBlock(gradient(s[0], s[1]), s[0], s[1])
		if w%s[0] != 0 || h%s[1] != 0 || len(out) != w*h*4 || w*h > max(s[0]*s[1], tileBlockPixels) {
			t.Fatalf("%v: a %dx%d block of %d bytes", s, w, h, len(out))
		}
	}
}

type translatingBlits struct {
	*painter.PixelPainter
	noSurface
	blits int
}

// noSurface, embedded beside a PixelPainter, keeps the latter's SurfaceBounds
// from being promoted: the back-end then does not say where its surface is.
type noSurface struct{}

func (noSurface) SurfaceBounds() {}

func (c *translatingBlits) DrawImage(dst Rect, src []byte, w, h int) {
	c.blits++
	c.PixelPainter.DrawImage(dst, src, w, h)
}

// Every pixel of a tiled wallpaper is the source pixel at its offset from the
// rectangle's corner, whatever the tile's size and wherever the corner is.
func TestTilePicture(t *testing.T) {
	const sw, sh = 300, 280
	for _, tile := range [][2]int{{1, 1}, {3, 5}, {200, 1}, {1, 200}, {127, 129}, {40000, 1}} {
		iw, ih := tile[0], tile[1]
		src := gradient(iw, ih)
		for _, at := range [][2]int{{0, 0}, {7, 11}, {-501, -333}} {
			r := Rect{X: at[0], Y: at[1], W: 900, H: 700}
			got := countingSurface(sw, sh)
			drawWallpaper(got, NewWallpaper(src, iw, ih, WallpaperTile), r)
			want := surface(sw, sh)
			drawWallpaper(want, &Wallpaper{}, r)
			for y := max(r.Y, 0); y < min(r.Y+r.H, sh); y++ {
				for x := max(r.X, 0); x < min(r.X+r.W, sw); x++ {
					o := (((y-r.Y)%ih)*iw + (x-r.X)%iw) * 4
					want.PutPixel(x, y, RGBA{R: src[o], G: src[o+1], B: src[o+2], A: src[o+3]})
				}
			}
			sameBytes(t, "tiled", got.px, want)
		}
	}
}

// A rectangle that does not show makes no tile.
func TestTileOffTheSurface(t *testing.T) {
	p := countingSurface(8, 8)
	drawWallpaper(p, NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile), Rect{X: 100, Y: 100, W: 50, H: 50})
	if p.blits != 0 {
		t.Fatalf("%d blits off the surface", p.blits)
	}
}

// The gradient paints one band per row that shows.
func TestGradientWalksOnlyWhatShows(t *testing.T) {
	p := countingSurface(8, 8)
	drawWallpaper(p, NewWallpaperGradient(RGBA{A: 255}, RGBA{R: 255, A: 255}), Rect{Y: -100, W: 8, H: 1 << 16})
	if p.fills != 8 {
		t.Fatalf("%d bands for 8 rows", p.fills)
	}
}

func TestLerpDoesNotWrap(t *testing.T) {
	got := lerpRGBA(RGBA{A: 255}, RGBA{R: 255, G: 255, B: 255, A: 255}, 1<<30-1, 1<<31-1)
	if got.R != 127 {
		t.Fatalf("halfway = %d, want 127", got.R)
	}
}

// Cover scales past the int range without turning into a sliver.
func TestCoverDoesNotWrap(t *testing.T) {
	lowerWalk(t, 64)
	src := []byte{255, 0, 0, 255, 0, 0, 255, 255}
	got := grounded(4, 4)
	w := NewWallpaper(src, 1, 2, WallpaperFill)
	w.SetBounds(Rect{W: maxIntValue, H: 4})
	w.paintCover(&translating{noImage{basePainter{p: got}}}, w.Bounds())
	if r, b := got.Buf[0], got.Buf[2]; r != 255 && b != 255 {
		t.Fatalf("the picture does not cover (0,0): %v", got.Buf[:4])
	}
}

func BenchmarkTileSmall(b *testing.B) { benchTile(b, 1) }
func BenchmarkTile32(b *testing.B)    { benchTile(b, 32) }
func BenchmarkTileLarge(b *testing.B) { benchTile(b, 256) }

func benchTile(b *testing.B, side int) {
	w := NewWallpaper(gradient(side, side), side, side, WallpaperTile)
	w.SetBounds(Rect{W: 1920, H: 1080})
	p := surface(1920, 1080)
	th := DefaultLight()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		w.Draw(p, th)
	}
}

// Nothing to show costs nothing: not even the block of a small tile.
func TestTileOffTheSurfaceAllocatesNothing(t *testing.T) {
	p := countingSurface(8, 8)
	w := NewWallpaper(gradient(1, 1), 1, 1, WallpaperTile)
	w.SetBounds(Rect{X: 100, Y: 100, W: 50, H: 50})
	th := DefaultLight()
	if n := testing.AllocsPerRun(10, func() { w.Draw(p, th) }); n != 0 {
		t.Fatalf("%v allocations for a wallpaper that does not show", n)
	}
}

// A tile that needs no repeating is drawn from the picture itself, not a copy.
func TestTileBlockKeepsALargeTile(t *testing.T) {
	src := gradient(200, 200)
	out, w, h := tileBlock(src, 200, 200)
	if &out[0] != &src[0] || w != 200 || h != 200 {
		t.Fatalf("tileBlock copied a %dx%d picture into %dx%d", 200, 200, w, h)
	}
}
