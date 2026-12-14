package scene

import (
	"testing"

	"github.com/go-widgets/toolkit"
)

func sectionedListForDamage() *toolkit.ListBox {
	var items []string
	for i := 0; i < 30; i++ {
		items = append(items, string(rune('a'+i%26))+string(rune('0'+i/26)))
	}
	lb := toolkit.NewSectionedListBox(toolkit.ListSection{Title: "T", Items: items})
	lb.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 60})
	return lb
}

// An idle frame of a scene holding a sectioned ListBox damages nothing (its
// accessibility proxies used to be rebuilt, and their bounds re-set, every frame).
func TestIdleSectionedListBoxDamagesNothing(t *testing.T) {
	lb := sectionedListForDamage()
	root := newGroup(Rect{X: 0, Y: 0, W: 100, H: 400}, grey, lb)
	s := New(root)
	_, p := newBuf(100, 400)
	s.Render(p, th())
	if reg := s.Render(p, th()); len(reg.Rects()) != 0 {
		t.Fatalf("idle frame damaged %v", reg.Rects())
	}
}
