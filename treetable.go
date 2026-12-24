// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
)

// TreeTableColumn is one column definition for a TreeTable header — the
// same shape as TableColumn (title + optional fixed pixel Width + Align),
// reused here so a host that already knows Table's column model doesn't
// have to learn a second one.
type TreeTableColumn struct {
	Title string
	Width int // pixels; 0 = auto (equal share of remaining space)
	Align Align
}

// TreeTableNode is one row of a TreeTable. Cells[0] is rendered in the
// first (tree) column, indented by the node's depth and prefixed with a
// disclosure glyph when it has Children; Cells[1:] render as plain,
// column-aligned text in the remaining columns exactly like a Table row.
// A node shorter than len(Columns) renders blank trailing cells, mirroring
// Table.Rows' own "short row" tolerance.
type TreeTableNode struct {
	Cells    []string
	Children []*TreeTableNode
	Expanded bool

	// CellInk is an optional per-column text-ink override, parallel to Cells:
	// column j is painted with CellInk[j] when that index is present and opaque
	// (A != 0), and inherits the row's default ink otherwise (a shorter slice, a
	// zero-value entry). It lets a host tint individual cells without a custom
	// row renderer — a git-status badge column (green "clean", amber "modified",
	// red "deleted"), a severity column in a log grid, a diff +/- column. The
	// disclosure chevron always keeps the row ink; only the cell TEXT is tinted.
	// A selected row ignores CellInk and paints every cell in the selection ink,
	// so the accent-background highlight stays legible.
	CellInk []RGBA

	// Icon, when set, paints a small glyph in the first (tree) column just before
	// Cells[0]'s text — a file-type or folder icon in a file tree. It is called
	// with a square box sized to the row's glyph height and the cell's resolved
	// ink; a drawer that bakes in its own colour (e.g. a DrawIcon* func closed
	// over a fixed ink) may ignore the ink it is passed. The text shifts right by
	// the icon's width, so a row with an icon and one without keep the same
	// chevron and indent. nil draws nothing and leaves the text where it was.
	Icon func(p painter.Painter, r Rect, ink RGBA)
}

// TreeTable renders a Table-shaped grid whose body rows form a TREE: a
// fixed header row of column titles sits above body rows built from the
// visible (expand-aware) flattening of Root, exactly like TreeView flattens
// its single Root node. The first column carries the tree structure
// (indentation + a ▸/▾ disclosure glyph); the rest are plain cells.
//
// Rendering is windowed (virtualized) the same way TreeView is: only the
// rows that fit inside Bounds().H (below the header) are ever painted, no
// matter how many nodes are visible in the flattened order. See ScrollRow.
//
// Use for file managers, outline-grids, or anything that's "a Table, but
// the rows nest".
type TreeTable struct {
	Base
	focusState
	// Damager reports the table's own changes to the host: a selection move
	// damages the two rows involved, a scroll, an expand/collapse, a removal or a
	// focus change the whole widget. A host that edits Root, Columns or a node's
	// cells in place must call MarkDirty (or Scene.Invalidate) itself.
	Damager
	// Columns are the header cells. A zero Width means "auto" — the
	// column claims an equal share of whatever pixel budget is left
	// after the fixed-Width columns, same rule as Table.Columns.
	Columns []TreeTableColumn
	// Root holds the top-level nodes (a forest, not a single root, so a
	// host can list multiple top-level entries without a synthetic
	// invisible parent).
	Root []*TreeTableNode

	// selected / scrollRow are the widget's reactive state, MVVM-only:
	// the highlighted node and the top scroll row live in unexported
	// Observables exposed via [TreeTable.Selected] / [TreeTable.ScrollRow].
	// There is no settable Selected / ScrollRow field.
	selected  *mvvm.Observable[*TreeTableNode]
	scrollRow *mvvm.Observable[int]
	// drawing is true while Draw clamps ScrollRow: that frame already paints the
	// clamped window, so the change must not ask for another one.
	drawing bool
	// selPrev is the node selected before the latest change, so the subscriber
	// can damage the row the cursor left.
	selPrev *TreeTableNode

	// rows is a transient flat list of (node, depth) pairs computed on
	// every Draw + OnEvent so hit-tests + paint share one definition of
	// "visible", exactly like TreeView.rows.
	rows []treeTableRow

	// sbDrag tracks an in-progress drag of the vertical scrollbar thumb.
	sbDrag scrollDrag
}

type treeTableRow struct {
	node  *TreeTableNode
	depth int
}

