// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "github.com/go-widgets/painter"

// WallpaperMode selects how a [Wallpaper]'s source image maps onto its bounds.
type WallpaperMode int

const (
	// WallpaperFill ("cover") scales the image — preserving aspect — to the
	// smallest size that covers the whole bounds, centring it and cropping the
	// overflow. It is the zero value: the desktop-wallpaper default where the
	// picture fills the screen edge-to-edge.
	WallpaperFill WallpaperMode = iota
	// WallpaperFit ("contain") scales the image — preserving aspect — to the
	// largest size that fits entirely within the bounds and centres it; the
	// margin around it shows the fallback fill.
	WallpaperFit
	// WallpaperCenter paints the image 1:1 (no scaling) centred in the bounds;
	// an image smaller than the bounds shows the fallback around it, a larger
	// one is cropped to the bounds.
	WallpaperCenter
	// WallpaperTile repeats the image 1:1 from the top-left to cover the whole
	// bounds — the classic pattern backdrop.
	WallpaperTile
)

// Wallpaper is a full-bounds desktop backdrop: it paints an optional RGBA image
// scaled by Mode (fill / fit / center / tile) over a solid or vertical-gradient
// fallback. It complements [Backdrop] (a flat fill + optional grid) for the case
// a compositor actually wants a picture behind the scene.
//
// Fallback: the ground under (and around) the image is a vertical gradient from
// Top to Bottom. A zero (A==0) Top falls back to Theme.Background; a zero Bottom
// makes the fill a solid Top (no gradient). So a bare Wallpaper with no colours
// set reads as the theme background, a single opaque Top is a solid colour, and
// Top+Bottom is a gradient — all without an image.
//
// Like the corrected [Backdrop], a Wallpaper is event-transparent by default:
// its HitTest returns false so clicks pass THROUGH to the widgets composited
// over it (a full-cover backdrop that reported hits would swallow every click).
// Set Interactive to opt back in (a picker preview that should catch clicks).
type Wallpaper struct {
	Base
	// Pixels is the RGBA image (IW*IH*4 bytes); nil/empty paints only the
	// fallback.
	Pixels []byte
	IW, IH int
	// Mode selects the image placement (default WallpaperFill / cover).
	Mode WallpaperMode
	// Top / Bottom are the fallback gradient stops (top → bottom). Zero Top
	// (A==0) => Theme.Background; zero Bottom (A==0) => solid Top (no gradient).
	Top, Bottom RGBA
	// Interactive makes the Wallpaper catch pointer events; the zero value is
	// event-transparent (clicks pass through to the content above it).
	Interactive bool
}

// NewWallpaper builds an image Wallpaper (length must equal w*h*4) in the given
// mode. The fallback colours are left zero so uncovered margins read as the
// theme background.
func NewWallpaper(pixels []byte, w, h int, mode WallpaperMode) *Wallpaper {
	return &Wallpaper{Pixels: pixels, IW: w, IH: h, Mode: mode}
}

// NewWallpaperGradient builds an image-less Wallpaper that paints a vertical
// gradient from top to bottom (pass an equal pair for a solid colour).
func NewWallpaperGradient(top, bottom RGBA) *Wallpaper {
	return &Wallpaper{Top: top, Bottom: bottom}
}

// hasImage reports whether Pixels is a usable RGBA buffer for the source dims.
func (w *Wallpaper) hasImage() bool {
	return pixelsFit(w.Pixels, w.IW, w.IH)
}

// HitTest returns false unless Interactive is set, so by default a full-cover
// wallpaper lets clicks pass through to the widgets composited over it (the
// Backdrop / Label pass-through idiom). When Interactive is set it hit-tests
// against its Bounds like any other widget.
func (w *Wallpaper) HitTest(px, py int) bool {
	if !w.Interactive {
		return false
	}
	return w.Bounds().Contains(px, py)
}

