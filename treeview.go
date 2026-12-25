// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
)

// TreeNode is one entry in a TreeView. Children are nested arbitrarily
// deep; Expanded controls whether the children are rendered.
type TreeNode struct {
	Label    string
	Expanded bool
	Children []*TreeNode

	// Anything the host wants to associate with this node (typically a
	// path, an id, or the model object). The toolkit doesn't read it.
	Data any
}

// TreeView renders a hierarchical TreeNode set as indented rows.
// Click on a row's ▶/▼ chevron toggles Expanded; click anywhere
// else on the row selects it + fires OnActivate with the clicked
// node.
//
// Rendering is windowed (virtualized): only the rows that fit inside
// Bounds().H are ever painted, no matter how many nodes are visible in
// the flattened (expand-aware) order. See ScrollRow.
//
// Use for file browsers, settings hierarchies, JSON inspectors,
// outline views.
type TreeView struct {
	Base
	focusState
	// Damager reports the view's own changes to the host: a selection move or a
	// change of the multi-select set damages the rows involved (the whole view
	// past eight), a scroll, an expand/collapse, a removal or a focus change the
	// whole view. A host that edits Root, a node's Label or Children in place
	// must call MarkDirty (or Scene.Invalidate) itself.
	Damager
	Root       *TreeNode
	OnActivate func(node *TreeNode)
	RowHeight  int // default 18

	// RowRenderer, when non-nil, draws each row's CONTENT (right of the
	// chevron) instead of the default node.Label text. contentRect is the
	// row rectangle AFTER the chevron + indent, already inset for the
	// scrollbar gutter; the TreeView still paints the selection background,
	// the chevron, and owns scroll/hit-test/keyboard. selected reports
	// whether the row is the current Selected node (or, in MultiSelect mode,
	// a member of the selection set); ink is the resolved text colour
	// (theme.OnSurface, or theme.Background when selected). This is the
	// rich-row seam: a host can draw an icon/pastille + label + count badge +
	// spinner. The zero value (nil) keeps the original one-line Label render,
	// byte-identical to before this field existed.
	//
	// What the renderer paints is clipped to what a change of its row repaints:
	// the row, chevron and indent included, plus above and below it the room the
	// glyphs of the tree's own font (EffectiveFont) may take outside a line (the
	// whole widget when the font cannot say). A painter that cannot clip does not
	// enforce this.
	RowRenderer func(p painter.Painter, theme *Theme, contentRect Rect, node *TreeNode, selected bool, ink RGBA)

	// rowFont, when set, is the font RowRenderer draws with: that of the widget
	// which owns this tree.
	rowFont func() Font

	// extendTo is the MOVING END of a keyboard range extension (Shift + a
	// movement key), or nil when no extension is in progress. The ANCHOR is
	// Selected and does not move.
	//
	// ⛔ A NODE and not a row index. Expanding or collapsing a subtree
	// renumbers every row below it, so an index kept between key presses would
	// come to name a different node -- and the extension would jump.
	extendTo *TreeNode

	// MultiSelect enables a multi-node selection set on top of the
	// single-node Selected anchor. When false (the default), TreeView
	// behaves exactly as before: only Selected is tracked/painted.
	MultiSelect bool

	// HideRoot omits the Root node's own row and renders its children as the
	// top-level rows (at depth 0), turning the single-rooted tree into a forest.
	// The Root still owns the children (its Expanded flag is ignored — its
	// children are always shown), but it is never itself a visible row, so it is
	// not selectable or hit-testable; a host that wants a "select everything" row
	// makes it the first child instead of the root. Selection, keyboard and
	// hit-testing operate on the visible children exactly as when the root is
	// shown. The zero value (false) keeps the original root-visible behaviour.
	HideRoot bool

	// HideScrollbar suppresses the TreeView's own overflow scrollbar (track +
	// thumb) while keeping every other behaviour — the gutter inset, row-based
	// scrolling, keyboard and hit-testing — unchanged. It is for a host that draws
	// its OWN scrollbar over the tree so every panel in its UI shares one bar
	// style; that host reads ScrollExtent to size and position it. The zero value
	// (false) draws the built-in scrollbar as before.
	HideScrollbar bool

	// selected is the primary (anchor) selection as a shared
	// [mvvm.Observable]: a host binds it (Set / Subscribe / two-way)
	// via the [TreeView.Selected] accessor — there is no settable
	// Selected field. The zero value is nil (no selection).
	selected *mvvm.Observable[*TreeNode]
	// selPrev is the node selected before the latest change, so the subscriber
	// can damage the row the cursor left.
	selPrev *TreeNode

	// scrollRow is the reactive scroll position (top visible row index)
	// as a shared [mvvm.Observable], exposed via [TreeView.ScrollRow].
	// It's clamped on every Draw / OnEvent to [0, max(0,
	// visibleCount-windowRows)]; prefer ScrollTo/ScrollBy for
	// arithmetic on it. When the whole tree fits in Bounds().H it is 0,
	// painting byte-identically to a TreeView with no virtualization.
	scrollRow *mvvm.Observable[int]
	// drawing is true while Draw clamps ScrollRow: that frame already paints the
	// clamped window, so the change must not ask for another one.
	drawing bool

	// selectionSet is the multi-select set. Only consulted when
	// MultiSelect is true. The Selected anchor node is used as the
	// start of a Shift range: it follows plain + Ctrl clicks, but a
	// Shift click (a range extension) never itself becomes the new
	// anchor, so repeated Shift clicks keep extending from the same
	// origin.
	selectionSet map[*TreeNode]bool

	// rows is a transient flat list of (node, depth) pairs computed on
	// every Draw + OnEvent so hit-tests + paint share one definition
	// of "visible".
	rows []treeRow

	// sbDrag tracks an in-progress drag of the vertical scrollbar thumb.
	sbDrag scrollDrag
}

