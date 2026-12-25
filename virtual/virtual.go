// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

// Package virtual adds live-data list virtualization on top of the
// go-widgets/toolkit widget set. Where the core ListBox / Table / TreeView
// window a static []string, the widgets here bind to a live
// mvvm.ObservableList and realise ONLY the rows (or cells) that intersect the
// viewport, so a model with a million items costs the same per frame as one
// with a handful.
//
// Two widgets are provided, both toolkit.Widget (Draw / OnEvent / Bounds /
// SetBounds via the embedded toolkit.Base):
//
//   - VirtualList — a scrollable vertical list with a per-row draw callback and
//     optional VARIABLE row heights. The scroll-offset → first-visible-row
//     lookup is O(1) when every row is the same height and O(log n) via a
//     Fenwick (binary-indexed) prefix-sum tree when heights vary.
//   - VirtualGrid — the gengrid analogue: it reflows N uniform cells into as
//     many columns as the width allows and realises only the visible cells.
//
// Both subscribe to their model's ListEvent stream and keep the scroll anchor
// stable across mutations: an insert (or remove) ABOVE the viewport shifts the
// offset so the rows on screen do not jump, while a change below the top item
// leaves the offset untouched. Rendering reuses painter.Clipper (when the
// back-end supports it) to clip the partially-visible trailing item to the
// exact viewport edge.
package virtual

