// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"os"
	"strings"
	"testing"

	"github.com/go-widgets/painter"
)

const edW, edH = 200, 100

// editFixture is a view with a sink attached and one frame painted, with the
// reports of the set-up thrown away.
func editFixture(v *TextView, draw func(painter.Painter, *Theme), prep ...func()) *recSink {
	if v.Bounds() == (Rect{}) {
		v.SetBounds(Rect{W: edW, H: edH})
	}
	s := &recSink{}
	v.SetDamageSink(s)
	for _, f := range prep {
		f()
	}
	if draw == nil {
		draw = v.Draw
	}
	draw(edPainter(), DefaultLight())
	s.got = nil
	return s
}

func edPainter() painter.Painter {
	return painter.NewPixelPainter(make([]byte, 4*400*edH), 400, edH)
}

func wholeReported(s *recSink) bool {
	for _, r := range s.got {
		if r == (Rect{}) {
			return true
		}
	}
	return false
}

// span is the vertical extent of the reports, top included, bottom excluded.
func edSpan(s *recSink) (top, bottom int) {
	top, bottom = 1<<30, -1
	for _, r := range s.got {
		if r.W == 1 { // a caret cell
			continue
		}
		top, bottom = min(top, r.Y), max(bottom, r.Y+r.H)
	}
	return top, bottom
}

func edType(v *TextView, s string)   { v.OnEvent(Event{Kind: EventChar, Code: s}) }
func press(v *TextView, code string) { v.OnEvent(Event{Kind: EventKeyDown, Code: code}) }

func edLines(n int) string {
	return strings.TrimSuffix(strings.Repeat("abcd\n", n), "\n")
}

// An edit that can be bounded damages the rows it changed and nothing above
// them; one that keeps the line count damages nothing below them either.
func TestTextViewEditDamagesOnlyTheRowsItChanged(t *testing.T) {
	cases := []struct {
		name        string
		line, col   int
		do          func(v *TextView)
		first, last int // rows damaged, last < 0 meaning to the bottom of the view
	}{
		{"typing", 1, 2, func(v *TextView) { edType(v, "x") }, 1, 1},
		{"backspace in a line", 1, 2, func(v *TextView) { press(v, "Backspace") }, 1, 1},
		{"two lines replaced by two", 0, 0, func(v *TextView) { v.ReplaceInput(5, 14, "xx\nyy") }, 1, 2},
		{"enter", 1, 2, func(v *TextView) { press(v, "Enter") }, 1, -1},
		{"backspace joining lines", 2, 0, func(v *TextView) { press(v, "Backspace") }, 1, -1},
		{"multi-line paste", 1, 2, func(v *TextView) { v.Paste("p\nq\nr") }, 1, -1},
	}
	for _, c := range cases {
		v := NewTextView("abcd\nabcd\nabcd\nabcd")
		v.ShowLineNumbers = true
		s := editFixture(v, nil, func() {
			v.SetFocused(true)
			v.CursorLine().Set(c.line)
			v.CursorCol().Set(c.col)
		})
		c.do(v)
		if wholeReported(s) || len(s.got) == 0 {
			t.Errorf("%s: reports = %v, want bounded ones", c.name, s.got)
			continue
		}
		wantTop, wantBottom := v.rowBandRect(c.first).Y, edH
		if c.last >= 0 {
			b := v.rowBandRect(c.last)
			wantBottom = b.Y + b.H
		}
		if top, bottom := edSpan(s); top != wantTop || bottom != wantBottom {
			t.Errorf("%s: damaged rows %d..%d, want %d..%d (%v)", c.name, top, bottom, wantTop, wantBottom, s.got)
		}
	}
}

// Undo and redo of a one-line edit are one-line edits.
func TestTextViewUndoRedoDamageTheEditedRow(t *testing.T) {
	v := NewTextView("abcd\nabcd\nabcd")
	var p = painter.NewPixelPainter(make([]byte, 4*edW*edH), edW, edH)
	s := editFixture(v, nil, func() { v.CursorLine().Set(1) })
	edType(v, "x")
	for _, code := range []string{"Ctrl+Z", "Ctrl+Y"} {
		v.Draw(p, DefaultLight())
		s.got = nil
		press(v, code)
		b := v.rowBandRect(1)
		if top, bottom := edSpan(s); wholeReported(s) || top != b.Y || bottom != b.Y+b.H {
			t.Errorf("%s: reports = %v, want the row %v", code, s.got, b)
		}
	}
}