type treeRow struct {
	node  *TreeNode
	depth int
}

// TreeChevronW is the pixel column the chevron lives in.
const TreeChevronW = 14

// TreeIndentW is the per-depth pixel indent.
const TreeIndentW = 16

// TreeIconGap is the pixel gap between a row's optional [TreeTableNode.Icon] and
// its first-column text.
const TreeIconGap = 4

// NewTreeView builds a TreeView rooted at root (which may be nil for
// an empty initial view).
func NewTreeView(root *TreeNode) *TreeView {
	// RowHeight stays 0 ("the default"): rowHeight() resolves that against the
	// scale in force when a row is drawn. Storing scaled(18) here froze the
	// scale of the moment the tree was built, so a window dragged to the other
	// display kept rows of the old display's height.
	t := &TreeView{Root: root}
	t.initSelected()
	t.initScroll()
	return t
}

// initSelected and initScroll create the two observables and wire them to the
// damage sink.
func (t *TreeView) initSelected() {
	t.selected = mvvm.NewObservable[*TreeNode](nil)
	t.selPrev = nil
	t.selected.Subscribe(func(n *TreeNode) {
		// Only the row the cursor left and the row it reached change on screen. A
		// move that scrolls reports the whole view through the scroll observable.
		old := t.selPrev
		t.selPrev = n
		t.markNodeRow(old)
		t.markNodeRow(n)
	})
}

func (t *TreeView) initScroll() {
	t.scrollRow = mvvm.NewObservable(0)
	t.scrollRow.Subscribe(func(int) {
		if !t.drawing {
			t.MarkDirty()
		}
	})
}

// rowRect is the widget-local rectangle Draw fills for flattened row idx, and
// false when that row is not on screen. Callers flatten() first. It mirrors
// Draw: the full width minus the scrollbar gutter while windowed, the last row
// cut at the bottom edge.
func (t *TreeView) rowRect(idx int) (Rect, bool) {
	if t.DamageSink() == nil { // nobody to tell, so no rectangle to compute
		return Rect{}, false
	}
	total := len(t.rows)
	wr := t.windowRows()
	windowed := wr > 0 && total > wr
	start, end := 0, total
	if windowed {
		start = t.clampScrollRow(t.ScrollRow().Get(), total, wr)
		end = start + wr
	}
	if idx < start || idx >= end {
		return Rect{}, false
	}
	b := t.Bounds()
	w := b.W
	if windowed {
		w -= scrollGutter()
	}
	return localRowRect(b, (idx-start)*t.rowHeight(), w, t.rowHeight())
}

// markNodeRow reports the row showing n damaged, when it is on screen.
func (t *TreeView) markNodeRow(n *TreeNode) {
	if n == nil || t.DamageSink() == nil {
		return
	}
	t.flatten()
	if r, ok := t.rowRect(t.rowOf(n)); ok {
		markRowInk(&t.Damager, t.rowInkFont(), r, t.rowHeight(), t.Bounds().H)
	}
}

// snapshotSet is a copy of the multi-select set when the view has a sink to
// report to, and nil (nothing to copy) when it has not.
func (t *TreeView) snapshotSet() map[*TreeNode]bool {
	if t.DamageSink() == nil {
		return nil
	}
	cp := make(map[*TreeNode]bool, len(t.selectionSet))
	for n := range t.selectionSet {
		cp[n] = true
	}
	return cp
}

// markSetDiff reports the rows whose membership in the multi-select set differs
// from before (a snapshotSet), or the whole view when there are many.
func (t *TreeView) markSetDiff(before map[*TreeNode]bool) {
	if t.DamageSink() == nil {
		return
	}
	var changed []*TreeNode
	for n := range before {
		if !t.selectionSet[n] {
			changed = append(changed, n)
		}
	}
	for n := range t.selectionSet {
		if !before[n] {
			changed = append(changed, n)
		}
	}
	if len(changed) > maxRowReports {
		t.MarkDirty()
		return
	}
	for _, n := range changed {
		t.markNodeRow(n)
	}
}

