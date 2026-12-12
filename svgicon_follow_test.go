// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/go-widgets/painter"
)

// TestBuiltinIconDrawAllocs: a draw through drawBuiltinIcon builds the drawer
// on every call, so the viewBox scan must not allocate per frame (it is
// cached with the document): at most 2 allocations per draw.
func TestBuiltinIconDrawAllocs(t *testing.T) {
	buf := make([]byte, 20*20*4)
	p := painter.NewPixelPainter(buf, 20, 20)
	r := Rect{W: 20, H: 20}
	drawBuiltinIcon(p, r, "folder", RGBA{A: 255}) // warm the raster cache
	if n := testing.AllocsPerRun(100, func() { drawBuiltinIcon(p, r, "folder", RGBA{A: 255}) }); n > 2 {
		t.Errorf("%v allocs per draw, want <= 2", n)
	}
}

// TestSVGIconPreserveAspectRatioNone: SVG 2 §8.7 -- a root
// preserveAspectRatio="none" stretches the viewBox over the box; anything
// else keeps the default xMidYMid meet.
func TestSVGIconPreserveAspectRatioNone(t *testing.T) {
	const none = `<svg viewBox="0 0 10 10" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10" fill="#f00"/></svg>`
	const meet = `<svg viewBox="0 0 10 10" preserveAspectRatio="xMinYMin meet" xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10" fill="#f00"/></svg>`
	r := Rect{W: 40, H: 18}
	if _, _, w, h := iconInkBox(SVGIcon(none), 40, 18, r); w != 40 || h != 18 {
		t.Errorf("none: glyph is %dx%d, want the 40x18 box", w, h)
	}
	if _, _, w, h := iconInkBox(SVGIcon(meet), 40, 18, r); w != 18 || h != 18 {
		t.Errorf("meet: glyph is %dx%d, want 18x18", w, h)
	}
}

// TestSVGIconViewBoxFromRootOnly: only the root <svg>'s viewBox sizes the
// icon, never a nested <svg> or <symbol> that comes first in the text, and a
// comment or prolog before the root is skipped.
func TestSVGIconViewBoxFromRootOnly(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		w, h      float64
	}{
		{"root after prolog", `<?xml version="1.0"?><!DOCTYPE svg><!-- <svg viewBox="0 0 1 1"> --><svg  xmlns="x" viewBox="0 0 24 12"/>`, 24, 12},
		{"nested svg first", `<svg xmlns="x"><svg viewBox="0 0 1 1"/><symbol viewBox="0 0 2 2"/></svg>`, 0, 0},
		{"nested then root attr", `<svg xmlns="x" data-x='>' viewBox="0 0 24 12"><symbol viewBox="0 0 2 2"/></svg>`, 24, 12},
		{"not an svg root", `<g viewBox="0 0 5 5"/>`, 0, 0},
		{"svgx is not svg", `<svgx viewBox="0 0 5 5"/>`, 0, 0},
		{"no element", `plain text`, 0, 0},
		{"unterminated tag", `<svg viewBox="0 0 5 5"`, 0, 0},
		{"unterminated comment", `<!-- <svg viewBox="0 0 5 5">`, 0, 0},
		{"unterminated prolog", `<?xml`, 0, 0},
		{"unterminated prolog hides root", `<?xml <svg viewBox="0 0 5 5"`, 0, 0},
		{"comment holding > then svg", `<!-- ><svg viewBox="0 0 5 5">`, 0, 0},
		{"comment then root", `<!-- c --><svg viewBox="0 0 5 6">`, 5, 6},
		{"empty", ``, 0, 0},
		{"valueless then end", `<svg a`, 0, 0},
		{"equals then end", `<svg a=`, 0, 0},
		{"equals then end after space", `<svg a= `, 0, 0},
		{"lone slash", `<svg /`, 0, 0},
		{"bare svg", `<svg`, 0, 0},
		{"tab before attr", "<svg\tviewBox=\"0 0 7 8\">", 7, 8},
		{"viewBoxx is not viewBox", `<svg data-viewBox="0 0 5 5" viewBoxx="0 0 6 6"/>`, 0, 0},
		{"unquoted value", `<svg viewBox=0 viewBox2="1"/>`, 0, 0},
		{"valueless attr", `<svg hidden viewBox = "0 0 3 4"/>`, 3, 4},
		{"stray equals", `<svg ="x" viewBox="0 0 3 4"/>`, 0, 0},
		{"unterminated name", `<svg hidden`, 0, 0},
		{"unterminated value", `<svg viewBox="0 0 3 4/>`, 0, 0},
	} {
		w, h := viewBoxOrPanic(t, tc.name, tc.doc)
		if w != tc.w || h != tc.h {
			t.Errorf("%s: svgViewBoxSize = %g x %g, want %g x %g", tc.name, w, h, tc.w, tc.h)
		}
	}
	// the sized raster follows the root too: the nested 1x1 must not decide it.
	const doc = `<svg xmlns="http://www.w3.org/2000/svg"><svg viewBox="0 0 1 1"/><rect width="10" height="10"/></svg>`
	if s := iconScale(doc, 16); s != 0 {
		t.Errorf("iconScale used a nested viewBox: %g", s)
	}
}

