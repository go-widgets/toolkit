// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"sort"
	"strconv"
	"strings"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
)

// ListBox is a vertical list of selectable string rows. Click on a
// row selects it + fires OnActivate.
//
// Visual: each row is RowHeight pixels tall. The selected row uses
// Theme.Accent as background + Theme.Background as ink; unselected
// rows use Theme.Surface + Theme.OnSurface. Rows are rendered via
// font.DrawText with a 4 px left margin.
//
// Multi-selection: setting MultiSelect enables Ctrl/Shift-modified
// clicks that build a set of selected rows (see IsSelected /
// SelectedIndices / SetSelection / ClearSelection / ToggleSelect /
// SelectRange). Selected remains the anchor/cursor row -- the point a
// Shift-click range is measured from, and the row most recently
// clicked (plain or Ctrl). When MultiSelect is false (the default)
// none of this is reachable: Ctrl/Shift are ignored and only Selected
// is ever highlighted, exactly as before this feature existed.
//
// Virtual scrolling: ListBox is self-contained -- it never relies on
// an outer ScrollView. ScrollRow is the index of the top visible row;
// Draw paints only the rows that fit in Bounds().H (windowed
// rendering, so a list with thousands of rows costs the same per
// frame as one with a handful), and OnEvent maps click coordinates
// back through ScrollRow so hit-testing stays correct while scrolled.
// See ScrollTo / ScrollBy. When every row already fits in the
// viewport (len(Items) <= the number of visible rows) rendering is
// byte-identical to a ListBox with no scrolling at all -- no
// scrollbar is drawn and the windowing has no visible effect.
//
// Drag-to-reorder: setting Reorderable turns the ListBox into both a
// DragSource and a DropTarget for its own private "listrow:" payload
// scheme (see ListRowDragPrefix / DragData / AcceptsDrop) -- a host wires
// its native drag gestures to the widget exactly as it would for any other
// DragSource/DropTarget pair (see dnd.go), and the ListBox handles
// tracking the pressed row, painting an insertion-line indicator on
// EventDragMove, and reordering Items in place on EventDrop, firing
// OnReorder. When Reorderable is false (the default) none of this is
// reachable: DragData always returns "", AcceptsDrop always returns
// false, EventDragMove/EventDragLeave/EventDrop are no-ops, and Draw never
// paints an indicator -- rendering + behavior are byte-identical to a
// ListBox with no drag-to-reorder support at all.
type ListBox struct {
	Base
	focusState
	Damager
	Items []string

	// Sections, when non-empty, switches the ListBox into sectioned mode: its
	// rows render grouped under non-selectable header captions instead of as one
	// flat run, and the flat Items slice is ignored (see the "Sectioned
	// navigation lists" section below and [NewSectionedListBox]). Empty (the
	// default) leaves the widget byte-identical to the flat ListBox above. It is
	// set-once layout/data config, not reactive state — mutate it and call the
	// next SetBounds/Draw to re-lay the rows out.
	Sections []ListSection

	// kids/kidRows cache the sectioned accessibility proxies [ListBox.Children]
	// returns, rebuilt only when Sections changes (see kidsFresh).
	kids       []Widget
	kidProxies []*isoProxy // the proxies in kids as built; kids is compared against it
	kidRows    []lbRow

	// RowHeight is the height of a row in LOGICAL pixels, multiplied by
	// [MetricScale] when drawn and hit-tested, like every other size here;
	// default 18 via NewListBox. It used to hold device pixels fixed at
	// construction, which a list built at one scale kept after the window moved to
	// a display of another.
	RowHeight int
	// selectedRow is the anchor/cursor row (-1 = no selection). The reactive
	// selection is MVVM-only: it lives in an unexported Observable exposed via
	// [ListBox.Selected]; there is no settable Selected field.
	selectedRow *mvvm.Observable[int]

	// selPrev is the value selectedRow held before its latest change, so the
	// subscriber can report the row the cursor left as well as the one it reached.
	selPrev     int
	OnActivate  func(idx int)
	MultiSelect bool // enable Ctrl/Shift multi-row selection

	// ItemRenderer, when non-nil, draws each row's CONTENT instead of the
	// default single line of text. It is handed the row's content rectangle
	// rc (full row height, minus the scrollbar gutter), the row index, the
	// item string, whether the row is selected, and the resolved text ink
	// (theme.OnSurface, or theme.Background when selected). The ListBox still
	// paints the row background (selection highlight) and owns scrolling,
	// selection and drag-reorder -- the renderer only fills in the content, so
	// a host can draw an icon + multi-line text, badges, a progress bar, etc.
	// This is the DataView seam. The zero value (nil) keeps the original
	// one-line text render, byte-identical to before this field existed.
	//
	// What the renderer paints is clipped to what a change of its row repaints:
	// rc, plus above and below it the room the glyphs of the list's own font
	// (EffectiveFont) may take outside a line (the whole widget when the font
	// cannot say). A painter that cannot clip does not enforce this.
	ItemRenderer func(p painter.Painter, theme *Theme, rc Rect, index int, item string, selected bool, ink RGBA)

	// rowFont, when set, is the font ItemRenderer draws with: that of the
	// widget which owns this list.
	rowFont func() Font

	// Reorderable enables drag-to-reorder (see the type doc). Default
	// false leaves the ListBox exactly as it behaved before this feature
	// existed.
	Reorderable bool

	// OnReorder fires after a successful drag-reorder with the row's
	// original index (from) and its final index after the move (to).
	// Nil-guarded; never called while Reorderable is false.
	OnReorder func(from, to int)

	// scrollRow is the index of the row painted at the very top of the
	// widget's bounds. The reactive scroll position is MVVM-only: it lives in
	// an unexported Observable exposed via [ListBox.ScrollRow]; there is no
	// settable ScrollRow field. Reads through Draw/OnEvent are clamped to
	// [0, maxScrollRow()] on the fly (see clampedScrollRow), so Setting it
	// directly to an out-of-range value is safe -- it just behaves as
	// whichever in-range value it clamps to. Prefer ScrollTo/ScrollBy, which
	// clamp + write back immediately.
	scrollRow *mvvm.Observable[int]

	// selected holds the multi-selection set. Only consulted for
	// rendering/queries when MultiSelect is true, but the mutator
	// methods (SetSelection, ToggleSelect, SelectRange, ...) work
	// regardless of MultiSelect so callers can drive selection
	// programmatically before switching the widget into multi mode.
	selected map[int]bool

	// extendTo is the MOVING END of a keyboard range extension (Shift + an
	// arrow/page/Home/End), or -1 when no extension is in progress.
	//
	// ⛔ A list has ONE index Observable, and it is the ANCHOR: a Shift-click
	// leaves Selected alone so successive Shift-clicks extend from the same
	// origin. A Shift-arrow needs the same anchor AND a second end that moves,
	// and that end must survive between key presses -- without it every
	// Shift-ArrowDown would extend exactly one row from the anchor and the
	// selection would never grow. Any gesture that moves the anchor (a plain
	// click, a toggle, a plain arrow) resets it to -1; a Shift-click sets it to
	// the clicked row, so a Shift-arrow continues from where the mouse stopped.
	extendTo int

	// pressedRow is the row hit by the most recent valid EventClick, or
	// -1 if none has landed yet. DragData reads it to know which row a
	// drag beginning "now" should carry -- a host starts a drag right
	// after the mousedown that already reached us as EventClick, so the
	// pressed row IS the row being dragged.
	pressedRow int

	// dropIndicator is the insertion boundary (an index in
	// [0, len(Items)]) Draw paints a line at while a Reorderable drag
	// hovers over this ListBox, or -1 when there is none to show. Driven
	// by EventDragMove/EventDragLeave/EventDrop.
	dropIndicator int

	// sbDrag tracks an in-progress drag of the vertical scrollbar thumb.
	sbDrag scrollDrag

	// seen is the public fields as of the previous CheckFields (fieldcheck.go).
	seen listFields
}

