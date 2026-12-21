// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/toolkit"
)

// listFields is the copy of the public fields VirtualList.Draw reads, kept at
// the previous [VirtualList.CheckFields]. Funcs are kept as nil-ness.
type listFields[T any] struct {
	model        *mvvm.ObservableList[T]
	scrollOffset int
	cacheBG      toolkit.RGBA
	hasRender    bool
	hasCacheKey  bool
	known        bool // false until the first CheckFields has recorded a baseline
}

// CheckFields implements [toolkit.FieldChecker]: it reports the whole list as
// damaged when Model, ScrollOffset, CacheBackground, or the nil-ness of Render
// or CacheKey changed since the previous call. The first call only records the
// baseline.
//
// Limits: a func field is compared only against nil, so replacing Render or
// CacheKey by another func is NOT seen; call MarkDirty. RowHeight is not
// compared at all: assigning it changes nothing until the height index is
// rebuilt, which is InvalidateHeights' job (it reports the damage). Base.Font
// is not compared either. CardList embeds a VirtualList and inherits this
// check and adds its own; see [CardList.CheckFields].
func (v *VirtualList[T]) CheckFields() {
	cur := listFields[T]{
		model: v.Model, scrollOffset: v.ScrollOffset, cacheBG: v.CacheBackground,
		hasRender: v.Render != nil, hasCacheKey: v.CacheKey != nil, known: true,
	}
	if v.seen != cur { // compare first: an idle frame writes nothing
		first := !v.seen.known
		v.seen = cur
		if !first {
			v.MarkDirty()
		}
	}
}

// cardFields is the copy of CardList's own public fields that its drawing reads,
// kept at the previous [CardList.CheckFields]. Funcs are kept as nil-ness.
type cardFields struct {
	selected       int
	fetchingTop    bool
	fetchingBottom bool
	topLabel       string
	bottomLabel    string
	hasDimmed      bool
	hasCardRender  bool
	known          bool // false until the first CheckFields has recorded a baseline
}

// CheckFields implements [toolkit.FieldChecker]. It runs the embedded
// VirtualList's check, then reports the whole list as damaged when Selected,
// FetchingTop, FetchingBottom, TopLabel, BottomLabel, or the nil-ness of Dimmed
// or CardRender changed since the previous call. The first call only records the
// baseline, and an idle frame allocates nothing.
//
// A selection move made by CardList's own click and key handlers is reported
// there and recorded as seen, so it is not reported a second time here.
//
// Limits: Dimmed and CardRender are compared only against nil, so replacing one
// by another func is NOT seen; call MarkDirty. With CacheKey set, the key must
// also cover Selected, Dimmed and what CardRender paints, as the CacheKey doc
// requires: a changed field is reported here, but a row whose key did not
// change is still served from its cached tile.
func (c *CardList[T]) CheckFields() {
	c.VirtualList.CheckFields()
	cur := cardFields{
		selected: c.Selected, fetchingTop: c.FetchingTop, fetchingBottom: c.FetchingBottom,
		topLabel: c.TopLabel, bottomLabel: c.BottomLabel,
		hasDimmed: c.Dimmed != nil, hasCardRender: c.CardRender != nil, known: true,
	}
	if c.seen != cur { // compare first: an idle frame writes nothing
		first := !c.seen.known
		c.seen = cur
		if !first {
			c.MarkDirty()
		}
	}
}

// gridFields is the copy of the public fields VirtualGrid.Draw reads, kept at
// the previous [VirtualGrid.CheckFields]. Render is kept as nil-ness.
type gridFields[T any] struct {
	model        *mvvm.ObservableList[T]
	cellSize     toolkit.Size
	scrollOffset int
	hasRender    bool
	known        bool // false until the first CheckFields has recorded a baseline
}

// CheckFields implements [toolkit.FieldChecker]: it reports the whole grid as
// damaged when Model, CellSize, ScrollOffset, or the nil-ness of Render changed
// since the previous call. The first call only records the baseline, and an idle
// frame allocates nothing.
//
// Limits: Render is compared only against nil, so replacing it by another func
// is NOT seen; call MarkDirty. A direct write to ScrollOffset or CellSize is
// painted, and the next model change resyncs the item the grid keeps in place
// from it. A direct write to Model is painted but not resynced: call ScrollTo
// after assigning Model. A newly assigned Model is subscribed here, so its
// changes are heard before the next Draw and the old model's are not.
func (g *VirtualGrid[T]) CheckFields() {
	g.ensure()
	cur := gridFields[T]{
		model: g.Model, cellSize: g.CellSize, scrollOffset: g.ScrollOffset,
		hasRender: g.Render != nil, known: true,
	}
	if g.seen != cur { // compare first: an idle frame writes nothing
		first := !g.seen.known
		g.seen = cur
		if !first {
			g.MarkDirty()
		}
	}
}

var (
	_ toolkit.FieldChecker = (*VirtualList[int])(nil)
	_ toolkit.FieldChecker = (*CardList[int])(nil)
	_ toolkit.FieldChecker = (*VirtualGrid[int])(nil)
)
