// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"container/list"
	"crypto/sha256"
	"html"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/go-gfx/gfx/svg"
	"github.com/go-widgets/painter"
)

//go:generate go test -run ^TestBuiltinIconsetIsCurrent$ -update-iconset .

// drawBuiltinIcon paints one of the toolkit's built-in Iconoir glyphs into r,
// recoloured to ink; a name outside the built-in set draws nothing.
//
// The toolkit does not import go-icons/iconoir: that package embeds the whole
// set, which the linker cannot trim, so every toolkit program carried ~1,500
// SVGs (#588). The glyphs the widgets draw are copied into iconset_gen.go by
// internal/iconsetgen, and TestBuiltinIconsetIsCurrent fails when that copy is
// stale. A program that wants any Iconoir glyph imports
// github.com/go-widgets/toolkit/iconoir, which pays for the whole set on
// purpose, or hands its own SVG to [SVGIcon].
func drawBuiltinIcon(p painter.Painter, r Rect, name string, ink RGBA) {
	SVGIcon(builtinIcon(name))(p, r, ink)
}

// SVGIcon returns an icon drawer that renders the SVG document doc into the box
// it is handed, fitted and centred with its own aspect kept (a square glyph in
// a 40x18 box is 18x18, never stretched to 40x18; sizes are device pixels, so a
// HiDPI host hands the logical box times its ratio) — for a [TreeTableNode.Icon], or anywhere a
// func(painter.Painter, Rect, RGBA) drawer is wanted. A root
// preserveAspectRatio="none" (SVG 2 §8.7) stretches the viewBox over the box
// instead: it is rasterised straight to the box with one scale per axis
// (svg.Options.ScaleX and ScaleY), so the blit is 1:1 and no column or row is
// dropped -- unless the box itself is past 512x512 pixels' worth of area or a
// side past 4096: then the raster is shrunk in proportion to that bound and the
// blit enlarges it.
// The root is read by local name (<svg:svg> works). Looking for it costs at
// most 64 KiB of text and markup before the root start tag, which may itself be
// at most 64 KiB; comments, the XML declaration and the doctype before it are
// skipped without counting toward that, but at most 1 MiB of them are skipped
// (a root past that is not found, so there is no viewBox). An attribute given
// both prefixed and unprefixed (x:viewBox and viewBox) is the unprefixed one:
// the SVG-namespace attribute wins, whatever the order. viewBox entities are
// decoded, NaN/Inf mean no viewBox, and SVG 2 has no
// "defer", so "defer none" is not none. The SVG is rasterised ONCE per (document, ink, box size) at the
// size that fits the box — anti-aliased by the rasteriser at the pixels it will
// be shown at, so a HiDPI host (a larger box under a larger MetricScale) gets a
// sharper glyph, not an enlarged one — and cached; each draw blits the cached
// bitmap 1:1, so a file tree can show a real icon-pack glyph without
// re-parsing the SVG every frame. A document with no viewBox on its root
// <svg> has no size to fit: it renders at the rasteriser's default scale and is
// centred (scaled down, aspect kept, only when that is larger than the box).
//
// ink recolours the SVG's default / currentColor fills; a pack whose icons carry
// their own colours keeps them. A document that fails to parse, is refused by
// the rasteriser's resource limits (1 MiB, 20,000 elements, 200,000 path
// segments -- safe for server-supplied logos), or makes it panic, caches empty
// and draws nothing, so one bad icon never panics a tree. The cache of
// rasterised icons is bounded (512 icons, 32 MiB of pixels, least recently drawn
// evicted), so a program may hand SVGIcon any number of distinct documents. A painter that cannot blit
// an image draws nothing (only PixelPainter and CellPainter implement
// painter.ImagePainter — both do).
func SVGIcon(doc string) func(p painter.Painter, r Rect, ink RGBA) {
	sum := sha256.Sum256([]byte(doc))
	meta := cachedIconMeta(doc, sum)
	return func(p painter.Painter, r Rect, ink RGBA) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		ip, ok := p.(painter.ImagePainter)
		if !ok {
			return
		}
		px, py := iconFitPx(r, meta.vbW, meta.vbH), 0
		if meta.stretch {
			// "none": rasterise straight to the box with one scale per axis
			// (svg.Options.ScaleX/ScaleY), so no column or row is dropped by a
			// nearest-neighbour shrink; only a box past the pixel bound is enlarged.
			px, py = iconStretchPx(r)
		}
		ras := rasterizeIconAxes(doc, sum, ink, px, py)
		if ras.pix == nil {
			return
		}
		// Without "none" the raster is the largest size of the SVG's own aspect
		// that fits the box (SVG 2 §8.7, "xMidYMid meet"), so the blit is 1:1 and
		// centred: DrawImage samples nearest-neighbour, and squeezing a 64-px
		// raster into a 14-px box dropped most of each stroke -- the jagged icons
		// a HiDPI-aware host still showed. Only a document with no viewBox, or
		// "none", is resized by the blit, and then only downwards.
		dst := Rect{X: r.X + (r.W-ras.w)/2, Y: r.Y + (r.H-ras.h)/2, W: ras.w, H: ras.h}
		switch {
		case meta.stretch:
			dst = r
		case ras.w > r.W || ras.h > r.H:
			// no viewBox: the rasteriser's default size; scale it to fit, keeping
			// its aspect, rather than stretching it over the box.
			w, h := fitRasterInto(ras.w, ras.h, r.W, r.H)
			dst = Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
		}
		ip.DrawImage(dst, ras.pix, ras.w, ras.h)
	}
}