// SetFocused records focus and, when it changed, reports the view damaged (the
// focus ring).
func (t *TreeView) SetFocused(focused bool) {
	if t.focused != focused {
		t.focused = focused
		t.MarkDirty()
	}
}

// Selected is the current single (anchor) selection as a shared
// [mvvm.Observable]: a host binds it (Set / Subscribe / two-way) —
// there is no settable Selected field. A click, an arrow-key move, or
// SetSelection Sets it (notifying subscribers); the zero value is nil.
func (t *TreeView) Selected() *mvvm.Observable[*TreeNode] {
	if t.selected == nil {
		t.initSelected()
	}
	return t.selected
}

// ScrollRow is the reactive index, into the current visible-flattened
// node list, of the top row Draw paints, as a shared [mvvm.Observable].
// It's clamped on every Draw / OnEvent to [0, max(0,
// visibleCount-windowRows)]; prefer ScrollTo/ScrollBy for arithmetic on
// it. When the whole tree fits in Bounds().H it is 0.
func (t *TreeView) ScrollRow() *mvvm.Observable[int] {
	if t.scrollRow == nil {
		t.initScroll()
	}
	return t.scrollRow
}

// flatten populates rows by walking Root in depth-first order +
// skipping the children of any collapsed node.
func (t *TreeView) flatten() {
	t.rows = t.rows[:0]
	if t.Root == nil {
		return
	}
	if t.HideRoot {
		// Forest mode: the root is a hidden container; show its children as the
		// top-level rows (always, regardless of the root's Expanded flag).
		for _, c := range t.Root.Children {
			t.walkTree(c, 0)
		}
		return
	}
	t.walkTree(t.Root, 0)
}

// walkTree recurses into n + its children if Expanded.
func (t *TreeView) walkTree(n *TreeNode, depth int) {
	t.rows = append(t.rows, treeRow{n, depth})
	if !n.Expanded {
		return
	}
	for _, c := range n.Children {
		t.walkTree(c, depth+1)
	}
}

// rowHeight returns the effective per-row pixel height, applying the same "0
// means default" fallback everywhere it's needed, then clamping UP to the
// density minimum hit target via [TouchTarget]. Under [DensityCompact] the
// clamp is a pass-through, so the row is byte-identical to the configured (or
// default scaled-18) height; under [DensityTouch] a short row grows to the
// finger floor (>=44 device px) so both the drawn band and its tap target reach
// it.
func (t *TreeView) rowHeight() int {
	h := t.RowHeight
	if h <= 0 {
		h = scaled(18)
	}
	return TouchTarget(h)
}

// windowRows returns how many full rows fit inside Bounds().H at the
// effective row height. 0 when Bounds().H hasn't been set (or is
// non-positive), which callers treat as "don't virtualize" so a
// TreeView used before SetBounds keeps painting every row.
func (t *TreeView) windowRows() int {
	h := t.Bounds().H
	if h <= 0 {
		return 0
	}
	return h / t.rowHeight()
}

// clampScrollRow confines row to [0, max(0, total-window)], the range
// that always leaves the window full of real rows (or, when the tree
// is shorter than the window, pinned at 0).
func (t *TreeView) clampScrollRow(row, total, window int) int {
	return clampInt(row, 0, max(0, total-window))
}

// ScrollTo sets ScrollRow to row, clamped against the tree's current
// flattened shape + the widget's bounds.
func (t *TreeView) ScrollTo(row int) {
	t.flatten()
	t.ScrollRow().Set(t.clampScrollRow(row, len(t.rows), t.windowRows()))
}

// ScrollBy adjusts ScrollRow by delta, with the same clamping as
// ScrollTo. Negative delta scrolls up.
func (t *TreeView) ScrollBy(delta int) {
	t.ScrollTo(t.ScrollRow().Get() + delta)
}

// scrollToSelected nudges ScrollRow by the minimum amount needed to
// bring Selected back inside the visible window. A nil Selected (no
// selection yet) is a deliberate no-op: without a node to locate
// there's no valid target row, and computing one anyway is exactly
// how a stray -1 "not found" index turns into a negative ScrollRow.
func (t *TreeView) scrollToSelected() {
	sel := t.Selected().Get()
	if sel == nil {
		return
	}
	t.flatten()
	idx := -1
	for i, row := range t.rows {
		if row.node == sel {
			idx = i
			break
		}
	}
	if idx == -1 {
		return
	}
	wr := t.windowRows()
	sr := t.ScrollRow().Get()
	switch {
	case idx < sr:
		sr = idx
	case wr > 0 && idx >= sr+wr:
		sr = idx - wr + 1
	}
	t.ScrollRow().Set(t.clampScrollRow(sr, len(t.rows), wr))
}