// viewBoxOrPanic is svgViewBoxSize with a panic reported as a failed
// assertion naming the document, so a scan that crashes on a malformed
// document is a stated failure, not luck.
func viewBoxOrPanic(t *testing.T, name, doc string) (w, h float64) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: svgViewBoxSize(%q) panicked: %v", name, doc, r)
		}
	}()
	return svgViewBoxSize(doc)
}

// TestIconMetaCacheIsBounded: a stream of distinct documents cannot grow the
// metadata cache past iconMetaMax, and a document seen again after the reset
// is still scanned correctly.
func TestIconMetaCacheIsBounded(t *testing.T) {
	for i := 0; i < iconMetaMax+10; i++ {
		doc := fmt.Sprintf(`<svg viewBox="0 0 %d 4"/>`, i+1)
		if m := cachedIconMeta(doc, sha256.Sum256([]byte(doc))); m.vbW != float64(i+1) || m.vbH != 4 {
			t.Fatalf("doc %d: meta %+v", i, m)
		}
	}
	iconMetaCache.Lock()
	n := len(iconMetaCache.m)
	iconMetaCache.Unlock()
	if n > iconMetaMax {
		t.Errorf("cache holds %d entries, bound is %d", n, iconMetaMax)
	}
	// a document seen before the reset is scanned again, correctly.
	const first = `<svg viewBox="0 0 1 4"/>`
	if m := cachedIconMeta(first, sha256.Sum256([]byte(first))); m.vbW != 1 || m.vbH != 4 {
		t.Errorf("re-query after the reset: meta %+v", m)
	}
}

// TestSVGIconNamespacedRoot: a root under a prefix (<svg:svg>) is the root, as
// the rasteriser reads it by local name; attributes too.
func TestSVGIconNamespacedRoot(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		w, h      float64
	}{
		{"prefixed", `<svg:svg xmlns:svg="http://www.w3.org/2000/svg" viewBox="0 0 24 12"/>`, 24, 12},
		{"prefixed attr", `<s:svg xmlns:s="x" s:viewBox="0 0 5 6"/>`, 5, 6},
		{"prefixed not svg", `<svg:g viewBox="0 0 5 5"/>`, 0, 0},
		{"prefix only", `<svg:/>`, 0, 0},
		{"svgx under prefix", `<a:svgx viewBox="0 0 5 5"/>`, 0, 0},
		{"entity in value", `<svg viewBox="0 0 &#50;4 &#x31;2"/>`, 24, 12},
		{"NaN", `<svg viewBox="0 0 NaN 4"/>`, 0, 0},
		{"NaN height", `<svg viewBox="0 0 4 nan"/>`, 0, 0},
		{"Inf", `<svg viewBox="0 0 +Inf 4"/>`, 0, 0},
		{"Inf height", `<svg viewBox="0 0 4 Inf"/>`, 0, 0},
	} {
		w, h := viewBoxOrPanic(t, tc.name, tc.doc)
		if w != tc.w || h != tc.h {
			t.Errorf("%s: svgViewBoxSize = %g x %g, want %g x %g", tc.name, w, h, tc.w, tc.h)
		}
	}
	// the pixels agree: a prefixed root is fitted by its viewBox like <svg>.
	const doc = `<svg:svg xmlns:svg="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><svg:rect width="10" height="10" fill="#f00"/></svg:svg>`
	if _, _, w, h := iconInkBox(SVGIcon(doc), 40, 18, Rect{W: 40, H: 18}); w != 18 || h != 18 {
		t.Errorf("prefixed root: glyph is %dx%d, want 18x18", w, h)
	}
}