// A change outside the window paints nothing: the same line count below or above
// it reports nothing, a shifting one reports from the first row in view.
func TestTextViewEditOutsideTheWindow(t *testing.T) {
	v := NewTextView(edLines(30))
	s := editFixture(v, nil)
	v.lines[20] = "z"
	v.sync()
	if wholeReported(s) || len(s.got) != 0 {
		t.Errorf("below the view: reports = %v, want none", s.got)
	}
	s = editFixture(v, nil, func() { v.ScrollLine().Set(10) })
	v.lines[0] = "z"
	v.sync()
	if len(s.got) != 0 {
		t.Errorf("above the view: reports = %v, want none", s.got)
	}
	s = editFixture(v, nil, func() { v.ScrollLine().Set(10) })
	v.lines = append([]string{""}, v.lines...)
	v.sync()
	if top, bottom := edSpan(s); wholeReported(s) || top > 0 || bottom != edH {
		t.Errorf("lines added above the view: reports = %v, want the whole height", s.got)
	}
}

// An edit that leaves the lines as they are paints nothing.
func TestTextViewIdenticalReplaceReportsNothing(t *testing.T) {
	v := NewTextView("abcd\nabcd")
	// With a minimap, which any changed line would repaint.
	v.ShowScrollbars, v.ShowMinimap = true, true
	v.SetBounds(Rect{W: 400, H: edH})
	s := editFixture(v, nil, func() { v.CursorCol().Set(1) })
	v.ReplaceInput(0, 1, "a")
	if len(s.got) != 0 {
		t.Errorf("reports = %v, want none", s.got)
	}
}

// The minimap and the scrollbar thumbs show more than the edited row.
func TestTextViewEditDamagesMinimapAndScrollbars(t *testing.T) {
	has := func(s *recSink, want Rect) bool {
		for _, r := range s.got {
			if r == want {
				return true
			}
		}
		return false
	}
	v := NewTextView(edLines(30))
	v.ShowScrollbars, v.ShowMinimap = true, true
	v.SetBounds(Rect{W: 400, H: edH})
	s := editFixture(v, nil)
	edType(v, "x")
	if v.minimapW() == 0 || wholeReported(s) || !has(s, v.minimapRect()) {
		t.Errorf("minimap: reports = %v, want %v among them", s.got, v.minimapRect())
	}

	v = NewTextView(edLines(30))
	v.ShowScrollbars = true
	s = editFixture(v, nil)
	press(v, "Enter")
	g, ok := v.vbarGeom()
	if !ok || wholeReported(s) || !has(s, Rect{X: g.cross0, Y: g.trackStart, W: g.crossW, H: g.trackLen}) {
		t.Errorf("vertical bar: reports = %v", s.got)
	}
	v.Draw(painter.NewPixelPainter(make([]byte, 4*edW*edH), edW, edH), DefaultLight())
	s.got = nil
	edType(v, "x") // same line count: the thumb stays
	g, _ = v.vbarGeom()
	if has(s, Rect{X: g.cross0, Y: g.trackStart, W: g.crossW, H: g.trackLen}) {
		t.Errorf("vertical bar damaged though the thumb did not move: %v", s.got)
	}

	v = NewTextView(strings.Repeat("a", 100))
	v.ShowScrollbars = true
	s = editFixture(v, nil)
	v.lines[0] += "a"
	v.sync()
	h, ok := v.hbarGeom()
	if !ok || wholeReported(s) || !has(s, Rect{X: h.trackStart, Y: h.cross0, W: h.trackLen, H: h.crossW}) {
		t.Errorf("horizontal bar: reports = %v", s.got)
	}
}