// handleKey drives the keyboard roving cursor over the visible flattened
// rows: Arrow Up/Down + Page + Home/End move Selected (auto-scrolling to keep
// it visible); ArrowRight expands a collapsed node or descends into an
// already-expanded one; ArrowLeft collapses an expanded node or moves to the
// parent; Enter / Space activate the cursor node like a click. A disabled
// TreeView, or an empty tree, ignores every key.
func (t *TreeView) handleKey(ev Event) {
	if t.Disabled().Get() {
		return
	}
	t.flatten()
	if len(t.rows) == 0 {
		return
	}
	cur := t.cursorRow()
	// ⌘ is the command modifier on macOS and Ctrl everywhere else; a widget
	// cannot tell which platform it is painting on, so it answers to both.
	cmd := ev.Ctrl || ev.Meta
	switch ev.Code {
	case "Enter", " ", "Space":
		// Ctrl/⌘ + Space toggles the cursor node WITHOUT activating it: the one
		// gesture that adds a single far-apart node from the keyboard.
		// Activating collapses the selection to the cursor, which is the
		// opposite of what this is for.
		if t.MultiSelect && cmd && ev.Code != "Enter" {
			if cur >= 0 {
				t.ToggleSelect(t.rows[cur].node)
			}
			t.extendTo = nil
			return
		}
		t.activateCursor()
		return
	case "ArrowRight":
		t.expandOrDescend(cur)
		return
	case "ArrowLeft":
		t.collapseOrParent(cur)
		return
	case "a", "A":
		if t.MultiSelect && cmd {
			t.SelectAll()
			return
		}
	}
	// ⛔ EVERY key rovingIndex understands extends, not only the arrows. A
	// Shift + movement that fell through to setCursorRow below did not merely
	// fail to extend: in MultiSelect mode setCursorRow calls SetSelection, so it
	// COLLAPSED the whole selection to the cursor node. Measured: a selection of
	// four nodes became one.
	if t.MultiSelect && ev.Shift {
		t.extendSelection(ev.Code)
		return
	}
	if idx, ok := rovingIndex(cur, len(t.rows), t.windowRows(), ev.Code); ok {
		t.setCursorRow(idx)
		t.extendTo = nil
	}
}

// extendSelection answers Shift + a movement key: it moves the extension's
// other end and reselects the range from the anchor to there, scrolling the END
// into view.
//
// ⛔ The movement is computed from extendTo and NOT from the anchor, which does
// not move. Computing it from the anchor would make every Shift-ArrowDown
// extend by exactly one row and the selection would never pass two nodes.
func (t *TreeView) extendSelection(code string) {
	t.flatten()
	anchor := t.Selected().Get()
	// Where to move from: the kept end, else the anchor, else the top.
	//
	// ⛔ rowOf answers -1 both for a nil node and for one that is no longer
	// VISIBLE, and the second is the case that matters: collapsing a subtree
	// hides the end, and an extension that went on using it would describe a
	// range through a node nobody can see.
	from := t.rowOf(t.extendTo)
	if from < 0 {
		from = t.rowOf(anchor)
	}
	if from < 0 {
		from = 0
	}
	// ⛔ Asked BEFORE the anchor is seeded. rovingIndex refuses an empty tree
	// and a key that means no movement, and asking it first is what makes a
	// separate "is the tree empty" guard unnecessary -- a guard that, sitting
	// behind handleKey's own emptiness check, could never be reached or tested.
	next, ok := rovingIndex(from, len(t.rows), t.windowRows(), code)
	if !ok {
		return
	}
	if t.rowOf(anchor) < 0 {
		anchor = t.rows[0].node
		t.Selected().Set(anchor)
	}
	node := t.rows[next].node
	t.extendTo = node
	t.selectRangeOnly(anchor, node)
	t.scrollToRow(next)
}

// selectRangeOnly selects exactly the nodes between a and b, dropping whatever
// else was selected.
//
// ⛔ It exists because [TreeView.SelectRange] accumulates on purpose (see its
// doc), and an extension that accumulates cannot be made smaller: every
// Shift-ArrowUp would describe a range already inside the set and change
// nothing. Shift means "the range from the anchor to here", which is a
// statement about what IS selected and not about what to add.
func (t *TreeView) selectRangeOnly(a, b *TreeNode) {
	before := t.snapshotSet()
	t.selectionSet = nil
	t.selectRange(a, b)
	t.markSetDiff(before)
}

// rowOf is n's index in the visible flattened order, or -1 when it is not
// visible. Callers have already flattened.
func (t *TreeView) rowOf(n *TreeNode) int {
	for i, row := range t.rows {
		if row.node == n {
			return i
		}
	}
	return -1
}

// scrollToRow brings the flattened row idx into the window.
//
// It exists apart from scrollToSelected because a keyboard range extension
// follows its MOVING END, which is deliberately not Selected -- the anchor
// stays put while the other end travels, and scrolling to the anchor would
// leave the node the user is reaching for off screen.
func (t *TreeView) scrollToRow(idx int) {
	wr := t.windowRows()
	sr := t.ScrollRow().Get()
	switch {
	case idx < sr:
		sr = idx
	case wr > 0 && idx >= sr+wr:
		sr = idx - wr + 1
	}
	t.ScrollRow().Set(t.clampScrollRow(sr, len(t.rows), wr))
}

