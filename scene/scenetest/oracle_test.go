// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene/scenetest"
)

type Rect = toolkit.Rect

var (
	red   = toolkit.RGB(0xC0, 0x10, 0x10)
	green = toolkit.RGB(0x10, 0xC0, 0x10)
	blue  = toolkit.RGB(0x10, 0x10, 0xC0)
	grey  = toolkit.RGB(0x40, 0x40, 0x40)
)

// rep fills its bounds and reports its own damage.
type rep struct {
	toolkit.Base
	toolkit.Damager
	col toolkit.RGBA
}

func newRep(r Rect, col toolkit.RGBA) *rep {
	w := &rep{col: col}
	w.SetBounds(r)
	return w
}

func (w *rep) Draw(p painter.Painter, _ *toolkit.Theme) { p.FillRect(w.Bounds(), w.col) }
func (w *rep) set(c toolkit.RGBA)                       { w.col = c; w.MarkDirty() }

// mute is a rep that changes WITHOUT reporting.
type mute struct {
	toolkit.Base
	col toolkit.RGBA
}

func (w *mute) Draw(p painter.Painter, _ *toolkit.Theme) { p.FillRect(w.Bounds(), w.col) }

// flicker paints a different colour on every Draw: the incremental and the
// reference renderings can never agree, even on the initial frame.
type flicker struct {
	toolkit.Base
	n uint8
}

func (w *flicker) Draw(p painter.Painter, _ *toolkit.Theme) {
	w.n++
	p.FillRect(w.Bounds(), toolkit.RGB(w.n, 0, 0))
}

// box is a container: DrawSelf paints the chrome, Draw recurses.
type box struct {
	toolkit.Base
	bg   toolkit.RGBA
	kids []toolkit.Widget
}

func newBox(r Rect, bg toolkit.RGBA, kids ...toolkit.Widget) *box {
	b := &box{bg: bg, kids: kids}
	b.SetBounds(r)
	return b
}

func (b *box) Children() []toolkit.Widget { return b.kids }

func (b *box) DrawSelf(p painter.Painter, _ *toolkit.Theme) {
	if b.bg.A != 0 {
		p.FillRect(b.Bounds(), b.bg)
	}
}

func (b *box) Draw(p painter.Painter, th *toolkit.Theme) {
	b.DrawSelf(p, th)
	for _, k := range b.kids {
		k.Draw(p, th)
	}
}

// failT records Errorf instead of failing the real test.
type failT struct {
	testing.TB
	failed bool
	msg    string
}

func (f *failT) Helper() {}
func (f *failT) Errorf(format string, _ ...any) {
	f.failed = true
	f.msg = format
}

func TestSelfReportedRecolour(t *testing.T) {
	a := newRep(Rect{X: 10, Y: 10, W: 30, H: 20}, red)
	b := newRep(Rect{X: 50, Y: 40, W: 30, H: 20}, green)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, a, b)
	quiet := scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { a.set(blue) },
		func() { b.set(red) },
		func() { a.set(green); b.set(blue) },
	})
	if quiet != 0 {
		t.Fatalf("%d steps produced no damage, want every step visible", quiet)
	}
}

func TestExplicitTheme(t *testing.T) {
	a := newRep(Rect{X: 10, Y: 10, W: 30, H: 20}, red)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, a)
	scenetest.SelfReportOracle(t, root, 100, 80, toolkit.DefaultDark(), []func(){func() { a.set(blue) }})
}

func TestForgetfulWidgetFails(t *testing.T) {
	// A widget that changes without reporting leaves stale pixels: the oracle
	// must fail, and report that the step produced no damage.
	m := &mute{col: red}
	m.SetBounds(Rect{X: 10, Y: 10, W: 30, H: 20})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, m)
	ft := &failT{}
	quiet := scenetest.SelfReportOracle(ft, root, 100, 80, nil, []func(){
		func() { m.col = blue },
		func() { t.Errorf("script continued after a failed step") },
	})
	if !ft.failed {
		t.Fatalf("a widget that never reports passed the oracle")
	}
	if quiet != 1 {
		t.Fatalf("quiet = %d, want 1", quiet)
	}
}

func TestInitialFrameMismatchFails(t *testing.T) {
	f := &flicker{}
	f.SetBounds(Rect{X: 10, Y: 10, W: 30, H: 20})
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, f)
	ft := &failT{}
	quiet := scenetest.SelfReportOracle(ft, root, 100, 80, nil, []func(){
		func() { t.Errorf("script ran after a failed initial frame") },
	})
	if !ft.failed || quiet != 0 {
		t.Fatalf("failed=%v quiet=%d, want an initial-frame failure and no steps", ft.failed, quiet)
	}
}

// Defect (b): widgets added to and removed from the tree must repaint what they
// cover and uncover, with no Invalidate.
func TestAddedAndRemovedWidgets(t *testing.T) {
	a := newRep(Rect{X: 10, Y: 10, W: 30, H: 20}, red)
	extra := newRep(Rect{X: 50, Y: 40, W: 30, H: 20}, green)
	nested := newRep(Rect{X: 5, Y: 50, W: 20, H: 20}, blue)
	inner := newBox(Rect{X: 0, Y: 45, W: 45, H: 35}, toolkit.RGBA{}, nested)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 80}, grey, a)
	quiet := scenetest.SelfReportOracle(t, root, 100, 80, nil, []func(){
		func() { root.kids = append(root.kids, extra) },
		func() { extra.set(blue) },
		func() { root.kids = append(root.kids, inner) },
		func() { nested.set(red) },
		func() { root.kids = []toolkit.Widget{a, inner} },
		func() { root.kids = []toolkit.Widget{a} },
		func() { nested.set(green); extra.set(green) }, // detached: report into the void
		func() { root.kids = append(root.kids, extra) },
		func() { extra.set(red) },
	})
	// The detached step damages nothing, by design; every other step is visible.
	if quiet != 1 {
		t.Fatalf("quiet = %d, want 1 (only the detached-widget step)", quiet)
	}
}

// Claim (c) of the issue, through self-reported damage: a widget inside a scrolled
// ScrollView is PAINTED at its content position minus the offset.
func TestSelfReportInsideScrolledScrollView(t *testing.T) {
	r := newRep(Rect{X: 60, Y: 320, W: 20, H: 20}, green)
	content := newBox(Rect{X: 0, Y: 0, W: 100, H: 400}, toolkit.RGBA{}, r)
	sv := toolkit.NewScrollView(content)
	sv.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 100})
	content.SetBounds(Rect{X: 0, Y: 0, W: 100, H: 400})
	sv.SetContentSize(100, 400)
	sv.OffsetY().Set(250)
	root := newBox(Rect{X: 0, Y: 0, W: 100, H: 100}, grey, sv)
	quiet := scenetest.SelfReportOracle(t, root, 100, 100, nil, []func(){
		func() { r.set(blue) },
		func() { r.MarkDirtyRect(Rect{X: 2, Y: 2, W: 6, H: 6}) },
	})
	if quiet != 1 { // the second step recolours nothing, so it is allowed to be as quiet as a no-op
		t.Logf("quiet = %d", quiet)
	}
}
