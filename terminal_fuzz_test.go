// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"strconv"
	"testing"
)

// fuzzSink checks every damage rectangle against the widget's bounds.
type fuzzSink struct {
	w, h  int
	n     int
	wrong string
}

func (s *fuzzSink) Damage(r Rect) {
	s.n++
	if r == (Rect{}) {
		return
	}
	if r.X < 0 || r.Y < 0 || r.W <= 0 || r.H <= 0 || r.X+r.W > s.w || r.Y+r.H > s.h {
		s.wrong = "rect outside the bounds"
	}
}

var fuzzChunks = []string{
	"abc", "\r\n", "\n", "\r", "\b", "\t", "世界", "e\u0301", "\x1b[H", "\x1b[2J", "\x1b[3J", "\x1b[K", "\x1b[1K",
	"\x1b[?1049h", "\x1b[?1049l", "\x1b[?47h", "\x1b[?47l", "\x1b[2;3r", "\x1b[r", "\x1bM", "\x1bD", "\x1b[L", "\x1b[M",
	"\x1b[@", "\x1b[P", "\x1b[X", "\x1b[S", "\x1b[T", "\x1bc", "\x1b[!p", "\x1b[?25l", "\x1b[?25h", "\x1b[8m", "\x1b[0m",
	"\x1b[?6h", "\x1b[?7l", "\x1b[?7h", "\x1b[4h", "\x1b[4l", "\x1b[999;999H", "\x1b[1;1H", "\x1b[A", "\x1b[C", "\x1b[D",
	"\x1b[?2004h", "\x1b[?2004l", "\x1b#8", "\x1b[8;3;5t", "\x1b[?3h", "\x1b[?3l", "\x1b[b", "\x1b[5b", "W世", "\x1b[?69h\x1b[2;4s",
}

// runTerminalProgram interprets prog as operations on a hosted terminal (output,
// mouse, scroll, resize, copy, paste) and returns the first invariant it
// breaks: a selection stays in range and ordered, a write never creates one or
// changes the text of a live one, the damage stays inside the widget and is at
// most one report per row, the scroll offset follows the model.
func runTerminalProgram(prog []byte) string {
	SetClipboard(nil)
	defer SetClipboard(nil)
	const cw, ch = 8, 12
	term := NewTerminal(8, 4, 6)
	term.SetPadding(0)
	term.SetCellSize(cw, ch)
	term.SetBounds(Rect{X: 3, Y: 2, W: 8 * cw, H: 4 * ch})
	sink := &fuzzSink{w: 8 * cw, h: 4 * ch}
	term.SetDamageSink(sink)
	arg := func(i int) int {
		if i < len(prog) {
			return int(prog[i])
		}
		return 0
	}
	extremes := []int{0, 1, -1, 7, math.MaxInt32, math.MinInt32, math.MaxInt, math.MinInt, 1 << 20}
	for i := 0; i < len(prog); i += 3 {
		op, a, b := prog[i], arg(i+1), arg(i+2)
		s := term.Screen()
		switch op % 12 {
		case 0, 1, 2, 3: // output
			var p []byte
			if op%12 == 3 {
				p = prog[i+1 : min(i+3, len(prog))] // raw bytes
			} else {
				p = []byte(fuzzChunks[a%len(fuzzChunks)] + fuzzChunks[b%len(fuzzChunks)])
			}
			_, _, ok0 := s.Selection()
			txt0 := term.Selection()
			sink.n = 0
			term.Write(p)
			if _, _, ok1 := s.Selection(); ok1 {
				if !ok0 {
					return "a Write created a selection"
				}
				if got := term.Selection(); got != txt0 {
					return "selection text changed under a live selection: " + strconv.Quote(txt0) + " -> " + strconv.Quote(got) + " after " + strconv.Quote(string(p))
				}
			}
			if sink.n > s.Rows()+1 {
				return "more damage reports than rows: " + strconv.Itoa(sink.n)
			}
		case 4:
			term.OnEvent(Event{Kind: EventClick, X: a % 80, Y: b % 60})
		case 5:
			term.OnEvent(Event{Kind: EventMouseDrag, X: a % 80, Y: b % 60})
			if f, to, ok := s.Selection(); ok {
				if f.Line < 0 || to.Line >= s.Lines() || f.Col < 0 || to.Col >= s.Cols() || to.Before(f) {
					return "selection out of range or inverted: from " + strconv.Itoa(f.Line) + ":" + strconv.Itoa(f.Col) + " to " + strconv.Itoa(to.Line) + ":" + strconv.Itoa(to.Col) +
						" lines " + strconv.Itoa(s.Lines()) + " cols " + strconv.Itoa(s.Cols())
				}
			}
		case 6:
			term.OnEvent(Event{Kind: EventMouseUp})
		case 7:
			term.ScrollBy(a - 128)
		case 8:
			term.ScrollOffset().Set(extremes[a%len(extremes)])
			if got := term.ScrollOffset().Get(); got != s.ViewOffset() || got < 0 || got > s.ScrollbackLen() {
				return "scroll offset out of step with the model: " + strconv.Itoa(got)
			}
		case 9:
			term.SetBounds(Rect{X: 3, Y: 2, W: a % 100, H: b % 70})
			sink.w, sink.h = a%100, b%70
		case 10:
			term.OnEvent(Event{Kind: EventClick, X: extremes[a%len(extremes)], Y: extremes[b%len(extremes)]})
			term.OnEvent(Event{Kind: EventMouseDrag, X: extremes[b%len(extremes)], Y: extremes[a%len(extremes)]})
			term.OnEvent(Event{Kind: EventScroll, Delta: extremes[a%len(extremes)]})
		case 11:
			had := term.Selection()
			if term.Copy() {
				if ClipboardText() != had {
					return "Copy put something else than the selection on the clipboard"
				}
				term.Paste()
			}
			_ = term.A11y()
		}
		if sink.wrong != "" {
			return sink.wrong
		}
		if n := len(term.Selection()); n > 4*(s.Lines()*(s.Cols()+1)+1) {
			return "selection text larger than the grid: " + strconv.Itoa(n)
		}
	}
	return ""
}

func FuzzTerminalSelection(f *testing.F) {
	f.Add([]byte{0, 0, 0, 4, 0, 0, 5, 40, 30, 0, 1, 1, 11, 0, 0})
	f.Add([]byte{0, 0, 1, 0, 0, 1, 0, 0, 1, 4, 8, 0, 0, 13, 0, 5, 60, 40, 0, 14, 0, 5, 10, 10})
	f.Add([]byte{0, 6, 6, 4, 0, 0, 5, 70, 5, 0, 22, 23, 10, 5, 6, 8, 7, 0, 9, 90, 60})
	f.Add([]byte{0, 53, 6, 4, 60, 0, 5, 0, 0, 0, 52, 0, 7, 130, 0, 3, 0xe4, 0xb8})
	f.Fuzz(func(t *testing.T, prog []byte) {
		if len(prog) > 600 {
			return
		}
		if msg := runTerminalProgram(prog); msg != "" {
			t.Fatal(msg)
		}
	})
}
