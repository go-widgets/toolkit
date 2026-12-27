// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"slices"
	"testing"
)

// deepMenu is a root menu with three submenus below it, each opened by row 1.
// Every other row records its own name ("2.0" is row 0 of the second submenu).
// The deepest menu is longer than the others, so it reaches below them.
func deepMenu(fired *[]string) *Menu {
	item := func(name string) MenuItem {
		return MenuItem{Label: name, Action: func() { *fired = append(*fired, name) }}
	}
	l3 := NewMenu([]MenuItem{item("3.0"), item("3.1"), item("3.2"), item("3.3"), item("3.4"), item("3.5")})
	l2 := NewMenu([]MenuItem{item("2.0"), {Label: "deeper", Submenu: l3}, item("2.2")})
	l1 := NewMenu([]MenuItem{item("1.0"), {Label: "deeper", Submenu: l2}, item("1.2")})
	return NewMenu([]MenuItem{item("0.0"), {Label: "more", Submenu: l1}, item("0.2")})
}

// rowPoint is the surface point in the middle of row of the menu depth submenus
// below root, which must be open.
func rowPoint(t *testing.T, root *Menu, depth, row int) (int, int) {
	t.Helper()
	m, r := root, root.Bounds()
	for range depth {
		sub, cb, ok := m.openSubmenu()
		if !ok {
			t.Fatalf("no submenu open %d deep", depth)
		}
		m, r = sub, cb
	}
	return r.X + 10, r.Y + m.RowTop(row) + m.RowHeight(row)/2
}

// deepHosts are the two ways a click reaches a menu: through a ContextMenu, and
// straight into Menu.OnEvent in the root's local frame.
func deepHosts() map[string]func(fired *[]string) (root *Menu, send func(Event), open func() bool) {
	return map[string]func(*[]string) (*Menu, func(Event), func() bool){
		"context": func(fired *[]string) (*Menu, func(Event), func() bool) {
			m := deepMenu(fired)
			cm := NewContextMenu(m)
			cm.SetBounds(Rect{W: 900, H: 600})
			cm.Popup(20, 30)
			m.SetBounds(cm.MenuBounds())
			return m, cm.OnEvent, func() bool { return cm.Open().Get() }
		},
		"menu": func(fired *[]string) (*Menu, func(Event), func() bool) {
			m := deepMenu(fired)
			w, h := m.preferredSize()
			m.SetBounds(Rect{X: 20, Y: 30, W: w, H: h})
			closed := false
			m.OnClose = func() { closed = true }
			send := func(ev Event) {
				ev.X -= m.Bounds().X
				ev.Y -= m.Bounds().Y
				m.OnEvent(ev)
			}
			return m, send, func() bool { return !closed }
		},
	}
}

// openDeep clicks the submenu rows until depth submenus are open.
func openDeep(t *testing.T, m *Menu, send func(Event), depth int) {
	t.Helper()
	for d := range depth {
		x, y := rowPoint(t, m, d, 1)
		send(Event{Kind: EventClick, X: x, Y: y})
	}
}

func TestClickReachesSubmenuAtAnyDepth(t *testing.T) {
	for host, build := range deepHosts() {
		for depth, want := range map[int]string{1: "1.0", 2: "2.0", 3: "3.0"} {
			var fired []string
			m, send, open := build(&fired)
			openDeep(t, m, send, depth)
			x, y := rowPoint(t, m, depth, 0)
			send(Event{Kind: EventClick, X: x, Y: y})
			if !slices.Equal(fired, []string{want}) || open() {
				t.Errorf("%s depth %d: fired %v, open %v; want [%s] and closed", host, depth, fired, open(), want)
			}
		}
	}
}

func TestPointerMoveReachesSubmenuAtAnyDepth(t *testing.T) {
	for host, build := range deepHosts() {
		for depth := 1; depth <= 3; depth++ {
			var fired []string
			m, send, _ := build(&fired)
			for d := range depth { // the pointer's way down opens each submenu
				x, y := rowPoint(t, m, d, 1)
				send(Event{Kind: EventMouseMove, X: x, Y: y})
			}
			x, y := rowPoint(t, m, depth, 2)
			send(Event{Kind: EventMouseMove, X: x, Y: y})
			deepest, above := m, []int{}
			for range depth {
				above = append(above, deepest.Hover().Get())
				deepest, _, _ = deepest.openSubmenu()
			}
			if got := deepest.Hover().Get(); got != 2 {
				t.Errorf("%s depth %d: hovered row %d of the deepest menu, want 2", host, depth, got)
			}
			if slices.Contains(above, -1) {
				t.Errorf("%s depth %d: hover above the pointer cleared: %v", host, depth, above)
			}
		}
	}
}