// TreeTableHeaderHeight is the pixel height of the header row.
const TreeTableHeaderHeight = 24

// TreeTableRowHeight is the pixel height of one body row.
const TreeTableRowHeight = 22

// Selected is the highlighted node as a shared [mvvm.Observable]: a host binds
// it (Set / Subscribe / two-way) — there is no settable Selected field. A row
// click or a keyboard cursor move Sets it (nil for no selection); subscribers
// are notified on change. The node is painted with Theme.Accent when it is a
// currently-visible row.
func (t *TreeTable) Selected() *mvvm.Observable[*TreeTableNode] {
	if t.selected == nil {
		t.initSelected()
	}
	return t.selected
}

// initSelected and initScroll create the two observables and wire them to the
// damage sink.
func (t *TreeTable) initSelected() {
	t.selected = mvvm.NewObservable[*TreeTableNode](nil)
	t.selPrev = nil
	t.selected.Subscribe(func(n *TreeTableNode) {
		// Only the row the cursor left and the row it reached change on screen. A
		// move that scrolls reports the whole widget through the scroll observable.
		old := t.selPrev
		t.selPrev = n
		t.markNodeRow(old)
		t.markNodeRow(n)
	})
}

func (t *TreeTable) initScroll() {
	t.scrollRow = mvvm.NewObservable(0)
	t.scrollRow.Subscribe(func(int) {
		if !t.drawing {
			t.MarkDirty()
		}
	})
}

// rowRect is the widget-local rectangle Draw fills for flattened row idx, and
// false when that row is not on screen. Callers flatten() first. It mirrors
// Draw: below the header, the body width minus the scrollbar track while
// windowed, the last row cut at the bottom edge.
func (t *TreeTable) rowRect(idx int) (Rect, bool) {
	if t.DamageSink() == nil { // nobody to tell, so no rectangle to compute
		return Rect{}, false
	}
	total := len(t.rows)
	wr := t.bodyVisibleRows()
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
		w -= scrollbarTrack()
	}
	return localRowRect(b, scaled(TreeTableHeaderHeight)+(idx-start)*t.rowH(), w, t.rowH())
}

// markNodeRow reports the row showing n damaged, when it is on screen.
func (t *TreeTable) markNodeRow(n *TreeTableNode) {
	if n == nil || t.DamageSink() == nil {
		return
	}
	t.flatten()
	for i, row := range t.rows {
		if row.node == n {
			if r, ok := t.rowRect(i); ok {
				markRowInk(&t.Damager, t.EffectiveFont(), r, t.rowH(), t.Bounds().H)
			}
			return
		}
	}
}

// SetFocused records focus and, when it changed, reports the table damaged (the
// focus ring).
func (t *TreeTable) SetFocused(focused bool) {
	if t.focused != focused {
		t.focused = focused
		t.MarkDirty()
	}
}

// ScrollRow is the index, into the current visible-flattened node list, of the
// top row Draw paints, as a shared [mvvm.Observable]. It's clamped on every Draw
// / OnEvent to [0, max(0, visibleCount-windowRows)], so it's always safe to Set
// directly; prefer ScrollTo/ScrollBy for arithmetic on it. When the whole tree
// fits in Bounds().H, ScrollRow==0 paints every row.
func (t *TreeTable) ScrollRow() *mvvm.Observable[int] {
	if t.scrollRow == nil {
		t.initScroll()
	}
	return t.scrollRow
}

// NewTreeTable builds a TreeTable with the given columns + forest of root
// nodes.
func NewTreeTable(cols []TreeTableColumn, root []*TreeTableNode) *TreeTable {
	t := &TreeTable{Columns: cols, Root: root}
	t.initSelected()
	t.initScroll()
	return t
}

// rowH is the effective body-row pixel height used for every body layout and
// hit-test: the HiDPI-scaled [TreeTableRowHeight] clamped UP to the density
// minimum hit target via [TouchTarget]. Under [DensityCompact] the clamp is a
// pass-through, so it equals scaled(TreeTableRowHeight); under [DensityTouch] a
// short body row grows to the finger floor (>=44 device px) so both the drawn
// band and its tap target reach it. The header row is a non-interactive band
// and keeps its plain scaled(TreeTableHeaderHeight).
func (t *TreeTable) rowH() int { return TouchTarget(scaled(TreeTableRowHeight)) }

// flatten populates rows by walking every tree in Root in depth-first
// order + skipping the children of any collapsed node — the forest
// analogue of TreeView.flatten.
func (t *TreeTable) flatten() {
	t.rows = t.rows[:0]
	for _, n := range t.Root {
		t.walk(n, 0)
	}
}