// TestSVGScanIsBounded: the work of finding the root start tag is bounded, so a
// huge document costs a bounded scan (and holds no lock while it is scanned).
// Comments, the prolog and the doctype are skipped without counting toward
// svgScanMax (a long licence comment must not hide the viewBox) but are capped
// by svgSkipMax; text and the start tag itself count toward svgScanMax.
func TestSVGScanIsBounded(t *testing.T) {
	comment := func(n int) string { return "<!--" + strings.Repeat("x", n) + "-->" }
	const root = `<svg viewBox="0 0 3 4"/>`
	for _, tc := range []struct {
		name, doc string
		found     bool
	}{
		{"comment under the scan bound", comment(svgScanMax/2) + root, true},
		{"comment past the scan bound", comment(svgScanMax*2) + root, true},
		{"comment just under the skip bound", comment(svgSkipMax-100) + root, true},
		{"comment past the skip bound", comment(svgSkipMax) + root, false},
		{"5 MB comment", comment(5<<20) + root, false},
		{"doctype past the scan bound", "<!DOCTYPE svg [" + strings.Repeat("x", 2*svgScanMax) + "]>" + root, true},
		{"prolog past the scan bound", "<?xml " + strings.Repeat("x", 2*svgScanMax) + "?>" + root, true},
		{"comment bomb", strings.Repeat("<!---->", svgSkipMax/7+1) + root, false},
		{"text past the scan bound", strings.Repeat(" ", svgScanMax) + root, false},
		{"text under the scan bound", strings.Repeat(" ", svgScanMax/2) + root, true},
		{"start tag past the scan bound", `<svg a="` + strings.Repeat("x", svgScanMax) + `" viewBox="0 0 3 4"/>`, false},
	} {
		w, h := svgViewBoxSize(tc.doc)
		if got := w == 3 && h == 4; got != tc.found {
			t.Errorf("%s: viewBox %g x %g, found = %v, want %v", tc.name, w, h, got, tc.found)
		}
	}
	big := comment(5<<20) + root
	if m := cachedIconMeta(big, sha256.Sum256([]byte(big))); m.vbW != 0 {
		t.Errorf("5 MB document: meta %+v, want no viewBox", m)
	}
}

// FuzzSVGRootScan: the root scan and the sizes derived from it never panic and
// stay inside their bounds, whatever the bytes (a document may come from a
// server): a readable viewBox is positive and finite, and the "none" raster
// size is in [1, maxCoverSide] for any box.
func FuzzSVGRootScan(f *testing.F) {
	for _, s := range []string{
		``, `<svg/>`, `<svg viewBox="0 0 24 12"/>`, `<svg:svg xmlns:svg="u" svg:viewBox="0 0 1 1" viewBox="0 0 2 3">`,
		`<?xml version="1.0"?><!DOCTYPE svg><!-- c --><svg viewBox='0,0,5,6' preserveAspectRatio="none"/>`,
		`<svg viewBox="0 0 NaN Inf"/>`, `<svg viewBox="0 0 1e-320 1"/>`, `<!--`, `<?`, `<!`, `<svg a=`, `<svg a="`,
	} {
		f.Add(s, 40, 18)
	}
	f.Fuzz(func(t *testing.T, doc string, w, h int) {
		root := svgRootAttrs(doc)
		vw, vh := viewBoxFields(root["viewBox"])
		if vw < 0 || vh < 0 || math.IsNaN(vw) || math.IsNaN(vh) || math.IsInf(vw, 0) || math.IsInf(vh, 0) || (vw == 0) != (vh == 0) {
			t.Fatalf("viewBox %g x %g from %q is not a size", vw, vh, doc)
		}
		if vw > 0 {
			r := Rect{W: max(w, 1), H: max(h, 1)}
			if pw, ph := iconStretchPx(r); pw < 1 || ph < 1 || pw > maxCoverSide || ph > maxCoverSide || int64(pw)*int64(ph) > maxIconPx*maxIconPx {
				t.Fatalf("stretch size %dx%d for box %v and viewBox %g x %g", pw, ph, r, vw, vh)
			}
			if px := iconFitPx(r, vw, vh); px < 1 || px > maxIconPx {
				t.Fatalf("fit size %d for box %v and viewBox %g x %g", px, r, vw, vh)
			}
		}
	})
}