// NewListBox builds a ListBox containing items. Selected starts at
// -1 (no row selected) and RowHeight defaults to 18 (a comfortable
// 7-px font + 11 px vertical padding).
func NewListBox(items []string) *ListBox {
	l := &ListBox{
		Items:         items,
		RowHeight:     18,
		extendTo:      -1,
		pressedRow:    -1,
		dropIndicator: -1,
	}
	l.initSelected(-1)
	l.initScroll()
	return l
}

// initSelected and initScroll create the two observables and wire them to the
// damage sink: a Set from anywhere (a click, a key, a binding) repaints the
// list, the only region either can change.
func (l *ListBox) initSelected(v int) {
	l.selectedRow = mvvm.NewObservable(v)
	l.selPrev = v
	l.selectedRow.Subscribe(func(n int) {
		// Only the row the cursor left and the row it reached change on screen.
		// A move that scrolls reports the whole list through the scroll observable.
		old := l.selPrev
		l.selPrev = n
		l.markItemRow(old)
		l.markItemRow(n)
	})
}

// maxRowReports is how many changed rows a selection edit reports one by one;
// past it the whole list is reported (the host unions them into one rectangle
// anyway, so many small reports buy nothing).
const maxRowReports = 8

// itemVisualRow maps a selectable item index to its visual row (the row index
// the scroll window counts in), or -1 when i is not a listed item. In sectioned
// mode each section's header row above it is counted, with no allocation.
func (l *ListBox) itemVisualRow(i int) int {
	if i < 0 {
		return -1
	}
	if !l.sectioned() {
		if i >= len(l.Items) {
			return -1
		}
		return i
	}
	v := 0
	for s := range l.Sections {
		sec := &l.Sections[s]
		if sec.Title != "" {
			v++
		}
		if i < len(sec.Items) {
			return v + i
		}
		i -= len(sec.Items)
		v += len(sec.Items)
	}
	return -1
}

// rowRect is the widget-local rectangle Draw fills for visual row v, and false
// when v is outside the scroll window (nothing of it is on screen). It mirrors
// Draw: the full content width, minus the scrollbar gutter while overflowing,
// and the last row cut at the bottom edge.
func (l *ListBox) rowRect(v int) (Rect, bool) {
	if l.DamageSink() == nil { // nobody to tell, so no rectangle to compute
		return Rect{}, false
	}
	vr := l.visibleRows()
	rel := v - l.clampedScrollRow()
	if v < 0 || vr <= 0 || rel < 0 || rel >= vr {
		return Rect{}, false
	}
	b := l.Bounds()
	rh := l.rowHeight()
	w := b.W
	if l.rowCount() > vr {
		w -= scrollGutter()
	}
	y := rel * rh
	h := min(rh, b.H-y)
	if w <= 0 || h <= 0 {
		return Rect{}, false
	}
	return Rect{X: 0, Y: y, W: w, H: h}, true
}

// markItemRow reports the row of item i damaged, when it is on screen.
func (l *ListBox) markItemRow(i int) {
	if r, ok := l.rowRect(l.itemVisualRow(i)); ok {
		markRowInk(&l.Damager, l.rowInkFont(), r, l.rowHeight(), l.Bounds().H)
	}
}

// markSelectionDiff reports the rows whose membership in the selection set
// differs between before and after, or the whole list when there are many.
func (l *ListBox) markSelectionDiff(before, after map[int]bool) {
	// An unhosted list walks nothing: both sets read as empty.
	before, after = l.reportable(before), l.reportable(after)
	if changedRows(before, after) > maxRowReports {
		l.MarkDirty()
		return
	}
	for i := range before {
		if !after[i] {
			l.markItemRow(i)
		}
	}
	for i := range after {
		if !before[i] {
			l.markItemRow(i)
		}
	}
}

// reportable is set itself when the list has a sink to report to, and nil
// (nothing to walk) when it has not.
func (l *ListBox) reportable(set map[int]bool) map[int]bool {
	if l.DamageSink() == nil {
		return nil
	}
	return set
}

// changedRows counts the rows whose membership differs between before and
// after, stopping once the count passes maxRowReports (the caller only asks
// whether it did).
func changedRows(before, after map[int]bool) int {
	n := 0
	for i := range before {
		if !after[i] {
			n++
			if n > maxRowReports {
				return n
			}
		}
	}
	for i := range after {
		if !before[i] {
			n++
			if n > maxRowReports {
				return n
			}
		}
	}
	return n
}

func (l *ListBox) initScroll() {
	l.scrollRow = mvvm.NewObservable(0)
	l.scrollRow.Subscribe(func(int) { l.MarkDirty() })
}

// SetFocused records focus and, when it changed, reports the list damaged (the
// focus ring).
func (l *ListBox) SetFocused(focused bool) {
	if l.focused != focused {
		l.focused = focused
		l.MarkDirty()
	}
}

// Selected is the anchor/cursor row as a shared [mvvm.Observable]: a host binds
// it (Set / Subscribe / two-way) — there is no settable Selected field. A click
// or an arrow-key move Sets it; subscribers are notified. A bare &ListBox{}
// lazy-inits the observable to 0; NewListBox seeds it to -1 (no selection).
func (l *ListBox) Selected() *mvvm.Observable[int] {
	if l.selectedRow == nil {
		l.initSelected(0)
	}
	return l.selectedRow
}

// ScrollRow is the index of the top visible row as a shared [mvvm.Observable]:
// a host binds it (Set / Subscribe / two-way) — there is no settable ScrollRow
// field. A wheel scroll, an arrow-key scroll-into-view, or a scrollbar drag
// Sets it (always clamped, see ScrollTo/ScrollBy); Draw reads it back. A bare
// &ListBox{} lazy-inits the observable to 0; NewListBox seeds it to 0 too.
func (l *ListBox) ScrollRow() *mvvm.Observable[int] {
	if l.scrollRow == nil {
		l.initScroll()
	}
	return l.scrollRow
}

