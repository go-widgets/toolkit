// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"unicode/utf8"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit/vt"
)

// Terminal is a terminal emulator widget: the view of a [vt.Screen] (the
// model, which parses the output stream) plus the keyboard encoding,
// scrollback viewing, selection and copy/paste a terminal needs. The host
// writes a program's output with Write and receives what the user types,
// already encoded as a terminal sends it ("\r" for Enter, "\x1b[A" for the
// up arrow, "\x03" for Ctrl-C), through OnInput.
//
// It is safe for untrusted output by construction: the model has no reply
// channel and discards every string sequence (see package vt), so output
// can neither write the clipboard, nor make links, nor type into the
// shell. Pasted text is stripped of control characters (only tabs and
// line ends survive, as "\r") so a paste cannot smuggle an escape sequence
// into the input either.
//
// Keys: Ctrl+Shift+C / Cmd+C copy the selection, Ctrl+Shift+V / Cmd+V
// paste, Shift+PageUp / Shift+PageDown and the wheel scroll the history;
// every other key goes to the program. [Terminal.ClaimsKey] tells a host
// which keys to leave alone while the terminal has focus.
type Terminal struct {
	Base
	focusState
	Damager

	// Palette overrides the 16 standard colours; an entry left zero (A==0)
	// keeps xterm's default for that index. Changing it is not reported: call
	// MarkDirty afterwards (as after writing to Screen() directly).
	Palette [16]RGBA

	// OnInput receives the bytes the user typed (keys, pastes).
	OnInput func(s string)

	// OnResize is told the grid's new size when it changes, so the host can
	// tell the program (a pty's TIOCSWINSZ, or nothing). It fires from
	// SetBounds, SetFont, SetCellSize and SetPadding, and, for a font changed
	// some other way, from CheckFields or Draw.
	OnResize func(cols, rows int)

	// pinW / pinH, when positive, pin an explicit per-cell pixel size that
	// overrides the font-derived metrics (zero on an axis: derive that axis
	// from the font). Set by SetCellSize.
	pinW, pinH int

	// padPx is the SetPadding override in logical pixels, in force when padSet.
	padPx  int
	padSet bool
	padDev int // the device-pixel gap the grid was last fitted with

	screen  *vt.Screen
	offset  *mvvm.Observable[int]
	bounded bool

	selecting  bool
	hasSel     bool
	selA, selB vt.Pos
	cellW      int
	cellH      int
	fitted     fontStamp // the font the cell was resolved from

	// writing is set while Write moves the scroll offset itself: that move keeps
	// the view on the lines it shows, so Write reports the cells that changed
	// instead of the whole widget. snap / snapNext / dmgLo / dmgHi are the
	// buffers of that comparison, reused between writes.
	writing        bool
	snap, snapNext termSnap
	dmgLo, dmgHi   []int
}

// NewTerminal returns a terminal over a new cols x rows screen keeping
// scrollback lines of history (bounds: see [vt.New]). SetBounds refits the
// grid to the widget's size.
func NewTerminal(cols, rows, scrollback int) *Terminal {
	return &Terminal{screen: vt.New(cols, rows, scrollback)}
}

// Screen is the model the terminal shows.
func (t *Terminal) Screen() *vt.Screen {
	if t.screen == nil {
		t.screen = vt.New(80, 24, 1000)
	}
	return t.screen
}

// ScrollOffset is how many lines the view is scrolled back from the live
// bottom (0: following the output).
func (t *Terminal) ScrollOffset() *mvvm.Observable[int] {
	if t.offset == nil {
		t.offset = mvvm.NewObservable(0)
		// Every line moves when the view scrolls, unless Write did it to stay put.
		t.offset.Subscribe(func(int) {
			if !t.writing {
				t.MarkDirty()
			}
		})
	}
	return t.offset
}

// Write feeds program output to the screen. A view scrolled back stays on
// the lines it shows; a view at the bottom follows the output.
//
// When the terminal is hosted, the cells the output changed (and the cursor's
// old and new cell) are reported as one rectangle per changed row; output that
// moves every row (a scroll) reports the whole widget. A host that writes to
// [Terminal.Screen] directly must call MarkDirty itself.
func (t *Terminal) Write(p []byte) (int, error) {
	s := t.Screen()
	hosted := t.DamageSink() != nil
	if hosted {
		t.capture(&t.snap)
	}
	before := s.ScrollbackLen()
	t.writing = true
	n, err := s.Write(p)
	if off := t.ScrollOffset().Get(); off > 0 {
		t.ScrollOffset().Set(min(off+s.ScrollbackLen()-before, s.ScrollbackLen()))
	}
	t.writing = false
	if hosted {
		t.markWritten()
	}
	return n, err
}