import (
	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// DefaultRowHeight is the row height a VirtualList uses when its RowHeight
// callback is nil — a comfortable uniform default that mirrors the core
// ListBox's proportions.
const DefaultRowHeight = 20

// ---------------------------------------------------------------------------
// height index — the O(1)/O(log n) offset↔row model
// ---------------------------------------------------------------------------

// heightIndex answers two queries over a list of row heights: prefix(row) (the
// pixel Y at which row starts) and locate(offset) (the first row whose span
// contains pixel offset). When every row is the same height it stores a single
// height and both queries are plain arithmetic (O(1)); when heights vary it
// builds a Fenwick / binary-indexed prefix-sum tree so both queries stay
// O(log n) instead of O(n).
type heightIndex struct {
	n       int
	uniform bool
	rowH    int   // uniform heights only
	heights []int // per-row heights (variable case) for O(1) heightAt in Draw
	fen     []int // 1-indexed Fenwick tree of heights; nil when uniform
	total   int   // total content height in pixels
	hi      int   // highest power of two ≤ n, for the Fenwick binary lift
}

// norm clamps a caller-supplied height to a non-negative value, so a callback
// that returns a bogus negative height degrades to a zero-height row rather
// than corrupting the prefix sums.
func norm(h int) int {
	if h < 0 {
		return 0
	}
	return h
}

// buildIndex scans the n row heights once. If they are all equal it keeps the
// uniform O(1) fast path; otherwise it builds a Fenwick tree for O(log n)
// lookups. The scan is the only O(n) work and happens just at (re)build time,
// never per scroll tick.
func buildIndex(n int, h func(i int) int) *heightIndex {
	idx := &heightIndex{n: n}
	if n <= 0 {
		idx.uniform = true
		return idx
	}
	h0 := norm(h(0))
	uniform := true
	total := h0
	for i := 1; i < n; i++ {
		hi := norm(h(i))
		total += hi
		if hi != h0 {
			uniform = false
		}
	}
	idx.total = total
	if uniform {
		idx.uniform = true
		idx.rowH = h0
		return idx
	}
	heights := make([]int, n)
	fen := make([]int, n+1)
	for i := 0; i < n; i++ {
		hv := norm(h(i))
		heights[i] = hv
		fen[i+1] = hv
	}
	for i := 1; i <= n; i++ {
		if j := i + (i & -i); j <= n {
			fen[j] += fen[i]
		}
	}
	idx.heights = heights
	idx.fen = fen
	p := 1
	for p<<1 <= n {
		p <<= 1
	}
	idx.hi = p
	return idx
}

// prefix returns the cumulative height of rows [0, row) — i.e. the pixel Y at
// which row would start. row is clamped to [0, n].
func (idx *heightIndex) prefix(row int) int {
	if row <= 0 {
		return 0
	}
	if row > idx.n {
		row = idx.n
	}
	if idx.uniform {
		return row * idx.rowH
	}
	sum := 0
	for i := row; i > 0; i -= i & -i {
		sum += idx.fen[i]
	}
	return sum
}

// heightAt returns row i's height, or 0 for an out-of-range index.
func (idx *heightIndex) heightAt(i int) int {
	if i < 0 || i >= idx.n {
		return 0
	}
	if idx.uniform {
		return idx.rowH
	}
	return idx.heights[i]
}

// locate returns the first row whose vertical span contains pixel offset — the
// largest row with prefix(row) ≤ offset. O(1) for uniform heights, O(log n)
// via a Fenwick binary lift otherwise.
func (idx *heightIndex) locate(offset int) int {
	if idx.n == 0 || offset <= 0 {
		return 0
	}
	if offset >= idx.total {
		return idx.n - 1
	}
	if idx.uniform {
		return offset / idx.rowH
	}
	pos, rem := 0, offset
	for k := idx.hi; k > 0; k >>= 1 {
		next := pos + k
		if next <= idx.n && idx.fen[next] <= rem {
			pos = next
			rem -= idx.fen[next]
		}
	}
	return pos
}

// remapMoveTop maps a tracked "top" item index across an mvvm ListMove of the
// item at from to the destination index to (both in mvvm's final-index space:
// remove at from, then insert at to). It keeps a virtualized view's scroll
// anchor pointing at the same logical item after a move.
func remapMoveTop(top, from, to int) int {
	if from == to {
		return top
	}
	if top == from {
		return to
	}
	t := top
	if top > from {
		t--
	}
	if t >= to {
		t++
	}
	return t
}

// ---------------------------------------------------------------------------
// VirtualList
// ---------------------------------------------------------------------------

// VirtualList binds a scrollable vertical list to a live mvvm.ObservableList
// and a per-row draw callback, realising only the rows that intersect the
// viewport. Row heights may be uniform (a constant RowHeight, or nil for
// DefaultRowHeight) or variable (an arbitrary RowHeight function); the
// scroll-offset → first-visible-row lookup is O(1) in the uniform case and
// O(log n) via a Fenwick prefix-sum tree in the variable case. It subscribes
// to the model and holds the scroll anchor stable across inserts / removes
// above the viewport.
type VirtualList[T any] struct {
	toolkit.Base
	// Damager reports the list's own damage (scroll, model changes) to a scene
	// host, so no manual Invalidate is needed.
	toolkit.Damager

	// Model is the live backing collection. Setting it (via the field or
	// NewVirtualList) rewires the subscription on the next operation.
	Model *mvvm.ObservableList[T]
	// RowHeight returns row i's pixel height. A constant function yields the
	// uniform O(1) fast path; a varying one drives the Fenwick index. nil means
	// a uniform DefaultRowHeight.
	//
	// RowHeight is read when the height index is built (a first draw, a model
	// insert, remove, move or reset, or a new Model) and, on a replace of item
	// i, for row i alone: a changed height there rebuilds the index, an
	// unchanged one damages only row i. A RowHeight that also depends on state
	// outside the item (a width, a font, a collapsed flag of another row) is NOT
	// re-read when an item is replaced: after such state changes, call
	// InvalidateHeights.
	RowHeight func(i int) int
	// Render draws one row into rectangle r (its exact on-screen span). It is
	// invoked only for rows currently in the viewport, and what it paints is
	// clipped to r (by a painter that can clip).
	Render func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, item T)

	// ScrollOffset is the pixel offset of the viewport top from the top of the
	// content. Reads clamp it to [0, maxOffset]; prefer ScrollTo / ScrollBy.
	ScrollOffset int

	// CacheKey, when non-nil, turns on per-row RASTER CACHING: each visible row is
	// rendered once into an offscreen tile keyed by CacheKey(i, item) (plus the
	// row's pixel size), and later frames BLIT the tile instead of re-running
	// Render. It is the compositing/layer-cache best practice: an animation
	// elsewhere on screen no longer re-rasterises a feed of unchanged, expensive
	// rows (rounded card frames, laid-out text) every frame.
	//
	// The key MUST change whenever the row's appearance does — its content and any
	// state Render paints (selection, read/dimmed veil) — or a stale tile is
	// shown. Left nil, rows render directly every frame, exactly as before (no
	// behaviour change for an existing consumer).
	//
	// Caching assumes the pixels behind a row are a solid CacheBackground (the
	// common case for a card feed): the tile is filled with it before Render, so a
	// row whose content leaves gaps — a card's rounded corners, a translucent veil
	// — composites over the same colour it would on screen. A non-solid backdrop
	// is not cacheable this way; leave CacheKey nil.
	CacheKey func(i int, item T) string
	// CacheBackground is the solid colour a cached row's tile is filled with
	// before Render. Only consulted when CacheKey is set.
	CacheBackground toolkit.RGBA

	// OnVisibleRow, when set, is called once per frame for every row currently in
	// the viewport, with the row's on-screen rect — before that row is painted and
	// REGARDLESS of the raster cache. It is the seam for per-row work that must
	// still happen every frame even when the paint is served from a cached tile:
	// collecting the text runs a selection spans, reporting a row as seen, arming a
	// lazy load. It must not itself paint (its work is not cached); leave it nil
	// when unused.
	OnVisibleRow func(i int, r toolkit.Rect, item T)

	idx        *heightIndex
	unsub      func()
	subscribed *mvvm.ObservableList[T]
	closed     bool // set by Close: ensure never subscribes again
	// builtFor and builtRev name the model and its Revision the index was built
	// from. Every build stamps them (rebuild), never Close: a Close run by another
	// subscriber in the middle of a change, before onChange folded it in, must not
	// vouch for an index built from the old contents. They are read only once
	// closed: a closed list hears no change, so it compares them on each read and
	// rebuilds only when either moved.
	builtFor *mvvm.ObservableList[T]
	builtRev uint64
	rowCache map[string]cachedRow
	cacheHit map[string]bool
	tileBG   toolkit.RGBA  // CacheBackground the cached tiles were filled with
	seen     listFields[T] // public fields at the last CheckFields (fieldcheck.go)
}