// SelectAll selects every VISIBLE node, leaving the anchor where it is.
//
// ⛔ Visible, not every node in the tree. A collapsed subtree is not something
// the person can see, and a verb that then acted on "everything selected" would
// act on nodes they were never shown -- which for a delete is the difference
// between what they meant and what they lose. It is the same rule SelectRange
// follows.
//
// It is exported because the keyboard is not the only way the gesture arrives:
// a native host routes a command chord (Ctrl/⌘ + A) to its own shortcut sink
// rather than to the key path, so a host wiring an Edit ▸ Select All menu item
// needs to ask for it directly.
func (t *TreeView) SelectAll() {
	before := t.snapshotSet()
	t.flatten()
	t.selectionSet = make(map[*TreeNode]bool, len(t.rows))
	for _, row := range t.rows {
		t.selectionSet[row.node] = true
	}
	t.extendTo = nil
	t.markSetDiff(before)
}

// cursorRow returns the flattened-row index of Selected, or -1 when nothing is
// selected or Selected is not currently visible. Callers flatten() first.
func (t *TreeView) cursorRow() int {
	sel := t.Selected().Get()
	if sel == nil {
		return -1
	}
	for i, row := range t.rows {
		if row.node == sel {
			return i
		}
	}
	return -1
}

// setCursorRow moves the cursor to flattened row idx, mirroring a plain click:
// in MultiSelect mode the node becomes the sole selection, then the view
// scrolls to keep it visible. Callers pass an in-range idx.
func (t *TreeView) setCursorRow(idx int) {
	node := t.rows[idx].node
	t.Selected().Set(node)
	if t.MultiSelect {
		t.SetSelection(node)
	}
	t.scrollToSelected()
}

// activateCursor fires the same selection + OnActivate a click on the cursor
// node would. A nil Selected (nothing under the cursor) is a no-op, and a nil
// OnActivate is safe.
func (t *TreeView) activateCursor() {
	sel := t.Selected().Get()
	if sel == nil {
		return
	}
	if t.MultiSelect {
		t.SetSelection(sel)
	}
	if t.OnActivate != nil {
		t.OnActivate(sel)
	}
}

// expandOrDescend implements ArrowRight: on a collapsed parent it expands the
// node (reusing the same Expanded toggle a chevron click drives); on an
// already-expanded parent it descends to the first child (the next flattened
// row); on a leaf it does nothing. With no cursor yet it selects the first
// row so the tree becomes navigable.
func (t *TreeView) expandOrDescend(cur int) {
	if cur < 0 {
		t.setCursorRow(0)
		return
	}
	node := t.rows[cur].node
	if len(node.Children) == 0 {
		return
	}
	if !node.Expanded {
		node.Expanded = true
		t.MarkDirty()
		t.flatten()
		t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), t.windowRows()))
		return
	}
	// The node is expanded and has children, so its first child is the very
	// next flattened row -- descend onto it.
	t.setCursorRow(cur + 1)
}

// collapseOrParent implements ArrowLeft: on an expanded parent it collapses the
// node; otherwise it moves the cursor to the parent -- the nearest preceding
// row at a shallower depth. A cursor at the top level with nothing to collapse
// simply stays put. With no cursor yet it does nothing.
func (t *TreeView) collapseOrParent(cur int) {
	if cur < 0 {
		return
	}
	node := t.rows[cur].node
	if len(node.Children) > 0 && node.Expanded {
		node.Expanded = false
		t.MarkDirty()
		t.flatten()
		t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), t.windowRows()))
		return
	}
	depth := t.rows[cur].depth
	for i := cur - 1; i >= 0; i-- {
		if t.rows[i].depth < depth {
			t.setCursorRow(i)
			return
		}
	}
}

// IsSelected reports whether n is part of the multi-select set. It
// only reflects MultiSelect state; when MultiSelect is false it
// always returns false (single-select uses Selected directly).
func (t *TreeView) IsSelected(n *TreeNode) bool {
	return t.selectionSet != nil && t.selectionSet[n]
}

// SelectedNodes returns the multi-selected nodes in visible
// (pre-order, expanded-aware) traversal order. Empty when
// MultiSelect is false or nothing is selected.
func (t *TreeView) SelectedNodes() []*TreeNode {
	if len(t.selectionSet) == 0 {
		return nil
	}
	t.flatten()
	out := make([]*TreeNode, 0, len(t.selectionSet))
	for _, row := range t.rows {
		if t.selectionSet[row.node] {
			out = append(out, row.node)
		}
	}
	return out
}

// SetSelection replaces the multi-select set with nodes. The last
// node (if any) becomes the anchor (Selected).
func (t *TreeView) SetSelection(nodes ...*TreeNode) {
	before := t.snapshotSet()
	t.selectionSet = make(map[*TreeNode]bool, len(nodes))
	for _, n := range nodes {
		t.selectionSet[n] = true
	}
	t.markSetDiff(before)
	if len(nodes) > 0 {
		t.Selected().Set(nodes[len(nodes)-1])
	}
}