// TestSVGAttributePrecedence: an attribute given both prefixed and unprefixed
// is the unprefixed (SVG-namespace) one, whatever the order; a prefixed one
// alone is still read.
func TestSVGAttributePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		w, h      float64
	}{
		{"prefixed after", `<svg xmlns:x="u" viewBox="0 0 24 12" x:viewBox="0 0 1 1"/>`, 24, 12},
		{"prefixed before", `<svg xmlns:x="u" x:viewBox="0 0 1 1" viewBox="0 0 24 12"/>`, 24, 12},
		{"prefixed between", `<svg xmlns:x="u" x:viewBox="0 0 2 2" viewBox="0 0 24 12" y:viewBox="0 0 3 3"/>`, 24, 12},
		{"prefixed only", `<svg xmlns:x="u" x:viewBox="0 0 5 6"/>`, 5, 6},
		{"two prefixed, first wins", `<svg xmlns:x="u" x:viewBox="0 0 5 6" y:viewBox="0 0 7 8"/>`, 5, 6},
		{"two prefixed then plain", `<svg xmlns:x="u" x:viewBox="0 0 5 6" y:viewBox="0 0 7 8" viewBox="0 0 9 4"/>`, 9, 4},
	} {
		if w, h := svgViewBoxSize(tc.doc); w != tc.w || h != tc.h {
			t.Errorf("%s: viewBox %g x %g, want %g x %g", tc.name, w, h, tc.w, tc.h)
		}
	}
}

// TestIconStretchKeepsEveryColumn: "none" rasterises straight to the box, one
// scale per axis. A 30x10 viewBox in an 18x40 box used to be rasterised at the
// 120x40 cover size and shrunk by the blit, which dropped 102 of its 120 columns;
// now the raster is 18x40 and each of its 18 columns is a distinct stripe.
func TestIconStretchKeepsEveryColumn(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 10" preserveAspectRatio="none">`)
	for i := 0; i < 30; i += 2 { // 15 one-user-unit-wide stripes on a 2-unit pitch
		fmt.Fprintf(&b, `<rect x="%d" width="1" height="10" fill="#000"/>`, i)
	}
	b.WriteString(`</svg>`)
	doc := b.String()
	r := Rect{W: 18, H: 40}
	pw, ph := iconStretchPx(r)
	if pw != 18 || ph != 40 {
		t.Fatalf("stretch size %dx%d, want the box 18x40", pw, ph)
	}
	ras := rasterizeIconAxes(doc, sha256.Sum256([]byte(doc)), RGBA{A: 255}, pw, ph)
	if ras.w != 18 || ras.h != 40 {
		t.Fatalf("raster %dx%d, want 18x40", ras.w, ras.h)
	}
	// 18 px over 30 units: a stripe is 0.6 px on a 1.2 px pitch, so every
	// column holds some ink or none, and ink alternates: no run of dropped
	// columns the way a nearest-neighbour shrink of 120 columns made.
	ink := 0
	for x := 0; x < ras.w; x++ {
		if ras.pix[(20*ras.w+x)*4+3] > 0 {
			ink++
		}
	}
	if ink < 12 {
		t.Errorf("%d of 18 columns carry ink, want the stripes spread over the box (>= 12)", ink)
	}
	// The box is drawn 1:1: the blit is handed a raster of the box's own size.
	p := &counting{Painter: painter.NewPixelPainter(make([]byte, 18*40*4), 18, 40)}
	SVGIcon(doc)(p, r, RGBA{A: 255})
	if p.images != 1 || p.imageW != 18 || p.imageH != 40 {
		t.Errorf("blit of %d raster(s) %dx%d, want one 18x40", p.images, p.imageW, p.imageH)
	}
}