var _ toolkit.Widget = (*VirtualList[int])(nil)

// NewVirtualList builds a VirtualList over model with the given per-row height
// and draw callbacks, wiring the model subscription immediately.
func NewVirtualList[T any](
	model *mvvm.ObservableList[T],
	rowHeight func(i int) int,
	render func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, item T),
) *VirtualList[T] {
	v := &VirtualList[T]{Model: model, RowHeight: rowHeight, Render: render}
	v.ensure()
	return v
}

// modelLen is the backing list length (0 for a nil model).
func (v *VirtualList[T]) modelLen() int {
	if v.Model == nil {
		return 0
	}
	return v.Model.Len()
}

// rowHeightFn is the effective height callback (RowHeight, or a uniform
// DefaultRowHeight when unset).
func (v *VirtualList[T]) rowHeightFn() func(i int) int {
	if v.RowHeight != nil {
		return v.RowHeight
	}
	// DefaultRowHeight is a logical-pixel metric; scale it to device pixels so a
	// HiDPI feed's default rows track the rest of the toolkit's scaled chrome.
	return func(int) int { return toolkit.Scaled(DefaultRowHeight) }
}

// ensure lazily (re)subscribes when Model changes and (re)builds the height
// index when it has been invalidated. Called at the head of every read; a
// no-op — and allocation-free — once the model is subscribed and the index is
// current, which is the steady state a scroll tick runs in.
//
// After Close it never subscribes. A closed list hears no model change, so it
// keeps the model and the model's Revision its index was built from, and
// rebuilds only when Model was reassigned or the model emitted a change since:
// an idle closed list is as cheap, and as allocation-free, as an open one.
func (v *VirtualList[T]) ensure() {
	if v.closed {
		if v.idx == nil || v.Model != v.builtFor || v.modelRev() != v.builtRev {
			v.rebuild()
		}
		return
	}
	if v.Model != v.subscribed {
		if v.unsub != nil {
			v.unsub()
			v.unsub = nil
		}
		v.subscribed = v.Model
		v.idx = nil
		if v.Model != nil {
			v.unsub = v.Model.Subscribe(v.onChange)
		}
	}
	if v.idx == nil {
		v.rebuild()
	}
}

// rebuild builds the height index from the current Model and stamps the model
// and its Revision it was built from, which a closed list compares on each read.
func (v *VirtualList[T]) rebuild() {
	v.idx = buildIndex(v.modelLen(), v.rowHeightFn())
	v.builtFor, v.builtRev = v.Model, v.modelRev()
}

// Close unsubscribes from the model for good: no later call (Draw, ScrollTo,
// SetBounds, or any other after a reassigned Model) subscribes again, so the
// model keeps no reference to the list. A closed list still draws its current
// Model: it rebuilds its height index when the model's Revision moved or Model
// was reassigned, not on every read, and as on an open list InvalidateHeights
// re-reads RowHeight after state other than the model changed. It no longer
// keeps the scroll anchor across a mutation nor reports one as damage; build
// a new VirtualList to listen again. Safe to call more than once.
func (v *VirtualList[T]) Close() {
	v.closed = true
	if v.unsub != nil {
		v.unsub()
		v.unsub = nil
	}
	v.subscribed = nil
}

// modelRev is Model's Revision (0 for a nil model).
func (v *VirtualList[T]) modelRev() uint64 {
	if v.Model == nil {
		return 0
	}
	return v.Model.Revision()
}

// clampOffset clamps off to [0, total-viewportHeight].
func (v *VirtualList[T]) clampOffset(off int) int {
	if off < 0 {
		return 0
	}
	m := v.idx.total - v.Bounds().H
	if m < 0 {
		m = 0
	}
	if off > m {
		return m
	}
	return off
}

// SetBounds positions the list and, with non-empty bounds, clamps the exported
// ScrollOffset to the new viewport, so a host that reads it agrees with Draw.
// Bounds with no area keep the offset (its range is unknowable there). Drawing already
// clamps on every read, so the write-back reports no damage. A VirtualList keeps
// no cached anchor (every model change reads the offset), so a direct write to
// ScrollOffset needs no resync.
func (v *VirtualList[T]) SetBounds(r toolkit.Rect) {
	v.Base.SetBounds(r)
	if r.W > 0 && r.H > 0 {
		v.ensure()
		v.ScrollOffset = v.clampOffset(v.ScrollOffset)
	}
}

// ScrollTo sets the pixel scroll offset, clamped to the valid range.
func (v *VirtualList[T]) ScrollTo(offset int) {
	v.ensure()
	v.setOffset(v.clampOffset(offset))
}

