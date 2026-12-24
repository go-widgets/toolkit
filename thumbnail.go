// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"image"
	"slices"

	// The codec-free half of go-images: importing the root package would link
	// every image decoder through their init-time registration.
	images "github.com/go-images/images/ops"
	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
)

// Thumbnail renders a source RGBA buffer scaled down (aspect-preserved,
// centred) into its bounds, with an optional caption strip and a
// selected/hover border. It is the window-preview tile an Exposé grid, an
// Alt-Tab switcher, or a dock-hover peek is built from: give it the client's
// framebuffer + a title, size it into a grid cell, and it paints a shrunk
// snapshot with a label under it.
//
// Downscale quality: Nearest (the zero value) is one sample per destination
// pixel — fast, fine for a live-updating peek. Area averages the source region
// each destination pixel covers, so a large snapshot shrunk to a small tile
// stays legible instead of shimmering; use it for static previews.
//
// The average comes from go-images (images.Area, the same box filter as PIL's
// Image.BOX and OpenCV's INTER_AREA) rather than from a loop written here: it
// is an image-processing operation and go-images is where those live. It is
// also weighted by fractional coverage where the toolkit's own loop truncated
// the box to whole source pixels, so an uneven ratio now averages what it
// actually covers.
//
// Because a scaled image depends only on the source and the target size, it is
// computed once and kept. A caller that overwrites the CONTENTS of Pixels in
// place must call Invalidate; assigning a new buffer through SetPixels does it
// for them. This is the static-preview case by construction — a live-updating
// peek wants Nearest, which keeps no cache and reads Pixels every frame.
//
// Selection: Selected draws a 2-px Accent border (the switcher's current
// choice); Hover draws a 1-px Accent border (the pointer is over the tile).
// Selected wins when both are set. With neither, a plain 1-px Border frames the
// image. OnClick fires on EventClick so a grid can select the tile.
type Thumbnail struct {
	Base
	// Pixels is the source RGBA image (IW*IH*4 bytes); an invalid buffer paints
	// just the frame + label.
	Pixels []byte
	IW, IH int
	// Label is an optional caption drawn in a strip along the bottom; empty
	// gives the whole cell to the image.
	Label string
	// Alt is the tile's accessible name when it should differ from the visible
	// Label — a filename shown as the caption, say, while the picture itself is
	// worth describing. Empty falls back to Label.
	Alt string
	// Area selects the box-averaging downscale (cached, from go-images) over the
	// default of one source sample per destination pixel. A reduced cell too
	// large to buffer (above 1<<24 pixels) is area-averaged in either mode.
	Area bool
	// OnClick fires on EventClick (nil-safe) so a container can select the tile.
	OnClick func()

	// selected / hover drive the border as reactive state (see the type doc and
	// [Thumbnail.Selected] / [Thumbnail.Hover]).
	selected *mvvm.Observable[bool]
	hover    *mvvm.Observable[bool]

	// areaCache holds the last Area downscale, valid for the source and the
	// destination size recorded beside it.
	areaCache          []byte
	areaW, areaH       int
	areaSrcW, areaSrcH int
	areaSrcLen         int

	// nearBuf is drawNearest's reusable destination-sized sample buffer.
	nearBuf []byte
}

// Selected is the tile's reactive selection state as a shared [mvvm.Observable]:
// true draws the 2-px Accent border (a switcher's current choice). Lazily
// created, defaulting to false.
func (t *Thumbnail) Selected() *mvvm.Observable[bool] {
	if t.selected == nil {
		t.selected = mvvm.NewObservable(false)
	}
	return t.selected
}

// Hover is the tile's reactive hover state as a shared [mvvm.Observable]: true
// draws the 1-px Accent border (the pointer is over the tile). Lazily created,
// defaulting to false.
func (t *Thumbnail) Hover() *mvvm.Observable[bool] {
	if t.hover == nil {
		t.hover = mvvm.NewObservable(false)
	}
	return t.hover
}

// SetPixels replaces the source image and drops any cached downscale.
func (t *Thumbnail) SetPixels(pixels []byte, w, h int) {
	t.Pixels, t.IW, t.IH = pixels, w, h
	t.Invalidate()
}

// Invalidate drops the cached Area downscale. Call it after overwriting the
// contents of Pixels in place; SetPixels already does.
func (t *Thumbnail) Invalidate() {
	t.areaCache, t.areaW, t.areaH = nil, 0, 0
}

// ThumbnailLabelPad is the vertical padding above + below the caption text in
// the label strip.
const ThumbnailLabelPad = 2

// NewThumbnail wraps a source image (length must equal w*h*4) in a thumbnail
// with no caption and the default nearest-sample downscale (Area false; set it
// for the averaged one).
func NewThumbnail(pixels []byte, w, h int) *Thumbnail {
	return &Thumbnail{Pixels: pixels, IW: w, IH: h}
}

// hasImage reports whether Pixels is a usable RGBA buffer for the source dims.
func (t *Thumbnail) hasImage() bool {
	return pixelsFit(t.Pixels, t.IW, t.IH)
}

// maxThumbPixels bounds the destination a thumbnail samples or averages into a
// buffer of its own (64 MiB of RGBA). A cell larger than that gets no buffer:
// its picture is handed straight to the painter, which averages a reduced axis
// whatever Area says.
const maxThumbPixels = 1 << 24

