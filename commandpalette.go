// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"github.com/go-widgets/mvvm"
	"strings"

	"github.com/go-widgets/painter"
)

// PaletteCommand is one entry in a CommandPalette: a human-readable Label the
// user searches for and an Action to run when it is chosen. Action may be nil
// (e.g. a placeholder or disabled entry); activating such a command simply
// dismisses the palette without running anything.
type PaletteCommand struct {
	Label  string
	Action func()
}

// CommandPalette is a centered overlay that combines a search-query input row
// with a filtered, keyboard-navigable list of commands — the "Ctrl+Shift+P"
// palette pattern. It layers a SearchEntry-style query field over a ListBox-
// style result list and, like ContextMenu, catches an outside-click anywhere
// on its surface to dismiss itself.
//
// The palette's own Bounds is the whole surface it may cover (so it can catch
// an outside-click anywhere); the panel is measured and centered inside that
// frame, and incoming event coordinates are in that same surface frame.
//
// The selection index always addresses the FILTERED list (the indices returned
// by filtered()), never Commands directly, and is re-clamped after any mutation
// to the query so it can never point past the end of a shrinking list.
//
// The query string and selection index are private so every mutation flows
// through the clamping accessors (SetQuery / SetSelected / MoveSelection) or the
// key-feed (HandleKey); this lets a host — e.g. the wasmdesk Spotlight — drive
// and read the palette (Query, Selected, FilteredCommands) instead of
// re-implementing the filter + navigation itself, while the invariant above
// always holds.
type CommandPalette struct {
	Base
	Commands  []PaletteCommand
	query     string
	selected  int
	scroll    int
	visible   *mvvm.Observable[bool] // reactive via Visible()
	OnDismiss func()
}

// Visible is reactive state as a shared [mvvm.Observable]; edits Set it. Lazily created.
func (c *CommandPalette) Visible() *mvvm.Observable[bool] {
	if c.visible == nil {
		c.visible = mvvm.NewObservable[bool](false)
	}
	return c.visible
}

// Query returns the current search text. Host-driver accessor: pair with
// SetQuery to read/write the query without touching internal state.
func (c *CommandPalette) Query() string { return c.query }

// SetQuery replaces the search text and re-clamps the selection into the newly
// filtered list, exactly as typing would. Use it to seed or override the query
// from a host.
func (c *CommandPalette) SetQuery(q string) {
	c.query = q
	c.clampSelected()
}

// Selected returns the current selection index within the FILTERED list.
func (c *CommandPalette) Selected() int { return c.selected }

// SetSelected sets the selection index (clamped into the filtered list).
func (c *CommandPalette) SetSelected(i int) {
	c.selected = i
	c.clampSelected()
}

// MoveSelection shifts the selection by delta (negative = up, positive = down)
// within the filtered list, clamped at both ends (no wraparound), matching the
// ArrowUp/ArrowDown behaviour.
//
// A selection left past the end (Commands shrank under it) highlights no row, so
// it counts as standing just after the last one: a move up lands on the last row.
func (c *CommandPalette) MoveSelection(delta int) {
	c.selected = min(c.selected, len(c.filtered())) + delta
	c.clampSelected()
}

// FilteredCommands returns the commands currently visible under the query, in
// display order — the exact list the result rows render. A host can read it to
// mirror the palette's filtering (e.g. to show a live count) without duplicating
// the match logic.
func (c *CommandPalette) FilteredCommands() []PaletteCommand {
	idx := c.filtered()
	out := make([]PaletteCommand, len(idx))
	for i, ci := range idx {
		out[i] = c.Commands[ci]
	}
	return out
}

// PaletteMinW is the floor on the panel width so a palette of short labels
// still reads as a dialog.
const PaletteMinW = 240

// PaletteRowH is the pixel height of every row (the query row and each result
// row).
const PaletteRowH = 18

// PaletteMaxRows caps how many result rows the panel shows at once; a broader
// query's remaining matches are reachable by scrolling (see scroll), so the
// panel never grows taller than one query row plus PaletteMaxRows results.
const PaletteMaxRows = 12

// PalettePadX is the horizontal padding between the panel border and its text
// content.
const PalettePadX = 8

// palettePadY is the vertical inset above the query row and below the last
// result row.
const palettePadY = 4

// paletteCaret is the trailing marker drawn after the query text to hint at the
// text-entry caret. The toolkit's bitmap font has no blinking-caret glyph, so
// underscore stands in.
const paletteCaret = "_"

// NewCommandPalette builds a hidden CommandPalette over the given commands.
// Query starts empty and Selected at 0; call Open to show it.
func NewCommandPalette(cmds []PaletteCommand) *CommandPalette {
	return &CommandPalette{Commands: cmds}
}