// setOffset stores the scroll offset and reports the damage when it moved.
func (v *VirtualList[T]) setOffset(off int) {
	if off != v.ScrollOffset {
		v.ScrollOffset = off
		v.MarkDirty()
	}
}

// ScrollBy shifts the pixel scroll offset by delta, clamped.
func (v *VirtualList[T]) ScrollBy(delta int) {
	v.ensure()
	v.setOffset(v.clampOffset(v.ScrollOffset + delta))
}

// ScrollByRows shifts the viewport by whole rows (negative scrolls up),
// snapping the offset to the resulting row's top so wheel scrolling advances a
// row at a time regardless of variable heights.
func (v *VirtualList[T]) ScrollByRows(delta int) {
	v.ensure()
	if v.idx.n == 0 {
		return
	}
	first := v.idx.locate(v.clampOffset(v.ScrollOffset))
	nf := first + delta
	if nf < 0 {
		nf = 0
	}
	if nf > v.idx.n {
		nf = v.idx.n
	}
	v.setOffset(v.clampOffset(v.idx.prefix(nf)))
}

// VisibleRange returns the index of the first visible row and the number of
// rows that intersect the viewport (including the partially-visible top and
// bottom rows). It is O(1) for uniform heights and O(log n) otherwise, and
// allocation-free, so it is safe to call every scroll tick; on a closed list
// whose model changed since the last read it first rebuilds the height index
// (see [VirtualList.Close]).
func (v *VirtualList[T]) VisibleRange() (first, count int) {
	v.ensure()
	if v.idx.n == 0 || v.idx.total <= 0 {
		return 0, 0
	}
	h := v.Bounds().H
	if h <= 0 {
		return 0, 0
	}
	off := v.clampOffset(v.ScrollOffset)
	first = v.idx.locate(off)
	last := v.idx.locate(off + h - 1)
	count = last - first + 1
	return first, count
}

// onChange keeps the scroll anchor stable across a model mutation: it locates
// the top visible row + the sub-row remainder BEFORE the index is rebuilt,
// shifts that anchor by the change when it lands at or above the top, rebuilds
// the index against the mutated model, and restores the offset so the same
// content stays on screen (an insert/remove above the viewport does not make
// the visible rows jump). A Reset scrolls back to the top.
func (v *VirtualList[T]) onChange(ev mvvm.ListEvent[T]) {
	if ev.Kind == mvvm.ListReplace && ev.Index >= 0 && ev.Index < v.idx.n && v.idx.n == v.modelLen() &&
		norm(v.rowHeightFn()(ev.Index)) == v.idx.heightAt(ev.Index) {
		// One row's item changed and its height did not, so nothing moved: the index
		// and the offset stay as they are and only that row is repainted. (RowHeight
		// may read the item, so a changed height takes the rebuild path below.)
		// The index moves one Revision on only if it was current just before this
		// event. Each emit bumps Revision by one before notifying, so a change made by
		// another subscriber inside an outer change reaches this list first, with the
		// outer change not folded in yet: dating the index then would let a list
		// closed before the outer event arrives vouch for heights it never read.
		// (If Model was reassigned meanwhile, this event comes from the old model and
		// the comparison is across two lists; MarkRowDirty's ensure then subscribes to
		// the new Model and rebuilds, which stamps afresh.)
		if v.builtRev+1 == v.modelRev() {
			v.builtRev++
		}
		v.MarkRowDirty(ev.Index)
		return
	}
	off := v.clampOffset(v.ScrollOffset)
	top := v.idx.locate(off)
	rem := off - v.idx.prefix(top)
	switch ev.Kind {
	case mvvm.ListInsert:
		if ev.Index <= top {
			top += ev.Count
		}
		if v.modelLen() == ev.Count {
			top, rem = 0, 0 // the list was empty: no row to keep in place
		}
	case mvvm.ListRemove:
		switch {
		case ev.Index+ev.Count <= top:
			top -= ev.Count
		case ev.Index <= top:
			top = ev.Index
			rem = 0
		}
	case mvvm.ListMove:
		top = remapMoveTop(top, ev.Index, ev.To)
	case mvvm.ListReset:
		top = 0
		rem = 0
	}
	v.rebuild()
	v.ScrollOffset = v.clampOffset(v.idx.prefix(top) + rem)
	v.MarkDirty() // rows came, went or moved
}

// InvalidateHeights re-reads RowHeight for every row of the current Model,
// rebuilds the height index, keeps the same top ROW (the offset inside it is
// clamped to the row's new height, and the whole offset to the new content)
// and reports the whole widget as damaged. Call it after state that RowHeight
// reads, other than the item itself, has changed (a width, a font, a
// collapsed flag): a Set that leaves its own row's height alone does not
// re-read the others.
func (v *VirtualList[T]) InvalidateHeights() {
	v.ensure()
	off := v.clampOffset(v.ScrollOffset)
	top := v.idx.locate(off)
	rem := off - v.idx.prefix(top)
	v.rebuild()
	if h := v.idx.prefix(top+1) - v.idx.prefix(top); rem >= h {
		rem = max(h-1, 0) // the row shrank: stay inside it
	}
	v.ScrollOffset = v.clampOffset(v.idx.prefix(top) + rem)
	v.MarkDirty()
}