// thumbBytes returns the byte size of the buffer a destination of dst needs, and
// whether it is one a thumbnail makes.
func thumbBytes(dst Rect) (int, bool) {
	if dst.W <= 0 || dst.H <= 0 || dst.H > maxThumbPixels/dst.W {
		return 0, false
	}
	return imageBytes(dst.W, dst.H)
}

// labelStrip is the height reserved at the bottom for the caption (0 when
// Label is empty).
func (t *Thumbnail) labelStrip() int {
	if t.Label == "" {
		return 0
	}
	return t.glyphHeight() + 2*ThumbnailLabelPad
}

// Draw paints the (downscaled) image into the image area, the optional caption
// strip, then the selection/hover/plain border over the whole cell. An empty
// rectangle paints nothing.
func (t *Thumbnail) Draw(p painter.Painter, theme *Theme) {
	r := t.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	area := Rect{X: r.X, Y: r.Y, W: r.W, H: r.H - t.labelStrip()}
	if t.hasImage() && area.W > 0 && area.H > 0 {
		dst := FitBounds(t.IW, t.IH, area)
		if t.Area {
			t.drawArea(p, dst)
		} else {
			t.drawNearest(p, dst)
		}
	}
	if t.Label != "" {
		strip := Rect{X: r.X, Y: r.Y + r.H - t.labelStrip(), W: r.W, H: t.labelStrip()}
		fillRect(p, strip.X, strip.Y, strip.W, strip.H, theme.Surface)
		tw := t.textWidth(t.Label)
		tx := strip.X + (strip.W-tw)/2
		ty := strip.Y + ThumbnailLabelPad
		t.drawText(p, tx, ty, t.Label, theme.OnSurface)
	}
	switch {
	case t.Selected().Get():
		strokeRect(p, r.X, r.Y, r.W, r.H, theme.Accent)
		strokeRect(p, r.X+1, r.Y+1, r.W-2, r.H-2, theme.Accent)
	case t.Hover().Get():
		strokeRect(p, r.X, r.Y, r.W, r.H, theme.Accent)
	default:
		strokeRect(p, r.X, r.Y, r.W, r.H, theme.Border)
	}
}

// drawNearest samples one source pixel per destination pixel. blitImage alone
// would not do: the painter now averages an axis it reduces, so a reduced
// thumbnail is first sampled into a destination-sized buffer here, and that
// buffer (1:1, a row copy for the painter) is what is blitted. The buffer is
// refilled every frame and only reused as storage, so a caller who rewrites
// Pixels in place still sees it on the next Draw. An enlarged thumbnail goes
// straight through: the painter keeps one sample per pixel on an enlarged axis.
func (t *Thumbnail) drawNearest(p painter.Painter, dst Rect) {
	if dst.W >= t.IW && dst.H >= t.IH {
		blitImage(p, dst, dst, t.Pixels, t.IW, t.IH)
		return
	}
	n, ok := thumbBytes(dst)
	if !ok {
		blitImage(p, dst, dst, t.Pixels, t.IW, t.IH)
		return
	}
	t.nearBuf = slices.Grow(t.nearBuf[:0], n)[:n]
	sampleNearest(t.nearBuf, dst.W, dst.H, t.Pixels, t.IW, t.IH)
	blitImage(p, dst, dst, t.nearBuf, dst.W, dst.H)
}

// drawArea blits the cached area downscale, computing it first if the source or
// the destination size has changed since it was made.
func (t *Thumbnail) drawArea(p painter.Painter, dst Rect) {
	if _, ok := thumbBytes(dst); !ok {
		blitImage(p, dst, dst, t.Pixels, t.IW, t.IH)
		return
	}
	if !t.areaValid(dst) {
		t.buildArea(dst)
	}
	// The cache is already the destination size, so this is a 1:1 blit and the
	// painter copies it a row at a time.
	blitImage(p, dst, dst, t.areaCache, dst.W, dst.H)
}

// areaValid reports whether the cache was made from this source at this size.
func (t *Thumbnail) areaValid(dst Rect) bool {
	return t.areaCache != nil &&
		t.areaW == dst.W && t.areaH == dst.H &&
		t.areaSrcW == t.IW && t.areaSrcH == t.IH && t.areaSrcLen == len(t.Pixels)
}

// buildArea scales the source down once, through go-images rather than a loop
// of our own. The source is wrapped, not copied: image.RGBA is a header over
// exactly the bytes Pixels already holds.
func (t *Thumbnail) buildArea(dst Rect) {
	src := &image.RGBA{
		Pix:    t.Pixels,
		Stride: t.IW * 4,
		Rect:   image.Rect(0, 0, t.IW, t.IH),
	}
	// The error case is dst.W or dst.H being non-positive, which Draw has
	// already excluded; falling back to nearest rather than panicking keeps a
	// future caller's mistake to a worse picture instead of a crash.
	out, err := images.Resize(src, dst.W, dst.H, images.Area)
	if err != nil {
		t.areaCache, t.areaW, t.areaH = nil, 0, 0
		return
	}
	t.areaCache = out.Pix
	t.areaW, t.areaH = dst.W, dst.H
	t.areaSrcW, t.areaSrcH, t.areaSrcLen = t.IW, t.IH, len(t.Pixels)
}

// OnEvent fires OnClick on EventClick; other event kinds are ignored. OnClick
// is nil-safe.
func (t *Thumbnail) OnEvent(ev Event) {
	if ev.Kind == EventClick && t.OnClick != nil && !t.Disabled().Get() {
		t.OnClick()
	}
}