// Draw paints the fallback ground then, if a valid image is present, the image
// placed per Mode. An empty rectangle paints nothing.
func (w *Wallpaper) Draw(p painter.Painter, theme *Theme) {
	r := w.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	w.paintFallback(p, r, theme)
	if !w.hasImage() {
		return
	}
	switch w.Mode {
	case WallpaperFit:
		img := Image{Pixels: w.Pixels, W: w.IW, H: w.IH, Scale: ScaleFit}
		img.SetBounds(r)
		img.Draw(p, theme)
	case WallpaperCenter:
		w.paintCenter(p, r)
	case WallpaperTile:
		w.paintTile(p, r)
	default: // WallpaperFill (cover)
		w.paintCover(p, r)
	}
}

// paintFallback fills r with the vertical gradient (or a solid colour).
func (w *Wallpaper) paintFallback(p painter.Painter, r Rect, theme *Theme) {
	top := w.Top
	if top.A == 0 {
		top = theme.Background
	}
	if w.Bottom.A == 0 { // solid: no gradient stop
		fillRect(p, r.X, r.Y, r.W, r.H, top)
		return
	}
	// Only the rows that show, each coloured by its place in the whole of r.
	xlo, xhi, ylo, yhi := wallpaperSpans(p, r)
	for row := ylo; row < ylo+min(yhi-ylo, wallpaperRuns(p, xhi-xlo, 1)); row++ {
		fillRect(p, r.X, r.Y+row, r.W, 1, lerpRGBA(top, w.Bottom, row, r.H))
	}
}

// paintCover scales the image to cover the whole rect (aspect-preserved),
// centred, cropping the overflow. A reduced axis is averaged, an enlarged or 1:1
// axis takes the nearest source pixel (see [blitImage]).
func (w *Wallpaper) paintCover(p painter.Painter, r Rect) {
	scaledW, scaledH := r.W, mulDiv(w.IH, r.W, w.IW)
	if scaledH < r.H {
		scaledH, scaledW = r.H, mulDiv(w.IW, r.H, w.IH)
	}
	ox := r.X + (r.W-scaledW)/2
	oy := r.Y + (r.H-scaledH)/2
	// The scaled image covers r by construction, so painting it whole and
	// letting the clip crop the overflow samples exactly what the per-pixel
	// version sampled -- its clamp never bit inside r.
	blitImage(p, Rect{X: ox, Y: oy, W: scaledW, H: scaledH}, r, w.Pixels, w.IW, w.IH)
}

// paintCenter blits the image 1:1 centred in r, clipping to r.
func (w *Wallpaper) paintCenter(p painter.Painter, r Rect) {
	ox := r.X + (r.W-w.IW)/2
	oy := r.Y + (r.H-w.IH)/2
	blitImage(p, Rect{X: ox, Y: oy, W: w.IW, H: w.IH}, r, w.Pixels, w.IW, w.IH)
}

// paintTile repeats the image 1:1 from the top-left to cover r.
func (w *Wallpaper) paintTile(p painter.Painter, r Rect) {
	// Only the tiles that show (see wallpaperSpans), so the work follows what is
	// visible and not the size of r.
	xlo, xhi, ylo, yhi := wallpaperSpans(p, r)
	if xhi <= xlo {
		return
	}
	src, tw, th := tileBlock(w.Pixels, w.IW, w.IH)
	// One 1:1 blit per block: each starts a whole number of images from the
	// corner of r, and the clip trims the blocks that run off its edges. Blocks
	// are counted rather than compared with an end, which could wrap.
	x0, y0 := xlo-xlo%tw, ylo-ylo%th
	// tw*th fits an int since src holds that many pixels.
	runs := wallpaperRuns(p, tw, th)
	nx := min((xhi-1-x0)/tw+1, runs)
	ny := min((yhi-1-y0)/th+1, max(1, runs/nx))
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			blitImage(p, Rect{X: r.X + (x0 + i*tw), Y: r.Y + (y0 + j*th), W: tw, H: th}, r, src, tw, th)
		}
	}
}

// maxRuns is the most gradient rows, or tile blits, one Draw asks for.
// maxRunPixels, or nine surfaces if that is more, is the most pixels those calls
// can paint together; a call is charged what of it fits the surface. They only
// matter on a back-end that translates and reports neither a clip nor where its
// surface is, which nothing else bounds: rows or tiles that cover a surface come
// to at most three times its width by three times its height. Both count from the first row or tile of the
// part wallpaperSpans returns. Variables so that a test can reach them.
var (
	maxRuns      = 1 << 24
	maxRunPixels = 1 << 28
)