// walk recurses into n + its children if Expanded.
func (t *TreeTable) walk(n *TreeTableNode, depth int) {
	t.rows = append(t.rows, treeTableRow{n, depth})
	if !n.Expanded {
		return
	}
	for _, c := range n.Children {
		t.walk(c, depth+1)
	}
}

// bodyVisibleRows returns how many full body rows fit below the header at
// Bounds().H, the tree-table analogue of Table.bodyVisibleRows — except,
// like TreeView.windowRows, it rounds DOWN (no partial row is ever
// painted), so no per-row clip is needed to keep a partial row from
// spilling past Bounds(). 0 means "don't virtualize" (Bounds().H not yet
// set), so a TreeTable used before SetBounds paints every row.
func (t *TreeTable) bodyVisibleRows() int {
	h := t.Bounds().H - scaled(TreeTableHeaderHeight)
	if h <= 0 {
		return 0
	}
	return h / t.rowH()
}

// clampScrollRow confines row to [0, max(0, total-window)], the range
// that always leaves the window full of real rows (or, when the tree is
// shorter than the window, pinned at 0) — identical to TreeView's helper.
func (t *TreeTable) clampScrollRow(row, total, window int) int {
	return clampInt(row, 0, max(0, total-window))
}

// ScrollTo sets ScrollRow to row, clamped against the tree's current
// flattened shape + the widget's bounds.
func (t *TreeTable) ScrollTo(row int) {
	t.flatten()
	t.ScrollRow().Set(t.clampScrollRow(row, len(t.rows), t.bodyVisibleRows()))
}

// ScrollBy adjusts ScrollRow by delta, with the same clamping as ScrollTo.
// Negative delta scrolls up.
func (t *TreeTable) ScrollBy(delta int) {
	t.ScrollTo(t.ScrollRow().Get() + delta)
}

// scrollToSelected nudges ScrollRow by the minimum amount needed to bring
// Selected back inside the visible window. A nil Selected (no selection
// yet) is a deliberate no-op — mirrors TreeView.scrollToSelected exactly,
// including the "Selected isn't currently visible" no-op (idx==-1).
func (t *TreeTable) scrollToSelected() {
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
	wr := t.bodyVisibleRows()
	sr := t.ScrollRow().Get()
	switch {
	case idx < sr:
		t.ScrollRow().Set(idx)
	case wr > 0 && idx >= sr+wr:
		t.ScrollRow().Set(idx - wr + 1)
	}
	t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), wr))
}

// handleKey drives the keyboard roving cursor over the visible flattened
// rows: Arrow Up/Down + Page + Home/End move Selected (auto-scrolling to keep
// it visible); ArrowRight expands a collapsed node or descends into an
// already-expanded one; ArrowLeft collapses an expanded node or moves to the
// parent; Enter / Space select the cursor node like a click. A disabled
// TreeTable, or an empty forest, ignores every key.
func (t *TreeTable) handleKey(ev Event) {
	if t.Disabled().Get() {
		return
	}
	t.flatten()
	if len(t.rows) == 0 {
		return
	}
	cur := t.cursorRow()
	switch ev.Code {
	case "Enter", " ", "Space":
		t.activateCursor()
		return
	case "ArrowRight":
		t.expandOrDescend(cur)
		return
	case "ArrowLeft":
		t.collapseOrParent(cur)
		return
	}
	if idx, ok := rovingIndex(cur, len(t.rows), t.bodyVisibleRows(), ev.Code); ok {
		t.setCursorRow(idx)
	}
}

// cursorRow returns the flattened-row index of Selected, or -1 when nothing is
// selected or Selected is not currently visible. Callers flatten() first.
func (t *TreeTable) cursorRow() int {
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

// setCursorRow moves the cursor to flattened row idx (Selected + scroll to
// keep it visible), the keyboard analogue of clicking that row. Callers pass
// an in-range idx.
func (t *TreeTable) setCursorRow(idx int) {
	t.Selected().Set(t.rows[idx].node)
	t.scrollToSelected()
}

// activateCursor applies to the cursor node what a click on it would: it sets
// it as Selected. A TreeTable click has no callback, so activation just keeps
// the cursor node selected (it already is). A nil cursor is a no-op.
func (t *TreeTable) activateCursor() {
	if cur := t.cursorRow(); cur >= 0 {
		t.Selected().Set(t.rows[cur].node)
	}
}

// expandOrDescend implements ArrowRight: expand a collapsed parent (the same
// Expanded toggle a chevron click drives), descend to the first child of an
// already-expanded parent, or do nothing on a leaf. With no cursor yet it
// selects the first row so the tree becomes navigable.
func (t *TreeTable) expandOrDescend(cur int) {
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
		t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), t.bodyVisibleRows()))
		return
	}
	// The node is expanded and has children, so its first child is the very
	// next flattened row -- descend onto it.
	t.setCursorRow(cur + 1)
}