// rowHeight is the effective per-row pixel height used for every layout and
// hit-test: the configured RowHeight clamped UP to the density minimum hit
// target via [TouchTarget]. Under [DensityCompact] the clamp is a pass-through
// (the minimum is 0), so the row is byte-identical to RowHeight; under
// [DensityTouch] a short row grows to the finger floor (>=44 device px) so both
// the drawn band and its tap target reach it. A non-positive RowHeight returns
// 0 unchanged -- the "no rows fit" sentinel callers already guard on -- so the
// clamp never conjures a phantom row height out of a disabled list.
func (l *ListBox) rowHeight() int {
	if l.RowHeight <= 0 {
		return 0
	}
	// Never under the font's own height: a RowHeight fixed at construction (at
	// another metric scale) must not stack lines closer than their glyphs.
	return max(TouchTarget(scaled(l.RowHeight)), GlyphHeight())
}

// ListBox is a DragSource + DropTarget when Reorderable (see the type doc).
var (
	_ DragSource = (*ListBox)(nil)
	_ DropTarget = (*ListBox)(nil)
)

// ListRowDragPrefix is the payload scheme ListBox's drag-to-reorder gesture
// uses: DragData returns ListRowDragPrefix followed by the pressed row's
// decimal index, and AcceptsDrop only recognizes payloads carrying this
// prefix -- so a foreign payload (say, a file path offered to a DropZone)
// is never mistaken for a reorder drag.
const ListRowDragPrefix = "listrow:"

// DragData returns the drag-to-reorder payload for the row hit by the most
// recent EventClick (see pressedRow), or "" when Reorderable is false or no
// row has been pressed yet.
func (l *ListBox) DragData() string {
	if l.sectioned() || !l.Reorderable || l.pressedRow < 0 {
		return ""
	}
	return ListRowDragPrefix + strconv.Itoa(l.pressedRow)
}

// AcceptsDrop reports whether payload is a reorder drag carrying ListBox's
// own "listrow:" scheme. It is always false when Reorderable is false, and
// false for any payload that doesn't carry the scheme (e.g. a different
// DragSource's payload).
func (l *ListBox) AcceptsDrop(payload string) bool {
	if l.sectioned() || !l.Reorderable || l.Disabled().Get() {
		return false
	}
	return strings.HasPrefix(payload, ListRowDragPrefix)
}

// Draw paints only the rows currently within the scroll window --
// [ScrollRow, ScrollRow+visibleRows) -- positioning row i at
// top + (i-ScrollRow)*RowHeight. When every row already fits
// (len(Items) <= visibleRows() and ScrollRow clamps to 0), that
// window covers the whole list and rendering is byte-identical to a
// non-scrolling ListBox: no scrollbar, full-width rows.
//
// Rows are always clipped to the content area (via painter.Clipper, if
// the backend supports it), so a row wider than the list stops at its
// right edge -- the host's ItemRenderer included. When the list
// overflows the viewport, the same clip keeps a partially-visible
// trailing row from bleeding past Bounds().H, and a thin scrollbar
// track+thumb is painted on the right edge.
func (l *ListBox) Draw(p painter.Painter, theme *Theme) {
	if l.sectioned() {
		l.drawSectioned(p, theme)
		return
	}
	r := l.Bounds()
	vr := l.visibleRows()
	overflow := len(l.Items) > vr

	cr := r // content rect: full bounds, minus the scrollbar gutter if any
	if overflow {
		cr.W -= scrollGutter()
	}

	// Rows are always clipped to the content rect: horizontally so a row wider
	// than the list stops at its edge (#481), and, while the list overflows,
	// vertically so a partial trailing row never bleeds past Bounds().H.
	clr, canClip := p.(painter.Clipper)
	if canClip {
		clr.PushClip(cr)
	}

	start := l.clampedScrollRow()
	end := start + vr
	if end > len(l.Items) {
		end = len(l.Items)
	}
	rh := l.rowHeight()
	for i := start; i < end; i++ {
		item := l.Items[i]
		y := r.Y + (i-start)*rh
		bg := theme.Surface
		ink := theme.OnSurface
		hi := i == l.Selected().Get()
		if l.MultiSelect {
			hi = l.IsSelected(i)
		}
		if hi {
			bg = theme.Accent
			ink = accentInk(theme)
		}
		fillRect(p, cr.X, y, cr.W, rh, bg)
		if l.ItemRenderer != nil {
			// DataView seam: hand the whole row content rect to the host.
			rc := Rect{X: cr.X, Y: y, W: cr.W, H: rh}
			if canClip {
				clr.PushClip(hostRowClip(l.rowInkFont(), rc, r))
			}
			l.ItemRenderer(p, theme, rc, i, item, hi, ink)
			if canClip {
				clr.PopClip()
			}
		} else {
			// Vertically centre the 7-px glyph inside the row.
			textY := y + (rh-l.glyphHeight())/2
			l.drawText(p, cr.X+scaled(4), textY, item, ink)
		}
	}

	if l.Reorderable && l.dropIndicator >= 0 {
		l.drawDropIndicator(p, theme, cr, start, end)
	}

	if canClip {
		clr.PopClip()
	}
	if overflow {
		l.drawScrollbar(p, theme, r)
	}
	l.drawFocusRing(p, theme, r)
}

// dropIndicatorHeight is the pixel thickness of the insertion line Draw
// paints between rows while a Reorderable drag hovers over this ListBox.
const dropIndicatorHeight = 2

// drawDropIndicator paints the reorder insertion line at dropIndicator's
// row boundary, straddling the gap between the row above and the row
// below it. cr is the content rect (full width minus the scrollbar column,
// if any); start/end are the currently-visible row window as computed by
// Draw. A boundary outside [start, end] -- the drag is hovering a row
// that's currently scrolled off-screen -- paints nothing, rather than an
// indicator jammed against the top/bottom edge.
func (l *ListBox) drawDropIndicator(p painter.Painter, theme *Theme, cr Rect, start, end int) {
	rel := l.dropIndicator - start
	if rel < 0 || rel > end-start {
		return
	}
	thick := scaled(dropIndicatorHeight)
	y := cr.Y + rel*l.rowHeight() - thick/2
	if y < cr.Y {
		y = cr.Y
	}
	fillRect(p, cr.X, y, cr.W, thick, theme.Accent)
}

// visibleRows is how many rows fit vertically within Bounds().H at
// RowHeight, rounded UP so a partially-visible trailing row still
// counts (Draw then clips it to the exact pixel boundary). A
// non-positive RowHeight or Bounds().H both collapse to 0 -- no rows
// fit, and callers must not divide by RowHeight in that case.
func (l *ListBox) visibleRows() int {
	if l.RowHeight <= 0 {
		return 0
	}
	h := l.Bounds().H
	if h <= 0 {
		return 0
	}
	rh := l.rowHeight()
	n := h / rh
	if h%rh != 0 {
		n++
	}
	return n
}

// maxScrollRow is the highest ScrollRow that still leaves a full
// window of content on screen: len(Items) - visibleRows(), floored
// at 0 so a list that already fits the viewport never scrolls.
func (l *ListBox) maxScrollRow() int {
	m := l.rowCount() - l.visibleRows()
	if m < 0 {
		return 0
	}
	return m
}