// fitRasterInto is the size of a w x h raster scaled down into a bw x bh box
// with its aspect kept, at least 1 x 1. The cross products are int64: on a
// 32-bit int, w*bh wraps for a box a few thousand times larger than the raster.
func fitRasterInto(w, h, bw, bh int) (int, int) {
	if int64(w)*int64(bh) > int64(h)*int64(bw) { // wider than the box: width-bound
		return bw, max(int(int64(h)*int64(bw)/int64(w)), 1)
	}
	return max(int(int64(w)*int64(bh)/int64(h)), 1), bh
}

// iconMeta is what the drawer needs from the document's root <svg>.
type iconMeta struct {
	vbW, vbH float64 // root viewBox size, 0 when absent or unreadable
	stretch  bool    // root preserveAspectRatio="none" with a readable viewBox
}

// iconMetaCache holds the scanned metadata per document digest, so a drawer
// rebuilt every frame (drawBuiltinIcon, iconoir.Draw) does not rescan the
// document. It is cleared when it passes iconMetaMax entries: a stream of
// distinct server documents cannot grow it without bound.
var iconMetaCache = struct {
	sync.Mutex
	m map[[sha256.Size]byte]iconMeta
}{m: map[[sha256.Size]byte]iconMeta{}}

const iconMetaMax = 4096

// svgScanMax bounds the work of looking for the root start tag: the text that
// is not a comment, declaration or doctype before it, and the tag itself.
// svgSkipMax separately bounds those skipped constructs, which do not count
// toward svgScanMax: a licence comment or a long doctype before the root must
// not hide its viewBox, and a bomb of comments must not make the scan unbounded.
const (
	svgScanMax = 64 << 10
	svgSkipMax = 1 << 20
)

// cachedIconMeta returns the metadata of doc (digest sum). The lock covers the
// lookup and the insert only; the scan, which is bounded by svgScanMax anyway,
// runs outside it, so a large document never blocks another draw.
func cachedIconMeta(doc string, sum [sha256.Size]byte) iconMeta {
	iconMetaCache.Lock()
	m, ok := iconMetaCache.m[sum]
	iconMetaCache.Unlock()
	if ok {
		return m
	}
	root := svgRootAttrs(doc)
	m.vbW, m.vbH = viewBoxFields(root["viewBox"])
	m.stretch = m.vbW > 0 && preserveAspectIsNone(root["preserveAspectRatio"])
	iconMetaCache.Lock()
	if len(iconMetaCache.m) >= iconMetaMax {
		clear(iconMetaCache.m)
	}
	iconMetaCache.m[sum] = m
	iconMetaCache.Unlock()
	return m
}

