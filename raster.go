// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "github.com/go-widgets/painter"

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
// axis enlarged or at 1:1 takes one source pixel per destination pixel.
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
// identical either way (for a translucent reduced source, within the bound
// blitReduced states). That equivalence is what TestBlitImageMatchesThePerPixelLoop
// asserts byte for byte.
func blitImage(p painter.Painter, dst, clip Rect, src []byte, srcW, srcH int) {
	if srcW <= 0 || srcH <= 0 || dst.W <= 0 || dst.H <= 0 || len(src) < srcW*srcH*4 {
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
	for dy := 0; dy < dst.H; dy++ {
		y := dst.Y + dy
		if y < clip.Y || y >= clip.Y+clip.H {
			continue
		}
		sy := dy * srcH / dst.H
		for dx := 0; dx < dst.W; dx++ {
			x := dst.X + dx
			if x < clip.X || x >= clip.X+clip.W {
				continue
			}
			o := (sy*srcW + dx*srcW/dst.W) * 4
			putPixel(p, x, y, RGBA{R: src[o], G: src[o+1], B: src[o+2], A: src[o+3]})
		}
	}
}

// blitReduced is the fallback for a picture shown smaller than it is on at
// least one axis. painter's DrawImage averages the source under every
// destination pixel on such an axis (premultiplied, fractional edges, rounded
// half up) and keeps one sample per pixel on an enlarged or 1:1 axis; this
// reaches the very same code by rendering the visible part of the destination
// into a scratch PixelPainter, then handing the pixels to p one by one. Writing
// a second box filter here would be a second thing to keep equal to the first.
//
// Only the part of dst inside clip and inside the surface is rendered, so the
// scratch is never larger than what is visible. An opaque source gives the
// primitive's bytes exactly. A translucent pixel comes back from the scratch
// premultiplied (the scratch starts empty, so blending over it multiplies the
// colour by the alpha); it is divided out again, and the quotient is rounded,
// which can move a composited channel by at most 2 from what the primitive
// writes. A pixel whose averaged alpha rounds to 0 is not drawn, as there.
func blitReduced(p painter.Painter, dst, clip Rect, src []byte, srcW, srcH int) {
	sw, sh := p.Size()
	x0, y0 := max(dst.X, clip.X, 0), max(dst.Y, clip.Y, 0)
	x1 := min(dst.X+dst.W, clip.X+clip.W, sw)
	y1 := min(dst.Y+dst.H, clip.Y+clip.H, sh)
	// Nothing visible leaves w or h at 0, so the scratch is empty and no pixel
	// is walked; no early return is needed.
	w, h := max(0, x1-x0), max(0, y1-y0)
	scratch := &painter.PixelPainter{Buf: make([]byte, w*h*4), Width: w, Height: h}
	scratch.DrawImage(Rect{X: dst.X - x0, Y: dst.Y - y0, W: dst.W, H: dst.H}, src, srcW, srcH)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			a := int(scratch.Buf[o+3])
			if a == 0 {
				continue
			}
			c := RGBA{R: scratch.Buf[o], G: scratch.Buf[o+1], B: scratch.Buf[o+2], A: uint8(a)}
			if a != 0xFF {
				c.R, c.G, c.B = unPremul(c.R, a), unPremul(c.G, a), unPremul(c.B, a)
			}
			putPixel(p, x0+x, y0+y, c)
		}
	}
}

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
		row := (y * srcH / dstH) * srcW
		for x := 0; x < dstW; x++ {
			s := (row + x*srcW/dstW) * 4
			d := (y*dstW + x) * 4
			copy(buf[d:d+4], src[s:s+4])
		}
	}
}

// rectEncloses reports whether outer covers every pixel of inner. Rect.Contains
// answers the same question for a POINT, hence the different name.
func rectEncloses(outer, inner Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}