// wallpaperRuns is how many calls of w by h pixels each one Draw may ask p for:
// at least one, whatever their size.
func wallpaperRuns(p painter.Painter, w, h int) int {
	sw, sh := p.Size()
	budget := max(int64(maxRunPixels), 9*int64(sw)*int64(sh))
	cost := max(1, int64(min(w, sw))*int64(min(h, sh)))
	return int(min(int64(maxRuns), max(1, budget/cost)))
}

// wallpaperSpans is the part of r that can show: inside the clip in force when
// p reports one, and inside the surface when p says where that is (see
// painter.SurfaceBounder) or does not translate. It does not cut at maxWalk,
// which would leave the far rows of a large wallpaper blank. All four are zero
// when nothing shows.
func wallpaperSpans(p painter.Painter, r Rect) (xlo, xhi, ylo, yhi int) {
	clip := r
	if cb, ok := p.(painter.ClipBounder); ok {
		if c, ok := cb.ClipBounds(); ok {
			clip = c
		}
	}
	xlo, xhi, ylo, yhi = shownSpans(p, r, clip)
	sb, ok := p.(painter.SurfaceBounder)
	if !ok {
		return xlo, xhi, ylo, yhi
	}
	// A translating painter with no clip in force reports none: without the
	// surface, the calls Draw may make would be counted from the start of r.
	sxlo, sxhi, sylo, syhi := shownSpans(p, r, sb.SurfaceBounds())
	xlo, xhi = max(xlo, sxlo), min(xhi, sxhi)
	ylo, yhi = max(ylo, sylo), min(yhi, syhi)
	if xhi <= xlo || yhi <= ylo {
		return 0, 0, 0, 0
	}
	return xlo, xhi, ylo, yhi
}

// A tile smaller than tileBlockSide on a side is repeated up to it, so that a
// one-pixel pattern is not one blit per pixel; a block built for that holds at
// most tileBlockPixels.
const (
	tileBlockSide   = 128
	tileBlockPixels = 1 << 15
)

// tileBlock returns the picture one blit of a tiled wallpaper draws, and its
// size: src itself, or src repeated a whole number of times each way. A new
// buffer each time, since a back-end may keep the slice it is handed. src must
// hold iw x ih pixels.
func tileBlock(src []byte, iw, ih int) ([]byte, int, int) {
	// How many copies the block may hold: none to spare for a large picture.
	// iw*ih fits an int since src holds that many pixels.
	room := tileBlockPixels / (iw * ih)
	kx := max(1, min(tileBlockSide/iw, room))
	ky := max(1, min(tileBlockSide/ih, room/kx))
	if kx == 1 && ky == 1 {
		return src, iw, ih
	}
	tw, th := iw*kx, ih*ky
	out := make([]byte, tw*th*4)
	for y := 0; y < ih; y++ {
		row := out[y*tw*4 : (y+1)*tw*4]
		for n := copy(row, src[y*iw*4:(y+1)*iw*4]); n < len(row); n *= 2 {
			copy(row[n:], row[:n])
		}
	}
	for n := ih * tw * 4; n < len(out); n *= 2 {
		copy(out[n:], out[:n])
	}
	return out, tw, th
}

// lerpRGBA interpolates from a (num==0) to b (num==den-1) linearly. den<=1
// returns a. The result is opaque.
func lerpRGBA(a, b RGBA, num, den int) RGBA {
	if den <= 1 {
		return a
	}
	d := int64(den - 1)
	// In 64 bits: 255*num passes 32 bits from a gradient a little over 2^23 rows tall.
	at := func(a, b uint8) uint8 { return uint8(int64(a) + (int64(b)-int64(a))*int64(num)/d) }
	return RGBA{R: at(a.R, b.R), G: at(a.G, b.G), B: at(a.B, b.B), A: 255}
}