// collapseOrParent implements ArrowLeft: collapse an expanded parent, else
// move to the parent -- the nearest preceding row at a shallower depth. A
// top-level leaf simply stays put; with no cursor yet it does nothing.
func (t *TreeTable) collapseOrParent(cur int) {
	if cur < 0 {
		return
	}
	node := t.rows[cur].node
	if len(node.Children) > 0 && node.Expanded {
		node.Expanded = false
		t.MarkDirty()
		t.flatten()
		t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), t.bodyVisibleRows()))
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

// columnWidths distributes the total pixel budget across every column —
// the TreeTableColumn analogue of Table.columnWidths, same fixed/auto
// split + same "remainder onto the last auto column" rule.
func (t *TreeTable) columnWidths(total int) []int {
	n := len(t.Columns)
	if n == 0 {
		return nil
	}
	widths := make([]int, n)
	fixedTotal := 0
	autoCount := 0
	lastAutoIdx := -1
	for i, col := range t.Columns {
		if col.Width > 0 {
			widths[i] = col.Width
			fixedTotal += col.Width
		} else {
			autoCount++
			lastAutoIdx = i
		}
	}
	if autoCount == 0 {
		return widths
	}
	remaining := total - fixedTotal
	if remaining < 0 {
		remaining = 0
	}
	share := remaining / autoCount
	for i, col := range t.Columns {
		if col.Width <= 0 {
			widths[i] = share
		}
	}
	sum := 0
	for _, w := range widths {
		sum += w
	}
	widths[lastAutoIdx] += total - sum
	if widths[lastAutoIdx] < 0 {
		widths[lastAutoIdx] = 0
	}
	return widths
}

// cellText returns row's text for column j, or "" if the row carries
// fewer cells than there are columns — the same short-row tolerance
// Table.Rows gets.
func cellText(row *TreeTableNode, j int) string {
	if j < len(row.Cells) {
		return row.Cells[j]
	}
	return ""
}

// cellInkFor returns the text ink for column j of node: the node's per-column
// CellInk override when that index is present and opaque, else rowInk. A
// selected row always uses rowInk (the selection ink) so its accent-background
// highlight stays legible regardless of any per-cell tint.
func cellInkFor(node *TreeTableNode, j int, rowInk RGBA, selected bool) RGBA {
	if selected {
		return rowInk
	}
	if j < len(node.CellInk) && node.CellInk[j].A != 0 {
		return node.CellInk[j]
	}
	return rowInk
}