// clampedScrollRow returns ScrollRow clamped to [0, maxScrollRow()]
// WITHOUT mutating the field. Draw + OnEvent read through this
// instead of ScrollRow directly, so an out-of-range value (set
// directly, or left stale after Items shrank) never paints or
// hit-tests outside the valid window.
func (l *ListBox) clampedScrollRow() int {
	s := l.ScrollRow().Get()
	if s < 0 {
		s = 0
	}
	if m := l.maxScrollRow(); s > m {
		s = m
	}
	return s
}

// ScrollTo moves the top visible row to row, clamped to
// [0, maxScrollRow()], and writes the clamped value back to
// ScrollRow.
func (l *ListBox) ScrollTo(row int) {
	l.ScrollRow().Set(row)
	l.ScrollRow().Set(l.clampedScrollRow())
}

// ScrollBy shifts ScrollRow by delta rows (negative scrolls up),
// clamped exactly like ScrollTo.
func (l *ListBox) ScrollBy(delta int) {
	l.ScrollTo(l.ScrollRow().Get() + delta)
}

// scrollToSelected nudges ScrollRow so Selected stays within the
// visible window: scrolling up if Selected sits above ScrollRow,
// down if it sits at or past the last visible row. It is a no-op
// when nothing is selected (Selected < 0) so a fresh or
// selection-cleared list is never pulled to a bogus ScrollRow.
//
// The keyboard roving cursor (handleKey) uses this to keep the moving
// selection on screen; it is also exposed for a host that drives Selected
// externally and wants the list to keep it in view.
func (l *ListBox) scrollToSelected() {
	if l.sectioned() {
		l.scrollToSelectedSectioned()
		return
	}
	l.scrollToRow(l.Selected().Get())
}

// scrollToRow nudges ScrollRow so row sits within the visible window. A
// negative row is a no-op, so a fresh or selection-cleared list is never pulled
// to a bogus ScrollRow.
//
// It exists apart from scrollToSelected because a keyboard range extension
// follows its MOVING END (extendTo), which is deliberately not Selected -- the
// anchor stays put while the other end travels, and scrolling to the anchor
// would leave the row the user is reaching for off screen.
func (l *ListBox) scrollToRow(row int) {
	if row < 0 {
		return
	}
	if row < l.ScrollRow().Get() {
		l.ScrollTo(row)
		return
	}
	vr := l.visibleRows()
	if vr <= 0 {
		return
	}
	if row >= l.ScrollRow().Get()+vr {
		l.ScrollTo(row - vr + 1)
	}
}

// drawScrollbar paints the vertical scrollbar track (always, while
// overflowing) + a proportionally-sized thumb (while there's
// something to scroll) on the right edge of r -- the full widget
// bounds, not the shrunk content rect. Modelled on ScrollView's
// track+thumb proportion math, but driven by ScrollRow (whole rows)
// rather than a pixel offset, since ListBox only ever scrolls by
// full rows.
func (l *ListBox) drawScrollbar(p painter.Painter, theme *Theme, r Rect) {
	track := scrollbarTrack()
	trackX := r.X + r.W - track
	paintScrollTrack(p, theme, trackX, r.Y, track, r.H)

	g, ok := l.scrollbarGeom()
	if !ok {
		return
	}
	paintScrollThumb(p, theme, r.X+g.cross0, r.Y+g.thumbStart, track, g.thumbLen)
}

// scrollbarGeom returns the vertical scrollbar's widget-local geometry and
// whether the thumb is live (the content overflows the bounds). It is the single
// definition of the thumb shared by drawScrollbar and OnEvent; the track column
// itself is always painted by drawScrollbar while the list overflows. Modelled on
// ScrollView's proportion math but driven by ScrollRow (whole rows).
func (l *ListBox) scrollbarGeom() (sbGeom, bool) {
	r := l.Bounds()
	contentH := l.rowCount() * l.rowHeight()
	if r.H <= 0 || contentH <= r.H {
		return sbGeom{}, false
	}
	thumbH := r.H * r.H / contentH
	if thumbH < scaled(8) {
		thumbH = scaled(8)
	}
	max := l.maxScrollRow()
	thumbY := 0
	if max > 0 {
		thumbY = l.clampedScrollRow() * (r.H - thumbH) / max
	}
	return sbGeom{
		cross0:     r.W - scrollbarTrack(),
		crossW:     scrollbarTrack(),
		trackStart: 0,
		trackLen:   r.H,
		thumbStart: thumbY,
		thumbLen:   thumbH,
		travelNum:  r.H - thumbH,
		travelDen:  max,
		maxScroll:  max,
	}, true
}

// OnEvent dispatches: EventClick to onClick (selection, unchanged from
// before this feature); EventDragMove/EventDragLeave/EventDrop to the
// drag-to-reorder handlers below, which are all no-ops while Reorderable
// is false, so behavior is byte-identical to a ListBox with no
// drag-to-reorder support when the feature isn't opted into. EventScroll
// (wheel) scrolls the visible window; the Arrow/Page/Home/End keys move the
// selection cursor and Enter/Space activate it (see handleKey). Every other
// event kind is ignored.
func (l *ListBox) OnEvent(ev Event) {
	if l.Disabled().Get() {
		// Everything is inert -- click, wheel, drag and drop, not only keys -- and
		// a scrollbar thumb in hand is let go rather than kept for the next move.
		l.sbDrag.release()
		return
	}
	switch ev.Kind {
	case EventScroll:
		// Native wheel scroll: shift the visible window by Delta rows
		// (ScrollBy clamps at top + bottom).
		l.ScrollBy(ev.Delta)
	case EventKeyDown:
		// Arrow / Page / Home / End move the selection cursor (Selected) by
		// rows or pages, auto-scrolling to keep it visible; Enter / Space
		// activate the cursor row like a click. A disabled list ignores keys.
		l.handleKey(ev)
	case EventClick:
		// A press on the scrollbar grabs its thumb (or pages the track); it
		// must not also select a row, so consume it before onClick.
		if g, ok := l.scrollbarGeom(); l.sbDrag.press(g, ok, ev, l.visibleRows(), l.ScrollBy) {
			return
		}
		l.onClick(ev)
	case EventMouseDrag:
		g, ok := l.scrollbarGeom()
		l.sbDrag.drag(g, ok, ev, l.ScrollTo)
	case EventMouseUp:
		l.sbDrag.release()
	case EventDragMove:
		l.onDragMove(ev)
	case EventDragLeave:
		l.onDragLeave()
	case EventDrop:
		l.onDrop(ev)
	}
}

