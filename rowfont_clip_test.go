// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

// openPainter is a pixel painter that ignores every clip and keeps every other
// capability.
type openPainter struct{ *painter.PixelPainter }

func (openPainter) PushClip(painter.Rect) {}
func (openPainter) PopClip()              {}

// A column's list reports row damage, so it must reach as far as the browser's
// own font paints.
func TestColumnBrowserRowDamageCoversTheOwnersFont(t *testing.T) {
	const w, h = 320, 320
	tt, err := NewTrueTypeFont(testFontTTF, 40)
	if err != nil {
		t.Fatal(err)
	}
	v := NewColumnBrowser(sampleTree())
	v.Font = tt
	v.SetRoot("root")
	v.SetBounds(Rect{W: 300, H: 300})
	s := &recSink{}
	v.SetDamageSink(s)
	draw := func() []byte {
		p := painter.NewPixelPainter(make([]byte, w*h*4), w, h)
		v.Draw(openPainter{p}, DefaultLight())
		return p.Buf
	}
	before := draw()
	v.cols[0].list.Selected().Set(1)
	after := draw()
	if len(s.got) == 0 {
		t.Fatal("no damage")
	}
	outside := 0
	for y := range h {
		for x := range w {
			i := (y*w + x) * 4
			if string(before[i:i+4]) == string(after[i:i+4]) {
				continue
			}
			covered := false
			for _, d := range s.got {
				covered = covered || (x >= d.X && x < d.X+d.W && y >= d.Y && y < d.Y+d.H)
			}
			if !covered {
				outside++
			}
		}
	}
	if outside != 0 {
		t.Errorf("%d changed pixels outside the damage %v", outside, s.got)
	}
}

// FileTree, ColumnBrowser and the completion popup draw their rows in their own
// font, not in the font of the list or tree that lays the rows out. The row clip
// must follow the font the rows are drawn with, or it cuts glyphs.
func TestOwnedRowsAreNotCutInTheOwnersFont(t *testing.T) {
	const w, h = 320, 320
	cases := map[string]func(f Font) (Widget, func() Rect){
		"filetree": func(f Font) (Widget, func() Rect) {
			v := NewFileTree([]FileEntry{{Path: "Ågjpqy", Size: 3}, {Path: "ÉÅjy", Size: 5}, {Path: "Égypte"}, {Path: "jpgqy"}, {Path: "plain"}})
			v.ShowSizes = true
			v.Font = f
			v.SetBounds(Rect{W: 260, H: 300})
			return v, v.Bounds
		},
		"column browser": func(f Font) (Widget, func() Rect) {
			v := NewColumnBrowser(sampleTree())
			v.Font = f
			v.SetRoot("root")
			v.SetBounds(Rect{W: 300, H: 300})
			return v, v.Bounds
		},
		"completion": func(f Font) (Widget, func() Rect) {
			c, _ := newCompletionEditor()
			c.Font = f
			c.SetBounds(Rect{W: 300, H: 300})
			typeString(c, "\\se")
			return c, c.CompletionBounds
		},
	}
	old := CurrentFont()
	defer SetFont(old)
	for _, size := range []int{18, 24, 28, 40} {
		tt, err := NewTrueTypeFont(testFontTTF, size)
		if err != nil {
			t.Fatal(err)
		}
		for name, build := range cases {
			for mode, fonts := range map[string][2]Font{"own": {old, tt}, "global": {tt, nil}} {
				SetFont(fonts[0])
				v, area := build(fonts[1])
				got := painter.NewPixelPainter(make([]byte, w*h*4), w, h)
				v.Draw(got, DefaultLight())
				want := painter.NewPixelPainter(make([]byte, w*h*4), w, h)
				v.Draw(openPainter{want}, DefaultLight())
				r := area()
				if r.W <= 0 || r.H <= 0 {
					t.Fatalf("%s/%s/%d: nothing to compare", name, mode, size)
				}
				cut := 0
				for y := r.Y; y < min(r.Y+r.H, h); y++ {
					for x := r.X; x < min(r.X+r.W, w); x++ {
						i := (y*w + x) * 4
						if string(got.Buf[i:i+4]) != string(want.Buf[i:i+4]) {
							cut++
						}
					}
				}
				if cut != 0 {
					t.Errorf("%s/%s/%d: %d pixels differ from the unclipped draw", name, mode, size, cut)
				}
			}
		}
	}
}