// Whatever an edit can change beyond the rows it touched repaints the view.
func TestTextViewEditThatCannotBeBoundedDamagesEverything(t *testing.T) {
	long := strings.Repeat("a", 100) + "\n" + strings.Repeat("b", 60)
	cases := []struct {
		name string
		text string
		prep func(v *TextView) // before the frame
		do   func(v *TextView) // after it
	}{
		{"a host row background", "a\nb", func(v *TextView) {
			v.RowBackground = func(int) (RGBA, bool) { return RGBA{}, false }
		}, func(v *TextView) { edType(v, "x") }},
		{"a host highlighter", "a\nb", func(v *TextView) {
			v.Highlighter = func(int, string) []TextSpan { return nil }
		}, func(v *TextView) { edType(v, "x") }},
		{"a preedit painted and then dropped", "a\nb", func(v *TextView) { v.SetPreedit(Preedit{Text: "ni"}) },
			func(v *TextView) { v.ReplaceInput(0, 0, "x") }},
		{"a preedit not yet painted", "a\nb", nil,
			func(v *TextView) { v.composition = "ni"; v.lines[0] = "x"; v.sync() }},
		{"an open annotation panel", "a\nb", func(v *TextView) { v.EnableAnnotations(true); v.OpenAnnotation(1) },
			func(v *TextView) { v.SetText("x\nb") }},
		{"co-editor marks and a new line", "a\nb", func(v *TextView) { v.Decorations = []Decoration{{CursorLine: 2}} },
			func(v *TextView) { press(v, "Enter") }},
		{"one more gutter digit", edLines(9), func(v *TextView) { v.ShowLineNumbers = true },
			func(v *TextView) { press(v, "Enter") }},
		{"a vertical bar appears", edLines(4), func(v *TextView) { v.ShowScrollbars = true },
			func(v *TextView) { v.ReplaceInput(0, 0, "\n\n\n\n\n\n\n\n") }},
		{"a horizontal bar appears", "a", func(v *TextView) { v.ShowScrollbars = true },
			func(v *TextView) { v.ReplaceInput(0, 0, long) }},
		{"the horizontal offset is clamped", long, func(v *TextView) {
			v.ShowScrollbars = true
			v.ScrollX().Set(1 << 20)
		}, func(v *TextView) { v.ReplaceInput(60, 100, "") }},
		{"the vertical offset is clamped", edLines(30), func(v *TextView) {
			v.ShowScrollbars = true
			v.ScrollLine().Set(1 << 20)
		}, func(v *TextView) { v.ReplaceInput(0, 10, "") }},
		{"text set from outside", "a\nb", nil, func(v *TextView) { v.Text().Set("x\nb") }},
		{"an edit after text set from outside, before a frame", "a\nb",
			func(v *TextView) { v.Text() }, func(v *TextView) { v.Text().Set("x\nb"); edType(v, "y") }},
	}
	for _, c := range cases {
		v := NewTextView(c.text)
		var prep []func()
		if c.prep != nil {
			prep = append(prep, func() { c.prep(v) })
		}
		s := editFixture(v, nil, prep...)
		c.do(v)
		if !wholeReported(s) {
			t.Errorf("%s: reports = %v, want the whole view", c.name, s.got)
		}
	}
}

// Before the first frame nothing is known of what is on screen, and a sink
// attached after frames drawn without one knows no more.
func TestTextViewEditBeforeAFrameDamagesEverything(t *testing.T) {
	p := painter.NewPixelPainter(make([]byte, 4*edW*edH), edW, edH)
	v := NewTextView("a\nb")
	v.SetBounds(Rect{W: edW, H: edH})
	s := &recSink{}
	v.SetDamageSink(s)
	edType(v, "x")
	if !wholeReported(s) {
		t.Errorf("never drawn: reports = %v, want the whole view", s.got)
	}
	v.Draw(p, DefaultLight())
	v.SetDamageSink(nil)
	edType(v, "x") // unreported
	v.Draw(p, DefaultLight())
	v.SetDamageSink(s)
	s.got = nil
	edType(v, "x")
	if !wholeReported(s) {
		t.Errorf("sink attached late: reports = %v, want the whole view", s.got)
	}
}