// RowRect is the rectangle row i occupies in the list's local coordinates
// (origin at the top-left corner of Bounds()), clipped to the viewport. ok is
// false for a row that is not in the model, has no height, or is scrolled out
// of view.
func (v *VirtualList[T]) RowRect(i int) (r toolkit.Rect, ok bool) {
	v.ensure()
	if i < 0 || i >= v.idx.n {
		return toolkit.Rect{}, false
	}
	// The height is read straight from the index (heightAt would answer 0 for
	// a stray row), so the range check above is the only thing that keeps
	// a row past the end from being reported.
	h := v.idx.rowH
	if !v.idx.uniform {
		h = v.idx.heights[i]
	}
	b := v.Bounds()
	r = toolkit.Rect{
		Y: v.idx.prefix(i) - v.clampOffset(v.ScrollOffset),
		W: b.W,
		H: h,
	}
	if r.Y < 0 {
		r.H += r.Y
		r.Y = 0
	}
	if r.Y+r.H > b.H {
		r.H = b.H - r.Y
	}
	if r.W <= 0 || r.H <= 0 {
		return toolkit.Rect{}, false
	}
	return r, true
}

// MarkRowDirty reports that row i must be repainted: call it for each row whose
// Render output changed because of state the host owns (the selected row, the
// hovered row). Only that row's rectangle is damaged; a row outside the
// viewport reports nothing.
func (v *VirtualList[T]) MarkRowDirty(i int) {
	if r, ok := v.RowRect(i); ok {
		v.MarkDirtyRect(r)
	}
}

// renderClipped runs a host's render under a clip of r, the rectangle
// MarkRowDirty and MarkCellDirty report, so that nothing the host paints
// outlives a repaint of its row or cell. A painter that cannot clip runs it
// unclipped.
func renderClipped[T any](
	render func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, item T),
	p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, item T,
) {
	c, ok := p.(painter.Clipper)
	if ok {
		c.PushClip(r)
	}
	render(p, th, r, i, item)
	if ok {
		c.PopClip()
	}
}

// Draw paints only the rows intersecting the viewport, positioning row i at its
// exact content Y minus the scroll offset. When the content overflows the
// bounds it pushes a clip rect (if the painter supports Clipper) so the
// partially-visible trailing (and leading) row is clipped to the viewport edge.
func (v *VirtualList[T]) Draw(p painter.Painter, th *toolkit.Theme) {
	first, count := v.VisibleRange() // runs ensure: one index build per Draw
	r := v.Bounds()
	if r.W <= 0 || r.H <= 0 || v.idx.n == 0 || v.Render == nil {
		return
	}
	off := v.clampOffset(v.ScrollOffset)
	overflow := v.idx.total > r.H

	var clr painter.Clipper
	canClip := false
	if overflow {
		clr, canClip = p.(painter.Clipper)
		if canClip {
			clr.PushClip(r)
		}
	}

	y := r.Y + v.idx.prefix(first) - off
	for k := 0; k < count; k++ {
		i := first + k
		hgt := v.idx.heightAt(i)
		rr := toolkit.Rect{X: r.X, Y: y, W: r.W, H: hgt}
		item := v.Model.At(i)
		if v.OnVisibleRow != nil {
			v.OnVisibleRow(i, rr, item)
		}
		v.drawRow(p, th, rr, i, item)
		y += hgt
	}
	v.sweepCache()

	if overflow && canClip {
		clr.PopClip()
	}
}

// OnEvent handles a wheel EventScroll by scrolling whole rows; every other
// event kind is ignored (the row-content widgets the Render callback draws
// handle their own input).
//
// A Disabled list drops every event, the wheel included.
func (v *VirtualList[T]) OnEvent(ev toolkit.Event) {
	if v.Disabled().Get() {
		return
	}
	if ev.Kind == toolkit.EventScroll {
		v.ScrollByRows(ev.Delta)
	}
}

// A11y reports the list as a list, Disabled while the flag is set. The rows are
// drawn by the Render callback, so they are not nodes of their own.
func (v *VirtualList[T]) A11y() toolkit.A11yInfo {
	return toolkit.A11yInfo{Role: toolkit.RoleList, Disabled: v.Disabled().Get()}
}

// ---------------------------------------------------------------------------
// VirtualGrid — the gengrid analogue
// ---------------------------------------------------------------------------

