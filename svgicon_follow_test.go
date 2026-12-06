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
			if px := iconCoverPx(r, vw, vh); px < 1 || px > maxCoverSide {
				t.Fatalf("cover size %d for box %v and viewBox %g x %g", px, r, vw, vh)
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
		{"two prefixed, last wins", `<svg xmlns:x="u" x:viewBox="0 0 5 6" y:viewBox="0 0 7 8"/>`, 7, 8},
	} {
		if w, h := svgViewBoxSize(tc.doc); w != tc.w || h != tc.h {
			t.Errorf("%s: viewBox %g x %g, want %g x %g", tc.name, w, h, tc.w, tc.h)
		}
	}
}

// TestIconCoverKeepsBothAxesWhileBounded: "none" in a 40x18 box with a 100x1
// viewBox needs a 1800x18 raster, within the bound, so its short axis is not
// enlarged by the blit (v0.421.1 capped the long side at 512 and got 512x5).
func TestIconCoverKeepsBothAxesWhileBounded(t *testing.T) {
	const doc = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 1" preserveAspectRatio="none"><rect width="100" height="1" fill="#f00"/></svg>`
	r := Rect{W: 40, H: 18}
	px := iconCoverPx(r, 100, 1)
	ras := rasterizeIcon(doc, RGBA{A: 255}, px)
	if ras.w < r.W || ras.h < r.H {
		t.Errorf("cover raster %dx%d (px %d) does not cover the %dx%d box", ras.w, ras.h, px, r.W, r.H)
	}
	if ras.w*ras.h > maxIconPx*maxIconPx {
		t.Errorf("cover raster %dx%d is past %d pixels", ras.w, ras.h, maxIconPx*maxIconPx)
	}
	// Too elongated for the bound: the raster stays inside it (the short axis
	// is then enlarged by the blit, as documented).
	px = iconCoverPx(r, 1000, 1)
	if px > maxCoverSide || px*(px/1000) > maxIconPx*maxIconPx {
		t.Errorf("elongated cover size %d breaks the bound", px)
	}
	if px := iconCoverPx(Rect{W: 40, H: 18}, 100000, 1); px < 1 || px > maxCoverSide {
		t.Errorf("very elongated cover size %d outside [1, %d]", px, maxCoverSide)
	}
}

// TestIconCoverPxClampsBeforeConversion: a float that is +Inf, NaN or huge
// becomes an int by clamping, not by a conversion whose result depends on the
// platform (int(+Inf) is the minimum int on amd64 and the maximum on arm64).
func TestIconCoverPxClampsBeforeConversion(t *testing.T) {
	r := Rect{W: 40, H: 18}
	for _, tc := range []struct{ vbW, vbH float64 }{
		{5e-324, 1}, {1, 5e-324}, {1e-320, 1e-320}, {1e308, 1e-308}, {1e-308, 1e308},
	} {
		if px := iconCoverPx(r, tc.vbW, tc.vbH); px < 1 || px > maxCoverSide {
			t.Errorf("viewBox %g x %g: cover size %d outside [1, %d]", tc.vbW, tc.vbH, px, maxCoverSide)
		}
	}
	if px := iconCoverPx(r, 5e-324, 1); px != maxCoverSide {
		t.Errorf("denormal viewBox width: cover size %d, want %d", px, maxCoverSide)
	}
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

// TestIconCoverPx: the "none" raster covers the box on both axes (the blit may
// only shrink), whatever the viewBox shape and the box shape.
func TestIconCoverPx(t *testing.T) {
	for _, tc := range []struct {
		r        Rect
		vbW, vbH float64
	}{
		{Rect{W: 40, H: 18}, 10, 10}, {Rect{W: 10, H: 40}, 20, 10}, {Rect{W: 40, H: 10}, 10, 20},
		{Rect{W: 7, H: 7}, 24, 12}, {Rect{W: 30, H: 30}, 3, 1},
	} {
		px := iconCoverPx(tc.r, tc.vbW, tc.vbH)
		s := float64(px) / max(tc.vbW, tc.vbH)
		if tc.vbW*s < float64(tc.r.W)-0.5 || tc.vbH*s < float64(tc.r.H)-0.5 {
			t.Errorf("box %v viewBox %gx%g: raster %gx%g does not cover the box", tc.r, tc.vbW, tc.vbH, tc.vbW*s, tc.vbH*s)
		}
	}
	if px := iconCoverPx(Rect{W: 5000, H: 5000}, 1, 1); px != maxIconPx {
		t.Errorf("unbounded cover size %d, want %d", px, maxIconPx)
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