// The editor's own spans are line by line only while it has no Syntax and the
// host has not put its own highlighter in their place.
func TestCodeEditorEditDamage(t *testing.T) {
	cases := []struct {
		name  string
		prep  func(c *CodeEditor)
		whole bool
	}{
		{"no syntax", func(*CodeEditor) {}, false},
		{"syntax", func(c *CodeEditor) { c.Syntax = markerHL{} }, true},
		{"a host highlighter", func(c *CodeEditor) {
			c.Highlighter = func(int, string) []TextSpan { return nil }
		}, true},
		{"the completion popup", func(c *CodeEditor) {
			c.CompletionSource = func([]string, int, int) []CompletionItem { return []CompletionItem{{Label: "xylem"}} }
			edType(c.TextView, "x")
			c.OnEvent(Event{Kind: EventKeyDown, Code: "Ctrl+Space"})
		}, true},
	}
	for _, tc := range cases {
		c := NewCodeEditor("\nabcd\nabcd")
		s := editFixture(c.TextView, c.Draw, func() { tc.prep(c) })
		if tc.name == "the completion popup" && !c.CompletionActive() {
			t.Fatal("the popup did not open")
		}
		c.ReplaceInput(0, 0, "y")
		if got := wholeReported(s); got != tc.whole {
			t.Errorf("%s: whole = %v, want %v (%v)", tc.name, got, tc.whole, s.got)
		}
	}
}

// A keystroke costs no more allocations with a sink than without one.
func TestTextViewEditDamageAllocatesNothing(t *testing.T) {
	p := painter.NewPixelPainter(make([]byte, 4*edW*edH), edW, edH)
	th := DefaultLight()
	count := func(v *TextView, draw func(painter.Painter, *Theme), sink DamageSink) float64 {
		v.SetBounds(Rect{W: edW, H: edH})
		v.SetFocused(true)
		v.SetDamageSink(sink)
		draw(p, th)
		return testing.AllocsPerRun(100, func() {
			edType(v, "x")
			press(v, "Backspace")
		})
	}
	for name, mk := range map[string]func() (*TextView, func(painter.Painter, *Theme)){
		"TextView": func() (*TextView, func(painter.Painter, *Theme)) {
			v := NewTextView(edLines(200))
			v.ShowScrollbars, v.ShowLineNumbers, v.ShowMinimap = true, true, true
			return v, v.Draw
		},
		"CodeEditor": func() (*TextView, func(painter.Painter, *Theme)) {
			c := NewCodeEditor(edLines(200))
			return c.TextView, c.Draw
		},
	} {
		v, draw := mk()
		bare := count(v, draw, nil)
		v, draw = mk()
		if got := count(v, draw, &nopSink{}); got > bare {
			t.Errorf("%s: %v allocs with a sink, %v without", name, got, bare)
		}
	}
}

type nopSink struct{}

func (*nopSink) Damage(Rect) {}

type markerHL struct{}

func (markerHL) Highlight(_ string, lines []string, _ *Theme) [][]TextSpan {
	return make([][]TextSpan, len(lines))
}

// Only the built-in bitmap font is known to stay inside its row band: with any
// other the damage takes in a glyph height above and below the rows.
func TestTextViewEditDamageCoversTallGlyphs(t *testing.T) {
	data, err := os.ReadFile("testdata/goregular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	f, err := NewTrueTypeFont(data, 14)
	if err != nil {
		t.Fatal(err)
	}
	v := NewTextView(edLines(8))
	v.Font = f
	v.SetBounds(Rect{W: edW, H: 8 * (f.Height() + lineGap())})
	s := editFixture(v, nil, func() { v.CursorLine().Set(3) })
	edType(v, "x")
	band := v.rowBandRect(3)
	over := max(0, lineGap()/2-2)
	if top, bottom := edSpan(s); top != band.Y-f.Height() || bottom != band.Y+band.H+over+f.Height() {
		t.Errorf("damage spans %d..%d around band %v, glyph height %d", top, bottom, band, f.Height())
	}
}