// Open shows the palette, clearing any prior query and selection so it always
// reopens in a fresh state.
func (c *CommandPalette) Open() {
	c.Visible().Set(true)
	c.query = ""
	c.selected = 0
	c.scroll = 0
}

// visibleRows is how many result rows the panel shows: the filtered count capped
// at PaletteMaxRows.
func (c *CommandPalette) visibleRows() int {
	n := len(c.filtered())
	if n > PaletteMaxRows {
		n = PaletteMaxRows
	}
	return n
}

// maxScroll is the highest scroll that still fills the result window:
// len(filtered) - PaletteMaxRows, floored at 0.
func (c *CommandPalette) maxScroll() int {
	m := len(c.filtered()) - PaletteMaxRows
	if m < 0 {
		m = 0
	}
	return m
}

// clampScroll pins scroll into [0, maxScroll] without mutating anything else.
func (c *CommandPalette) clampScroll() {
	if c.scroll < 0 {
		c.scroll = 0
	}
	if m := c.maxScroll(); c.scroll > m {
		c.scroll = m
	}
}

// scrollSelectedIntoView nudges scroll so the selected result stays within the
// PaletteMaxRows-tall window, keeping ArrowUp/ArrowDown navigation visible past
// the fold.
func (c *CommandPalette) scrollSelectedIntoView() {
	if c.selected < c.scroll {
		c.scroll = c.selected
	} else if c.selected >= c.scroll+PaletteMaxRows {
		c.scroll = c.selected - PaletteMaxRows + 1
	}
	c.clampScroll()
}

// Dismiss hides the palette and resets its query + selection. It does NOT call
// OnDismiss itself: OnDismiss is a cancellation signal invoked only by the
// event handlers that dismiss on user intent (Escape / outside-click), mirroring
// how ContextMenu keeps activation and cancellation on separate paths.
func (c *CommandPalette) Dismiss() {
	c.Visible().Set(false)
	c.query = ""
	c.selected = 0
	c.scroll = 0
}

// filtered returns indices of Commands whose Label contains Query,
// case-insensitively (substring match, not fuzzy/subsequence). An empty Query
// matches everything.
func (c *CommandPalette) filtered() []int {
	q := strings.ToLower(c.query)
	var out []int
	for i, cmd := range c.Commands {
		if q == "" || strings.Contains(strings.ToLower(cmd.Label), q) {
			out = append(out, i)
		}
	}
	return out
}

// clampSelected keeps Selected inside [0, len(filtered())-1]. On an empty
// filtered list Selected pins to 0, and clampScroll brings the scroll back to 0
// with it. Called after every Query mutation so a shrinking list never leaves
// Selected dangling past the end.
func (c *CommandPalette) clampSelected() {
	c.clampScroll()
	n := len(c.filtered())
	if n == 0 {
		c.selected = 0
		return
	}
	if c.selected < 0 {
		c.selected = 0
	}
	if c.selected >= n {
		c.selected = n - 1
	}
	c.scrollSelectedIntoView()
}

// panelBounds measures the panel and centers it inside the surface (Bounds()).
// Width is the widest visible label (query + caret and every filtered label)
// plus horizontal padding, floored at PaletteMinW. Height is one query row plus
// one row per filtered command, plus the top+bottom vertical inset.
func (c *CommandPalette) panelBounds() Rect {
	rows := c.filtered()
	w := PaletteMinW
	if lw := c.textWidth(c.query+paletteCaret) + 2*PalettePadX; lw > w {
		w = lw
	}
	for _, i := range rows {
		if lw := c.textWidth(c.Commands[i].Label) + 2*PalettePadX; lw > w {
			w = lw
		}
	}
	h := (1+c.visibleRows())*PaletteRowH + 2*palettePadY
	surf := c.Bounds()
	x := surf.X + (surf.W-w)/2
	y := surf.Y + (surf.H-h)/2
	return Rect{X: x, Y: y, W: w, H: h}
}