// VirtualGrid reflows N uniform-sized cells (CellSize) into as many columns as
// the widget width allows and realises only the cells that intersect the
// viewport — the recycled 2-D card / thumbnail grid. It binds to a live
// mvvm.ObservableList and keeps its scroll anchor stable across mutations above
// the viewport, exactly like VirtualList.
type VirtualGrid[T any] struct {
	toolkit.Base
	// Damager reports the grid's own damage to a scene host: a scroll and a model
	// change repaint the viewport, a replaced item repaints its own cell, and
	// MarkCellDirty repaints one cell for state the host keeps (selection, hover),
	// so no manual Invalidate is needed.
	toolkit.Damager

	// Model is the live backing collection.
	Model *mvvm.ObservableList[T]
	// CellSize is every cell's fixed footprint in painter units.
	CellSize toolkit.Size
	// Render draws one cell into rectangle r (its exact on-screen span),
	// invoked only for the cells currently in the viewport; what it paints is
	// clipped to r (by a painter that can clip).
	Render func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, item T)

	// ScrollOffset is the pixel offset of the viewport top from the top of the
	// content. Reads clamp it; prefer ScrollTo / ScrollBy.
	ScrollOffset int

	// anchor is the item index the grid keeps pinned to the top-left of the
	// viewport across model mutations. It is resynced from the offset whenever
	// the user scrolls (or the bounds change) and shifted — not recomputed — on
	// each model change, so a run of small inserts above the viewport
	// accumulates correctly instead of quantising away sub-row shifts.
	anchor int
	// anchorOff and anchorCell are the ScrollOffset and CellSize the anchor was
	// computed from. A host may write either field directly; when they differ
	// the anchor is stale and is resynced before it is consulted.
	anchorOff  int
	anchorCell toolkit.Size

	unsub      func()
	subscribed *mvvm.ObservableList[T]
	closed     bool          // set by Close: ensure never subscribes again
	seen       gridFields[T] // public fields at the last CheckFields (fieldcheck.go)
}

var _ toolkit.Widget = (*VirtualGrid[int])(nil)

// NewVirtualGrid builds a VirtualGrid over model with the given cell size and
// draw callback, wiring the model subscription immediately.
func NewVirtualGrid[T any](
	model *mvvm.ObservableList[T],
	cell toolkit.Size,
	render func(p painter.Painter, th *toolkit.Theme, r toolkit.Rect, i int, item T),
) *VirtualGrid[T] {
	g := &VirtualGrid[T]{Model: model, CellSize: cell, Render: render}
	g.ensure()
	return g
}

// modelLen is the backing list length (0 for a nil model).
func (g *VirtualGrid[T]) modelLen() int {
	if g.Model == nil {
		return 0
	}
	return g.Model.Len()
}

// ensure lazily (re)subscribes when Model changes. The grid needs no prefix-sum
// index (cells are uniform), so this is a no-op — and allocation-free — once
// the model is subscribed. After Close it never subscribes; the grid reads the
// model's length directly, so a closed grid needs nothing rebuilt.
func (g *VirtualGrid[T]) ensure() {
	if g.Model != g.subscribed && !g.closed {
		if g.unsub != nil {
			g.unsub()
			g.unsub = nil
		}
		g.subscribed = g.Model
		if g.Model != nil {
			g.unsub = g.Model.Subscribe(g.onChange)
		}
	}
}

// Close unsubscribes from the model for good: no later call (Draw, ScrollTo,
// ScrollBy, ScrollByRows, SetBounds, CheckFields, or any other after a
// reassigned Model) subscribes again, so the model keeps no reference to the
// grid. A closed grid still draws its current Model but no longer keeps its
// anchor across model changes; build a new VirtualGrid to listen again. Safe
// to call more than once.
func (g *VirtualGrid[T]) Close() {
	g.closed = true
	if g.unsub != nil {
		g.unsub()
		g.unsub = nil
	}
	g.subscribed = nil
}

// cols is how many columns fit across the current width (at least 1 whenever
// there is any width and cell width to work with, 0 when the grid cannot lay
// out at all).
func (g *VirtualGrid[T]) cols() int {
	w := g.Bounds().W
	if g.CellSize.W <= 0 || w <= 0 {
		return 0
	}
	c := w / g.CellSize.W
	if c < 1 {
		c = 1
	}
	return c
}

// contentHeight is the total pixel height of the cell rows of a model of n
// items at the current column count. n is a parameter, not modelLen(), so
// onChange can ask about the length before the change.
func (g *VirtualGrid[T]) contentHeight(n int) int {
	c := g.cols()
	if c <= 0 || g.CellSize.H <= 0 || n == 0 {
		return 0
	}
	rows := (n + c - 1) / c
	return rows * g.CellSize.H
}

// clampOffset clamps off to [0, contentHeight(n)-viewportHeight].
func (g *VirtualGrid[T]) clampOffset(off, n int) int {
	if off < 0 {
		return 0
	}
	m := g.contentHeight(n) - g.Bounds().H
	if m < 0 {
		m = 0
	}
	if off > m {
		return m
	}
	return off
}