// The bounding box of an open chain holds points that are on none of its menus.
// A click there fires nothing, even level with a row of the root.
func TestClickBesideTheChainFiresNothing(t *testing.T) {
	for host, build := range deepHosts() {
		var fired []string
		m, send, open := build(&fired)
		openDeep(t, m, send, 3)
		box := m.extent()
		x, _ := rowPoint(t, m, 3, 0)
		_, y := rowPoint(t, m, 0, 0)
		on := m.Bounds().Contains(x, y)
		for sub, cb, ok := m.openSubmenu(); ok; sub, cb, ok = sub.openSubmenu() {
			sub.SetBounds(cb)
			on = on || cb.Contains(x, y)
		}
		if !box.Contains(x, y) || on {
			t.Fatalf("%s: (%d,%d) is not a gap inside %v", host, x, y, box)
		}
		send(Event{Kind: EventClick, X: x, Y: y})
		if len(fired) != 0 {
			t.Errorf("%s: a click in the gap fired %v", host, fired)
		}
		if host == "context" && open() {
			t.Errorf("%s: a click in the gap did not dismiss", host)
		}
	}
}

// A click beside a menu with no submenu open fires nothing either.
func TestMenuClickOutsideBodyFiresNothing(t *testing.T) {
	var fired []string
	m := deepMenu(&fired)
	w, h := m.preferredSize()
	m.SetBounds(Rect{W: w, H: h})
	for _, x := range []int{-1, w, w + 50} {
		m.OnEvent(Event{Kind: EventClick, X: x, Y: m.RowTop(0) + 1})
	}
	if len(fired) != 0 {
		t.Errorf("clicks beside the menu fired %v", fired)
	}
}

// deepFileTree is a narrow, short FileTree whose entry menu ends in three levels
// of submenu, which therefore leave its Bounds.
func deepFileTree(fired *[]string) *FileTree {
	f := NewFileTree([]FileEntry{{Path: "a.txt"}})
	f.MenuExtra = func(string, bool) []MenuItem {
		return []MenuItem{{Label: "Deep", Submenu: deepMenu(fired)}}
	}
	f.SetBounds(Rect{X: 30, Y: 40, W: 150, H: 200})
	return f
}

// fileTreeMenuClick clicks the middle of row of the menu depth submenus below
// the FileTree's context menu, and reports whether that was outside its Bounds.
func fileTreeMenuClick(t *testing.T, f *FileTree, depth, row int) bool {
	t.Helper()
	f.menu.Menu.SetBounds(f.menu.MenuBounds())
	x, y := rowPoint(t, f.menu.Menu, depth, row)
	b := f.Bounds()
	f.OnEvent(Event{Kind: EventClick, X: x - b.X, Y: y - b.Y})
	return !b.Contains(x, y)
}

func TestFileTreeClickReachesSubmenuAtAnyDepth(t *testing.T) {
	// The FileTree's own "Deep" row leads to deepMenu's root, one level down, so
	// deepMenu's submenu n is n+1 deep here.
	for depth, want := range map[int]string{1: "0.0", 2: "1.0", 3: "2.0"} {
		var fired []string
		f := deepFileTree(&fired)
		f.Context(10, 4)
		fileTreeMenuClick(t, f, 0, len(f.menu.Menu.Items)-1)
		for d := 1; d < depth; d++ {
			fileTreeMenuClick(t, f, d, 1)
		}
		outside := fileTreeMenuClick(t, f, depth, 0)
		if depth > 1 && !outside {
			t.Errorf("depth %d: the click was inside the FileTree, which tests nothing", depth)
		}
		if !slices.Equal(fired, []string{want}) || f.menu.Open().Get() {
			t.Errorf("depth %d: fired %v, open %v; want [%s] and closed", depth, fired, f.menu.Open().Get(), want)
		}
		if got := f.PaintBounds(); got != f.Bounds() {
			t.Errorf("depth %d: closed menu still paints %v", depth, got)
		}
	}
}