// ClearSelection empties the multi-select set. Selected (the anchor)
// is left untouched.
func (t *TreeView) ClearSelection() {
	before := t.snapshotSet()
	t.selectionSet = nil
	t.markSetDiff(before)
}

// ToggleSelect flips n's membership in the multi-select set.
func (t *TreeView) ToggleSelect(n *TreeNode) {
	if n == nil {
		return
	}
	if t.selectionSet == nil {
		t.selectionSet = make(map[*TreeNode]bool)
	}
	if t.selectionSet[n] {
		delete(t.selectionSet, n)
	} else {
		t.selectionSet[n] = true
	}
	t.markNodeRow(n)
}

// SelectRange selects every node between a + b (inclusive) over the
// currently-visible flattened node order (collapsed subtrees are
// excluded, matching what the user can actually see). If either node
// isn't currently visible, SelectRange is a no-op.
//
// ⛔ It ADDS to the selection set rather than replacing it -- unlike
// [ListBox.SelectRange] and [Table.SelectRowRange], whose docs say they
// replace. That difference is deliberate here and asserted by
// TestTreeViewSelectRangeAccumulatesAcrossCalls, so it is left alone. The
// consequence, measured, is that a RANGE cannot shrink through this method: a
// click on "a" then a Shift-click on "c" gives {a, b, b1, c}, and a Shift-click
// back on "b" gives {a, b, b1, c} again, because the range now being described
// is a subset of what is already there. The keyboard extension therefore uses
// selectRangeOnly instead of changing this.
func (t *TreeView) SelectRange(a, b *TreeNode) {
	before := t.snapshotSet()
	t.selectRange(a, b)
	t.markSetDiff(before)
}

// selectRange is SelectRange without the damage report.
func (t *TreeView) selectRange(a, b *TreeNode) {
	t.flatten()
	ai, bi := -1, -1
	for i, row := range t.rows {
		if row.node == a {
			ai = i
		}
		if row.node == b {
			bi = i
		}
	}
	if ai == -1 || bi == -1 {
		return
	}
	if ai > bi {
		ai, bi = bi, ai
	}
	if t.selectionSet == nil {
		t.selectionSet = make(map[*TreeNode]bool)
	}
	for i := ai; i <= bi; i++ {
		t.selectionSet[t.rows[i].node] = true
	}
}

// Draw paints the rows in the current scroll window: flattened nodes
// [ScrollRow, ScrollRow+windowRows). When the whole tree fits inside
// Bounds().H, that window covers every row + ScrollRow clamps to 0, so
// painting is byte-identical to an unvirtualized TreeView. When it
// doesn't fit, a right-edge scrollbar track+thumb is painted too.
func (t *TreeView) Draw(p painter.Painter, theme *Theme) {
	t.flatten()
	r := t.Bounds()
	rh := t.rowHeight()
	total := len(t.rows)
	wr := t.windowRows()
	windowed := wr > 0 && total > wr
	scroll := t.clampScrollRow(t.ScrollRow().Get(), total, wr)
	t.drawing = true
	t.ScrollRow().Set(scroll)
	t.drawing = false

	rowW := r.W
	if windowed {
		rowW = r.W - scrollGutter()
	}
	start, end := 0, total
	if windowed {
		start = scroll
		end = start + wr
	}

	// Only clip when actually windowing: an unclipped Draw (the whole
	// tree fits) must stay byte-identical to a pre-virtualization
	// TreeView, including for rows whose label overflows Bounds().W —
	// today that's drawn, not clipped, and this must not change it.
	var clr painter.Clipper
	if windowed {
		if c, ok := p.(painter.Clipper); ok {
			clr = c
			clr.PushClip(Rect{X: r.X, Y: r.Y, W: rowW, H: r.H})
		}
	}
	for i := start; i < end; i++ {
		row := t.rows[i]
		y := r.Y + (i-start)*rh
		bg := theme.Surface
		ink := theme.OnSurface
		isSel := row.node == t.Selected().Get()
		if t.MultiSelect {
			isSel = t.IsSelected(row.node)
		}
		if isSel {
			bg = theme.Accent
			ink = accentInk(theme)
		}
		fillRect(p, r.X, y, rowW, rh, bg)
		indent := r.X + row.depth*scaled(TreeIndentW)
		// Chevron if the node has children: ▶ collapsed, ▼ expanded.
		// The wide base sits away from the pointing direction: for ▼
		// the widest row is at the top (y = cy-1) narrowing to the tip
		// at the bottom (y = cy+2); for ▶ the tallest column is on
		// the left (x = cx-1) narrowing to the tip on the right (x =
		// cx+2).
		if len(row.node.Children) > 0 {
			cx := indent + scaled(4)
			cy := y + rh/2
			if row.node.Expanded {
				for q := 0; q < 4; q++ {
					fillRect(p, cx-q, cy+2-q, 1+2*q, 1, ink)
				}
			} else {
				for q := 0; q < 4; q++ {
					fillRect(p, cx+2-q, cy-q, 1, 1+2*q, ink)
				}
			}
		}
		if t.RowRenderer != nil {
			// Rich-row seam: hand the host the content rect right of the
			// chevron + indent, bounded by the (gutter-inset) row width.
			contentX := indent + scaled(TreeChevronW)
			contentW := r.X + rowW - contentX
			if contentW < 0 {
				contentW = 0
			}
			hc, canClip := p.(painter.Clipper)
			if canClip {
				hc.PushClip(hostRowClip(t.rowInkFont(), Rect{X: r.X, Y: y, W: rowW, H: rh}, r))
			}
			t.RowRenderer(p, theme, Rect{X: contentX, Y: y, W: contentW, H: rh}, row.node, isSel, ink)
			if canClip {
				hc.PopClip()
			}
		} else {
			textY := y + (rh-t.glyphHeight())/2
			t.drawText(p, indent+scaled(TreeChevronW), textY, row.node.Label, ink)
		}
	}
	if clr != nil {
		clr.PopClip()
	}
	if windowed && !t.HideScrollbar {
		t.drawScrollbar(p, theme, r)
	}
	t.drawFocusRing(p, theme, r)
}

