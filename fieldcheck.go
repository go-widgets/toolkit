// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

// Damage on assignment of a public field: the [FieldChecker] implementations of
// Entry and ListBox. A scene host calls CheckFields once per frame, so each one
// compares plain values and allocates nothing.

// ringFields is the part of [focusState] that changes pixels.
type ringFields struct{ radius, width int }

func (f *focusState) ring() ringFields {
	return ringFields{f.FocusRingRadius, f.FocusRingWidth}
}

// entryFields is the copy of the public fields Entry.Draw reads, kept at the
// previous [Entry.CheckFields].
type entryFields struct {
	placeholder string
	mask        rune
	ring        ringFields
	known       bool // false until the first CheckFields has recorded a baseline
}

// CheckFields implements [FieldChecker]: it reports the whole Entry as damaged
// when Placeholder, Mask, FocusRingRadius or FocusRingWidth changed since the
// previous call. The first call only records the baseline. Base.Font is not
// compared (an interface value that may not be comparable); after replacing it
// call MarkDirty.
func (e *Entry) CheckFields() {
	cur := entryFields{e.Placeholder, e.Mask, e.ring(), true}
	if e.seen != cur { // compare first: an idle frame writes nothing
		first := !e.seen.known
		e.seen = cur
		if !first {
			e.MarkDirty()
		}
	}
}

var _ FieldChecker = (*Entry)(nil)

// listFields is the copy of the public fields ListBox.Draw reads, kept at the
// previous [ListBox.CheckFields]. Slices are kept as length and first-element
// address, funcs as nil-ness.
type listFields struct {
	items       *string
	nItems      int
	sections    *ListSection
	nSections   int
	rowHeight   int
	multiSelect bool
	reorderable bool
	hasRenderer bool
	ring        ringFields
	known       bool
}

// CheckFields implements [FieldChecker]: it reports the whole ListBox as
// damaged when Items, Sections, RowHeight, MultiSelect, Reorderable,
// ItemRenderer, FocusRingRadius or FocusRingWidth changed since the previous
// call. The first call only records the baseline.
//
// Limits: a slice is compared by length and first-element address, so
// `l.Items[i] = "x"` (an element written in place) is NOT seen, nor is a change
// inside a section's Items, nor `l.Items = append(l.Items[:0], ...)` at the same
// length (same backing array); ItemRenderer is compared only against nil, so
// replacing one renderer by another is NOT seen. Call MarkDirty after those.
// Base.Font is not compared.
func (l *ListBox) CheckFields() {
	cur := listFields{
		nItems: len(l.Items), nSections: len(l.Sections),
		rowHeight: l.RowHeight, multiSelect: l.MultiSelect, reorderable: l.Reorderable,
		hasRenderer: l.ItemRenderer != nil, ring: l.ring(), known: true,
	}
	if len(l.Items) > 0 {
		cur.items = &l.Items[0]
	}
	if len(l.Sections) > 0 {
		cur.sections = &l.Sections[0]
	}
	if l.seen != cur { // compare first: an idle frame writes nothing
		first := !l.seen.known
		l.seen = cur
		if !first {
			l.MarkDirty()
		}
	}
}

var _ FieldChecker = (*ListBox)(nil)

// noteItems records the current Items as already reported, for the code that
// replaces Items itself and reports its own damage (a whole-widget MarkDirty),
// so that CheckFields does not report it a second time.
func (l *ListBox) noteItems() {
	l.seen.nItems = len(l.Items)
	l.seen.items = nil
	if len(l.Items) > 0 {
		l.seen.items = &l.Items[0]
	}
}