// handleKey drives the keyboard roving cursor: Arrow/Page/Home/End move
// Selected over the items (auto-scrolling to keep it visible), and Enter /
// Space activate the cursor row exactly like a click. A disabled ListBox
// ignores every key. Selected doubles as the cursor, so the same Accent
// highlight a mouse selection shows also tracks keyboard navigation.
//
// In MultiSelect mode the keyboard reaches the whole selection set, which is
// the mirror of the Ctrl/Shift clicks onClick handles:
//
//   - Shift + a movement key EXTENDS the selection from the anchor, moving the
//     other end (see extendTo) and leaving the anchor where it is;
//   - Ctrl/⌘ + A selects every row;
//   - Ctrl/⌘ + Space toggles the cursor row WITHOUT activating it -- the one
//     gesture that adds a single far-apart row from the keyboard;
//   - a plain movement key still collapses the selection to the cursor row.
//
// ⛔ Sectioned mode is single-selection (a caption has no place in a range), so
// none of this runs there: it falls through to the plain roving cursor.
func (l *ListBox) handleKey(ev Event) {
	// ⌘ is the command modifier on macOS and Ctrl everywhere else; a widget
	// cannot tell which platform it is painting on, so it answers to both.
	cmd := ev.Ctrl || ev.Meta
	multi := l.MultiSelect && !l.sectioned()
	switch ev.Code {
	case "Enter", " ", "Space":
		if multi && cmd {
			l.ToggleSelect(l.Selected().Get())
			l.extendTo = -1
			return
		}
		l.activateCursor()
		return
	case "a", "A":
		if multi && cmd {
			l.SelectAll()
			return
		}
	}
	if multi && ev.Shift {
		l.extendSelection(ev.Code)
		return
	}
	if idx, ok := rovingIndex(l.Selected().Get(), l.itemCount(), l.visibleRows(), ev.Code); ok {
		l.Selected().Set(idx)
		// A plain move mirrors a plain click: in MultiSelect mode the cursor
		// row becomes the sole selection (and the anchor).
		if l.MultiSelect {
			l.SetSelection(idx)
			l.extendTo = -1
		}
		l.scrollToSelected()
	}
}

// anchorRow is the range anchor a Shift gesture starts from: Selected, held
// inside the rows. After Items shrank, Selected can still be past the end, and a
// range from there would be empty (or end past the rows); the last row takes its
// place. -1 (no anchor) stays -1.
//
// ⛔ Only the two Shift callers clamp. SelectRange and SetSelection stay as they
// are: a caller may preselect rows before it assigns Items.
func (l *ListBox) anchorRow() int {
	return min(l.Selected().Get(), l.itemCount()-1)
}

// extendSelection answers Shift + a movement key: it moves the extension's
// other end by whatever that key means and reselects the range from the anchor
// to there, scrolling the END into view.
//
// ⛔ The movement is computed from extendTo, NOT from Selected. Selected is the
// anchor and does not move, so computing from it would make every Shift-arrow
// extend by exactly one row from the anchor and the selection would never grow
// past two rows.
//
// With no anchor yet (Selected < 0, a list nothing has touched) the first row
// becomes the anchor, so the first Shift-ArrowDown selects rows 0 and 1 rather
// than doing nothing.
func (l *ListBox) extendSelection(code string) {
	anchor := l.anchorRow()
	if anchor < 0 {
		if l.itemCount() <= 0 {
			return
		}
		anchor = 0
		l.Selected().Set(anchor)
	}
	end := l.extendTo
	if end < 0 {
		end = anchor
	}
	// Clamped like the anchor: Items may have shrunk in the middle of this
	// extension, and rovingIndex reads an end past the last row as "after the
	// last row".
	end = min(end, l.itemCount()-1)
	next, ok := rovingIndex(end, l.itemCount(), l.visibleRows(), code)
	if !ok {
		return
	}
	l.extendTo = next
	l.SelectRange(anchor, next)
	l.scrollToRow(next)
}

// SelectAll selects every row, leaving the anchor (Selected) where it is. An
// empty list ends up with an empty selection rather than an error.
//
// It is exported because the keyboard is not the only way this gesture arrives.
// A native host routes a command chord (Ctrl/⌘ + A) to its own shortcut sink
// rather than to the key path -- go-widgets/application does exactly that, and
// its Key contract has "no room to say which modifiers were held" -- so a host
// wiring an Edit ▸ Select All menu item, or answering that chord itself, needs
// to be able to ask for it directly.
func (l *ListBox) SelectAll() {
	n := l.itemCount()
	if n <= 0 {
		l.ClearSelection()
		l.extendTo = -1
		return
	}
	set := make(map[int]bool, n)
	for i := 0; i < n; i++ {
		set[i] = true
	}
	old := l.selected
	l.selected = set
	l.extendTo = -1
	l.markSelectionDiff(old, set)
}

// activateCursor fires the same selection + OnActivate a plain click on the
// cursor row would: in MultiSelect mode it collapses the selection to the
// cursor row, then OnActivate(Selected) runs. A cursor that is out of range
// (nothing selected yet) is a no-op, and a nil OnActivate is safe.
func (l *ListBox) activateCursor() {
	sel := l.Selected().Get()
	if sel < 0 || sel >= l.itemCount() {
		return
	}
	if l.MultiSelect {
		l.SetSelection(sel)
	}
	if l.OnActivate != nil {
		l.OnActivate(sel)
	}
}

// onClick handles a click at (X, Y): it selects the row
// idx = ScrollRow + Y/RowHeight -- Y/RowHeight locates the row within
// the visible window, ScrollRow maps that back to an absolute Items
// index (clamped to the list length); OnActivate fires with that idx.
//
// When MultiSelect is false, a click simply moves Selected to idx --
// unchanged from the widget's original single-selection behaviour,
// and Ctrl/Shift are ignored entirely.
//
// When MultiSelect is true:
//   - a plain click selects ONLY idx (clearing any other selected
//     rows) and moves the anchor (Selected) to idx;
//   - a Ctrl-click -- or a Command (⌘) click, which is the SAME gesture on
//     macOS, where Ctrl-click is the secondary click that opens a context menu
//     and so cannot also mean "toggle" -- toggles idx's membership in the
//     selection set and moves the anchor to idx;
//   - a Shift-click selects the inclusive range between the current
//     anchor (Selected) and idx, replacing the selection set, and
//     leaves the anchor itself unchanged so successive Shift-clicks
//     keep extending/shrinking from the same origin.
//
// Every valid click also records idx as pressedRow (see DragData) --
// unconditionally, regardless of Reorderable, since it costs nothing and
// DragData itself already gates on Reorderable.
// IndexAt returns the Items index under widget-local (x, y), accounting for the
// scroll offset, or -1 for empty space past the last row (or a zero RowHeight).
// Exposed so a host can hit-test a right-click and build a context menu for the
// item under the cursor (x is accepted for signature symmetry; the row is
// determined by y).
func (l *ListBox) IndexAt(x, y int) int {
	if l.RowHeight <= 0 || y < 0 {
		return -1
	}
	if l.sectioned() {
		rows := l.sectionRows()
		v := l.clampedScrollRow() + y/l.rowHeight()
		if v >= len(rows) || rows[v].header {
			return -1
		}
		return rows[v].item
	}
	idx := l.clampedScrollRow() + y/l.rowHeight()
	if idx < 0 || idx >= len(l.Items) {
		return -1
	}
	return idx
}