// ScrollExtent reports the tree's vertical scroll state in ROW units: the clamped
// index of the first visible row, how many whole rows fit the window, and the
// total visible (expand-aware) row count. shown is false when the tree fits its
// window and no scrollbar is warranted. A host that suppresses the built-in bar
// (HideScrollbar) and draws its own reads this to size and position a matching
// one.
func (t *TreeView) ScrollExtent() (offset, window, total int, shown bool) {
	t.flatten()
	total = len(t.rows)
	window = t.windowRows()
	if window <= 0 || total <= window {
		return 0, window, total, false
	}
	return t.clampScrollRow(t.ScrollRow().Get(), total, window), window, total, true
}

// scrollbarGeom returns the vertical scrollbar's widget-local geometry and
// whether it is live (the flattened list overflows the window). It is the single
// definition of the track + thumb shared by drawScrollbar and OnEvent, using the
// same viewport/content proportion math ScrollView uses, driven by ScrollRow.
func (t *TreeView) scrollbarGeom() (sbGeom, bool) {
	r := t.Bounds()
	t.flatten()
	total := len(t.rows)
	wr := t.windowRows()
	if wr <= 0 || total <= wr {
		return sbGeom{}, false
	}
	thumbH := r.H * wr / total
	if thumbH < scaled(8) {
		thumbH = scaled(8)
	}
	maxScroll := total - wr // > 0 here (total > wr)
	scroll := t.clampScrollRow(t.ScrollRow().Get(), total, wr)
	return sbGeom{
		cross0:     r.W - scrollbarTrack(),
		crossW:     scrollbarTrack(),
		trackStart: 0,
		trackLen:   r.H,
		thumbStart: scroll * (r.H - thumbH) / maxScroll,
		thumbLen:   thumbH,
		travelNum:  r.H - thumbH,
		travelDen:  maxScroll,
		maxScroll:  maxScroll,
	}, true
}

// drawScrollbar paints the right-edge track + thumb from scrollbarGeom. Only
// called when the flattened list overflows the window.
func (t *TreeView) drawScrollbar(p painter.Painter, theme *Theme, r Rect) {
	// The caller only invokes this while windowed, which is exactly when
	// scrollbarGeom reports live, so the ok flag is always true here.
	g, _ := t.scrollbarGeom()
	track := scrollbarTrack()
	paintScrollTrack(p, theme, r.X+g.cross0, r.Y+g.trackStart, track, g.trackLen)
	paintScrollThumb(p, theme, r.X+g.cross0, r.Y+g.thumbStart, track, g.thumbLen)
}

// RowContentWidth returns the pixel width RowRenderer's contentRect gets for a
// row at the given depth: the widget width, minus the scrollbar gutter when the
// tree currently overflows its window, minus the chevron column and this depth's
// indent. It uses the same windowing decision Draw does, so a host can lay out
// (measure/elide) rich content before painting. Never negative (clamped to 0).
func (t *TreeView) RowContentWidth(depth int) int {
	r := t.Bounds()
	t.flatten()
	rowW := r.W
	if wr := t.windowRows(); wr > 0 && len(t.rows) > wr {
		rowW -= scrollGutter()
	}
	w := rowW - depth*scaled(TreeIndentW) - scaled(TreeChevronW)
	if w < 0 {
		w = 0
	}
	return w
}