// TestIconStretchPxBounds: the "none" raster is the box, held to maxCoverSide on
// a side and maxIconPx squared pixels, each axis clamped on its own (the blit
// stretches each axis to the box anyway): the long side to maxCoverSide, the
// short side to min(box, maxIconPx^2 / long side).
func TestIconStretchPxBounds(t *testing.T) {
	for _, tc := range []struct {
		r    Rect
		w, h int
	}{
		{Rect{W: 40, H: 18}, 40, 18}, {Rect{W: 18, H: 40}, 18, 40}, {Rect{W: 512, H: 512}, 512, 512},
		{Rect{W: 1024, H: 1024}, 512, 512}, {Rect{W: 4096, H: 64}, 4096, 64}, {Rect{W: 1 << 30, H: 1}, 4096, 1},
		{Rect{W: 5000, H: 5000}, 512, 512}, {Rect{W: 1, H: 1}, 1, 1},
		// Past the side bound alone: the long side is held to 4096, the short one
		// keeps its own size (it is within the area bound).
		{Rect{W: 10000, H: 10}, 4096, 10}, {Rect{W: 10, H: 10000}, 10, 4096},
		{Rect{W: 5120, H: 40}, 4096, 40},
		// Past both: the short side is held to the area bound over the long side.
		{Rect{W: 10000, H: 100}, 4096, 64}, {Rect{W: 100, H: 10000}, 64, 4096},
	} {
		if w, h := iconStretchPx(tc.r); w != tc.w || h != tc.h {
			t.Errorf("box %v: stretch %dx%d, want %dx%d", tc.r, w, h, tc.w, tc.h)
		}
	}
}