// preserveAspectIsNone reports whether a preserveAspectRatio value's align is
// "none" (SVG 2 §8.7: "<align> <meetOrSlice>?", meetOrSlice ignored for none).
// SVG 2's grammar has no "defer" (an SVG 1.1 keyword), so "defer none" is not
// valid there and keeps the default xMidYMid meet.
func preserveAspectIsNone(v string) bool {
	par := strings.Fields(v)
	return len(par) > 0 && par[0] == "none"
}

// iconStretchPx is the raster size, width and height, that "none" rasterises
// at: the box itself, one scale per axis, so the blit is 1:1. The raster is held
// to maxCoverSide on a side and maxIconPx*maxIconPx pixels, whatever the
// viewBox, so a denormal or elongated viewBox cannot ask for more: the scale is
// the size over the viewBox, never the other way round. A box past either bound
// is clamped PER AXIS, not in proportion: the blit stretches each axis to the
// box anyway, so a shared factor would only throw away rows of the short axis
// (a 5120x40 bar of 1-unit stripes would lose most of them). The long side is
// at most maxCoverSide, the short side at most min(box, maxIconPx^2 / long
// side): 10000x10 is 4096x10, 10000x100 is 4096x64. A box past maxIconPx on
// BOTH axes has no short side to spare and shrinks by one factor to the area
// bound (1024x1024 is 512x512).
func iconStretchPx(r Rect) (int, int) {
	w := min(float64(max(r.W, 1)), maxCoverSide)
	h := min(float64(max(r.H, 1)), maxCoverSide)
	const area = maxIconPx * maxIconPx
	switch {
	case w <= maxIconPx || h <= maxIconPx:
		// A bar: only its short side gives way to the area bound.
		if w >= h {
			h = min(h, area/w)
		} else {
			w = min(w, area/h)
		}
	default:
		// Past maxIconPx on both axes (so past the area bound): no short side to
		// spare, both give way by the one factor that meets the bound.
		k := math.Sqrt(area / (w * h))
		w, h = w*k, h*k
	}
	return clampPx(w, maxCoverSide), clampPx(h, maxCoverSide)
}

// clampPx converts a size to int in [1, hi]: NaN and anything below 1 are 1,
// +Inf and anything past hi are hi.
func clampPx(v float64, hi int) int {
	switch {
	case !(v > 1): // also NaN
		return 1
	case v >= float64(hi):
		return hi
	}
	return int(v)
}

// maxIconPx bounds the raster an icon box may ask for (a 512-px icon is
// already a page-sized glyph); maxCoverSide bounds one side of the raster that
// "none" asks for, whose area is held to maxIconPx squared.
const (
	maxIconPx    = 512
	maxCoverSide = 4096
)

// iconFitPx is the longer-side raster size of an icon with viewBox vbW x vbH
// fitted (aspect kept) into box r, bounded. A box that is not the viewBox's
// shape is fitted on its limiting side, not filled on its longer one: a square
// glyph in a 40x20 box is 20 px, not 40 px squeezed to 20. Without a readable
// viewBox (vbW or vbH <= 0) the box's shorter side is only the REQUESTED size:
// the rasteriser ignores it for such a document (iconScale is 0) and renders
// at its own default scale of 2, which SVGIcon then centres, or scales down to
// fit when it is larger than the box.
func iconFitPx(r Rect, vbW, vbH float64) int {
	side := float64(min(r.W, r.H))
	if vbW > 0 && vbH > 0 {
		s := min(float64(r.W)/vbW, float64(r.H)/vbH)
		side = s * max(vbW, vbH)
	}
	return clampPx(side+0.5, maxIconPx)
}

// iconRaster is a cached rasterised icon: straight-alpha RGBA, w*h pixels.
type iconRaster struct {
	pix  []byte
	w, h int
}

