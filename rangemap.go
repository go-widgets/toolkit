// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"fmt"
	"math"
	"sort"

	"github.com/go-widgets/painter"
)

// RangeSpan is one occupied range of an address space: [Start, Start+Size).
type RangeSpan struct {
	Start, Size uint64
	// Label names the span inside its cell when the cell is wide enough.
	Label string
	// Group picks the cell colour (cycled over RangeMap.Colors), so the spans of
	// one kind (code, data, a record type) share a tone.
	Group int
}

// RangeMap draws the occupied ranges of an address space (a firmware image's
// segments, a flash layout) as one bar of cells in address order, with every
// unoccupied range between two spans drawn as a hatched gap cell. The axis
// shows the lowest and the highest address.
//
// Cell widths follow the sizes, so a big segment reads bigger than a small one,
// but two things are bounded so the bar stays legible on a space as wide as
// 2^64: a gap never takes more than a sixth of the occupied bytes' width (a
// 0x08000000 flash and a 0x20000000 RAM would otherwise leave the bar empty),
// and no cell is thinner than a few pixels. Overlapping spans are clipped to the
// part that is not already covered; zero-size spans are skipped. Display-only.
type RangeMap struct {
	Base
	Spans []RangeSpan
	// Colors overrides the categorical palette, cycled by Group.
	Colors []RGBA
	// GapColor tints the hatching of a gap cell; zero uses a warm red.
	GapColor RGBA
	// FormatAddr renders one axis address; nil uses "0x%x".
	FormatAddr func(uint64) string
}

// NewRangeMap builds a RangeMap over the given spans.
func NewRangeMap(spans []RangeSpan) *RangeMap { return &RangeMap{Spans: spans} }

// rangeCell is one drawn cell: an occupied part of Spans[span] or a gap.
type rangeCell struct {
	lo, hi uint64
	span   int
	gap    bool
}

// rangeGapShare bounds a gap's drawn weight to this fraction of the occupied bytes.
const rangeGapShare = 6

func (m *RangeMap) cells() []rangeCell {
	idx := make([]int, 0, len(m.Spans))
	for i, s := range m.Spans {
		if s.Size > 0 {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool { return m.Spans[idx[a]].Start < m.Spans[idx[b]].Start })
	var out []rangeCell
	var end uint64
	for _, i := range idx {
		st := m.Spans[i].Start
		e := st + m.Spans[i].Size
		if e < st {
			e = math.MaxUint64
		}
		if len(out) > 0 {
			if e <= end {
				continue
			}
			if st > end {
				out = append(out, rangeCell{lo: end, hi: st, span: -1, gap: true})
			}
			st = max(st, end)
		}
		out = append(out, rangeCell{lo: st, hi: e, span: i})
		end = e
	}
	return out
}

// Extent is the lowest start and the highest end of the occupied ranges; both
// are zero when nothing is occupied.
func (m *RangeMap) Extent() (lo, hi uint64) {
	for i, c := range m.cells() {
		if i == 0 {
			lo = c.lo
		}
		hi = max(hi, c.hi)
	}
	return lo, hi
}

// widths splits total pixels over the cells by weight, each at least min.
func rangeWidths(cells []rangeCell, total, minW int) []int {
	var occupied float64
	for _, c := range cells {
		if !c.gap {
			occupied += float64(c.hi - c.lo)
		}
	}
	weights := make([]float64, len(cells))
	var sum float64
	for i, c := range cells {
		w := float64(c.hi - c.lo)
		if c.gap {
			w = math.Min(w, occupied/rangeGapShare)
		}
		weights[i] = w
		sum += w
	}
	out := make([]int, len(cells))
	for i, w := range weights {
		out[i] = max(minW, int(w/sum*float64(total)))
	}
	return out
}

func (m *RangeMap) layerColor(group int) RGBA {
	if len(m.Colors) > 0 {
		return m.Colors[((group%len(m.Colors))+len(m.Colors))%len(m.Colors)]
	}
	return piePalette[((group%len(piePalette))+len(piePalette))%len(piePalette)]
}

func (m *RangeMap) gapColor() RGBA {
	if m.GapColor.A != 0 {
		return m.GapColor
	}
	return RGB(0xD9, 0x53, 0x4F)
}

func (m *RangeMap) formatAddr(a uint64) string {
	if m.FormatAddr != nil {
		return m.FormatAddr(a)
	}
	return fmt.Sprintf("0x%x", a)
}

// inkOn is the label ink that reads on the fill: near-black on a light tone,
// white on a dark one.
func inkOn(fill RGBA) RGBA {
	if (299*int(fill.R)+587*int(fill.G)+114*int(fill.B))/1000 > 140 {
		return RGB(0x10, 0x10, 0x10)
	}
	return RGB(0xFF, 0xFF, 0xFF)
}

// barRect is the strip the cells are laid out in, above the axis labels.
func (m *RangeMap) barRect() Rect {
	r := m.Bounds()
	pad := scaled(TimeSeriesChartPad)
	gh := m.glyphHeight()
	h := min(r.H-gh-3*pad, 3*gh)
	return Rect{X: r.X + pad, Y: r.Y + pad, W: r.W - 2*pad, H: h}
}

// Draw paints the cells, their labels and the two end addresses.
func (m *RangeMap) Draw(p painter.Painter, theme *Theme) {
	bar := m.barRect()
	cells := m.cells()
	if len(cells) == 0 || bar.W <= 0 || bar.H <= 0 {
		return
	}
	pad := scaled(TimeSeriesChartPad)
	widths := rangeWidths(cells, bar.W, scaled(3))
	x := bar.X
	right := bar.X + bar.W
	for i, c := range cells {
		w := min(widths[i], right-x)
		if w <= 0 {
			break
		}
		if c.gap {
			fillRect(p, x, bar.Y, w, bar.H, theme.Surface)
			gc := m.gapColor()
			bottom, top := bar.Y+bar.H-1, bar.Y
			for d := -bar.H; d < w; d += scaled(4) {
				sx, sy := x+d, bottom
				ex, ey := x+d+bar.H-1, top
				if sx < x {
					sy -= x - sx
					sx = x
				}
				if ex > x+w-1 {
					ey += ex - (x + w - 1)
					ex = x + w - 1
				}
				if sx <= ex {
					drawLine(p, sx, sy, ex, ey, gc)
				}
			}
		} else {
			s := m.Spans[c.span]
			fill := m.layerColor(s.Group)
			fillRect(p, x, bar.Y, w, bar.H, fill)
			if s.Label != "" && m.textWidth(s.Label)+2*pad <= w {
				m.drawText(p, x+(w-m.textWidth(s.Label))/2, bar.Y+(bar.H-m.glyphHeight())/2, s.Label, inkOn(fill))
			}
		}
		strokeRect(p, x, bar.Y, w, bar.H, theme.Border)
		x += w
	}
	lo, hi := m.Extent()
	ty := bar.Y + bar.H + pad
	label := dimInk(theme)
	m.drawText(p, bar.X, ty, m.formatAddr(lo), label)
	end := m.formatAddr(hi)
	m.drawText(p, bar.X+bar.W-m.textWidth(end), ty, end, label)
}

// A11y describes the map as an image with its span and gap counts.
func (m *RangeMap) A11y() A11yInfo {
	spans, gaps := 0, 0
	for _, c := range m.cells() {
		if c.gap {
			gaps++
		} else {
			spans++
		}
	}
	return A11yInfo{Role: RoleImg, Value: fmt.Sprintf("%d spans, %d gaps", spans, gaps)}
}

var _ Accessible = (*RangeMap)(nil)
