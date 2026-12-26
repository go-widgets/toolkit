// SPDX-License-Identifier: BSD-3-Clause

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

func drawOnce(w Widget) {
	p := painter.NewPixelPainter(make([]byte, 4*400*300), 400, 300)
	w.Draw(p, DefaultLight())
}

// Assigning the Font field bypasses SetFont: the next Draw must still refit the
// cell and tell the host its grid changed.
func TestTerminalFontFieldRefitsAtDraw(t *testing.T) {
	v := NewTerminal(3, 1, 0)
	var resized int
	v.OnResize = func(int, int) { resized++ }
	v.SetBounds(Rect{W: 400, H: 300})
	w, h, n := v.CellWidth(), v.CellHeight(), resized

	sink := &recSink{}
	v.SetDamageSink(sink)
	drawOnce(v)
	if len(sink.got) != 0 || resized != n {
		t.Fatalf("an unchanged font reported %v, %d resizes", sink.got, resized-n)
	}
	v.Font = NewBitmapFont(3)
	drawOnce(v)
	if v.CellWidth() != 3*w || v.CellHeight() != 3*h || resized != n+1 {
		t.Fatalf("cell %dx%d, %d resizes; want %dx%d, 1", v.CellWidth(), v.CellHeight(), resized-n, 3*w, 3*h)
	}
	if len(sink.got) == 0 || sink.got[len(sink.got)-1] != (Rect{}) {
		t.Fatalf("damage %v, want the whole widget", sink.got)
	}
}

func TestTerminalGlobalFontRefitsAtDraw(t *testing.T) {
	defer SetFont(nil)
	v := NewTerminal(3, 1, 0)
	v.SetBounds(Rect{W: 400, H: 300})
	w := v.CellWidth()
	SetFont(NewBitmapFont(2))
	drawOnce(v)
	if v.CellWidth() != 2*w {
		t.Fatalf("cell width %d, want %d", v.CellWidth(), 2*w)
	}
}

func TestTerminalViewFontChangeRefitsAtDraw(t *testing.T) {
	v := NewTerminalView(3, 1)
	v.SetBounds(Rect{W: 400, H: 300})
	w, h := v.CellWidth(), v.CellHeight()
	sink := &recSink{}
	v.SetDamageSink(sink)
	drawOnce(v)
	if len(sink.got) != 0 {
		t.Fatalf("an unchanged font reported %v", sink.got)
	}
	v.Font = NewBitmapFont(3)
	drawOnce(v)
	if v.CellWidth() != 3*w || v.CellHeight() != 3*h {
		t.Fatalf("cell %dx%d, want %dx%d", v.CellWidth(), v.CellHeight(), 3*w, 3*h)
	}
	if len(sink.got) == 0 {
		t.Fatal("no damage for the new cell size")
	}
}

// A font held by pointer is told apart by identity: another face with the same
// cell metrics still draws other glyphs, so the whole grid is damaged.
func TestTerminalSameMetricsFontIsAChange(t *testing.T) {
	v := NewTerminal(3, 1, 0)
	v.Font = NewBitmapFont(2)
	v.SetBounds(Rect{W: 400, H: 300})
	sink := &recSink{}
	v.SetDamageSink(sink)
	v.Font = NewBitmapFont(2)
	drawOnce(v)
	if len(sink.got) == 0 {
		t.Fatal("no damage for another face of the same size")
	}
}

// CheckFields, which a scene calls every frame, reports nothing until the font
// changes, then refits and reports the whole widget.
func TestCheckFieldsTakesUpAFontChangeOnce(t *testing.T) {
	term, view := NewTerminal(3, 1, 0), NewTerminalView(3, 1)
	for name, w := range map[string]interface {
		Widget
		DamageReporter
		FieldChecker
		SetBounds(Rect)
		CellWidth() int
	}{"terminal": term, "view": view} {
		w.SetBounds(Rect{W: 400, H: 300})
		cw := w.CellWidth()
		sink := &recSink{}
		w.SetDamageSink(sink)
		w.CheckFields()
		if len(sink.got) != 0 {
			t.Fatalf("%s: an unchanged font reported %v", name, sink.got)
		}
		term.Font, view.Font = NewBitmapFont(3), NewBitmapFont(3)
		w.CheckFields()
		if w.CellWidth() != 3*cw || len(sink.got) == 0 {
			t.Fatalf("%s: cell width %d, damage %v", name, w.CellWidth(), sink.got)
		}
		term.Font, view.Font = nil, nil
	}
}

// wideFont has the Advance and Height of the font it embeds and wider glyphs:
// a grid takes its cell from the glyphs, so it is another cell.
type wideFont struct {
	Font
	by int
}

func (f wideFont) Measure(s string) int { return f.by * f.Font.Measure(s) }

// wideValueFont is wideFont made uncomparable.
type wideValueFont struct {
	wideFont
	_ []int
}

func TestSameMetricsValueFontWithWiderGlyphsIsAChange(t *testing.T) {
	base := NewBitmapFont(1)
	for name, pair := range map[string][2]Font{
		"comparable":   {wideFont{base, 1}, wideFont{base, 3}},
		"uncomparable": {wideValueFont{wideFont: wideFont{base, 1}}, wideValueFont{wideFont: wideFont{base, 3}}},
	} {
		term, view := NewTerminal(3, 1, 0), NewTerminalView(3, 1)
		term.Font, view.Font = pair[0], pair[0]
		term.SetBounds(Rect{W: 400, H: 300})
		view.SetBounds(Rect{W: 400, H: 300})
		tw, vw := term.CellWidth(), view.CellWidth()
		if a := testing.AllocsPerRun(20, func() { term.CheckFields(); view.CheckFields() }); a != 0 {
			t.Errorf("%s: CheckFields allocates %v times", name, a)
		}
		term.Font, view.Font = pair[1], pair[1]
		drawOnce(term)
		drawOnce(view)
		if term.CellWidth() <= tw || view.CellWidth() <= vw {
			t.Errorf("%s: cells %d and %d wide, want wider than %d and %d", name, term.CellWidth(), view.CellWidth(), tw, vw)
		}
	}
}

// valueFont is a Font used by value and not comparable: comparing it with ==
// would panic.
type valueFont struct {
	Font
	_ []int
}

func TestFontStampOfAValueFont(t *testing.T) {
	small := valueFont{Font: NewBitmapFont(1)}
	big := valueFont{Font: NewBitmapFont(2)}
	if stampFont(small) != stampFont(small) {
		t.Fatal("the same value font has two stamps")
	}
	if stampFont(small) == stampFont(big) {
		t.Fatal("two metrics share a stamp")
	}
	v := NewTerminal(3, 1, 0)
	v.Font = small
	v.SetBounds(Rect{W: 400, H: 300})
	w := v.CellWidth()
	v.Font = big
	drawOnce(v)
	if v.CellWidth() != 2*w {
		t.Fatalf("cell width %d, want %d", v.CellWidth(), 2*w)
	}
}