func (l *ListBox) onClick(ev Event) {
	if l.sectioned() {
		l.onClickSectioned(ev)
		return
	}
	if l.RowHeight <= 0 {
		return
	}
	if ev.Y < 0 { // Go truncates toward zero -- guard early.
		return
	}
	idx := l.clampedScrollRow() + ev.Y/l.rowHeight()
	if idx >= len(l.Items) {
		return
	}
	l.pressedRow = idx

	if l.MultiSelect {
		switch {
		case ev.Shift:
			l.SelectRange(l.anchorRow(), idx)
			// The mouse just placed the moving end: a Shift-arrow after a
			// Shift-click continues from the clicked row, not from the anchor.
			l.extendTo = idx
		case ev.Ctrl, ev.Meta:
			l.ToggleSelect(idx)
			l.Selected().Set(idx)
			l.extendTo = -1
		default:
			l.SetSelection(idx)
			l.Selected().Set(idx)
			l.extendTo = -1
		}
	} else {
		l.Selected().Set(idx)
	}

	if l.OnActivate != nil {
		l.OnActivate(idx)
	}
}

// rowInsertionIndex maps a widget-local Y to a drag insertion boundary --
// the index in [0, len(Items)] a dropped row would land at if inserted
// there. It locates the row under the pointer via the same
// ScrollRow-relative math as onClick's hit-test, then picks the near edge
// of that row: the boundary above it if the pointer is in its top half,
// the boundary below (row+1) if in its bottom half. That way dragging to
// the middle of the list targets the nearest gap between rows rather than
// always "before".
func (l *ListBox) rowInsertionIndex(y int) int {
	if l.RowHeight <= 0 {
		return 0
	}
	if y < 0 {
		y = 0
	}
	rh := l.rowHeight()
	row := y / rh
	within := y % rh
	idx := l.clampedScrollRow() + row
	if within >= rh/2 {
		idx++
	}
	// idx can never be negative here: y and clampedScrollRow() are both
	// >= 0 at this point, so row and idx are too -- only the upper bound
	// needs clamping.
	if idx > len(l.Items) {
		idx = len(l.Items)
	}
	return idx
}

// onDragMove updates dropIndicator to the insertion boundary under ev.Y
// while Reorderable; a no-op otherwise, so dropIndicator (and therefore
// Draw) never changes when the feature isn't opted into.
func (l *ListBox) onDragMove(ev Event) {
	if !l.Reorderable {
		return
	}
	if at := l.rowInsertionIndex(ev.Y); at != l.dropIndicator {
		l.dropIndicator = at
		l.MarkDirty()
	}
}

// onDragLeave clears dropIndicator while Reorderable; a no-op otherwise.
func (l *ListBox) onDragLeave() {
	if !l.Reorderable {
		return
	}
	if l.dropIndicator != -1 {
		l.dropIndicator = -1
		l.MarkDirty()
	}
}

// onDrop implements the reorder-drop half of the DnD lifecycle: while
// Reorderable, it parses ev.Code as one of this ListBox's own "listrow:"
// payloads (see DragData/AcceptsDrop), moves that row to the insertion
// boundary under ev.Y, keeps Selected + the multi-select set pointing at
// the same logical rows they pointed at before the move, clears
// dropIndicator, and fires OnReorder with the row's original + final
// index. A non-Reorderable ListBox, a payload AcceptsDrop rejects (a
// foreign scheme, or garbage), or an unparsable/out-of-range source row
// are all silently ignored -- Items is left untouched and OnReorder does
// not fire.
func (l *ListBox) onDrop(ev Event) {
	if !l.Reorderable {
		return
	}
	l.dropIndicator = -1
	l.MarkDirty() // the indicator line goes, and a reorder repaints the rows
	if !l.AcceptsDrop(ev.Code) {
		return
	}
	from, err := strconv.Atoi(strings.TrimPrefix(ev.Code, ListRowDragPrefix))
	if err != nil || from < 0 || from >= len(l.Items) {
		return
	}
	to := l.rowInsertionIndex(ev.Y)
	newIdx := l.moveItem(from, to)

	l.Selected().Set(remapReorderedIndex(l.Selected().Get(), from, to))
	if l.selected != nil {
		remapped := make(map[int]bool, len(l.selected))
		for i := range l.selected {
			remapped[remapReorderedIndex(i, from, to)] = true
		}
		l.selected = remapped
	}

	if l.OnReorder != nil {
		l.OnReorder(from, newIdx)
	}
}

// moveTargetIndex is the final resting index of a row moved from "from" to
// insertion boundary "to" (both in the pre-move index space -- "to" in
// [0, len(Items)], as produced by rowInsertionIndex). Removing "from"
// shifts every later boundary left by one, so a boundary past "from" lands
// one lower than it reads in the original space.
func moveTargetIndex(from, to int) int {
	if to > from {
		return to - 1
	}
	return to
}

// remapReorderedIndex maps idx -- any row's index BEFORE a move -- to its
// index after moving the row at "from" to boundary "to" (see
// moveTargetIndex). It mirrors the same remove-then-insert shift moveItem
// applies to Items, so callers can keep selection state (Selected, the
// multi-select set) pointing at the same logical rows across a reorder.
func remapReorderedIndex(idx, from, to int) int {
	target := moveTargetIndex(from, to)
	if idx == from {
		return target
	}
	j := idx
	if idx > from {
		j--
	}
	if j >= target {
		j++
	}
	return j
}

// moveItem relocates Items[from] to insertion boundary "to" (see
// rowInsertionIndex), preserving every other row's relative order, and
// returns the moved row's final index (see moveTargetIndex). The caller
// (onDrop) only ever passes a "from" already validated against
// len(Items).
func (l *ListBox) moveItem(from, to int) int {
	if from < 0 || from >= len(l.Items) {
		return from
	}
	target := moveTargetIndex(from, to)

	item := l.Items[from]
	rest := make([]string, 0, len(l.Items)-1)
	rest = append(rest, l.Items[:from]...)
	rest = append(rest, l.Items[from+1:]...)
	if target < 0 {
		target = 0
	}
	if target > len(rest) {
		target = len(rest)
	}

	out := make([]string, 0, len(l.Items))
	out = append(out, rest[:target]...)
	out = append(out, item)
	out = append(out, rest[target:]...)
	l.Items = out
	l.noteItems() // the drop reports its own damage
	return target
}

// IsSelected reports whether row i is a member of the multi-selection
// set. It is independent of MultiSelect + Selected, so it can be
// queried (and pre-seeded via SetSelection/ToggleSelect/SelectRange)
// even before multi-selection is switched on.
func (l *ListBox) IsSelected(i int) bool {
	return l.selected[i]
}