// iconKey identifies a cached raster by the SHA-256 of its source document
// (never the document itself: a key holding a server-supplied string would keep
// up to 1 MiB alive per entry), the recolour ink and the pixel size.
type iconKey struct {
	doc  [sha256.Size]byte
	ink  RGBA
	size int
	h    int // 0 for a uniform scale; else the height of a per-axis ("none") raster
}

// The icon cache is bounded, because the documents may come from a server and
// a stream of distinct ones must not grow it without limit: at most
// maxIconCacheEntries rasters and maxIconCacheBytes of pixels, the least
// recently drawn evicted first. An evicted icon is simply rasterised again.
const (
	maxIconCacheEntries = 512
	maxIconCacheBytes   = 32 << 20
)

// iconLRU is a mutex-guarded LRU of rasterised icons, bounded in entries and in
// pixel bytes. It is safe for concurrent use (a native host may draw off the
// main goroutine); the wasm host is single-threaded and pays nothing.
type iconLRU struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int
	bytes      int
	order      *list.List // front = most recently used; values are *iconEntry
	byKey      map[iconKey]*list.Element
}

type iconEntry struct {
	key iconKey
	ras iconRaster
}

func newIconLRU(maxEntries, maxBytes int) *iconLRU {
	return &iconLRU{maxEntries: maxEntries, maxBytes: maxBytes, order: list.New(), byKey: map[iconKey]*list.Element{}}
}

func (c *iconLRU) get(k iconKey) (iconRaster, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byKey[k]
	if !ok {
		return iconRaster{}, false
	}
	c.order.MoveToFront(e)
	return e.Value.(*iconEntry).ras, true
}

func (c *iconLRU) put(k iconKey, ras iconRaster) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.byKey[k]; ok { // two goroutines rasterised the same icon
		c.order.MoveToFront(e)
		return
	}
	c.byKey[k] = c.order.PushFront(&iconEntry{key: k, ras: ras})
	c.bytes += len(ras.pix)
	for c.order.Len() > c.maxEntries || c.bytes > c.maxBytes {
		last := c.order.Back() // never nil: the loop runs only while over a bound
		ev := c.order.Remove(last).(*iconEntry)
		delete(c.byKey, ev.key)
		c.bytes -= len(ev.ras.pix)
	}
}

// iconCache memoises rasterised icons so the SVG is parsed once per (doc, ink,
// size), not once per frame.
var iconCache = newIconLRU(maxIconCacheEntries, maxIconCacheBytes)

// rasterizeIcon renders doc so its viewBox's longer side is size pixels,
// recoloured to ink, with a transparent background, and caches the result
// (empty on any parse error).
func rasterizeIcon(doc string, ink RGBA, size int) iconRaster {
	return rasterizeIconSum(doc, sha256.Sum256([]byte(doc)), ink, size)
}

// rasterizeIconSum is rasterizeIcon with the document's digest already taken,
// so a drawer hashes its document once rather than once per frame.
func rasterizeIconSum(doc string, sum [sha256.Size]byte, ink RGBA, size int) iconRaster {
	return rasterizeIconAxes(doc, sum, ink, size, 0)
}

// rasterizeIconAxes is rasterizeIconSum for a "none" icon: h > 0 rasterises the
// viewBox to exactly size x h pixels (one scale per axis); h == 0 is the uniform
// path, the viewBox's longer side being size.
func rasterizeIconAxes(doc string, sum [sha256.Size]byte, ink RGBA, size, h int) iconRaster {
	key := iconKey{doc: sum, ink: ink, size: size, h: h}
	if ras, ok := iconCache.get(key); ok {
		return ras
	}
	ras := safeRasterize(doc, ink, size, h)
	iconCache.put(key, ras)
	return ras
}

// Icon documents may come from a server (a logo), so the rasteriser is held to
// icon-sized ceilings: a document past one is refused with a *svg.LimitError
// and the icon draws nothing. These are far below the svg package's defaults.
const (
	iconMaxBytes    = 1 << 20
	iconMaxElements = 20_000
	iconMaxSegments = 200_000
	iconMaxPixels   = 2 * maxIconPx * maxIconPx
)