// Draw paints the centered panel when Visible: a query row (the current Query
// plus a trailing caret marker) followed by one row per filtered command, with
// the Selected filtered row highlighted in Theme.Accent. Nothing is drawn when
// hidden. An empty filtered list still renders the panel with just the query
// row.
func (c *CommandPalette) Draw(p painter.Painter, theme *Theme) {
	if !c.Visible().Get() {
		return
	}
	pb := c.panelBounds()
	fillRect(p, pb.X, pb.Y, pb.W, pb.H, theme.Surface)
	strokePopupBorder(p, pb, theme)

	// Query row.
	qy := pb.Y + palettePadY
	textOff := (PaletteRowH - c.glyphHeight()) / 2
	c.drawText(p, pb.X+PalettePadX, qy+textOff, c.query+paletteCaret, theme.OnSurface)

	// Result rows: only the PaletteMaxRows-tall window starting at scroll is
	// painted, so a broad query's matches past the fold are reachable by
	// scrolling instead of growing the panel off-screen. At scroll == 0 with a
	// list that fits, the window is the whole list and this is byte-identical to
	// the unwindowed render.
	c.clampScroll()
	all := c.filtered()
	end := c.scroll + PaletteMaxRows
	if end > len(all) {
		end = len(all)
	}
	for win, i := range all[c.scroll:end] {
		abs := c.scroll + win
		ry := pb.Y + palettePadY + (win+1)*PaletteRowH
		ink := theme.OnSurface
		if abs == c.selected {
			fillRect(p, pb.X+1, ry, pb.W-2, PaletteRowH, theme.Accent)
			ink = accentInk(theme)
		}
		c.drawText(p, pb.X+PalettePadX, ry+textOff, c.Commands[i].Label, ink)
	}
}

// OnEvent drives the palette while Visible: EventChar appends to Query,
// Backspace trims it, ArrowUp/ArrowDown move Selected within the filtered list
// (clamped, no wraparound — matching ListBox/ContextMenu), Enter/row-click runs
// the selected command then dismisses, and Escape / outside-click dismisses and
// fires OnDismiss. Events while hidden are ignored.
func (c *CommandPalette) OnEvent(ev Event) {
	if !c.Visible().Get() || c.Disabled().Get() {
		return
	}
	switch ev.Kind {
	case EventChar, EventKeyDown:
		c.HandleKey(ev)
	case EventScroll:
		// Wheel over the panel shifts the result window so matches beyond
		// PaletteMaxRows are reachable.
		c.scroll += ev.Delta
		c.clampScroll()
	case EventClick:
		c.onClick(ev)
	}
}

// HandleKey feeds one keyboard event to the palette so a host can drive it
// directly (the wasmdesk Spotlight forwards its key events here): a printable
// EventChar extends the query + re-filters, Backspace trims it, ArrowUp/
// ArrowDown move the selection, Enter activates the selected command, and
// Escape dismisses (firing OnDismiss). Non-keyboard events are ignored. Unlike
// OnEvent it does not gate on Visible, so a host managing its own visibility can
// still feed keys; it is the exact keyboard path OnEvent routes through.
func (c *CommandPalette) HandleKey(ev Event) {
	if c.Disabled().Get() {
		return
	}
	switch ev.Kind {
	case EventChar:
		if ev.Code == "" {
			return
		}
		c.query += ev.Code
		c.clampSelected()
	case EventKeyDown:
		c.onKey(ev.Code)
	}
}

// onKey handles the keyboard commands routed from OnEvent.
func (c *CommandPalette) onKey(code string) {
	switch code {
	case "Backspace":
		runes := []rune(c.query)
		if len(runes) > 0 {
			c.query = string(runes[:len(runes)-1])
			c.clampSelected()
		}
	case "ArrowDown":
		c.MoveSelection(1)
	case "ArrowUp":
		c.MoveSelection(-1)
	case "Enter":
		c.activate()
	case "Escape":
		c.Dismiss()
		if c.OnDismiss != nil {
			c.OnDismiss()
		}
	}
}

// onClick routes a click: onto a result row it selects + runs that command;
// anywhere outside the panel it dismisses (firing OnDismiss). A click inside the
// panel but not on a result row (the query row or padding) is ignored.
func (c *CommandPalette) onClick(ev Event) {
	pb := c.panelBounds()
	inside := ev.X >= pb.X && ev.X < pb.X+pb.W && ev.Y >= pb.Y && ev.Y < pb.Y+pb.H
	if !inside {
		c.Dismiss()
		if c.OnDismiss != nil {
			c.OnDismiss()
		}
		return
	}
	// Row 0 is the query row; result rows start at row 1.
	rel := ev.Y - (pb.Y + palettePadY)
	if rel < PaletteRowH {
		return // query row / above the first result
	}
	// rel >= PaletteRowH here (the query row was handled above), so the window
	// row is >= 0; map it back to an absolute filtered index through the scroll
	// offset so a click after scrolling runs the right command.
	abs := c.scroll + rel/PaletteRowH - 1
	if abs >= len(c.filtered()) {
		return
	}
	c.selected = abs
	c.activate()
}

// activate runs the currently selected command's Action (if any) and then
// dismisses the palette. It is safe on an empty filtered list and on a nil
// Action: both simply dismiss without running anything.
func (c *CommandPalette) activate() {
	f := c.filtered()
	if c.selected < len(f) {
		if action := c.Commands[f[c.selected]].Action; action != nil {
			action()
		}
	}
	c.Dismiss()
}
