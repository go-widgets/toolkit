// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"math/bits"
	"sync"

	"github.com/go-widgets/painter"
)

// fillRect paints (x, y, w, h) with c through the Painter p.
// Coordinates may extend past the surface — the painter's own
// clipping prevents OOB writes so callers can pass arbitrary rects
// (e.g. a partially-occluded button) without pre-clipping.
//
// Retained as a package-internal shim so every widget's Draw reads
// naturally as `fillRect(p, r.X, r.Y, r.W, r.H, colour)` rather than
// constructing a Rect at every callsite. A future SIMD fast-path
// lands inside painter.PixelPainter + benefits every widget.
func fillRect(p painter.Painter, x, y, w, h int, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	p.FillRect(painter.Rect{X: x, Y: y, W: w, H: h}, c)
}

// strokeRect paints a one-LOGICAL-pixel border on the outline of (x, y, w, h)
// with c. Used by widgets that draw a frame around their body — Button, Frame,
// focus indicator, etc.
//
// One logical pixel, not one device pixel: a border is a metric like any other,
// and at twice the resolution it has to be twice as thick or it reads as a
// hairline against chrome that grew around it. This one line is why Button,
// Card, Badge, ProgressBar and every other framed widget scale at all.
func strokeRect(p painter.Painter, x, y, w, h int, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	p.StrokeRect(painter.Rect{X: x, Y: y, W: w, H: h}, c, strokeWidth())
}

// strokeWidth is one logical pixel in device pixels, never less than one: a
// border rounded to zero is a border that disappeared.
func strokeWidth() int {
	if w := scaled(1); w > 1 {
		return w
	}
	return 1
}

// fillRoundRect fills (x, y, w, h) with c, corners rounded to radius, through
// the Painter (anti-aliased on pixel back-ends; square on a cell grid). The
// naming mirrors fillRect so a widget's Draw reads as
// `fillRoundRect(p, r.X, r.Y, r.W, r.H, radius, colour)`.
func fillRoundRect(p painter.Painter, x, y, w, h, radius int, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	p.FillRoundRect(painter.Rect{X: x, Y: y, W: w, H: h}, radius, c)
}

// strokeRoundRect paints a one-logical-pixel rounded border on (x, y, w, h)
// with c. See strokeRect on the thickness.
func strokeRoundRect(p painter.Painter, x, y, w, h, radius int, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	p.StrokeRoundRect(painter.Rect{X: x, Y: y, W: w, H: h}, radius, c, strokeWidth())
}

// fillTopRoundRect fills (x, y, w, h) with c but rounds ONLY the two TOP
// corners to radius, leaving the bottom corners square: a fully rounded rect
// over-painted along its bottom radius band. It is the primitive a folder-tab
// body needs — rounded where it meets the air above the strip, square where it
// sits flush on (or connects into) the pane below. The naming mirrors
// fillRoundRect / fillRect so a widget's Draw reads uniformly. A radius below 1
// (or a body shorter than the radius) degrades gracefully to a plain fillRect.
func fillTopRoundRect(p painter.Painter, x, y, w, h, radius int, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	if radius < 1 {
		fillRect(p, x, y, w, h, c)
		return
	}
	fillRoundRect(p, x, y, w, h, radius, c)
	if h > radius {
		// Square off the bottom corners by over-painting the bottom radius band.
		fillRect(p, x, y+h-radius, w, radius, c)
	}
}