// ScrollBy moves the view n lines back into the history (negative: toward
// the live bottom), clamped to the history.
func (t *Terminal) ScrollBy(n int) {
	t.ScrollOffset().Set(min(max(t.ScrollOffset().Get()+n, 0), t.Screen().ScrollbackLen()))
}

// Selection is the selected text ("" without a selection).
func (t *Terminal) Selection() string {
	if !t.hasSel {
		return ""
	}
	return t.Screen().Text(t.selA, t.selB)
}

// ClearSelection drops the selection.
func (t *Terminal) ClearSelection() {
	old := t.selState()
	t.hasSel, t.selecting = false, false
	t.markSelection(old)
}

// Copy puts the selection on the clipboard and reports whether there was one.
func (t *Terminal) Copy() bool {
	if !t.hasSel {
		return false
	}
	SetClipboardText(t.Selection())
	return true
}

// Paste sends the clipboard's text as input, without its control
// characters.
func (t *Terminal) Paste() {
	if s := SanitizePaste(ClipboardText()); s != "" {
		t.send(s)
	}
}

// SanitizePaste keeps the printable text of s, tabs, and line ends (as
// "\r", what Enter sends): an escape sequence, a C1 control or invalid
// UTF-8 in pasted text never reaches the program.
func SanitizePaste(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\r")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r':
			b.WriteByte('\r')
		case r == '\t':
			b.WriteByte('\t')
		case r < 0x20 || r >= 0x7f && r <= 0x9f || r == utf8.RuneError:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (t *Terminal) send(s string) {
	t.ClearSelection()
	t.ScrollOffset().Set(0)
	if t.OnInput != nil {
		t.OnInput(s)
	}
}

// SetBounds places the terminal and refits the grid to as many cells as
// the bounds hold (at least 1 x 1), telling OnResize when that changes it.
func (t *Terminal) SetBounds(r Rect) {
	old := t.Bounds()
	t.Base.SetBounds(r)
	t.bounded = true
	t.refit()
	if old.W != r.W || old.H != r.H { // a pure move is tracked by the scene
		t.MarkDirty()
	}
}

// SetCellSize pins an explicit per-cell pixel size, overriding the
// font-derived metrics, like [TerminalView.SetCellSize]: a non-positive value
// on an axis clears that axis's override, restoring derivation from the
// active font. Once bounds are established the grid is refitted at once and
// OnResize told if its size changed, as a resize would.
func (t *Terminal) SetCellSize(w, h int) {
	t.pinW, t.pinH = w, h
	if t.bounded {
		t.refit()
	}
	t.MarkDirty()
}

// SetFont sets this terminal's own font (any [Font], e.g. an OpenType face
// from [NewTrueTypeFont]); nil restores the active global font. It returns
// the Base like [Base.SetFont]. The cell size follows the font unless pinned
// by SetCellSize, so the grid is refitted and OnResize told when it changes.
func (t *Terminal) SetFont(f Font) *Base {
	t.Base.SetFont(f)
	if t.bounded {
		t.refit()
	}
	t.MarkDirty()
	return &t.Base
}

// DefaultTerminalPadding is the logical-pixel gap a Terminal leaves between
// its frame and the cell grid on every side until SetPadding says otherwise.
const DefaultTerminalPadding = 8

// maxTerminalPadding bounds SetPadding (logical pixels) so the scaled gap
// cannot overflow the fit arithmetic.
const maxTerminalPadding = 1024

// SetPadding sets the gap, in logical pixels (scaled like every other metric,
// by [MetricScale] and the touch density), between the widget's edge and the
// cell grid, at most 1024; 0 draws the grid flush against the frame and a
// negative value restores [DefaultTerminalPadding]. Once bounds are
// established the grid is refitted at once and OnResize told if its size
// changed, as a resize would. The gap in force is resolved when the grid is
// fitted (SetBounds, SetFont, SetCellSize, SetPadding), with the cell size,
// and is capped so that at least one cell still fits.
func (t *Terminal) SetPadding(px int) {
	t.padPx, t.padSet = min(max(px, 0), maxTerminalPadding), px >= 0
	if t.bounded {
		t.refit()
	}
	t.MarkDirty()
}

// SetFocused records focus and, when it changed, reports the terminal damaged
// (the focus ring).
func (t *Terminal) SetFocused(focused bool) {
	if t.focused != focused {
		t.focusState.SetFocused(focused)
		t.MarkDirty()
	}
}

// padding is the device-pixel gap between the frame and the grid.
func (t *Terminal) padding() int {
	if t.padSet {
		return scaled(t.padPx)
	}
	return scaled(DefaultTerminalPadding)
}

// CellWidth is the pixel width of one cell (0 before SetBounds).
func (t *Terminal) CellWidth() int { return t.cellW }

// CellHeight is the pixel height of one cell (0 before SetBounds).
func (t *Terminal) CellHeight() int { return t.cellH }

// refit resolves the cell size (the SetCellSize override on each axis where
// positive, else the font's metrics, as TerminalView) and refits the grid to the
// bounds, telling OnResize when that changes the grid.
func (t *Terminal) refit() {
	oc, or := t.Screen().Size()
	ow, oh, op := t.cellW, t.cellH, t.padDev
	t.fit()
	if nc, nr := t.Screen().Size(); nc != oc || nr != or || t.cellW != ow || t.cellH != oh || t.padDev != op {
		t.MarkDirty() // every cell moved
	}
}

func (t *Terminal) fit() {
	r := t.Bounds()
	t.fitted = stampFont(t.EffectiveFont())
	t.cellW, t.cellH = t.pinW, t.pinH
	if t.cellW <= 0 {
		t.cellW = gridCellAdvance(t.EffectiveFont())
	}
	if t.cellH <= 0 {
		t.cellH = gridCellHeight(t.EffectiveFont())
	}
	if t.cellW <= 0 || t.cellH <= 0 {
		return
	}
	// Resolved here, with the cell size, so Draw and posAt use the padding the
	// grid was fitted with even if the metric scale changed since.
	// Never more than leaves room for one cell, so the grid is not pushed
	// outside the box (a cell larger than the box already was).
	pad := max(min(t.padding(), min(r.W-t.cellW, r.H-t.cellH)/2), 0)
	t.padDev = pad
	cols, rows := max((r.W-2*pad)/t.cellW, 1), max((r.H-2*pad)/t.cellH, 1)
	s := t.Screen()
	if c, rw := s.Size(); c == cols && rw == rows {
		return
	}
	s.Resize(cols, rows)
	cols, rows = s.Size()
	t.ScrollBy(0)
	if t.OnResize != nil {
		t.OnResize(cols, rows)
	}
}

// xterm's 16 standard colours.
var termPalette = [16]RGBA{
	RGB(0x00, 0x00, 0x00), RGB(0xcd, 0x00, 0x00), RGB(0x00, 0xcd, 0x00), RGB(0xcd, 0xcd, 0x00),
	RGB(0x00, 0x00, 0xee), RGB(0xcd, 0x00, 0xcd), RGB(0x00, 0xcd, 0xcd), RGB(0xe5, 0xe5, 0xe5),
	RGB(0x7f, 0x7f, 0x7f), RGB(0xff, 0x00, 0x00), RGB(0x00, 0xff, 0x00), RGB(0xff, 0xff, 0x00),
	RGB(0x5c, 0x5c, 0xff), RGB(0xff, 0x00, 0xff), RGB(0x00, 0xff, 0xff), RGB(0xff, 0xff, 0xff),
}

// TerminalColor resolves a cell colour against palette (16 entries; zero
// entries fall back to xterm's) and def, the default colour.
func TerminalColor(c vt.Color, palette *[16]RGBA, def RGBA) RGBA {
	if r, g, b, ok := c.RGB(); ok {
		return RGB(r, g, b)
	}
	n, ok := c.Index()
	switch {
	case !ok:
		return def
	case n < 16:
		if palette[n].A != 0 {
			return palette[n]
		}
		return termPalette[n]
	case n < 232:
		n -= 16
		level := func(v uint8) uint8 {
			if v == 0 {
				return 0
			}
			return 55 + v*40
		}
		return RGB(level(n/36), level(n/6%6), level(n%6))
	}
	g := 8 + (n-232)*10
	return RGB(g, g, g)
}

// cellColors is the ink and ground a cell paints with.
func (t *Terminal) cellColors(c vt.Cell, fg0, bg0 RGBA) (fg, bg RGBA) {
	fgc := c.FG
	if n, ok := fgc.Index(); ok && n < 8 && c.Attr&vt.Bold != 0 {
		fgc = vt.Indexed(n + 8) // bold brightens, as xterm does
	}
	fg = TerminalColor(fgc, &t.Palette, fg0)
	bg = TerminalColor(c.BG, &t.Palette, bg0)
	if c.Attr&vt.Faint != 0 {
		fg = blendRGBA(fg, bg, 0.5)
	}
	if c.Attr&vt.Reverse != 0 {
		fg, bg = bg, fg
	}
	return fg, bg
}

func (t *Terminal) selected(p vt.Pos) bool {
	if !t.hasSel {
		return false
	}
	a, b := t.selA, t.selB
	if b.Before(a) {
		a, b = b, a
	}
	return !p.Before(a) && !b.Before(p)
}

// asciiCells holds the one-rune string of every ASCII rune. string(r)
// allocates once it escapes into a Painter, and a full redraw draws every
// cell: 1920 allocations per 80 × 24 frame before this table.
var asciiCells = func() (t [utf8.RuneSelf]string) {
	for i := range t {
		t[i] = string(rune(i))
	}
	return t
}()

// runeText is the text of a cell holding r, without an allocation for ASCII.
func runeText(r rune) string {
	if r >= 0 && r < utf8.RuneSelf {
		return asciiCells[r]
	}
	return string(r)
}

// glyphMargin is [TerminalView]'s for this terminal's font: how far past its
// cell, on the left and on the right, a glyph may paint.
func (t *Terminal) glyphMargin() int {
	m, _ := inkOverhang(t.EffectiveFont())
	return max(0, m)
}

// CheckFields implements [FieldChecker]: a font changed without
// [Terminal.SetFont] (the Font field assigned, or the global font replaced)
// refits the grid, tells OnResize and reports the whole widget, before the
// scene paints.
func (t *Terminal) CheckFields() {
	if t.bounded && stampFont(t.EffectiveFont()) != t.fitted {
		t.refit()
		t.MarkDirty()
	}
}

// Draw paints the visible lines (scrolled back by ScrollOffset), the
// selection, the cursor (when shown and following the output) and the
// focus ring.
//
// A font changed without [Terminal.SetFont] is taken up by
// [Terminal.CheckFields] in a scene, and here for a host that calls Draw
// itself: the grid is refitted, OnResize told, and the whole widget reported.
func (t *Terminal) Draw(p painter.Painter, theme *Theme) {
	if t.bounded && stampFont(t.EffectiveFont()) != t.fitted {
		t.refit()
		t.MarkDirty()
	}
	r := t.Bounds()
	// An empty box paints nothing; the focus ring's r.W-2 would wrap for a
	// width near MinInt.
	if r.Empty() {
		return
	}
	fg0, bg0 := theme.OnSurface, theme.Surface
	fillRect(p, r.X, r.Y, r.W, r.H, bg0)
	if t.cellW <= 0 || t.cellH <= 0 {
		return
	}
	s := t.Screen()
	cols, rows := s.Size()
	first := s.ScrollbackLen() - t.ScrollOffset().Get()
	pad := t.padDev
	cx, cy, vis := s.Cursor()
	vis = vis && t.ScrollOffset().Get() == 0
	clr, canClip := p.(painter.Clipper)
	margin := 0
	if canClip {
		margin = t.glyphMargin()
	}
	// A cell can be larger than the box, the grid being at least 1 x 1: then the
	// whole of what follows is cut at the widget's edge, where its damage stops.
	if canClip && (t.cellW > r.W || t.cellH > r.H) {
		clr.PushClip(painter.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H})
		defer clr.PopClip()
	} else if canClip && (cols > (r.W-pad)/t.cellW || rows > (r.H-pad)/t.cellH) {
		// So is a grid larger than the box: a host called Screen().Resize.
		clr.PushClip(painter.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H})
		defer clr.PopClip()
	}
	// A painter that cannot clip is handed nothing that leaves the widget:
	// fills are intersected with it, and a glyph is drawn only where the cell,
	// and the font's own glyph box if that is larger, lie wholly inside.
	fill := func(x, y, w, h int, c RGBA) {
		q := painter.Rect{X: x, Y: y, W: w, H: h}.Intersect(r)
		fillRect(p, q.X, q.Y, q.W, q.H, c)
	}
	var fontW, fontH int
	if !canClip {
		f := t.EffectiveFont()
		fontW, fontH = gridCellAdvance(f), gridCellHeight(f)
	}
	// A glyph never leaves its cell's row, nor the columns x0 to x1 (at most
	// the margin past its cell), nor the widget: the damage of one cell is then
	// bounded whatever the font's metrics say. The cell itself is never cut.
	glyph := func(x, y, x0, x1 int, ru rune, fg RGBA) {
		if !canClip {
			box := painter.Rect{X: x, Y: y, W: max(t.cellW, fontW), H: max(t.cellH, fontH)}
			if box.Intersect(r) != box {
				return
			}
		}
		if canClip {
			x0 = max(x0, r.X)
			x1 = min(x1, max(r.X+r.W, x+t.cellW))
			clr.PushClip(painter.Rect{X: x0, Y: y, W: x1 - x0, H: t.cellH})
		}
		t.drawText(p, x, y, runeText(ru), fg)
		if canClip {
			clr.PopClip()
		}
	}
	// shown is what a cell paints with, under the selection and the cursor.
	shown := func(c vt.Cell, row, col int) (fg, bg RGBA) {
		fg, bg = t.cellColors(c, fg0, bg0)
		if t.selected(vt.Pos{Line: first + row, Col: col}) {
			fg, bg = bg0, theme.Accent
		}
		if vis && col == cx && row == cy {
			fg, bg = bg, fg
		}
		return fg, bg
	}
	for row := 0; row < rows; row++ {
		line := s.Line(first + row)
		if len(line) > cols {
			line = line[:cols]
		}
		y := r.Y + pad + row*t.cellH
		// Where ink leans out of its cell, every background of the row comes
		// first, so that a cell's background does not cover what its neighbour
		// leans into it. Ink that stays in its cell needs no second pass.
		if margin > 0 {
			for col, c := range line {
				if _, bg := shown(c, row, col); bg != bg0 {
					fill(r.X+pad+col*t.cellW, y, t.cellW, t.cellH, bg)
				}
			}
		}
		for col, c := range line {
			fg, bg := shown(c, row, col)
			x := r.X + pad + col*t.cellW
			if margin == 0 && bg != bg0 {
				fill(x, y, t.cellW, t.cellH, bg)
			}
			if c.Rune != 0 && c.Rune != ' ' && c.Attr&vt.Conceal == 0 {
				m := margin
				x0, x1 := x-m, x+t.cellW+m
				// The selection and the block cursor ink the glyph for their
				// own ground. On another ground that colour may not show, so
				// the ink that leans there keeps the cell's own, in a call of
				// its own: inside a selected run one call still does it. Each
				// pixel is inked once: a second pass would fringe the
				// antialiasing.
				if m > 0 {
					if own, _ := t.cellColors(c, fg0, bg0); own != fg {
						left, right := own, own
						if col > 0 {
							if _, g := shown(line[col-1], row, col-1); g == bg {
								left = fg
							}
						}
						if col+1 < len(line) {
							if _, g := shown(line[col+1], row, col+1); g == bg {
								right = fg
							}
						}
						if left != fg {
							glyph(x, y, x0, x, c.Rune, left)
							x0 = x
						}
						if right != fg {
							glyph(x, y, x+t.cellW, x1, c.Rune, right)
							x1 = x + t.cellW
						}
					}
				}
				glyph(x, y, x0, x1, c.Rune, fg)
			}
			if c.Attr&vt.Underline != 0 {
				fill(x, y+t.cellH-1, t.cellW, 1, fg)
			}
			if c.Attr&vt.Strike != 0 {
				fill(x, y+t.cellH/2, t.cellW, 1, fg)
			}
		}
	}
	t.drawFocusRing(p, theme, r)
}

