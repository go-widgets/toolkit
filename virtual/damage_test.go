// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

type countSink struct{ n int }

func (s *countSink) Damage(toolkit.Rect) { s.n++ }

func damageList() (*VirtualList[int], *mvvm.ObservableList[int], *countSink) {
	items := make([]int, 30)
	m := mvvm.NewObservableList(items...)
	l := NewVirtualList(m, func(int) int { return 10 },
		func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int) {})
	l.SetBounds(toolkit.Rect{X: 0, Y: 0, W: 50, H: 50})
	s := &countSink{}
	l.SetDamageSink(s)
	return l, m, s
}

// Every call that moves the viewport or changes the rows reports damage; a
// call that changes nothing reports nothing.
func TestVirtualListReportsEachKindOfChange(t *testing.T) {
	l, m, s := damageList()
	moved := map[string]func(){
		"ScrollTo":     func() { l.ScrollTo(20) },
		"ScrollBy":     func() { l.ScrollBy(-5) },
		"ScrollByRows": func() { l.ScrollByRows(1) },
		"wheel":        func() { l.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 1}) },
		"Append":       func() { m.Append(1) },
		"Insert":       func() { m.Insert(0, 1) },
		"RemoveAt":     func() { m.RemoveAt(0) },
		"Move":         func() { m.Move(0, 2) },
		"Set":          func() { first, _ := l.VisibleRange(); m.Set(first, 3) }, // a row in view
		"Clear":        func() { m.Clear(); m.Append(make([]int, 30)...) },
	}
	for _, name := range []string{"ScrollTo", "ScrollBy", "ScrollByRows", "wheel", "Append", "Insert", "RemoveAt", "Move", "Set", "Clear"} {
		before := s.n
		moved[name]()
		if s.n == before {
			t.Errorf("%s reported no damage", name)
		}
	}
	l.ScrollTo(0)
	for name, f := range map[string]func(){
		"ScrollTo same":   func() { l.ScrollTo(0) },
		"ScrollBy 0":      func() { l.ScrollBy(0) },
		"ScrollBy top":    func() { l.ScrollBy(-9) },
		"ScrollByRows up": func() { l.ScrollByRows(-1) },
	} {
		before := s.n
		f()
		if s.n != before {
			t.Errorf("%s reported damage though nothing moved", name)
		}
	}
}