// rasterizeSVG is svg.Rasterize; a variable so a test can make it panic.
var rasterizeSVG = svg.Rasterize

// safeRasterize renders one icon. Any failure -- a refused document, a parse
// error or a panic inside the rasteriser -- yields the empty raster, so an
// icon that fails draws nothing and never takes the program down.
func safeRasterize(doc string, ink RGBA, size, h int) (ras iconRaster) {
	defer func() {
		if recover() != nil {
			ras = iconRaster{}
		}
	}()
	scale, sx, sy := iconScale(doc, float64(size)), 0.0, 0.0
	if vw, vh := svgViewBoxSize(doc); h > 0 && vw > 0 && vh > 0 {
		scale, sx, sy = 0, float64(size)/vw, float64(h)/vh
	}
	res, err := rasterizeSVG(doc, svg.Options{
		Scale:       scale,
		ScaleX:      sx,
		ScaleY:      sy,
		Ink:         color.RGBA{R: ink.R, G: ink.G, B: ink.B, A: ink.A},
		MaxBytes:    iconMaxBytes,
		MaxElements: iconMaxElements,
		MaxSegments: iconMaxSegments,
		MaxPixels:   iconMaxPixels,
	})
	if err == nil && res != nil && res.Image != nil && res.Image.W > 0 && res.Image.H > 0 {
		ras = iconRaster{pix: res.Image.Pix, w: res.Image.W, h: res.Image.H}
	}
	return ras
}

// iconScale returns the svg.Rasterize scale that renders doc's viewBox to px
// pixels on its larger side, whatever coordinate grid the icon was authored
// on. A doc with no readable viewBox falls back to the rasteriser's own
// default (a small icon rendered at 1:1-ish).
func iconScale(doc string, px float64) float64 {
	if longest := svgViewBoxLongestSide(doc); longest > 0 {
		return px / longest
	}
	return 0 // svg.Rasterize treats <=0 as its default scale
}

// svgViewBoxLongestSide reads the width/height of the root <svg>'s viewBox and
// returns the larger, or 0 when there is no readable "viewBox=\"minX minY
// w h\"". It is a light string scan, not an XML parse — enough to size the raster.
func svgViewBoxLongestSide(doc string) float64 {
	w, h := svgViewBoxSize(doc)
	if w > h {
		return w
	}
	return h
}

// svgViewBoxSize is the width and height of the root <svg>'s viewBox, or 0, 0
// when there is none or it is unreadable. A viewBox on a nested <svg> or a
// <symbol> is not the document's.
func svgViewBoxSize(doc string) (w, h float64) {
	return viewBoxFields(svgRootAttrs(doc)["viewBox"])
}

// svgRootAttrs scans doc's root element, if it is an <svg>, and returns its
// attributes (quoted values only). Comments, the XML declaration and the
// doctype before the root are skipped; anything malformed yields nil.
func svgRootAttrs(doc string) map[string]string {
	// The walk reads at most svgScanMax+svgSkipMax bytes, so its cost is bounded
	// whatever the document: an unterminated comment, prolog or text has no root
	// after it. Text before a tag counts toward svgScanMax; the comments, prolog
	// and doctype that are skipped count toward svgSkipMax instead.
	s := doc[:min(len(doc), svgScanMax+svgSkipMax)]
	work, skipped := 0, 0
	for {
		text, rest, ok := strings.Cut(s, "<")
		work += len(text) + 1
		if !ok || work > svgScanMax {
			return nil
		}
		var skip string
		switch {
		case strings.HasPrefix(rest, "!--"):
			skip, s, ok = strings.Cut(rest[3:], "-->")
			skipped += len(skip) + 6
		case strings.HasPrefix(rest, "?"), strings.HasPrefix(rest, "!"):
			skip, s, ok = strings.Cut(rest, ">")
			skipped += len(skip) + 2
		default:
			return svgStartTagAttrs(rest[:min(len(rest), svgScanMax)])
		}
		if !ok || skipped > svgSkipMax {
			return nil
		}
	}
}