// TestIconStretchOfDegenerateViewBoxIsBounded: a denormal or huge viewBox cannot
// make the per-axis scale ask for more than the box: the rasteriser is handed
// the box size, and an absurd scale is refused by its own ceiling, drawing nothing.
func TestIconStretchOfDegenerateViewBoxIsBounded(t *testing.T) {
	for _, vb := range []string{"0 0 5e-324 1", "0 0 1 5e-324", "0 0 1e308 1e-308", "0 0 1e-308 1e308"} {
		doc := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="` + vb + `" preserveAspectRatio="none"><rect width="1" height="1"/></svg>`
		ras := rasterizeIconAxes(doc, sha256.Sum256([]byte(doc)), RGBA{A: 255}, 40, 18)
		if ras.pix != nil && ras.w*ras.h > iconMaxPixels {
			t.Errorf("viewBox %q: raster %dx%d past the pixel ceiling", vb, ras.w, ras.h)
		}
	}
}

// TestIconStretchWithoutReadableViewBoxIsUniform: rasterizeIconAxes with a
// height but no readable viewBox falls back to the uniform default scale.
func TestIconStretchWithoutReadableViewBoxIsUniform(t *testing.T) {
	const doc = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16"/></svg>`
	if ras := rasterizeIconAxes(doc, sha256.Sum256([]byte(doc)), RGBA{A: 255}, 40, 18); ras.pix == nil || ras.w != 32 || ras.h != 32 {
		t.Errorf("raster %dx%d, want the 32x32 default", ras.w, ras.h)
	}
}

// TestClampPxBeforeConversion: a float that is +Inf, NaN or huge
// becomes an int by clamping, not by a conversion whose result depends on the
// platform (int(+Inf) is the minimum int on amd64 and the maximum on arm64).
func TestClampPxBeforeConversion(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, tc := range []struct {
		v    float64
		hi   int
		want int
	}{{nan, 9, 1}, {inf, 9, 9}, {-inf, 9, 1}, {0.5, 9, 1}, {1, 9, 1}, {4.9, 9, 4}, {9, 9, 9}, {1e300, 9, 9}} {
		if got := clampPx(tc.v, tc.hi); got != tc.want {
			t.Errorf("clampPx(%g, %d) = %d, want %d", tc.v, tc.hi, got, tc.want)
		}
	}
}

// TestSVGIconStretchDrawAllocs: drawing a "none" icon keeps the two allocations
// of a draw (the drawer and its closure), however the cover raster is sized.
func TestSVGIconStretchDrawAllocs(t *testing.T) {
	const doc = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 1" preserveAspectRatio="none"><rect width="100" height="1" fill="#f00"/></svg>`
	buf := make([]byte, 40*18*4)
	p := painter.NewPixelPainter(buf, 40, 18)
	r := Rect{W: 40, H: 18}
	SVGIcon(doc)(p, r, RGBA{A: 255}) // warm the caches
	if n := testing.AllocsPerRun(100, func() { SVGIcon(doc)(p, r, RGBA{A: 255}) }); n > 2 {
		t.Errorf("%v allocs per draw, want <= 2", n)
	}
}

// TestCutLast: splits at the LAST separator; with none, after is the whole
// string (the value a caller then uses as the local name).
func TestCutLast(t *testing.T) {
	for _, tc := range []struct {
		s, before, after string
		found            bool
	}{
		{"svg", "", "svg", false}, {"a:svg", "a", "svg", true}, {"a:b:svg", "a:b", "svg", true}, {":", "", "", true}, {"", "", "", false},
	} {
		b, a, f := cutLast(tc.s, ':')
		if b != tc.before || a != tc.after || f != tc.found {
			t.Errorf("cutLast(%q) = %q, %q, %v; want %q, %q, %v", tc.s, b, a, f, tc.before, tc.after, tc.found)
		}
	}
}

// TestPreserveAspectNone: only an align of none stretches; SVG 2 §8.7 has no
// "defer", so "defer none" is not none.
func TestPreserveAspectNone(t *testing.T) {
	for v, want := range map[string]bool{"none": true, "none slice": true, "  none ": true, "": false, "xMidYMid": false, "defer none": false, "None": false} {
		if got := preserveAspectIsNone(v); got != want {
			t.Errorf("preserveAspectIsNone(%q) = %v, want %v", v, got, want)
		}
	}
}

// TestSVGIconWithoutViewBoxIsCentred: the glyph of a document with no viewBox
// (drawn at the rasteriser's default scale) is centred in its box whether it
// is fitted down (small box) or smaller than the box (large box).
func TestSVGIconWithoutViewBoxIsCentred(t *testing.T) {
	const doc = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#f00"/></svg>`
	for _, box := range []Rect{{X: 3, Y: 5, W: 48, H: 8}, {X: 3, Y: 5, W: 8, H: 48}, {X: 3, Y: 5, W: 200, H: 150}} {
		x, y, w, h := iconInkBox(SVGIcon(doc), 260, 260, box)
		if w == 0 || w != h {
			t.Fatalf("box %v: glyph %dx%d, want a square", box, w, h)
		}
		if x*2+w != box.X*2+box.W || y*2+h != box.Y*2+box.H {
			t.Errorf("box %v: glyph at %d,%d size %d not centred", box, x, y, w)
		}
	}
}

// TestIconStretchOfALongBarKeepsEveryStripe: a 5120x40 box of 40 alternating
// one-unit stripes. Each axis is clamped alone, so the 40 rows stay 40 and every
// stripe is a row (39 transitions down a column); shrinking both axes by one
// factor made a 4096x32 raster that merged them (15 transitions).
func TestIconStretchOfALongBarKeepsEveryStripe(t *testing.T) {
	for _, width := range []int{5120, 7680} {
		stripesOfABar(t, width)
	}
}

func stripesOfABar(t *testing.T, width int) {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 40" preserveAspectRatio="none">`, width)
	for i := 0; i < 40; i += 2 {
		fmt.Fprintf(&b, `<rect y="%d" width="%d" height="1" fill="#000"/>`, i, width)
	}
	b.WriteString(`</svg>`)
	doc := b.String()
	pw, ph := iconStretchPx(Rect{W: width, H: 40})
	if pw != 4096 || ph != 40 {
		t.Fatalf("%d: stretch size %dx%d, want 4096x40", width, pw, ph)
	}
	ras := rasterizeIconAxes(doc, sha256.Sum256([]byte(doc)), RGBA{A: 255}, pw, ph)
	if ras.w != pw || ras.h != ph {
		t.Fatalf("raster %dx%d, want %dx%d", ras.w, ras.h, pw, ph)
	}
	transitions, prev := 0, ras.pix[(0*ras.w+ras.w/2)*4+3] >= 128
	for y := 1; y < ras.h; y++ {
		on := ras.pix[(y*ras.w+ras.w/2)*4+3] >= 128
		if on != prev {
			transitions++
		}
		prev = on
	}
	if transitions != 39 {
		t.Errorf("%d wide: %d stripe transitions down the middle column, want 39", width, transitions)
	}
}

// TestIconStretchPxIsContinuous: one pixel more or less of the box never makes
// the raster jump. Sweeps the short side across maxIconPx and the long side
// across maxCoverSide; neither side nor the area changes by more than 3 % (or
// 2 px, for the tiny sides) between adjacent box sizes.
func TestIconStretchPxIsContinuous(t *testing.T) {
	near := func(a, b int) bool {
		d := float64(a - b)
		return math.Abs(d) <= 2 || math.Abs(d) <= 0.03*float64(max(a, b))
	}
	check := func(w0, h0, w1, h1 int) {
		pw0, ph0 := iconStretchPx(Rect{W: w0, H: h0})
		pw1, ph1 := iconStretchPx(Rect{W: w1, H: h1})
		if !near(pw0, pw1) || !near(ph0, ph1) || !near(pw0*ph0, pw1*ph1) {
			t.Errorf("box %dx%d -> %dx%d but %dx%d -> %dx%d", w0, h0, pw0, ph0, w1, h1, pw1, ph1)
		}
	}
	for h := 100; h < 700; h++ { // short side across maxIconPx (4096x200 included)
		check(4096, h, 4096, h+1)
		check(h, 4096, h+1, 4096)
		check(8000, h, 8000, h+1)
	}
	for _, short := range []int{40, 64, 100, 500, 513, 2000} { // long side across maxCoverSide
		for l := 3900; l < 4400; l++ {
			check(l, short, l+1, short)
			check(short, l, short, l+1)
		}
	}
}

// TestIconStretchOfAMidBarKeepsItsStripes: a 4096x500 box of 3-unit horizontal
// stripes (166 transitions at best). v0.423.0 rastered it 1465x178 (136); a bar
// branch that jumped to 4096x64 left 11.
func TestIconStretchOfAMidBarKeepsItsStripes(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4096 500" preserveAspectRatio="none">`)
	for y := 0; y < 500; y += 6 {
		fmt.Fprintf(&b, `<rect y="%d" width="4096" height="3" fill="#000"/>`, y)
	}
	b.WriteString(`</svg>`)
	doc := b.String()
	pw, ph := iconStretchPx(Rect{W: 4096, H: 500})
	if pw != 1465 || ph != 178 {
		t.Fatalf("stretch size %dx%d, want 1465x178", pw, ph)
	}
	// v0.423.0's one factor to the area bound: 4096x200 was 2317x113 (a bar that
	// kept only 64 rows is the defect).
	if w, h := iconStretchPx(Rect{W: 4096, H: 200}); w != 2317 || h != 113 {
		t.Fatalf("4096x200 stretch size %dx%d, want 2317x113", w, h)
	}
	if w, h := iconStretchPx(Rect{W: 4096, H: 512}); w != 1448 || h != 181 {
		t.Fatalf("4096x512 stretch size %dx%d, want 1448x181", w, h)
	}
	ras := rasterizeIconAxes(doc, sha256.Sum256([]byte(doc)), RGBA{A: 255}, pw, ph)
	transitions, prev := 0, ras.pix[(ras.w/2)*4+3] >= 128
	for y := 1; y < ras.h; y++ {
		on := ras.pix[(y*ras.w+ras.w/2)*4+3] >= 128
		if on != prev {
			transitions++
		}
		prev = on
	}
	if transitions < 136 {
		t.Errorf("%d stripe transitions, want at least 136 (v0.423.0)", transitions)
	}
}

// TestSVGStartTagAttrsAllocs: reading an ordinary root tag (no prefixed
// attribute) allocates only the result map, as before the first-wins tracking.
func TestSVGStartTagAttrsAllocs(t *testing.T) {
	const tag = `svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 12" width="24" height="12">`
	if n := testing.AllocsPerRun(100, func() { svgStartTagAttrs(tag) }); n > 2 {
		t.Errorf("%v allocations per parse, want at most 2", n)
	}
	// A tag with 11 attributes grows the map; the bound discriminates the
	// previous head f61fcc1 (8 allocations) from the merged one (5).
	const wide = `svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 12" width="24" height="12" fill="none" stroke="#000" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="icon" id="i">`
	if n := testing.AllocsPerRun(100, func() { svgStartTagAttrs(wide) }); n > 5 {
		t.Errorf("11 attributes: %v allocations per parse, want at most 5", n)
	}
}

// TestRepeatedUnprefixedAttributeKeepsTheFirst: gfx keeps the FIRST of a
// repeated attribute, so the toolkit sizes the icon from the same one.
func TestRepeatedUnprefixedAttributeKeepsTheFirst(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		w, h      float64
	}{
		{"two plain", `<svg viewBox="0 0 24 12" viewBox="0 0 1 1"/>`, 24, 12},
		{"plain, prefixed, plain", `<svg xmlns:x="u" viewBox="0 0 24 12" x:viewBox="0 0 3 3" viewBox="0 0 1 1"/>`, 24, 12},
		// The first unprefixed one replaces the prefixed value and must then
		// stop being replaceable (delete(viaPrefix, local)): B wins, not C.
		{"prefixed, plain, plain", `<svg xmlns:x="u" x:viewBox="0 0 3 3" viewBox="0 0 7 8" viewBox="0 0 9 4"/>`, 7, 8},
	} {
		if w, h := svgViewBoxSize(tc.doc); w != tc.w || h != tc.h {
			t.Errorf("%s: viewBox %g x %g, want %g x %g", tc.name, w, h, tc.w, tc.h)
		}
	}
}