// Draw paints the header, then the rows in the current scroll window:
// flattened nodes [ScrollRow, ScrollRow+bodyVisibleRows()). The first
// column is indented by depth + prefixed with a ▸/▾ disclosure glyph when
// the node has Children (identical shape to TreeView's chevron); the rest
// are plain cells, aligned per column exactly like Table. A right-edge
// scrollbar is painted only when the flattened list overflows the window.
func (t *TreeTable) Draw(p painter.Painter, theme *Theme) {
	r := t.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	t.flatten()
	total := len(t.rows)
	wr := t.bodyVisibleRows()
	windowed := wr > 0 && total > wr
	t.drawing = true
	t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), total, wr))
	t.drawing = false

	bodyW := r.W
	if windowed {
		bodyW = r.W - scrollbarTrack()
	}
	widths := t.columnWidths(bodyW)

	// --- Header row --------------------------------------------------
	fillRect(p, r.X, r.Y, bodyW, scaled(TreeTableHeaderHeight), theme.SurfaceAlt)
	fillRect(p, r.X, r.Y+scaled(TreeTableHeaderHeight)-1, bodyW, 1, theme.Border)
	hx := r.X
	hty := r.Y + (scaled(TreeTableHeaderHeight)-t.glyphHeight())/2
	for i, col := range t.Columns {
		t.drawText(p, cellTextX(&t.Base, hx, widths[i], col.Title, col.Align), hty, col.Title, theme.OnBackground)
		hx += widths[i]
	}

	// --- Body ----------------------------------------------------------
	bodyY := r.Y + scaled(TreeTableHeaderHeight)
	start, end := 0, total
	if windowed {
		start = t.ScrollRow().Get()
		end = start + wr
	}

	var clr painter.Clipper
	if windowed {
		if c, ok := p.(painter.Clipper); ok {
			clr = c
			clr.PushClip(Rect{X: r.X, Y: bodyY, W: bodyW, H: r.Y + r.H - bodyY})
		}
	}
	onAccent := accentInk(theme)
	sel := t.Selected().Get()
	for i := start; i < end; i++ {
		row := t.rows[i]
		y := bodyY + (i-start)*t.rowH()
		bg := theme.Surface
		ink := theme.OnSurface
		if row.node == sel {
			bg = theme.Accent
			ink = onAccent
		}
		fillRect(p, r.X, y, bodyW, t.rowH(), bg)
		cx := r.X
		cty := y + (t.rowH()-t.glyphHeight())/2
		selectedRow := row.node == sel
		for j, col := range t.Columns {
			cellW := widths[j]
			cellInk := cellInkFor(row.node, j, ink, selectedRow)
			if j == 0 {
				indent := r.X + row.depth*scaled(TreeIndentW)
				if len(row.node.Children) > 0 {
					cxg := indent + scaled(4)
					cyg := y + t.rowH()/2
					// ▾ (expanded): flat top narrowing to a point at the
					// bottom. ▸ (collapsed): flat left narrowing to a
					// point on the right. Same 4-row fillRect technique
					// TreeView's chevron uses.
					if row.node.Expanded {
						for q := 0; q < 4; q++ {
							fillRect(p, cxg-q, cyg+2-q, 1+2*q, 1, ink)
						}
					} else {
						for q := 0; q < 4; q++ {
							fillRect(p, cxg+2-q, cyg-q, 1, 1+2*q, ink)
						}
					}
				}
				tx := indent + scaled(TreeChevronW)
				if row.node.Icon != nil {
					iw := t.glyphHeight()
					iy := y + (t.rowH()-iw)/2
					row.node.Icon(p, Rect{X: tx, Y: iy, W: iw, H: iw}, cellInk)
					tx += iw + scaled(TreeIconGap)
				}
				t.drawText(p, tx, cty, cellText(row.node, 0), cellInk)
			} else {
				text := cellText(row.node, j)
				t.drawText(p, cellTextX(&t.Base, cx, cellW, text, col.Align), cty, text, cellInk)
			}
			cx += cellW
		}
	}
	if clr != nil {
		clr.PopClip()
	}

	// --- Column separators ---------------------------------------------
	sepX := r.X
	for i := 0; i < len(t.Columns)-1; i++ {
		sepX += widths[i]
		fillRect(p, sepX, r.Y, 1, r.H, theme.Border)
	}

	// --- Vertical scrollbar (right edge, body only) ---------------------
	if windowed {
		t.drawScrollbar(p, theme, r)
	}
	t.drawFocusRing(p, theme, r)
}

// scrollbarGeom returns the vertical scrollbar's widget-local geometry and
// whether it is live (the flattened list overflows the window). The header sits
// above the track and never scrolls, so the track spans only [scaled(TreeTableHeaderHeight),
// r.H). It is the single definition of the track + thumb shared by drawScrollbar
// and OnEvent, using the same row-count proportion TreeView uses.
func (t *TreeTable) scrollbarGeom() (sbGeom, bool) {
	r := t.Bounds()
	t.flatten()
	total := len(t.rows)
	wr := t.bodyVisibleRows()
	if wr <= 0 || total <= wr {
		return sbGeom{}, false
	}
	trackTop := scaled(TreeTableHeaderHeight)
	trackH := r.H - scaled(TreeTableHeaderHeight)
	thumbH := trackH * wr / total
	if thumbH < 8 {
		thumbH = 8
	}
	maxScroll := total - wr // > 0 here (total > wr)
	scroll := t.clampScrollRow(t.ScrollRow().Get(), total, wr)
	return sbGeom{
		cross0:     r.W - scrollbarTrack(),
		trackStart: trackTop,
		trackLen:   trackH,
		thumbStart: trackTop + scroll*(trackH-thumbH)/maxScroll,
		thumbLen:   thumbH,
		travelNum:  trackH - thumbH,
		travelDen:  maxScroll,
		maxScroll:  maxScroll,
	}, true
}