// svgStartTagAttrs parses the attributes of the start tag whose "<" has just
// been consumed, when that tag is <svg ...>; nil otherwise or when the tag
// never closes.
func svgStartTagAttrs(s string) map[string]string {
	// The element's local name must be "svg", under any prefix (<svg:svg>), as
	// the rasteriser reads it (encoding/xml's Name.Local).
	n := strings.IndexAny(s, " \t\r\n/>")
	if n < 0 {
		return nil
	}
	if _, local, _ := cutLast(s[:n], ':'); local != "svg" {
		return nil // not <svg>: "<g", or "<svgx" whose name continues
	}
	s = s[n:]
	attrs := map[string]string{}
	plain := map[string]bool{} // local names already given without a prefix
	for {
		s = strings.TrimLeft(s, " \t\r\n/")
		if s == "" {
			return nil
		}
		if s[0] == '>' {
			return attrs
		}
		n := strings.IndexAny(s, "= \t\r\n/>")
		if n < 0 {
			return nil
		}
		if n == 0 {
			return nil // a stray "="
		}
		name := s[:n]
		s = strings.TrimLeft(s[n:], " \t\r\n")
		if s == "" || s[0] != '=' {
			continue // a valueless attribute
		}
		s = strings.TrimLeft(s[1:], " \t\r\n")
		if s == "" || (s[0] != '"' && s[0] != '\'') {
			return nil
		}
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 {
			return nil
		}
		// Attributes are keyed by local name, as the rasteriser reads them. When
		// one is given both prefixed and unprefixed (x:viewBox and viewBox) the
		// unprefixed, SVG-namespace one wins, whatever the order; among prefixed
		// ones the FIRST wins, as in gfx's svg package (attr and attrMap).
		_, local, prefixed := cutLast(name, ':')
		val := html.UnescapeString(s[1 : 1+end])
		s = s[1+end+1:]
		_, seen := attrs[local]
		switch {
		case !prefixed:
			// The first unprefixed one wins too (gfx keeps the first).
			if !plain[local] {
				attrs[local] = val
				plain[local] = true
			}
		case !seen:
			attrs[local] = val
		}
	}
}

// cutLast is strings.Cut at the LAST sep; with none, found is false and after
// is s.
func cutLast(s string, sep byte) (before, after string, found bool) {
	i := strings.LastIndexByte(s, sep)
	if i < 0 {
		return "", s, false
	}
	return s[:i], s[i+1:], true
}

// viewBoxFields reads "minX minY w h" (spaces and/or commas) and returns the
// width and height, or 0, 0 when it is not four numbers with a positive size.
func viewBoxFields(v string) (w, h float64) {
	fields := strings.Fields(strings.ReplaceAll(v, ",", " "))
	if len(fields) != 4 {
		return 0, 0
	}
	w, err1 := strconv.ParseFloat(fields[2], 64)
	h, err2 := strconv.ParseFloat(fields[3], 64)
	// ParseFloat accepts "NaN" and "Inf": neither is a size.
	if err1 != nil || err2 != nil || !(w > 0 && h > 0) || math.IsInf(w, 0) || math.IsInf(h, 0) {
		return 0, 0
	}
	return w, h
}

// SVGGlyph is [SVGIcon] drawn in a square centred in its box whose side is
// num/den of the box's height — the idiom of an icon-only bar button, whose
// glyph is a fraction of the button (the list bar's + and − use 14/24), so an
// application never computes that layout itself. A den or num that is not
// positive draws the icon into the whole box, as SVGIcon does.
func SVGGlyph(doc string, num, den int) func(p painter.Painter, r Rect, ink RGBA) {
	icon := SVGIcon(doc)
	return func(p painter.Painter, r Rect, ink RGBA) {
		if num > 0 && den > 0 {
			s := r.H * num / den
			r = Rect{X: r.X + (r.W-s)/2, Y: r.Y + (r.H-s)/2, W: s, H: s}
		}
		icon(p, r, ink)
	}
}
