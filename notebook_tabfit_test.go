// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"testing"

	"github.com/go-widgets/painter"
)

var dashboardTabs = []string{"Logs", "Inspect", "Environment", "Mounts", "Networks", "Stats", "Shell"}

func tabFitNotebook(side TabSide, w int) *Notebook {
	nb := NewNotebook()
	nb.TabSide = side
	for _, l := range dashboardTabs {
		nb.AddTab(l, NewLabel(l))
	}
	nb.SetBounds(Rect{X: 10, Y: 10, W: w, H: 200})
	return nb
}

// assertTabsHoldLabels: every label is measured in the widget's font and must
// fit its own tab, no two tabs overlap, and the strip stays inside the box.
func assertTabsHoldLabels(t *testing.T, nb *Notebook, what string) {
	t.Helper()
	b := nb.Bounds()
	prevEnd := b.X
	for i, tab := range nb.Tabs {
		tr := nb.tabRect(i)
		if lw := nb.textWidth(tab.Label); lw > tr.W {
			t.Errorf("%s: label %q is %d px wide in a %d px tab (clipped)", what, tab.Label, lw, tr.W)
		}
		if tr.X < prevEnd {
			t.Errorf("%s: tab %q starts at %d, before the previous tab ends at %d (overlap)", what, tab.Label, tr.X, prevEnd)
		}
		prevEnd = tr.X + tr.W
	}
	if prevEnd > b.X+b.W {
		t.Errorf("%s: strip ends at %d, past the box edge %d", what, prevEnd, b.X+b.W)
	}
}

// TestNotebookTabLabelsFitAtEveryRatio: the Dashboard's seven tabs, laid in a
// notebook sized like its window (about 150 logical px a tab at ratio 2), hold
// their labels at pixel ratio 1 and 2, on a Top and a Bottom strip. The old
// equal slots measured nothing: "Environment" was clipped at 2x.
func TestNotebookTabLabelsFitAtEveryRatio(t *testing.T) {
	defer SetMetricScale(1)
	for _, ratio := range []float64{1, 2} {
		SetMetricScale(ratio)
		for _, side := range []TabSide{TabTop, TabBottom} {
			// a box with room for the labels and no more: equal slots of
			// W/7 are narrower than the longest label's need.
			nb := tabFitNotebook(side, 0)
			sumNeed := 0
			for _, tab := range nb.Tabs {
				sumNeed += nb.textWidth(tab.Label) + 2*scaled(NotebookTabPad)
			}
			nb.SetBounds(Rect{X: 10, Y: 10, W: sumNeed, H: 200})
			assertTabsHoldLabels(t, nb, "ratio")
		}
	}
}

// TestNotebookTabWidthsRegimes: roomy (nominal or label width), squeezed (the
// labels stay whole, nominal slack shared) and starved (proportional to the
// labels) all stay inside the box and keep the order.
func TestNotebookTabWidthsRegimes(t *testing.T) {
	nb := tabFitNotebook(TabTop, 4000)
	roomy := nb.tabWidths()
	sumWant, sumNeed := 0, 0
	for i, tab := range nb.Tabs {
		need := nb.textWidth(tab.Label) + 2*scaled(NotebookTabPad)
		sumNeed += need
		sumWant += roomy[i]
		if roomy[i] < scaled(NotebookTabWidth) || roomy[i] < need {
			t.Errorf("roomy tab %d is %d, under both nominal and its label", i, roomy[i])
		}
	}
	if sumWant <= sumNeed {
		t.Fatalf("test setup: nominal %d should exceed labels %d", sumWant, sumNeed)
	}
	// squeezed: between the labels' total and the nominal total.
	nb.SetBounds(Rect{W: (sumWant + sumNeed) / 2, H: 200})
	assertTabsHoldLabels(t, nb, "squeezed")
	// starved: narrower than the labels; proportional, inside the box, nothing 0.
	nb.SetBounds(Rect{W: sumNeed / 2, H: 200})
	total := 0
	for i, w := range nb.tabWidths() {
		if w <= 0 {
			t.Errorf("starved tab %d has width %d", i, w)
		}
		total += w
	}
	if total > sumNeed/2 {
		t.Errorf("starved strip is %d wide in a %d box", total, sumNeed/2)
	}
}

// inkFont wraps the current font and records the ink of every Draw call by text.
type inkFont struct {
	Font
	ink map[string]RGBA
}