// drawLine paints a 1-unit-wide line from (x0, y0) to (x1, y1) with c using
// Bresenham's algorithm. The pixels it lights are exactly those the
// pixel-by-pixel walk lights (it never lights one twice), but a run of pixels
// that share a row, on a shallow line, or a column, on a steep one, is handed
// to the painter as ONE one-unit-thick fillRect. A pixel painter does the same
// work, a CellPainter promotes the same cells, and a recording painter writes
// one element where it wrote one per pixel: an axis rule is a single rectangle,
// not a thousand. Chart widgets use it for polylines and axis rules.
func drawLine(p painter.Painter, x0, y0, x1, y1 int, c RGBA) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := 1
	if x0 > x1 {
		sx = -1
	}
	sy := 1
	if y0 > y1 {
		sy = -1
	}
	// The pending run is the rectangle (rx, ry, rw, rh) of pixels not yet painted.
	// A shallow line (dx >= dy) grows it along x, a steep one along y.
	shallow := dx >= dy
	rx, ry, rw, rh := x0, y0, 0, 0
	flush := func() {
		if rw > 0 {
			fillRect(p, rx, ry, rw, rh, c)
		}
	}
	err := dx - dy
	for {
		switch {
		case rw == 0:
			rx, ry, rw, rh = x0, y0, 1, 1
		case shallow && y0 == ry && x0 == rx+rw:
			rw++
		case shallow && y0 == ry && x0 == rx-1:
			rx--
			rw++
		case !shallow && x0 == rx && y0 == ry+rh:
			rh++
		case !shallow && x0 == rx && y0 == ry-1:
			ry--
			rh++
		default:
			flush()
			rx, ry, rw, rh = x0, y0, 1, 1
		}
		if x0 == x1 && y0 == y1 {
			flush()
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// dimInk returns a mid-tone RGBA that reads as a "dim label" against
// theme.Surface in ANY theme. It's a 60/40 blend of OnSurface and
// Surface — enough contrast against Surface to stay readable, less
// weight than OnSurface itself so it forms a visual hierarchy.
//
// Widgets that need a subordinate/muted text tone (HeaderBar
// Subtitle, ActionRow Subtitle, Stat Title, Timeline event Detail,
// …) should use this instead of theme.Border. The old convention
// of using theme.Border for dim text was fine in the default light
// palette where Border is a mid-grey visible on white Surface, but
// broke in dark themes where Border is deliberately close to
// Surface (compact border strokes look better with low contrast).
func dimInk(theme *Theme) RGBA {
	on, sf := theme.OnSurface, theme.Surface
	return RGBA{
		R: uint8((3*int(on.R) + 2*int(sf.R)) / 5),
		G: uint8((3*int(on.G) + 2*int(sf.G)) / 5),
		B: uint8((3*int(on.B) + 2*int(sf.B)) / 5),
		A: 255,
	}
}

// blitImage puts a block of RGBA pixels on the surface: src is srcW*srcH
// pixels, scaled into dst and restricted to clip (pass dst for "no restriction
// beyond the destination itself"). An axis shown smaller than the source is
// AVERAGED (painter v0.22.0 and later; the fallback below does the same); an
// axis enlarged or at 1:1 takes one source pixel per destination pixel. The
// exception is painter.CellPainter, whose DrawImage takes one sample per
// terminal cell.
//
// Widgets showing an image used to spell this out one pixel at a time — Image,
// Thumbnail, Wallpaper and Browser each carried their own copy of the same two
// loops. A back-end carrying painter.ImagePainter now does it in one call,
// deciding per ROW rather than per pixel, which measured 7.5x on a full
// 1000x700 window (painter v0.5.0).
//
// The capability is an optimisation, never a requirement: a back-end without it
// gets the same picture, through the loop the widgets used to write where
// nothing is reduced and through blitReduced where something is, so output is
// equivalent either way: byte for byte where the source is opaque or nothing is
// reduced, and within the bound blitReduced states for a translucent reduced
// source. TestBlitImageMatchesThePerPixelLoop asserts exactly that.
func blitImage(p painter.Painter, dst, clip Rect, src []byte, srcW, srcH int) {
	if srcW <= 0 || srcH <= 0 || dst.W <= 0 || dst.H <= 0 || !pixelsFit(src, srcW, srcH) {
		return
	}
	if ip, ok := p.(painter.ImagePainter); ok {
		// The enclosing case is tested FIRST, and not merely as the consolation
		// prize for a back-end without a Clipper: pushing a clip that cannot bite
		// still costs the primitive its fast paths, which only run unclipped.
		// Image and Thumbnail pass their own destination as the clip, so this is
		// the common case, not the corner one.
		if rectEncloses(clip, dst) {
			ip.DrawImage(dst, src, srcW, srcH)
			return
		}
		if clr, canClip := p.(painter.Clipper); canClip {
			clr.PushClip(clip)
			ip.DrawImage(dst, src, srcW, srcH)
			clr.PopClip()
			return
		}
	}
	if dst.W < srcW || dst.H < srcH {
		blitReduced(p, dst, clip, src, srcW, srcH)
		return
	}
	xlo, xhi, ylo, yhi := visibleSpans(p, dst, clip)
	for dy := ylo; dy < yhi; dy++ {
		sy := mulDiv(dy, srcH, dst.H)
		for dx := xlo; dx < xhi; dx++ {
			o := (sy*srcW + mulDiv(dx, srcW, dst.W)) * 4
			putPixel(p, dst.X+dx, dst.Y+dy, RGBA{R: src[o], G: src[o+1], B: src[o+2], A: src[o+3]})
		}
	}
}

// maxWalk bounds the destination pixels one blit of the fallback visits, and
// maxSpan the length of one destination axis it accepts. maxWalk is a whole
// 16384 x 16384 surface (2^28 pixels) and maxSpan is far
// longer than a screen;
// they exist so that an absurd rectangle costs a bounded amount of work instead
// of the product of its sides. Beyond maxWalk the top rows are drawn and the
// rest is left out, which on a back-end that translates (and so is not bounded
// by its surface) includes a picture of more than 2^28 pixels. It is that high on
// purpose: a back-end that translates is bounded by nothing else, and a long
// picture on one (2000 x 40000) must keep its bottom rows.
//
// The work of one blitReduced is bounded whatever the caller passes. For a
// visible part of w x h pixels, w*h <= maxWalk, it renders those pixels through
// one scratch of at most reducedTilePixels, so memory does not follow maxWalk,
// and it reads at most (srcW+w)*(srcH+h) source pixels: each destination pixel
// covers its share of the source plus one partly covered pixel on each axis.
const maxSpan = 1 << 24

// maxWalk is a variable only so that a test can lower it.
var maxWalk = 1 << 28

// maxIntValue is the largest int, on every word size.
const maxIntValue = int(^uint(0) >> 1)

// imageBytes returns w*h*4 for a w x h RGBA picture, and whether it fits an
// int: the multiplication cannot wrap, so a size that does not fit is refused
// instead of read as a small, valid one.
func imageBytes(w, h int) (int, bool) {
	if w <= 0 || h <= 0 || h > maxIntValue/4/w {
		return 0, false
	}
	return w * h * 4, true
}

// pixelsFit reports whether src holds a w x h RGBA picture.
func pixelsFit(src []byte, w, h int) bool {
	n, ok := imageBytes(w, h)
	return ok && len(src) >= n
}

// mulDiv returns a*n/d, for a and n not negative and d positive, held to the
// largest int. The product is taken in 128 bits, so it cannot wrap on any word
// size.
func mulDiv(a, n, d int) int {
	hi, lo := bits.Mul64(uint64(a), uint64(n))
	var q uint64
	switch {
	case hi == 0:
		q = lo / uint64(d)
	case hi < uint64(d):
		q, _ = bits.Div64(hi, lo, uint64(d))
	default:
		return maxIntValue
	}
	return int(min(q, uint64(maxIntValue)))
}

// visibleAxis returns the offsets [lo, hi) of an axis of length n, starting at
// origin, whose coordinates lie in [c0, c0+cn). Computed in saturating 64-bit
// arithmetic, so no extreme origin, length or clip can wrap; hi is also held to
// the largest coordinate an int can name.
func visibleAxis(origin, n, c0, cn int) (lo, hi int) {
	o := int64(origin)
	end := addSat(int64(c0), int64(cn))
	l := max(0, subSat(int64(c0), o))
	h := min(int64(n), subSat(end, o))
	if o > 0 {
		h = min(h, int64(maxIntValue)-o+1)
	}
	if h <= l {
		return 0, 0
	}
	return int(l), int(h)
}

// addSat and subSat are a+b and a-b held to the int64 range instead of wrapping.
func addSat(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

func subSat(a, b int64) int64 {
	if b < 0 && a > math.MaxInt64+b {
		return math.MaxInt64
	}
	if b > 0 && a < math.MinInt64+b {
		return math.MinInt64
	}
	return a - b
}

// visibleSpans returns the offsets, within dst, of the part of dst that can show:
// inside clip and, when it is certain what they mean, inside the surface.
//
// Coordinates here are LOGICAL: a back-end may translate them (painter.Translator,
// as a scrolling view does) before they reach the surface, so Size() is the
// surface's extent in the translated space only when no translation is in
// force. A back-end that cannot translate has none, so there the surface bounds
// the walk, exactly. One that can translate has its pixels clipped by its own
// PutPixel, and only clip and the work bound apply.
func visibleSpans(p painter.Painter, dst, clip Rect) (xlo, xhi, ylo, yhi int) {
	xlo, xhi, ylo, yhi = shownSpans(p, dst, clip)
	if xhi <= xlo {
		return 0, 0, 0, 0
	}
	// The length is bounded, then added: xlo may be next to the largest int,
	// where adding the bound first would wrap on a 32-bit int.
	xhi = xlo + min(xhi-xlo, maxSpan, maxWalk)
	if rows := maxWalk / (xhi - xlo); yhi-ylo > rows {
		yhi = ylo + max(rows, 1)
	}
	return xlo, xhi, ylo, yhi
}

// shownSpans is visibleSpans before the walk bound: for a caller that does not
// work pixel by pixel. All four are 0 when nothing shows.
func shownSpans(p painter.Painter, dst, clip Rect) (xlo, xhi, ylo, yhi int) {
	xlo, xhi = visibleAxis(dst.X, dst.W, clip.X, clip.W)
	ylo, yhi = visibleAxis(dst.Y, dst.H, clip.Y, clip.H)
	if _, moves := p.(painter.Translator); !moves {
		sw, sh := p.Size()
		sxlo, sxhi := visibleAxis(dst.X, dst.W, 0, sw)
		sylo, syhi := visibleAxis(dst.Y, dst.H, 0, sh)
		xlo, xhi = max(xlo, sxlo), min(xhi, sxhi)
		ylo, yhi = max(ylo, sylo), min(yhi, syhi)
	}
	if xhi <= xlo || yhi <= ylo {
		return 0, 0, 0, 0
	}
	return xlo, xhi, ylo, yhi
}

// blitReduced is the fallback for a picture shown smaller than it is on at
// least one axis. painter's DrawImage averages the source under every
// destination pixel on such an axis (premultiplied, fractional edges, rounded
// half up) and keeps one sample per pixel on an enlarged or 1:1 axis; this
// reaches the very same code by rendering the visible part of the destination
// into a scratch PixelPainter, then handing the pixels to p one by one. Writing
// a second box filter here would be a second thing to keep equal to the first.
//
// Only the visible part of dst (see visibleSpans) is rendered, in tiles of a
// bounded size drawn into one pooled scratch, so neither the memory nor the work
// follows the surface or the rectangle. A tile is exactly what the whole region
// would hold at its place: the primitive's result for a pixel does not depend on
// which window of the destination is asked for.
//
// An opaque source gives the primitive's bytes exactly. A translucent pixel
// comes back from the scratch premultiplied (the scratch starts empty, so
// blending over it multiplies the colour by the alpha); it is divided out again,
// and the quotient is rounded, which can move a composited channel by at most 2
// from what the primitive writes. A pixel whose averaged alpha rounds to 0 is
// not drawn, as there. A destination longer than maxSpan on an axis is not drawn.
func blitReduced(p painter.Painter, dst, clip Rect, src []byte, srcW, srcH int) {
	if dst.W > maxSpan || dst.H > maxSpan {
		return
	}
	xlo, xhi, ylo, yhi := visibleSpans(p, dst, clip)
	if xhi <= xlo || yhi <= ylo {
		return
	}
	tw := min(xhi-xlo, reducedTileW)
	th := max(1, reducedTilePixels/tw)
	bp := reducedScratch.Get().(*[]byte)
	defer reducedScratch.Put(bp)
	if need := tw * th * 4; cap(*bp) < need {
		*bp = make([]byte, need)
	}
	for ty := ylo; ty < yhi; ty += th {
		h := min(th, yhi-ty)
		for tx := xlo; tx < xhi; tx += tw {
			w := min(tw, xhi-tx)
			buf := (*bp)[:w*h*4]
			clear(buf)
			scratch := &painter.PixelPainter{Buf: buf, Width: w, Height: h}
			scratch.DrawImage(Rect{X: -tx, Y: -ty, W: dst.W, H: dst.H}, src, srcW, srcH)
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					o := (y*w + x) * 4
					a := int(buf[o+3])
					if a == 0 {
						continue
					}
					c := RGBA{R: buf[o], G: buf[o+1], B: buf[o+2], A: uint8(a)}
					if a != 0xFF {
						c.R, c.G, c.B = unPremul(c.R, a), unPremul(c.G, a), unPremul(c.B, a)
					}
					putPixel(p, dst.X+tx+x, dst.Y+ty+y, c)
				}
			}
		}
	}
}

// The tile one pass of blitReduced renders: at most reducedTileW columns and
// reducedTilePixels pixels (256 KiB). Variables so a test can make them small
// and cross tile borders with a small picture.
var (
	reducedTileW      = 4096
	reducedTilePixels = 1 << 16
	reducedScratch    = sync.Pool{New: func() any { b := make([]byte, 0, 4*reducedTilePixels); return &b }}
)

// unPremul divides a premultiplied channel by its alpha, rounded half up and
// capped at 255 (rounding in the premultiplied value can push it past). The
// caller never passes 0; max keeps the division defined all the same.
func unPremul(v uint8, a int) uint8 {
	return uint8(min(255, (int(v)*255+a/2)/max(a, 1)))
}

// sampleNearest fills buf, dstW*dstH pixels, with one source pixel per
// destination pixel: the pixel at the same fractional position, the rule the
// widgets always used.
func sampleNearest(buf []byte, dstW, dstH int, src []byte, srcW, srcH int) {
	for y := 0; y < dstH; y++ {
		row := mulDiv(y, srcH, dstH) * srcW
		for x := 0; x < dstW; x++ {
			s := (row + mulDiv(x, srcW, dstW)) * 4
			d := (y*dstW + x) * 4
			copy(buf[d:d+4], src[s:s+4])
		}
	}
}

// rectEncloses reports whether outer covers every pixel of inner. Rect.Contains
// answers the same question for a POINT, hence the different name.
func rectEncloses(outer, inner Rect) bool {
	return spanEncloses(outer.X, outer.W, inner.X, inner.W) &&
		spanEncloses(outer.Y, outer.H, inner.Y, inner.H)
}

// spanEncloses reports whether [o, o+ow) covers [i, i+iw), without forming
// either end: an end past the int range would wrap. Once i >= o, their distance
// is exact as a uint.
func spanEncloses(o, ow, i, iw int) bool {
	if i < o || ow < 0 {
		return false
	}
	d := uint(i) - uint(o)
	return d <= uint(ow) && uint(iw) <= uint(ow)-d
}