// SelectedIndices returns the selected rows in ascending order. The
// returned slice is a fresh copy the caller may mutate freely.
func (l *ListBox) SelectedIndices() []int {
	out := make([]int, 0, len(l.selected))
	for i := range l.selected {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

// SetSelection replaces the selection set with exactly the given
// indices. Indices outside [0, len(Items)) are silently dropped.
func (l *ListBox) SetSelection(indices ...int) {
	set := make(map[int]bool, len(indices))
	for _, i := range indices {
		if i < 0 || i >= len(l.Items) {
			continue
		}
		set[i] = true
	}
	old := l.selected
	l.selected = set
	l.markSelectionDiff(old, set)
}

// ClearSelection empties the selection set. Selected (the
// anchor/cursor row) is left untouched.
func (l *ListBox) ClearSelection() {
	old := l.selected
	l.selected = nil
	l.markSelectionDiff(old, nil)
}

// ToggleSelect flips row i's membership in the selection set.
// Out-of-range indices are a no-op.
func (l *ListBox) ToggleSelect(i int) {
	if i < 0 || i >= len(l.Items) {
		return
	}
	if l.selected == nil {
		l.selected = make(map[int]bool)
	}
	if l.selected[i] {
		delete(l.selected, i)
	} else {
		l.selected[i] = true
	}
	l.markItemRow(i)
}

// SelectRange selects the inclusive range of rows between a and b
// (either order accepted), replacing the current selection set. The
// range is clamped to [0, len(Items)); if the list is empty, or the
// clamped range is inverted, the resulting selection is empty.
func (l *ListBox) SelectRange(a, b int) {
	if a > b {
		a, b = b, a
	}
	if a < 0 {
		a = 0
	}
	if b >= len(l.Items) {
		b = len(l.Items) - 1
	}
	set := make(map[int]bool)
	for i := a; i <= b; i++ {
		set[i] = true
	}
	old := l.selected
	l.selected = set
	l.markSelectionDiff(old, set)
}

// --- Sectioned navigation lists -----------------------------------------
//
// A ListBox can group its rows under non-selectable section headers instead of
// presenting one flat run. This is the sidebar-navigator shape apps otherwise
// hand-roll (a "Favorites" caption over a run of places, a "Settings" caption
// over a run of categories): a caption row a screen reader announces as a
// heading, followed by selectable item rows a pointer or the arrow keys move
// between, skipping the captions.
//
// It is strictly additive. When Sections is empty (the default) the widget is
// byte-identical to the flat ListBox documented above: the flat Items slice is
// the model, and none of the code below runs. When Sections is non-empty the
// widget switches to sectioned mode: the flat Items slice is ignored, the
// selectable rows are the concatenation of every section's Items, and the
// Selected Observable, OnActivate, keyboard navigation and the multi-select
// clamp all address that flat item-index space (headers are never part of it).
// Sectioned mode is single-selection and, because a caption between two runs has
// no place in a drag-to-reorder gesture, disables Reorderable (DragData returns
// "" and AcceptsDrop returns false) — set one or the other, not both.

// ListSection is one labelled group of a sectioned ListBox: a non-selectable
// Title caption (drawn only when non-empty) followed by its selectable Items.
// It is the additive alternative to the flat [ListBox.Items] slice — see the
// Sections field and [NewSectionedListBox].
type ListSection struct {
	Title string
	Items []string
}

// lbRow is one laid-out VISUAL row of a sectioned ListBox: a non-selectable
// header (item < 0) carrying a section Title, or a selectable item row carrying
// its text and its flat selectable-item index.
type lbRow struct {
	header bool
	text   string
	item   int // flat selectable-item index; -1 for a header
}

// NewSectionedListBox builds a ListBox in sectioned mode: the given sections
// render as non-selectable header captions each followed by their selectable
// item rows. Selection, keyboard navigation and OnActivate address the flat
// concatenation of every section's items (headers are skipped). It is the
// section-aware sibling of [NewListBox]; everything else about the widget (the
// Selected / ScrollRow Observables, virtual scrolling, focus, accessibility) is
// identical, and passing no sections yields a plain flat ListBox.
func NewSectionedListBox(sections ...ListSection) *ListBox {
	lb := NewListBox(nil)
	lb.Sections = sections
	return lb
}

// sectioned reports whether the ListBox is in sectioned mode (at least one
// [ListSection] configured). In sectioned mode the flat Items slice is ignored;
// the selectable rows are grouped under non-selectable headers. When false the
// widget behaves exactly as it did before sections existed.
func (l *ListBox) sectioned() bool { return len(l.Sections) > 0 }

// itemCount is the number of SELECTABLE items: the flat Items length, or (in
// sectioned mode) the sum of the sections' item counts. Selection indices,
// keyboard navigation and the multi-select set all live in this flat item-index
// space; section headers are NOT part of it.
func (l *ListBox) itemCount() int {
	if !l.sectioned() {
		return len(l.Items)
	}
	n := 0
	for i := range l.Sections {
		n += len(l.Sections[i].Items)
	}
	return n
}

// rowCount is the number of VISUAL rows: one per Items entry in flat mode, or
// the items plus their section headers in sectioned mode. The scroll math
// (maxScrollRow, the scrollbar geometry) windows over visual rows, so a header
// occupies a row just like an item.
func (l *ListBox) rowCount() int {
	if !l.sectioned() {
		return len(l.Items)
	}
	n := 0
	for i := range l.Sections {
		if l.Sections[i].Title != "" {
			n++
		}
		n += len(l.Sections[i].Items)
	}
	return n
}

// flatItems is the flat list of selectable item strings: Items in flat mode, or
// the concatenation of every section's Items in sectioned mode. It is the item
// index space Selected, keyboard navigation and the multi-select set address;
// used where the actual string at an arbitrary index is needed (accessibility).
func (l *ListBox) flatItems() []string {
	if !l.sectioned() {
		return l.Items
	}
	out := make([]string, 0, l.itemCount())
	for i := range l.Sections {
		out = append(out, l.Sections[i].Items...)
	}
	return out
}

// sectionRows lays the visual rows out top to bottom: each section contributes a
// header row (only when its Title is non-empty) followed by one row per item,
// with a running flat item index. Only called in sectioned mode.
func (l *ListBox) sectionRows() []lbRow {
	rows := make([]lbRow, 0, l.rowCount())
	idx := 0
	for s := range l.Sections {
		sec := &l.Sections[s]
		if sec.Title != "" {
			rows = append(rows, lbRow{header: true, text: sec.Title, item: -1})
		}
		for _, it := range sec.Items {
			rows = append(rows, lbRow{text: it, item: idx})
			idx++
		}
	}
	return rows
}

// drawSectioned paints the sectioned ListBox: the same windowed, clipped,
// scrollbar-aware render as the flat Draw, but over the visual rows (headers +
// items). A header row is drawn as a muted caption on a SurfaceAlt band; an item
// row is drawn (and selection-highlighted) exactly as in flat mode, including
// the ItemRenderer content seam.
func (l *ListBox) drawSectioned(p painter.Painter, theme *Theme) {
	r := l.Bounds()
	rows := l.sectionRows()
	vr := l.visibleRows()
	overflow := len(rows) > vr

	cr := r // content rect: full bounds, minus the scrollbar gutter if any
	if overflow {
		cr.W -= scrollGutter()
	}

	// Rows are always clipped to the content rect: horizontally so a row wider
	// than the list stops at its edge (#481), and, while the list overflows,
	// vertically so a partial trailing row never bleeds past Bounds().H.
	clr, canClip := p.(painter.Clipper)
	if canClip {
		clr.PushClip(cr)
	}

	start := l.clampedScrollRow()
	end := start + vr
	if end > len(rows) {
		end = len(rows)
	}
	rh := l.rowHeight()
	sel := l.Selected().Get()
	for i := start; i < end; i++ {
		row := rows[i]
		y := r.Y + (i-start)*rh
		if row.header {
			l.drawSectionHeader(p, theme, cr, y, rh, row.text)
			continue
		}
		bg := theme.Surface
		ink := theme.OnSurface
		hi := row.item == sel
		if hi {
			bg = theme.Accent
			ink = accentInk(theme)
		}
		fillRect(p, cr.X, y, cr.W, rh, bg)
		if l.ItemRenderer != nil {
			rc := Rect{X: cr.X, Y: y, W: cr.W, H: rh}
			if canClip {
				clr.PushClip(hostRowClip(l.rowInkFont(), rc, r))
			}
			l.ItemRenderer(p, theme, rc, row.item, row.text, hi, ink)
			if canClip {
				clr.PopClip()
			}
		} else {
			textY := y + (rh-l.glyphHeight())/2
			l.drawText(p, cr.X+scaled(4), textY, row.text, ink)
		}
	}

	if canClip {
		clr.PopClip()
	}
	if overflow {
		l.drawScrollbar(p, theme, r)
	}
	l.drawFocusRing(p, theme, r)
}

// drawSectionHeader paints one non-selectable section caption: a SurfaceAlt band
// with the title in muted ink, visually distinct from the selectable item rows
// above and below it.
func (l *ListBox) drawSectionHeader(p painter.Painter, theme *Theme, cr Rect, y, rh int, title string) {
	fillRect(p, cr.X, y, cr.W, rh, theme.SurfaceAlt)
	textY := y + (rh-l.glyphHeight())/2
	l.drawText(p, cr.X+scaled(4), textY, title, mutedInk(theme))
}

// onClickSectioned handles a click in sectioned mode: it maps the pointer to a
// visual row and, when that row is a selectable item (never a header), moves
// Selected onto its flat item index and fires OnActivate. A click on a header,
// on empty space past the last row, or with a non-positive RowHeight selects
// nothing.
func (l *ListBox) onClickSectioned(ev Event) {
	if l.RowHeight <= 0 {
		return
	}
	if ev.Y < 0 { // Go truncates toward zero -- guard early.
		return
	}
	v := l.clampedScrollRow() + ev.Y/l.rowHeight()
	rows := l.sectionRows()
	if v >= len(rows) {
		return
	}
	row := rows[v]
	if row.header {
		return
	}
	l.Selected().Set(row.item)
	if l.OnActivate != nil {
		l.OnActivate(row.item)
	}
}

// scrollToSelectedSectioned keeps the selected item's VISUAL row within the
// window, mapping the flat selection index through the header rows above it. A
// selection that is not a currently-listed item (cleared, or out of range)
// scrolls nothing.
func (l *ListBox) scrollToSelectedSectioned() {
	sel := l.Selected().Get()
	v := -1
	for i, row := range l.sectionRows() {
		if !row.header && row.item == sel {
			v = i
			break
		}
	}
	if v < 0 {
		return
	}
	if v < l.ScrollRow().Get() {
		l.ScrollTo(v)
		return
	}
	vr := l.visibleRows()
	if vr <= 0 {
		return
	}
	if v >= l.ScrollRow().Get()+vr {
		l.ScrollTo(v - vr + 1)
	}
}

// Children exposes a sectioned ListBox's headers and items as synthetic
// accessibility proxies, in visual order, so [WalkA11y] announces each caption
// as a heading and each row as a list item (with "selected" on the current one).
// The proxies are non-visual — they are never laid out or painted, only the
// accessibility walk reads them. A flat ListBox holds no child widgets, so this
// returns nil and its accessibility is unchanged.
//
// The returned slice and its proxies are cached: they are reused and updated in
// place (bounds, "selected" marker) between calls while Sections is unchanged,
// and replaced when it changes. Callers must not retain them across calls nor
// modify them, and the UI must be driven from a single goroutine.
func (l *ListBox) Children() []Widget {
	if !l.sectioned() {
		return nil
	}
	if !l.kidsFresh() {
		rows := l.sectionRows()
		l.kidRows = rows
		l.kids = make([]Widget, len(rows))
		l.kidProxies = make([]*isoProxy, len(rows))
		for i, row := range rows {
			var pr *isoProxy
			if row.header {
				pr = &isoProxy{info: A11yInfo{Role: RoleHeading, Name: row.text}, id: "header:" + row.text}
			} else {
				pr = &isoProxy{info: A11yInfo{Role: RoleListItem, Name: row.text}, id: "item:" + row.text}
			}
			l.kidProxies[i] = pr
			l.kids[i] = pr
		}
	}
	// Geometry and the selected marker change without the rows changing, so
	// they are refreshed in place on every call (no allocation).
	r := l.Bounds()
	rh := l.rowHeight()
	start := l.clampedScrollRow()
	sel := l.Selected().Get()
	for i, row := range l.kidRows {
		pr := l.kidProxies[i]
		if !row.header {
			pr.info.Value = stateValue(row.item == sel, "selected")
		}
		pr.SetBounds(Rect{X: r.X, Y: r.Y + (i-start)*rh, W: r.W, H: rh})
	}
	return l.kids
}

// kidsFresh reports whether the cached accessibility proxies still describe
// the current Sections: it walks Sections against the cached rows without
// allocating, so an edit to a title or an item (Sections is a public field)
// is noticed on the very next call.
func (l *ListBox) kidsFresh() bool {
	if len(l.kids) != len(l.kidRows) || len(l.kidProxies) != len(l.kids) {
		return false
	}
	i, idx := 0, 0
	for s := range l.Sections {
		sec := &l.Sections[s]
		if sec.Title != "" {
			if i >= len(l.kidRows) || !l.kidRows[i].header || l.kidRows[i].text != sec.Title {
				return false
			}
			i++
		}
		for _, it := range sec.Items {
			if i >= len(l.kidRows) || l.kidRows[i].header || l.kidRows[i].text != it || l.kidRows[i].item != idx {
				return false
			}
			i++
			idx++
		}
	}
	if i != len(l.kidRows) {
		return false
	}
	// A caller that wrote into the returned slice (a nil, a foreign widget, or
	// one of our proxies moved to another slot) leaves a slot that is not the
	// proxy we put there: compare by identity and rebuild rather than trust it.
	for j, k := range l.kids {
		if k != Widget(l.kidProxies[j]) {
			return false
		}
	}
	return true
}
