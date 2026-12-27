// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit_test

import (
	"fmt"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

// inset places one child at a fixed rectangle, so that a popup can leave the
// child and stay on the surface.
type inset struct {
	toolkit.Base
	child toolkit.Widget
	at    toolkit.Rect
	after func()
	kids  [1]toolkit.Widget // Children must not allocate
}

func (c *inset) SetBounds(r toolkit.Rect) {
	c.Base.SetBounds(r)
	c.child.SetBounds(c.at)
	if c.after != nil {
		c.after()
	}
}

func (c *inset) Children() []toolkit.Widget {
	if c.child == nil {
		return nil
	}
	c.kids[0] = c.child
	return c.kids[:]
}

func (c *inset) Draw(p painter.Painter, th *toolkit.Theme) {
	if c.child != nil {
		c.child.Draw(p, th)
	}
}

// nestedMenuTree is a FileTree whose entry menu ends with a two-level submenu.
func nestedMenuTree() *toolkit.FileTree {
	f := toolkit.NewFileTree(selfReportEntries())
	f.MenuExtra = func(string, bool) []toolkit.MenuItem {
		deep := toolkit.NewMenu([]toolkit.MenuItem{{Label: "a deeper item"}, {Label: "another one"}, {Label: "a third"}})
		sub := toolkit.NewMenu([]toolkit.MenuItem{{Label: "one"}, {Label: "two", Submenu: deep}, {Label: "three"}, {Label: "four"}})
		return []toolkit.MenuItem{{Label: "More", Submenu: sub}}
	}
	return f
}

// menuWalk opens the menu of the first row, both submenus, moves around them,
// closes them one by one and opens the menu again elsewhere.
func menuWalk(f *toolkit.FileTree) []func() {
	d := fileTreeDriver{f}
	walk := []func(){func() { f.Context(40, 4) }}
	for range 5 { // down to "More"
		walk = append(walk, d.key("ArrowDown"))
	}
	return append(walk,
		d.key("ArrowRight"),
		d.key("ArrowDown"),
		d.key("ArrowDown"), // "two"
		d.key("ArrowRight"),
		d.key("ArrowDown"),
		d.key("ArrowDown"),
		d.key("ArrowLeft"),
		d.key("ArrowUp"),
		d.key("ArrowLeft"),
		d.key("ArrowRight"),
		func() { f.Context(20, 30) }, // the menu moves while a submenu is open
		d.key("Escape"),
		func() { f.Context(40, 4) },
		f.Dismiss,
	)
}

// A menu and its submenus that leave the FileTree are repainted, and repainted
// away when they shrink or close (toolkit#733).
func TestFileTreeMenuOutsideBoundsSelfReport(t *testing.T) {
	for _, h := range []int{200, 60} {
		t.Run(fmt.Sprint(h), func(t *testing.T) {
			f := nestedMenuTree()
			root := &inset{child: f, at: toolkit.Rect{X: 30, Y: 40, W: 150, H: h}}
			scenetest.SelfReportOracle(t, root, 700, 320, nil, menuWalk(f))
		})
	}
}

// An action fired by a click two submenus down closes the whole popup, and every
// part of it is repainted away.
func TestFileTreeDeepSubmenuClickSelfReport(t *testing.T) {
	fired := ""
	f := toolkit.NewFileTree(selfReportEntries())
	f.MenuExtra = func(string, bool) []toolkit.MenuItem {
		deep := toolkit.NewMenu([]toolkit.MenuItem{{Label: "a deeper item", Action: func() { fired = "deep" }}})
		sub := toolkit.NewMenu([]toolkit.MenuItem{{Label: "two", Submenu: deep}})
		return []toolkit.MenuItem{{Label: "More", Submenu: sub}}
	}
	// Tall enough for the root menu, so "More" shows; too narrow for its submenus.
	root := &inset{child: f, at: toolkit.Rect{X: 30, Y: 40, W: 150, H: 200}}
	scenetest.SelfReportOracle(t, root, 700, 320, nil, []func(){
		func() { f.Context(40, 4) },
		func() { toolkit.ClickMenuRow(f, 0, toolkit.MenuRows(f)-1) },
		func() { toolkit.ClickMenuRow(f, 1, 0) },
		func() { toolkit.ClickMenuRow(f, 2, 0) },
	})
	if fired != "deep" {
		t.Errorf("fired %q, want the item two submenus down", fired)
	}
}

// A FileTree taken out of its container while its menu is open leaves nothing
// behind.
func TestFileTreeRemovedWithOpenMenu(t *testing.T) {
	f := nestedMenuTree()
	root := &inset{child: f, at: toolkit.Rect{X: 30, Y: 40, W: 150, H: 60}}
	script := menuWalk(f)[:10]
	script = append(script, func() { root.child = nil })
	scenetest.SelfReportOracle(t, root, 700, 320, nil, script)
}

// A ScrollView still clips and translates the menu of a FileTree it scrolls.
func TestFileTreeMenuInScrollViewSelfReport(t *testing.T) {
	f := nestedMenuTree()
	f.SetBounds(toolkit.Rect{W: 150, H: 260})
	sv := toolkit.NewScrollView(f)
	root := &inset{child: sv, at: toolkit.Rect{X: 30, Y: 40, W: 420, H: 150}}
	root.after = func() { sv.SetContentSize(150, 260) }
	script := []func(){func() { sv.OffsetY().Set(20) }}
	script = append(script, menuWalk(f)[:12]...)
	script = append(script, func() { sv.OffsetY().Set(45) }, f.Dismiss)
	scenetest.SelfReportOracle(t, root, 700, 320, nil, script)
}

// The menu adds nothing to PaintBounds while closed, and a frame with nothing
// to repaint allocates nothing with it closed or open.
func TestFileTreePaintBoundsSteadyState(t *testing.T) {
	f := nestedMenuTree()
	root := &inset{child: f, at: toolkit.Rect{X: 30, Y: 40, W: 150, H: 60}}
	full := toolkit.Rect{W: 700, H: 320}
	root.SetBounds(full)
	sc := scene.New(root)
	pix := painter.NewPixelPainter(make([]byte, 4*700*320), 700, 320)
	th := toolkit.DefaultLight()
	steady := func(state string) {
		t.Helper()
		sc.Render(pix, th)
		sc.Render(pix, th)
		if n := testing.AllocsPerRun(20, func() { sc.Render(pix, th) }); n != 0 {
			t.Errorf("menu %s: %v allocations per idle frame", state, n)
		}
	}
	if got := f.PaintBounds(); got != f.Bounds() {
		t.Errorf("closed menu: PaintBounds %v, want %v", got, f.Bounds())
	}
	steady("closed")
	for _, step := range menuWalk(f)[:11] {
		step()
	}
	got, b := f.PaintBounds(), f.Bounds()
	if got.X != b.X || got.Y > b.Y || got.X+got.W <= b.X+b.W || got.Y+got.H <= b.Y+b.H {
		t.Errorf("open submenus: PaintBounds %v does not extend past %v", got, b)
	}
	steady("open")
}
