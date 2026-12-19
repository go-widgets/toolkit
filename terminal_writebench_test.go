// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"testing"

	"github.com/go-widgets/painter"
)

func benchHosted(b *testing.B) (*Terminal, *recSink) {
	t, _ := fullTerminal(b)
	t.SetCellSize(GlyphAdvance(), GlyphHeight())
	s := &recSink{}
	t.SetDamageSink(s)
	return t, s
}

func benchWrite(b *testing.B, pre, a, c string) {
	t, s := benchHosted(b)
	if pre != "" {
		t.Write([]byte(pre))
	}
	wa, wc := []byte(a), []byte(c)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if i&1 == 0 {
			t.Write(wa)
		} else {
			t.Write(wc)
		}
		i++
		s.got = s.got[:0]
	}
}

func BenchmarkTerminalWriteOneLine(b *testing.B) {
	benchWrite(b, "", "\x1b[5;1Hhello world", "\x1b[5;1Hjello world")
}

func BenchmarkTerminalWriteIdentical(b *testing.B) {
	benchWrite(b, "", "\x1b[5;1Hhello world", "\x1b[5;1Hhello world")
}

func BenchmarkTerminalWriteFullScreen(b *testing.B) {
	l := "\x1b[H" + strings.Repeat(strings.Repeat("a", 80)+"\r\n", 23) + strings.Repeat("a", 79)
	m := strings.ReplaceAll(l, "a", "b")
	benchWrite(b, "", l, m)
}

func BenchmarkTerminalWriteScroll(b *testing.B) {
	benchWrite(b, "", "line\r\n", "line\r\n")
}

func BenchmarkTerminalWriteScrolledBack(b *testing.B) {
	t, s := benchHosted(b)
	for range 200 {
		t.Write([]byte("history line\r\n"))
	}
	t.ScrollOffset().Set(5)
	w := []byte("\x1b[5;1Hhello world")
	b.ReportAllocs()
	for b.Loop() {
		t.Write(w)
		s.got = s.got[:0]
	}
}

// repaint is what a host does with the reports of one Write: draw the widget
// clipped to each reported rectangle (an empty one is the whole widget).
func repaint(t *Terminal, s *recSink, p *painter.PixelPainter, whole Rect) {
	theme := DefaultLight()
	for _, r := range s.got {
		if r == (Rect{}) {
			r = whole
		}
		p.PushClip(painter.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H})
		t.Draw(p, theme)
		p.PopClip()
	}
	s.got = s.got[:0]
}

// benchWriteRepaint times a Write and the repaint of what it reported, which
// is the cost a larger damaged area adds.
func benchWriteRepaint(b *testing.B, scrollback int, a, c string) {
	t, r := fullTerminal(b)
	t.SetCellSize(GlyphAdvance(), GlyphHeight())
	s := &recSink{}
	t.SetDamageSink(s)
	for range scrollback {
		t.Write([]byte("history line\r\n"))
	}
	if scrollback > 0 {
		t.ScrollOffset().Set(5)
	}
	p := newP(makeSurface(r.W, r.H), r.W)
	wa, wc := []byte(a), []byte(c)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if i&1 == 0 {
			t.Write(wa)
		} else {
			t.Write(wc)
		}
		i++
		repaint(t, s, p, r)
	}
}

func BenchmarkTerminalWriteRepaintOneLine(b *testing.B) {
	benchWriteRepaint(b, 0, "\x1b[5;1Hhello world", "\x1b[5;1Hjello world")
}

func BenchmarkTerminalWriteRepaintIdentical(b *testing.B) {
	benchWriteRepaint(b, 0, "\x1b[5;1Hhello world", "\x1b[5;1Hhello world")
}

func BenchmarkTerminalWriteRepaintScrolledBack(b *testing.B) {
	benchWriteRepaint(b, 200, "\x1b[5;1Hhello world", "\x1b[5;1Hhello world")
}
