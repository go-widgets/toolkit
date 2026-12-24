// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/go-opentype/fonts/notosansthai"
	"github.com/go-widgets/painter"
)

// spillFont is a host font that paints outside its line box, as any Font may.
type spillFont struct{ Font }

func (f spillFont) Draw(p painter.Painter, x, y int, text string, ink RGBA) {
	f.Font.Draw(p, x, y, text, ink)
	w := f.Measure(text)
	p.FillRect(Rect{X: x, Y: y - 16, W: w, H: 1}, ink)
	p.FillRect(Rect{X: x, Y: y + f.Height() + 15, W: w, H: 1}, ink)
}

type inked interface {
	Widget
	SetDamageSink(DamageSink)
}

const inkW, inkH = 200, 240

func drawInked(wd Widget, buf []byte, clip Rect) {
	for y := clip.Y; y < clip.Y+clip.H; y++ {
		clear(buf[4*(y*inkW+clip.X) : 4*(y*inkW+clip.X+clip.W)])
	}
	p := painter.NewPixelPainter(buf, inkW, inkH)
	p.PushClip(clip)
	wd.Draw(p, DefaultLight())
	p.PopClip()
}

// assertRepaintsDamage draws wd, applies change, repaints only what wd reported
// and compares with a full draw.
func assertRepaintsDamage(t *testing.T, name string, wd inked, change func()) {
	t.Helper()
	all := Rect{W: inkW, H: inkH}
	wd.SetBounds(all)
	sink := &recSink{}
	wd.SetDamageSink(sink)
	got := make([]byte, 4*inkW*inkH)
	drawInked(wd, got, all)
	sink.got = nil
	change()
	for _, r := range sink.got {
		if r == (Rect{}) {
			r = all
		}
		drawInked(wd, got, r)
	}
	want := make([]byte, len(got))
	drawInked(wd, want, all)
	if !bytes.Equal(got, want) {
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: stale ink at x %d y %d, damage %v", name, i/4%inkW, i/4/inkW, sink.got)
				return
			}
		}
	}
}

func TestRowDamageCoversInkOutsideTheRow(t *testing.T) {
	ttf := newTTFace(t, testFontTTF, 16)
	for name, f := range map[string]Font{"host": spillFont{NewBitmapFont(1)}, "truetype": ttf} {
		l := NewListBox([]string{"Ågjpy", "Ågjpy", "Ågjpy", "Ågjpy"})
		l.SetFont(f)
		assertRepaintsDamage(t, name+" list", l, func() { l.Selected().Set(1) })

		tb := NewTable([]TableColumn{{Title: "a"}}, [][]string{{"Ågjpy"}, {"Ågjpy"}, {"Ågjpy"}})
		tb.SetFont(f)
		assertRepaintsDamage(t, name+" table", tb, func() { tb.Selected().Set(1) })

		tree := NewTreeView(&TreeNode{Label: "Ågjpy", Expanded: true, Children: []*TreeNode{{Label: "Ågjpy"}, {Label: "Ågjpy"}}})
		tree.SetFont(f)
		assertRepaintsDamage(t, name+" tree", tree, func() { tree.Selected().Set(tree.Root.Children[0]) })

		kids := []*TreeTableNode{{Cells: []string{"Ågjpy"}}, {Cells: []string{"Ågjpy"}}, {Cells: []string{"Ågjpy"}}}
		tt := NewTreeTable([]TreeTableColumn{{Title: "a"}}, kids)
		tt.SetFont(f)
		assertRepaintsDamage(t, name+" tree table", tt, func() { tt.Selected().Set(kids[1]) })

		lv := NewLogView()
		lv.SetFont(f)
		lv.Append("00:00", LogInfo, "Ågjpy")
		assertRepaintsDamage(t, name+" log", lv, func() { lv.Append("00:01", LogInfo, "Ågjpy") })
	}
}

// A font taller than a row, whose height the widget does not follow, spills over
// the rows above and below it.
func TestRowDamageCoversAFontTallerThanTheRow(t *testing.T) {
	big := NewBitmapFont(4)
	l := NewListBox([]string{"Ågjpy", "Ågjpy", "Ågjpy", "Ågjpy"})
	l.SetFont(big)
	assertRepaintsDamage(t, "tall list", l, func() { l.Selected().Set(1) })

	tree := NewTreeView(&TreeNode{Label: "Ågjpy", Expanded: true, Children: []*TreeNode{{Label: "Ågjpy"}, {Label: "Ågjpy"}}})
	tree.SetFont(big)
	assertRepaintsDamage(t, "tall tree", tree, func() { tree.Selected().Set(tree.Root.Children[0]) })

	kids := []*TreeTableNode{{Cells: []string{"Ågjpy"}}, {Cells: []string{"Ågjpy"}}, {Cells: []string{"Ågjpy"}}}
	tt := NewTreeTable([]TreeTableColumn{{Title: "a"}}, kids)
	tt.SetFont(big)
	assertRepaintsDamage(t, "tall tree table", tt, func() { tt.Selected().Set(kids[1]) })
}

// A face declaring no line metrics is still drawn.
func TestZeroMetricFaceIsNotCutAway(t *testing.T) {
	f := *newTTFace(t, testFontTTF, 16)
	f.height, f.ascent = 0, 0
	buf := make([]byte, 4*inkW*inkH)
	f.Draw(painter.NewPixelPainter(buf, inkW, inkH), 4, 40, "Å", RGB(255, 255, 255))
	if bytes.Equal(buf, make([]byte, len(buf))) {
		t.Fatal("nothing drawn")
	}
}

// Text placed absurdly far away is cut, not a panic: the window arithmetic may
// wrap there.
func TestGlyphCutAtTheEndOfTheCoordinateRange(t *testing.T) {
	f := newTTFace(t, notosansthai.TTF, 14)
	p := painter.NewPixelPainter(make([]byte, 4*16*16), 16, 16)
	for d := range 200 {
		f.Draw(p, 0, math.MinInt+d, "ก"+strings.Repeat("่", 12), RGB(255, 255, 255))
		f.Draw(p, 0, math.MaxInt-d, "ก"+strings.Repeat("่", 12), RGB(255, 255, 255))
	}
}

// A run of combining marks climbs far above its line: the face bounds what it
// paints, so an edit's damage still covers it.
func TestStackedMarksStayWithinTheDamagePad(t *testing.T) {
	f := newTTFace(t, notosansthai.TTF, 14)
	tv := NewTextView("\n\n\n\n\n\n\nก" + strings.Repeat("่", 12))
	tv.SetFont(f)
	tv.SetFocused(true)
	tv.CursorLine().Set(7)
	tv.CursorCol().Set(13)
	assertRepaintsDamage(t, "stacked marks", tv, func() {
		tv.OnEvent(Event{Kind: EventKeyDown, Code: "Backspace"})
	})
}