// NodeAt returns the TreeNode at widget-local (x, y) in the current
// visible-flattened, scrolled layout, or nil for empty space below the last
// row. It does not mutate ScrollRow (unlike OnEvent). Exposed so a host can
// hit-test a right-click and build a context menu for that node.
func (t *TreeView) NodeAt(x, y int) *TreeNode {
	if y < 0 {
		return nil
	}
	t.flatten()
	rh := t.rowHeight()
	total := len(t.rows)
	wr := t.windowRows()
	localIdx := y / rh
	if wr > 0 && total > wr && localIdx >= wr {
		return nil
	}
	idx := localIdx + t.clampScrollRow(t.ScrollRow().Get(), total, wr)
	if idx < 0 || idx >= total {
		return nil
	}
	return t.rows[idx].node
}

// Remove detaches node n from the tree, removing it from its parent's Children.
// It returns true when n was found and removed; false for a nil node, an empty
// tree, or an attempt to remove the Root (which has no parent). Exposed so a
// host can implement a "delete node" menu action without threading parent
// pointers (TreeNode has none).
func (t *TreeView) Remove(n *TreeNode) bool {
	if n == nil || t.Root == nil || n == t.Root {
		return false
	}
	if removeTreeChild(t.Root, n) {
		t.MarkDirty()
		return true
	}
	return false
}

// removeTreeChild removes target from parent's subtree (depth-first), returning
// whether it was found.
func removeTreeChild(parent, target *TreeNode) bool {
	for i, c := range parent.Children {
		if c == target {
			parent.Children = append(parent.Children[:i], parent.Children[i+1:]...)
			return true
		}
		if removeTreeChild(c, target) {
			return true
		}
	}
	return false
}

// OnEvent: a click on the chevron toggles Expanded; a click anywhere
// else on the row selects the node + fires OnActivate. Y is mapped
// through ScrollRow back to the flattened index it targets.
func (t *TreeView) OnEvent(ev Event) {
	switch ev.Kind {
	case EventScroll:
		// Native wheel scroll: shift the visible row window by Delta rows
		// (ScrollBy clamps at top + bottom).
		t.ScrollBy(ev.Delta)
		return
	case EventKeyDown:
		// Arrow / Page / Home / End move the selection cursor (Selected) over
		// the visible flattened rows, auto-scrolling to keep it visible;
		// Right expands / descends, Left collapses / moves to the parent;
		// Enter / Space activate the cursor node like a click.
		t.handleKey(ev)
		return
	case EventClick:
		// A press on the scrollbar grabs its thumb (or pages the track); it
		// must not also select a row, so consume it here.
		if g, ok := t.scrollbarGeom(); t.sbDrag.press(g, ok, ev, t.windowRows(), t.ScrollBy) {
			return
		}
		// fall through to the click handling below.
	case EventMouseDrag:
		g, ok := t.scrollbarGeom()
		t.sbDrag.drag(g, ok, ev, t.ScrollTo)
		return
	case EventMouseUp:
		t.sbDrag.release()
		return
	default:
		return
	}
	t.flatten()
	rh := t.rowHeight()
	total := len(t.rows)
	wr := t.windowRows()
	windowed := wr > 0 && total > wr
	scroll := t.clampScrollRow(t.ScrollRow().Get(), total, wr)
	t.ScrollRow().Set(scroll)
	if ev.Y < 0 {
		return
	}
	localIdx := ev.Y / rh
	if windowed && localIdx >= wr {
		// Below the last painted row (only possible when Bounds().H
		// isn't an exact multiple of rh): nothing was drawn there.
		return
	}
	idx := localIdx + scroll
	if idx >= total {
		return
	}
	row := t.rows[idx]
	chevronX := row.depth*scaled(TreeIndentW) + scaled(4)
	if ev.X >= chevronX-scaled(3) && ev.X < chevronX+scaled(8) && len(row.node.Children) > 0 {
		row.node.Expanded = !row.node.Expanded
		t.MarkDirty()
		// Toggling a subtree can shrink (collapse) or grow (expand) the
		// visible row count out from under ScrollRow: re-flatten +
		// re-clamp so it never points past the new end of the list.
		t.flatten()
		t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), t.windowRows()))
		return
	}
	if t.MultiSelect {
		switch {
		case ev.Shift && t.Selected().Get() != nil:
			t.SelectRange(t.Selected().Get(), row.node)
			// The mouse just placed the moving end: a Shift-arrow after a
			// Shift-click continues from the clicked node, not from the anchor.
			t.extendTo = row.node
		case ev.Ctrl, ev.Meta:
			// ⛔ Command as well as Ctrl. On macOS Ctrl-click IS the secondary
			// click -- it opens a context menu -- so it cannot also mean "add
			// this node", and a ⌘-click fell through to the default branch and
			// acted as a plain click: there was no way to add a node with a Mac
			// mouse.
			t.ToggleSelect(row.node)
			t.Selected().Set(row.node)
			t.extendTo = nil
		default:
			t.SetSelection(row.node)
			t.extendTo = nil
		}
	} else {
		t.Selected().Set(row.node)
	}
	if t.OnActivate != nil {
		t.OnActivate(row.node)
	}
}
