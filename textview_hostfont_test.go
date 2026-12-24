package toolkit

import (
	"bytes"
	"testing"

	"github.com/go-widgets/painter"
)

// raisedFont is a host font that paints above its line box, further than one
// line height: nothing in the Font interface says how far.
type raisedFont struct{ Font }

func (f raisedFont) Draw(p painter.Painter, x, y int, text string, ink RGBA) {
	f.Font.Draw(p, x, y-2*f.Height(), text, ink)
}

// Repainting only what an edit reported leaves the same pixels as drawing the
// whole view, with a font of the host's own.
func TestTextViewEditDamageWithAHostFont(t *testing.T) {
	v := NewTextView(edLines(8))
	v.SetFont(raisedFont{NewBitmapFont(1)})
	v.SetBounds(Rect{W: edW, H: edH})
	s := editFixture(v, nil, func() { v.CursorLine().Set(5) })

	th := DefaultLight()
	got := painter.NewPixelPainter(make([]byte, 4*400*edH), 400, edH)
	want := painter.NewPixelPainter(make([]byte, 4*400*edH), 400, edH)
	v.Draw(got, th)
	s.got = nil
	edType(v, "M")
	if len(s.got) == 0 {
		t.Fatal("an edit reported nothing")
	}
	clips := s.got
	if wholeReported(s) {
		clips = []Rect{v.Bounds()}
	}
	for _, r := range clips {
		got.PushClip(r)
		v.Draw(got, th)
		got.PopClip()
	}
	v.Draw(want, th)
	if !bytes.Equal(got.Buf, want.Buf) {
		t.Fatalf("repainting %v differs from a full draw", clips)
	}
}