func (f *inkFont) Draw(p painter.Painter, x, y int, text string, ink RGBA) {
	f.ink[text] = ink
	f.Font.Draw(p, x, y, text, ink)
}

// TestNotebookInactiveTabInkContrast: the colour Draw ACTUALLY uses for an
// inactive tab's label (recorded through the notebook's font) is the same as the
// active tab's, theme.OnSurface (no dimmed style), and it clears WCAG AA over
// the SurfaceAlt fill an inactive tab is painted on, in the built-in themes.
func TestNotebookInactiveTabInkContrast(t *testing.T) {
	for name, th := range map[string]*Theme{"light": DefaultLight(), "dark": DefaultDark()} {
		nb := tabFitNotebook(TabTop, 4000)
		rec := &inkFont{Font: CurrentFont(), ink: map[string]RGBA{}}
		nb.Font = rec
		nb.Active().Set(0)
		buf := makeSurface(400, 300)
		nb.Draw(newP(buf, 400), th)
		active, inactive := rec.ink[dashboardTabs[0]], rec.ink[dashboardTabs[1]]
		if inactive != active || inactive != th.OnSurface {
			t.Errorf("%s: inactive ink %v, active ink %v, want both OnSurface %v", name, inactive, active, th.OnSurface)
		}
		if r := ContrastRatio(inactive, th.SurfaceAlt); r < 4.5 {
			t.Errorf("%s: inactive tab ink contrast %.2f, want >= 4.5", name, r)
		}
	}
}

// TestNotebookTabPaddingShrinksBeforeLabels: when the strip overflows even at
// the labels-plus-padding width, the padding goes first: at scale 1 in a box
// that holds the labels with a little room, every tab keeps its whole label.
// (Shrinking everything in proportion gave "Environment" 63 px for a 66 px label
// in a 300 px box.)
func TestNotebookTabPaddingShrinksBeforeLabels(t *testing.T) {
	defer SetMetricScale(1)
	SetMetricScale(1)
	nb := tabFitNotebook(TabTop, 300)
	assertTabsHoldLabels(t, nb, "padding-first")
	labels := 0
	for _, tab := range nb.Tabs {
		labels += nb.textWidth(tab.Label)
	}
	// and the labels themselves only shrink when they alone overflow.
	nb.SetBounds(Rect{W: labels - 7, H: 200})
	total := 0
	for i, w := range nb.tabWidths() {
		total += w
		if w <= 0 {
			t.Errorf("tab %d has width %d", i, w)
		}
	}
	if total > labels-7 {
		t.Errorf("strip is %d wide in a %d box", total, labels-7)
	}
}

// TestNotebookVerticalStripSkipsHorizontalLayout: a Left/Right strip has equal
// tabs, so drawing and hit-testing one never lays out horizontal widths (the
// notebook's width buffer stays unallocated), while Top and Bottom do.
func TestNotebookVerticalStripSkipsHorizontalLayout(t *testing.T) {
	for side, wantBuf := range map[TabSide]bool{TabLeft: false, TabRight: false, TabTop: true, TabBottom: true} {
		nb := tabFitNotebook(side, 400)
		nb.Draw(newP(makeSurface(500, 300), 500), DefaultLight())
		nb.tabAt(20, 20)
		if got := nb.tabBuf != nil; got != wantBuf {
			t.Errorf("side %v: width buffer allocated = %v, want %v", side, got, wantBuf)
		}
	}
}

// TestNotebookTabWidthsAllocFree: Draw lays the strip out once and reuses the
// buffer, and so does tabAt: once warm, both allocate nothing with seven tabs
// (measured on v0.420.0 and v0.421.0), not once per tab.
func TestNotebookTabWidthsAllocFree(t *testing.T) {
	nb := tabFitNotebook(TabTop, 4000)
	th := DefaultLight()
	p := newP(makeSurface(4100, 300), 4100)
	nb.Draw(p, th)
	nb.tabAt(20, 20)
	if got := testing.AllocsPerRun(50, func() { nb.Draw(p, th) }); got != 0 {
		t.Errorf("Draw with 7 tabs allocates %v times, want 0", got)
	}
	if got := testing.AllocsPerRun(50, func() { nb.tabAt(20, 20) }); got != 0 {
		t.Errorf("tabAt with 7 tabs allocates %v times, want 0", got)
	}
}