// drawScrollbar paints the right-edge track + thumb over the body rows from
// scrollbarGeom. Only called by Draw while windowed is true.
func (t *TreeTable) drawScrollbar(p painter.Painter, theme *Theme, r Rect) {
	// The caller only invokes this while windowed, which is exactly when
	// scrollbarGeom reports live, so the ok flag is always true here.
	g, _ := t.scrollbarGeom()
	paintScrollTrack(p, theme, r.X+g.cross0, r.Y+g.trackStart, scrollbarTrack(), g.trackLen)
	paintScrollThumb(p, theme, r.X+g.cross0, r.Y+g.thumbStart, scrollbarTrack(), g.thumbLen)
}

// OnEvent: a click on the first column's disclosure glyph toggles that
// node's Expanded (re-clamping ScrollRow, since toggling can shrink or
// grow the visible row count out from under it); a click anywhere else on
// NodeAt returns the TreeTableNode at widget-local (x, y) in the current
// visible-flattened, scrolled body, or nil for the header band or empty space
// below the last row. It does not mutate ScrollRow (unlike OnEvent). Exposed so
// a host can hit-test a right-click and build a context menu for that node.
func (t *TreeTable) NodeAt(x, y int) *TreeTableNode {
	if y < scaled(TreeTableHeaderHeight) {
		return nil
	}
	t.flatten()
	total := len(t.rows)
	wr := t.bodyVisibleRows()
	localIdx := (y - scaled(TreeTableHeaderHeight)) / t.rowH()
	if wr > 0 && total > wr && localIdx >= wr {
		return nil
	}
	idx := localIdx + t.clampScrollRow(t.ScrollRow().Get(), total, wr)
	if idx < 0 || idx >= total {
		return nil
	}
	return t.rows[idx].node
}

// Remove detaches node n from the forest — from a top-level Root slot or from
// its parent's Children. It returns true when n was found and removed; false
// for a nil node or one not in the tree. Exposed so a host can implement a
// "delete node" menu action (TreeTableNode has no parent pointer).
func (t *TreeTable) Remove(n *TreeTableNode) bool {
	if n == nil {
		return false
	}
	for i, c := range t.Root {
		if c == n {
			t.Root = append(t.Root[:i], t.Root[i+1:]...)
			t.MarkDirty()
			return true
		}
		if removeTreeTableChild(c, n) {
			t.MarkDirty()
			return true
		}
	}
	return false
}

// removeTreeTableChild removes target from parent's subtree (depth-first),
// returning whether it was found.
func removeTreeTableChild(parent, target *TreeTableNode) bool {
	for i, c := range parent.Children {
		if c == target {
			parent.Children = append(parent.Children[:i], parent.Children[i+1:]...)
			return true
		}
		if removeTreeTableChild(c, target) {
			return true
		}
	}
	return false
}

// a row selects the node. Y is mapped through ScrollRow back to the
// flattened index it targets, exactly like TreeView.OnEvent.
func (t *TreeTable) OnEvent(ev Event) {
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
		// Enter / Space activate (select) the cursor node like a click.
		t.handleKey(ev)
		return
	case EventClick:
		// A press on the scrollbar grabs its thumb (or pages the track); it
		// must not also select a row, so consume it here.
		if g, ok := t.scrollbarGeom(); t.sbDrag.press(g, ok, ev, t.bodyVisibleRows(), t.ScrollBy) {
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
	total := len(t.rows)
	wr := t.bodyVisibleRows()
	windowed := wr > 0 && total > wr
	t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), total, wr))

	if ev.Y < scaled(TreeTableHeaderHeight) {
		// Header row: no sort/resize behaviour on a TreeTable — a click
		// there is simply a no-op.
		return
	}
	localIdx := (ev.Y - scaled(TreeTableHeaderHeight)) / t.rowH()
	if windowed && localIdx >= wr {
		// Below the last painted row (only possible when the body height
		// isn't an exact multiple of t.rowH()): nothing was
		// drawn there.
		return
	}
	idx := localIdx + t.ScrollRow().Get()
	if idx >= total {
		return
	}
	row := t.rows[idx]
	chevronX := row.depth*scaled(TreeIndentW) + scaled(4)
	if ev.X >= chevronX-scaled(3) && ev.X < chevronX+scaled(8) && len(row.node.Children) > 0 {
		row.node.Expanded = !row.node.Expanded
		t.MarkDirty()
		t.flatten()
		t.ScrollRow().Set(t.clampScrollRow(t.ScrollRow().Get(), len(t.rows), t.bodyVisibleRows()))
		return
	}
	t.Selected().Set(row.node)
}
