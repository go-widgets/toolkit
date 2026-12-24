// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-opentype/fonts/notosansthai"
	"github.com/go-widgets/painter"
)

// fixedClip is a painter reporting one clip and drawing nothing.
type fixedClip struct {
	painter.Painter
	r  Rect
	ok bool
}

func (f fixedClip) ClipBounds() (Rect, bool) { return f.r, f.ok }

// noClipBounds hides every optional capability of the painter it wraps.
type noClipBounds struct{ painter.Painter }

func TestRowsInClip(t *testing.T) {
	// 100 rows, 10 px apart from y=50, painting 2 px above and 13 below.
	const y0, pitch, above, below, n = 50, 10, 2, 13, 100
	brute := func(c Rect) (first, end int) {
		first = -1
		for k := range n {
			if y0+k*pitch+below > c.Y && y0+k*pitch-above < c.Y+c.H {
				if first < 0 {
					first = k
				}
				end = k + 1
			}
		}
		return max(first, 0), end
	}
	for y := 0; y < 1100; y++ {
		for _, h := range []int{0, 1, 2, 9, 10, 40} {
			c := Rect{Y: y, W: 1, H: h}
			wf, we := brute(c)
			if h == 0 {
				wf, we = 0, 0
			}
			f, e := rowsInClip(fixedClip{r: c, ok: true}, y0, pitch, above, below, n)
			if f != wf || e != we {
				t.Fatalf("clip y=%d h=%d: rows [%d,%d), want [%d,%d)", y, h, f, e, wf, we)
			}
		}
	}
	const big = int(^uint(0) >> 1)
	for name, c := range map[string]struct {
		p          painter.Painter
		first, end int
	}{
		"no capability": {noClipBounds{}, 0, n},
		"no clip":       {fixedClip{}, 0, n},
		"empty clip":    {fixedClip{ok: true}, 0, 0},
		"far above":     {fixedClip{r: Rect{Y: -big, H: 1}, ok: true}, 0, 0},
		"far below":     {fixedClip{r: Rect{Y: big - 1, H: 1}, ok: true}, 0, 0},
		"everything":    {fixedClip{r: Rect{Y: -big / 2, H: big}, ok: true}, 0, n},
	} {
		refuses(t, name, func() {
			if f, e := rowsInClip(c.p, y0, pitch, above, below, n); f != c.first || e != c.end {
				t.Errorf("%s: rows [%d,%d), want [%d,%d)", name, f, e, c.first, c.end)
			}
		})
	}
}

const clipW, clipH = 180, 120

// clipDraw paints w over a grey surface, through a clip when band is not nil.
func clipDraw(w Widget, band *Rect) []byte {
	buf := bytes.Repeat([]byte{0x7f}, 4*clipW*clipH)
	p := painter.NewPixelPainter(buf, clipW, clipH)
	if band != nil {
		p.PushClip(*band)
	}
	w.Draw(p, DefaultLight())
	return buf
}

// sameInEveryBand asserts that a draw clipped to any row band of the surface is
// the full draw cropped to it, and leaves the rest alone.
func sameInEveryBand(t *testing.T, w Widget) {
	t.Helper()
	full := clipDraw(w, nil)
	for _, h := range []int{1, 3, 17} {
		for y := -2; y < clipH; y++ {
			got := clipDraw(w, &Rect{Y: y, W: clipW, H: h})
			want := bytes.Repeat([]byte{0x7f}, len(full))
			if lo, hi := max(y, 0), min(y+h, clipH); hi > lo {
				copy(want[lo*4*clipW:hi*4*clipW], full[lo*4*clipW:])
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("clip y=%d h=%d: the pixels differ from the cropped full draw", y, h)
			}
		}
	}
}

func clipLines() []string {
	var l []string
	for i := range 30 {
		l = append(l, strings.Repeat("Ag|jy_ ", 1+i%3))
	}
	return l
}

func clipEditor() *CodeEditor {
	c := NewCodeEditor(strings.Join(clipLines(), "\n"))
	c.SetBounds(Rect{X: 2, Y: 3, W: clipW - 4, H: clipH - 6})
	c.ShowLineNumbers = true
	c.ShowMinimap = true
	c.ScrollLine().Set(4)
	c.Selection().Set(Selection{StartLine: 5, StartCol: 1, EndLine: 7, EndCol: 3})
	c.SetMatchHighlights([]Selection{{StartLine: 6, EndLine: 6, EndCol: 4}})
	c.SetCurrentMatch(Selection{StartLine: 8, EndLine: 8, EndCol: 4})
	return c
}

func TestDrawInClipBandIsFullDrawCropped(t *testing.T) {
	for _, bars := range []bool{false, true} {
		c := clipEditor()
		c.ShowScrollbars = bars
		sameInEveryBand(t, c)
	}
	data, err := os.ReadFile("testdata/goregular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewTrueTypeFont(data, 13)
	if err != nil {
		t.Fatal(err)
	}
	c := clipEditor()
	c.SetFont(f)
	sameInEveryBand(t, c)
}

// One row's band walks that row and the one above, whose paint reaches into it,
// however long the document.
func TestDrawInClipBandWalksOnlyItsRows(t *testing.T) {
	tv := NewTextView(strings.Repeat("line\n", 10000))
	tv.SetBounds(Rect{W: 200, H: 300000})
	var seen []int
	tv.Highlighter = func(i int, _ string) []TextSpan {
		seen = append(seen, i)
		return nil
	}
	band := tv.rowBandRect(5000)
	p := painter.NewPixelPainter(make([]byte, 4*200*100), 200, 100)
	p.PushTranslate(0, -band.Y)
	p.PushClip(Rect{Y: band.Y, W: 200, H: band.H})
	tv.Draw(p, DefaultLight())
	if !slices.Equal(seen, []int{4999, 5000}) {
		t.Fatalf("walked rows %v, want [4999 5000]", seen)
	}
}

// A fallback face much taller than the primary one paints far outside the line
// box the primary's metrics give, on every side the rows are culled on.
func TestDrawInClipBandWithTallFallbackFace(t *testing.T) {
	tall, err := NewFallbackFont(newTTFace(t, testFontTTF, 13), newTTFace(t, notosansthai.TTF, 60))
	if err != nil {
		t.Fatal(err)
	}
	italic, err := NewSyntheticItalicFont(tall)
	if err != nil {
		t.Fatal(err)
	}
	bold, err := NewSyntheticBoldFont(italic)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []Font{tall, italic, bold} {
		c := clipEditor()
		c.ShowMinimap = false
		c.SetText(strings.Repeat("Ag ปิ๊ฐู\n", 30))
		c.SetFont(f)
		sameInEveryBand(t, c)
	}
}

// ownFont is a Font of the host's own: how far it paints is unknown.
type ownFont struct{ Font }

func TestDrawWithOwnFontWalksEveryRow(t *testing.T) {
	tv := NewTextView(strings.Repeat("line\n", 100))
	tv.SetBounds(Rect{W: 200, H: 3000})
	tv.SetFont(ownFont{NewBitmapFont(1)})
	seen := 0
	tv.Highlighter = func(int, string) []TextSpan {
		seen++
		return nil
	}
	p := painter.NewPixelPainter(make([]byte, 4*200*100), 200, 100)
	p.PushClip(Rect{W: 200, H: 1})
	tv.Draw(p, DefaultLight())
	if seen != len(tv.lines) {
		t.Fatalf("walked %d rows, want all %d", seen, len(tv.lines))
	}
}
