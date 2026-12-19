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
// check, but its own drawn fields (Selected, Dimmed, CardRender,
// FetchingTop/Bottom, TopLabel/BottomLabel) are NOT compared: after assigning
// one, call MarkDirty. Selection changes made by CardList's own click and key
// handlers are reported without any call. With CacheKey set, the key must also
// cover Selected, Dimmed and what CardRender paints, as the CacheKey doc
// requires; MarkDirty alone then shows the change.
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

var _ toolkit.FieldChecker = (*VirtualList[int])(nil)
