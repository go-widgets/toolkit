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