// termKeys are the named keys and the bytes a terminal sends for them.
var termKeys = map[string]string{
	"Enter": "\r", "Backspace": "\x7f", "Tab": "\t", "Escape": "\x1b",
	"ArrowUp": "\x1b[A", "ArrowDown": "\x1b[B", "ArrowRight": "\x1b[C", "ArrowLeft": "\x1b[D",
	"Home": "\x1b[H", "End": "\x1b[F", "Insert": "\x1b[2~", "Delete": "\x1b[3~",
	"PageUp": "\x1b[5~", "PageDown": "\x1b[6~",
	"F1": "\x1bOP", "F2": "\x1bOQ", "F3": "\x1bOR", "F4": "\x1bOS",
}

// termAction is what a key press does in a terminal.
type termAction int

const (
	termNone termAction = iota
	termSend
	termCopy
	termPaste
	termScrollUp
	termScrollDown
)

// keyAction decides what ev does, and the bytes to send for termSend.
func keyAction(ev Event) (termAction, string) {
	code := ev.Code
	clip := ev.Meta || ev.Ctrl && ev.Shift
	switch {
	case clip && (code == "c" || code == "C"):
		return termCopy, ""
	case clip && (code == "v" || code == "V"):
		return termPaste, ""
	case ev.Shift && code == "PageUp":
		return termScrollUp, ""
	case ev.Shift && code == "PageDown":
		return termScrollDown, ""
	case ev.Shift && code == "Tab":
		return termSend, "\x1b[Z"
	case ev.Meta:
		return termNone, "" // the platform's own shortcuts
	}
	if seq, ok := termKeys[code]; ok {
		if ev.Alt {
			seq = "\x1b" + seq
		}
		return termSend, seq
	}
	if len(code) != 1 {
		return termNone, ""
	}
	c := code[0]
	switch {
	case ev.Ctrl && (c >= 'a' && c <= 'z' || c >= '@' && c <= '_'):
		return termSend, string(rune(c & 0x1f))
	case ev.Ctrl && c == ' ':
		return termSend, "\x00"
	case ev.Alt && c >= ' ' && c < 0x7f:
		return termSend, "\x1b" + code
	}
	return termNone, ""
}