// SetBounds positions the grid and resyncs the anchor, since a width change
// reflows the columns (and so changes which item sits at the top-left).
//
// With non-empty bounds the exported ScrollOffset is also clamped, so a host
// that reads it (a hover hit-test) agrees with what Draw and CellRect use. An
// empty grid cannot say what the valid range is (its content height is 0), so
// it keeps the offset: clamping there would lose the position for good. The
// write-back does not change what is drawn (Draw clamps on every read), so it
// reports no damage. A Model assigned since the last call is subscribed here.
func (g *VirtualGrid[T]) SetBounds(r toolkit.Rect) {
	g.ensure()
	g.Base.SetBounds(r)
	if r.W > 0 && r.H > 0 {
		g.ScrollOffset = g.clampOffset(g.ScrollOffset, g.modelLen())
	}
	g.syncAnchor(g.modelLen())
}

// syncAnchor recomputes the anchored top-left item from the current offset,
// for a model of n items. It runs on user-driven scrolls (and bounds changes)
// with n = modelLen(); on a model change the anchor is shifted instead, so
// small mutations accumulate exactly — except after a direct write to
// ScrollOffset or CellSize, which onChange resyncs against the length the
// host's offset was written for, the one before the change.
func (g *VirtualGrid[T]) syncAnchor(n int) {
	g.anchorOff = g.ScrollOffset
	g.anchorCell = g.CellSize
	c := g.cols()
	ch := g.CellSize.H
	if c <= 0 || ch <= 0 {
		g.anchor = 0
		return
	}
	g.anchor = (g.clampOffset(g.ScrollOffset, n) / ch) * c
}

// ScrollTo sets the pixel scroll offset, clamped to the valid range, and
// resyncs the anchor. A Model assigned since the last call is subscribed first,
// so its changes are heard from here on and the old model's are not.
func (g *VirtualGrid[T]) ScrollTo(offset int) {
	g.ensure()
	if off := g.clampOffset(offset, g.modelLen()); off != g.ScrollOffset {
		g.ScrollOffset = off
		g.MarkDirty() // every cell moves with the viewport
	}
	g.syncAnchor(g.modelLen())
}

// CellRect is the rectangle cell i occupies in the grid's local coordinates
// (origin at the top-left corner of Bounds()), clipped to the viewport. ok is
// false for a cell that is not in the model or is scrolled out of view.
func (g *VirtualGrid[T]) CellRect(i int) (r toolkit.Rect, ok bool) {
	c := g.cols()
	if i < 0 || i >= g.modelLen() || c <= 0 || g.CellSize.H <= 0 || g.CellSize.W <= 0 {
		return toolkit.Rect{}, false
	}
	b := g.Bounds()
	r = toolkit.Rect{
		X: (i % c) * g.CellSize.W,
		Y: (i/c)*g.CellSize.H - g.clampOffset(g.ScrollOffset, g.modelLen()),
		W: g.CellSize.W,
		H: g.CellSize.H,
	}
	// r.X is never negative: it is a column index times the cell width.
	if r.Y < 0 {
		r.H += r.Y
		r.Y = 0
	}
	if r.X+r.W > b.W {
		r.W = b.W - r.X
	}
	if r.Y+r.H > b.H {
		r.H = b.H - r.Y
	}
	if r.W <= 0 || r.H <= 0 {
		return toolkit.Rect{}, false
	}
	return r, true
}

// MarkCellDirty reports that cell i must be repainted: call it for each cell
// whose Render output changed because of state the host owns (the selected cell
// and the hovered cell, before and after a move). Only that cell's rectangle is
// damaged; a cell outside the viewport reports nothing.
func (g *VirtualGrid[T]) MarkCellDirty(i int) {
	if r, ok := g.CellRect(i); ok {
		g.MarkDirtyRect(r)
	}
}

// ScrollBy shifts the pixel scroll offset by delta, clamped.
func (g *VirtualGrid[T]) ScrollBy(delta int) {
	g.ScrollTo(g.clampOffset(g.ScrollOffset, g.modelLen()) + delta)
}

// ScrollByRows shifts the viewport by whole cell-rows (negative scrolls up).
func (g *VirtualGrid[T]) ScrollByRows(delta int) {
	if g.CellSize.H <= 0 {
		return
	}
	g.ScrollTo(g.clampOffset(g.ScrollOffset, g.modelLen()) + delta*g.CellSize.H)
}

// VisibleRange returns the index of the first visible cell and the number of
// cells intersecting the viewport (a whole number of rows' worth, clamped to
// the model length). Allocation-free.
func (g *VirtualGrid[T]) VisibleRange() (first, count int) {
	n := g.modelLen()
	c := g.cols()
	ch := g.CellSize.H
	h := g.Bounds().H
	if n == 0 || c <= 0 || ch <= 0 || h <= 0 {
		return 0, 0
	}
	off := g.clampOffset(g.ScrollOffset, g.modelLen())
	firstRow := off / ch
	lastRow := (off + h - 1) / ch
	first = firstRow * c
	last := (lastRow+1)*c - 1
	if last >= n {
		last = n - 1
	}
	count = last - first + 1
	return first, count
}