// TestPrefixedViewBoxBesideViewBoxRendersAtTheBox: the root's unprefixed viewBox
// sizes the icon and the rasteriser agrees (gfx v0.45.0: the unprefixed
// attribute wins whatever the order), so the raster is the box and is inked, not
// a 1x1 sized from the foreign attribute. Among several prefixed ones the first
// wins on both sides.
func TestPrefixedViewBoxBesideViewBoxRendersAtTheBox(t *testing.T) {
	for _, tc := range []struct{ name, attrs string }{
		{"prefixed first", `x:viewBox="0 0 1 1" viewBox="0 0 24 12"`},
		{"prefixed last", `viewBox="0 0 24 12" x:viewBox="0 0 1 1"`},
		{"two prefixed, first wins", `x:viewBox="0 0 24 12" y:viewBox="0 0 1 1"`},
	} {
		doc := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:x="urn:x" xmlns:y="urn:y" ` + tc.attrs +
			` preserveAspectRatio="none"><rect width="24" height="12" fill="#000"/></svg>`
		r := Rect{W: 18, H: 40}
		pw, ph := iconStretchPx(r)
		ras := rasterizeIconAxes(doc, sha256.Sum256([]byte(doc)), RGBA{A: 255}, pw, ph)
		if ras.w != 18 || ras.h != 40 {
			t.Errorf("%s: raster %dx%d, want the 18x40 box", tc.name, ras.w, ras.h)
			continue
		}
		if ras.pix[(20*ras.w+9)*4+3] == 0 {
			t.Errorf("%s: the middle of the raster is not inked", tc.name)
		}
		p := &counting{Painter: painter.NewPixelPainter(make([]byte, 18*40*4), 18, 40)}
		SVGIcon(doc)(p, r, RGBA{A: 255})
		if p.imageW != 18 || p.imageH != 40 {
			t.Errorf("%s: blit %dx%d, want 18x40", tc.name, p.imageW, p.imageH)
		}
	}
}