// ClaimsKey reports whether the terminal acts on ev, a key press: a host
// with global shortcuts gives the terminal the keys it claims while it has
// focus (Ctrl-C, Ctrl-D, Ctrl-L, Ctrl-R, Ctrl-W, Ctrl-U, arrows, ...).
func (t *Terminal) ClaimsKey(ev Event) bool {
	a, _ := keyAction(ev)
	return a != termNone
}

func (t *Terminal) posAt(x, y int) vt.Pos {
	s := t.Screen()
	cols, rows := s.Size()
	pad := t.padDev
	col := min(max((x-pad)/max(t.cellW, 1), 0), cols-1)
	row := min(max((y-pad)/max(t.cellH, 1), 0), rows-1)
	return vt.Pos{Line: s.ScrollbackLen() - t.ScrollOffset().Get() + row, Col: col}
}

// OnEvent handles typing, the clipboard keys, scrolling and selection.
func (t *Terminal) OnEvent(ev Event) {
	if t.Disabled().Get() {
		return
	}
	old := t.selState()
	t.onEvent(ev)
	t.markSelection(old)
}

func (t *Terminal) onEvent(ev Event) {
	switch ev.Kind {
	case EventChar:
		if ev.Code == "" {
			return
		}
		if ev.Alt {
			t.send("\x1b" + ev.Code)
			return
		}
		t.send(ev.Code)
	case EventKeyDown:
		a, seq := keyAction(ev)
		_, rows := t.Screen().Size()
		switch a {
		case termSend:
			t.send(seq)
		case termCopy:
			t.Copy()
		case termPaste:
			t.Paste()
		case termScrollUp:
			t.ScrollBy(rows)
		case termScrollDown:
			t.ScrollBy(-rows)
		}
	case EventScroll:
		t.ScrollBy(-ev.Delta)
	case EventClick:
		t.selA = t.posAt(ev.X, ev.Y)
		t.selB = t.selA
		t.selecting, t.hasSel = true, false
	case EventMouseDrag:
		if t.selecting {
			t.selB = t.posAt(ev.X, ev.Y)
			t.hasSel = t.selA != t.selB
		}
	case EventMouseUp:
		t.selecting = false
	}
}

// A11y reports the terminal as a textbox whose value is the visible text.
func (t *Terminal) A11y() A11yInfo {
	s := t.Screen()
	cols, rows := s.Size()
	first := s.ScrollbackLen() - t.ScrollOffset().Get()
	return A11yInfo{Role: RoleTextbox, Name: "Terminal", Disabled: t.Disabled().Get(),
		Value: s.Text(vt.Pos{Line: first}, vt.Pos{Line: first + rows - 1, Col: cols - 1})}
}

var _ Accessible = (*Terminal)(nil)