// onChange keeps the scroll anchor stable across a model mutation by tracking
// the top-left visible cell's item index: it shifts that index by an
// insert/remove at or above it, then restores the offset to the row the same
// item now lands on (preserving the sub-row remainder). A Reset scrolls to the
// top, with or without geometry. When the grid has no usable geometry yet the
// offset of any other change is simply left to be clamped on the next read,
// unless the model is now empty: the item it pointed at is gone, so the grid
// goes back to the top. The Reset is tested by kind, not by length: another
// subscriber may refill the model before this one hears of the Reset.
func (g *VirtualGrid[T]) onChange(ev mvvm.ListEvent[T]) {
	c := g.cols()
	ch := g.CellSize.H
	if ev.Kind == mvvm.ListReset || g.modelLen() == 0 {
		g.anchor, g.ScrollOffset = 0, 0
	}
	if c <= 0 || ch <= 0 {
		return
	}
	if ev.Kind == mvvm.ListReplace {
		// One item changed and nothing moved, so the offset is not touched: the
		// stored anchor is only as fresh as the last ScrollTo/SetBounds, and a host
		// that wrote ScrollOffset or CellSize directly would otherwise see the view
		// jump while only this cell is reported.
		g.MarkCellDirty(ev.Index)
		return
	}
	// The offset describes the model as it was before this change, so it is
	// clamped against that length, not the new one.
	prev := g.modelLen()
	switch ev.Kind {
	case mvvm.ListInsert:
		prev -= ev.Count
	case mvvm.ListRemove:
		prev += ev.Count
	}
	if g.ScrollOffset != g.anchorOff || g.CellSize != g.anchorCell {
		// The host wrote ScrollOffset or CellSize directly: the anchor describes
		// the old view, so rebuild it from the fields before shifting it.
		g.syncAnchor(prev)
	}
	rem := g.clampOffset(g.ScrollOffset, prev) % ch
	a := g.anchor
	switch ev.Kind {
	case mvvm.ListInsert:
		if ev.Index <= a {
			a += ev.Count
		}
		if g.modelLen() == ev.Count {
			a, rem = 0, 0 // the grid was empty: no cell to keep in place
		}
	case mvvm.ListRemove:
		switch {
		case ev.Index+ev.Count <= a:
			a -= ev.Count
		case ev.Index <= a:
			a = ev.Index
			rem = 0
		}
	case mvvm.ListMove:
		a = remapMoveTop(a, ev.Index, ev.To)
	case mvvm.ListReset:
		a = 0
		rem = 0
	}
	g.anchor = a
	g.ScrollOffset = g.clampOffset((a/c)*ch+rem, g.modelLen())
	g.anchorOff = g.ScrollOffset
	g.MarkDirty() // cells came, went or moved
}

// Draw paints only the cells intersecting the viewport, each at its reflowed
// column/row position minus the scroll offset. When the content overflows it
// clips (if the painter supports Clipper) so partially-visible edge rows are
// trimmed to the viewport.
func (g *VirtualGrid[T]) Draw(p painter.Painter, th *toolkit.Theme) {
	g.ensure()
	r := g.Bounds()
	n := g.modelLen()
	c := g.cols()
	ch := g.CellSize.H
	cw := g.CellSize.W
	if r.W <= 0 || r.H <= 0 || n == 0 || c <= 0 || ch <= 0 || cw <= 0 || g.Render == nil {
		return
	}
	off := g.clampOffset(g.ScrollOffset, g.modelLen())
	// A cell wider than the grid also overflows: clip to Bounds so painting and
	// CellRect (clipped to the viewport) cover the same pixels.
	overflow := g.contentHeight(g.modelLen()) > r.H || cw > r.W

	var clr painter.Clipper
	canClip := false
	if overflow {
		clr, canClip = p.(painter.Clipper)
		if canClip {
			clr.PushClip(r)
		}
	}

	first, count := g.VisibleRange()
	for k := 0; k < count; k++ {
		i := first + k
		row := i / c
		col := i % c
		rc := toolkit.Rect{X: r.X + col*cw, Y: r.Y + row*ch - off, W: cw, H: ch}
		renderClipped(g.Render, p, th, rc, i, g.Model.At(i))
	}

	if overflow && canClip {
		clr.PopClip()
	}
}

// OnEvent handles a wheel EventScroll by scrolling whole cell-rows; every other
// event kind is ignored.
//
// A Disabled grid drops every event, the wheel included.
func (g *VirtualGrid[T]) OnEvent(ev toolkit.Event) {
	if g.Disabled().Get() {
		return
	}
	if ev.Kind == toolkit.EventScroll {
		g.ScrollByRows(ev.Delta)
	}
}

// A11y reports the grid as a grid, Disabled while the flag is set.
func (g *VirtualGrid[T]) A11y() toolkit.A11yInfo {
	return toolkit.A11yInfo{Role: toolkit.RoleGrid, Disabled: g.Disabled().Get()}
}

var (
	_ toolkit.Accessible = (*VirtualList[int])(nil)
	_ toolkit.Accessible = (*VirtualGrid[int])(nil)
	_ toolkit.Accessible = (*CardList[int])(nil)
)
