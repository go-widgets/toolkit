// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/vt"
)

// Terminal is a terminal emulator widget: the view of a [vt.Term] (the
// model, github.com/go-widgets/vt, which parses the output stream and owns
// the scrollback, the view's offset, the damage and the selection) plus the
// keyboard encoding, scrollback viewing and copy/paste a terminal needs. The
// host writes a program's output with Write and receives what the user types,
// already encoded as a terminal sends it ("\r" for Enter, "\x1b[A" for the
// up arrow, "\x03" for Ctrl-C), through OnInput.
//
// It is safe for untrusted output by construction: the model has no reply
// channel unless the host sets one, and discards every string sequence (see
// package vt), so output can neither write the clipboard, nor make links, nor
// type into the shell. Pasted text is stripped of control characters and of
// Unicode format characters (category Cf, the bidirectional overrides among
// them); only tabs and line ends survive, as "\r", so a paste cannot smuggle
// an escape sequence into the input either. When the program asked for
// bracketed paste (mode 2004) the paste is wrapped in ESC[200~ and ESC[201~.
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

	// OnResize is told the grid's new size when SetBounds changes it, so
	// the host can tell the program (a pty's TIOCSWINSZ, or nothing).
	OnResize func(cols, rows int)

	// pinW / pinH, when positive, pin an explicit per-cell pixel size that
	// overrides the font-derived metrics (zero on an axis: derive that axis
	// from the font). Set by SetCellSize.
	pinW, pinH int

	// padPx is the SetPadding override in logical pixels, in force when padSet.
	padPx  int
	padSet bool
	padDev int // the device-pixel gap the grid was last fitted with

	screen  *vt.Term
	offset  *mvvm.Observable[int]
	bounded bool

	// selecting is a mouse drag in progress from anchor; anchorTok is the
	// numbering the anchor was taken in (a change of it ends the drag). The
	// selection itself belongs to the model.
	selecting bool
	anchor    vt.Pos
	anchorTok termNumbering
	cellW     int
	cellH     int

	// writing is set while the scroll offset follows the model (a Write moved
	// it to keep the view on the lines it shows): that is not a scroll by the
	// user, so it does not damage the whole widget. dmgLo / dmgHi / dmgRows are
	// the buffers of the damage a Write reads, reused between writes.
	writing      bool
	dmgLo, dmgHi []int
	dmgRows      []int
}

// NewTerminal returns a terminal over a new cols x rows screen keeping
// scrollback lines of history. The size is clamped to [1, vt.MaxCols] x
// [1, vt.MaxRows] and the scrollback to [0, vt.MaxScrollback]. SetBounds
// refits the grid to the widget's size.
func NewTerminal(cols, rows, scrollback int) *Terminal {
	s := vt.New(min(max(cols, 1), vt.MaxCols), min(max(rows, 1), vt.MaxRows))
	s.SetScrollbackLimit(scrollback)
	return &Terminal{screen: s}
}

// Screen is the model the terminal shows: a [vt.Term] of
// github.com/go-widgets/vt (it used to return the in-repo
// toolkit/vt Screen, a different type: a breaking change).
func (t *Terminal) Screen() *vt.Term {
	if t.screen == nil {
		t.screen = vt.New(80, 24)
		t.screen.SetScrollbackLimit(1000)
	}
	return t.screen
}

// ScrollOffset is how many lines the view is scrolled back from the live
// bottom (0: following the output). The model owns the offset; setting this
// value scrolls it.
func (t *Terminal) ScrollOffset() *mvvm.Observable[int] {
	s := t.Screen()
	if t.offset == nil {
		t.offset = mvvm.NewObservable(s.ViewOffset())
		// Every line moves when the view scrolls, unless the model did it to stay put.
		t.offset.Subscribe(func(v int) {
			if t.writing {
				return
			}
			s.ScrollView(v - s.ViewOffset())
			if got := s.ViewOffset(); got != v { // clamped by the history, or on the alternate screen
				t.offset.Set(got)
			}
			t.MarkDirty()
		})
	}
	t.syncOffset()
	return t.offset
}

// syncOffset makes the observable say what the model's view offset is, without
// reporting damage: the model moved it itself (output while scrolled back).
func (t *Terminal) syncOffset() {
	if t.offset != nil && t.offset.Get() != t.Screen().ViewOffset() {
		t.writing = true
		t.offset.Set(t.Screen().ViewOffset())
		t.writing = false
	}
}

// Write feeds program output to the screen. A view scrolled back stays on
// the lines it shows; a view at the bottom follows the output.
//
// When the terminal is hosted, the cells the output wrote (and the cursor's
// old and new cell) are reported as one rectangle per changed row; output that
// moves every row (a scroll), and any output while the view is scrolled back,
// reports the whole widget. A selection the output touched is cleared by the
// model and its cells are reported too. A host that writes to [Terminal.Screen]
// directly must call MarkDirty itself.
func (t *Terminal) Write(p []byte) (int, error) {
	s := t.Screen()
	hosted := t.DamageSink() != nil
	var (
		cur0 termCursor
		sel0 termSel
		ev0  uint64
	)
	if hosted {
		s.ClearDamage()
		cur0, sel0, ev0 = t.cursorState(), t.selState(), s.Evicted()
	}
	s.Write(p)
	t.syncOffset()
	if hosted {
		t.markWritten(cur0, sel0, ev0)
	}
	return len(p), nil
}

// ScrollBy moves the view n lines back into the history (negative: toward
// the live bottom), clamped to the history.
func (t *Terminal) ScrollBy(n int) {
	t.ScrollOffset().Set(min(max(t.ScrollOffset().Get()+n, 0), t.Screen().ScrollbackLen()))
}

// Selection is the selected text ("" without a selection). The model owns the
// selection: it follows its text into the history, and is cleared when the
// text under it changes, the screen is resized or switched.
func (t *Terminal) Selection() string {
	return t.Screen().SelectionText()
}

// ClearSelection drops the selection.
func (t *Terminal) ClearSelection() {
	old := t.selState()
	t.selecting = false
	t.Screen().ClearSelection()
	t.markSelection(old)
}

// Copy puts the selection on the clipboard and reports whether there was one.
func (t *Terminal) Copy() bool {
	if _, _, ok := t.Screen().Selection(); !ok {
		return false
	}
	SetClipboardText(t.Selection())
	return true
}

// Paste sends the clipboard's text as input, without its control characters.
// When the program enabled bracketed paste (DECSET 2004) the text is wrapped
// in ESC[200~ and ESC[201~, so the program can tell a paste from typing; the
// text cannot contain the closing sequence (see [SanitizePaste]).
func (t *Terminal) Paste() {
	s := SanitizePaste(ClipboardText())
	if s == "" {
		return
	}
	if t.Screen().Has(vt.ModeBracketedPaste) {
		s = "\x1b[200~" + s + "\x1b[201~"
	}
	t.send(s)
}

// SanitizePaste keeps the printable text of s, tabs, and line ends (as
// "\r", what Enter sends): an escape sequence, a C1 control, a Unicode
// format character (category Cf: zero-width and bidirectional controls that
// hide or reorder what a command says) or invalid UTF-8 in pasted text never
// reaches the program. The bracketed-paste terminator ESC[201~ is removed
// before the escape characters are, so it cannot close the paste; what is left
// of a terminator that another one was nested in ("ESC[2ESC[201~01~") is the
// plain text "[201~", without its ESC. A real U+FFFD is kept, being valid text.
func SanitizePaste(s string) string {
	s = strings.ReplaceAll(s, "\x1b[201~", "")
	s = strings.ReplaceAll(s, "\r\n", "\r")
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case r == '\n' || r == '\r':
			b.WriteByte('\r')
		case r == '\t':
			b.WriteByte('\t')
		case r == utf8.RuneError && n == 1: // invalid UTF-8
		case r < 0x20 || r >= 0x7f && r <= 0x9f || unicode.Is(unicode.Cf, r):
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
// positive, else the font's advance and height) and refits the grid to the
// bounds, telling OnResize when that changes the grid.
func (t *Terminal) refit() {
	oc, or := t.Screen().Cols(), t.Screen().Rows()
	ow, oh, op := t.cellW, t.cellH, t.padDev
	t.fit()
	if nc, nr := t.Screen().Cols(), t.Screen().Rows(); nc != oc || nr != or || t.cellW != ow || t.cellH != oh || t.padDev != op {
		t.MarkDirty() // every cell moved
	}
}

func (t *Terminal) fit() {
	r := t.Bounds()
	t.cellW, t.cellH = t.pinW, t.pinH
	if t.cellW <= 0 {
		t.cellW = t.glyphAdvance()
	}
	if t.cellH <= 0 {
		t.cellH = t.glyphHeight()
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
	cols, rows := min(max((r.W-2*pad)/t.cellW, 1), vt.MaxCols), min(max((r.H-2*pad)/t.cellH, 1), vt.MaxRows)
	s := t.Screen()
	if s.Cols() == cols && s.Rows() == rows {
		return
	}
	s.Resize(cols, rows)
	t.syncOffset()
	cols, rows = s.Cols(), s.Rows()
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
	if r, g, b, ok := c.Direct(); ok {
		return RGB(r, g, b)
	}
	n, ok := c.Index()
	switch {
	case !ok || n < 0 || n > 255:
		return def
	case n < 16:
		if palette[n].A != 0 {
			return palette[n]
		}
		return termPalette[n]
	case n < 232:
		n -= 16
		level := func(v int) uint8 {
			if v == 0 {
				return 0
			}
			return uint8(55 + v*40)
		}
		return RGB(level(n/36), level(n/6%6), level(n%6))
	}
	g := uint8(8 + (n-232)*10)
	return RGB(g, g, g)
}

// cellColors is the ink and ground a cell paints with.
func (t *Terminal) cellColors(c vt.Cell, fg0, bg0 RGBA) (fg, bg RGBA) {
	fgc := c.FG
	if n, ok := fgc.Index(); ok && n < 8 && c.A&vt.Bold != 0 {
		fgc = vt.Indexed(n + 8) // bold brightens, as xterm does
	}
	fg = TerminalColor(fgc, &t.Palette, fg0)
	bg = TerminalColor(c.BG, &t.Palette, bg0)
	if c.A&vt.Faint != 0 {
		fg = blendRGBA(fg, bg, 0.5)
	}
	if c.A&vt.Inverse != 0 {
		fg, bg = bg, fg
	}
	return fg, bg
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

// Draw paints the visible lines (scrolled back by ScrollOffset), the
// selection, the cursor (when shown and following the output) and the
// focus ring.
func (t *Terminal) Draw(p painter.Painter, theme *Theme) {
	r := t.Bounds()
	fg0, bg0 := theme.OnSurface, theme.Surface
	fillRect(p, r.X, r.Y, r.W, r.H, bg0)
	if t.cellW <= 0 || t.cellH <= 0 {
		return
	}
	s := t.Screen()
	cols, rows := s.Cols(), s.Rows()
	first := s.ViewPos(0, 0).Line
	sel := t.selState()
	pad := t.padDev
	cx, cy, vis := s.Cursor()
	vis = vis && s.ViewOffset() == 0
	clr, canClip := p.(painter.Clipper)
	for row := 0; row < rows; row++ {
		slo, shi, selRow := sel.cols(first+row, cols)
		for col := 0; col < cols; col++ {
			c := s.ViewCell(row, col)
			if c.Wide == 2 {
				continue // the tail of a wide character: its lead draws both cells
			}
			span := 1
			if c.Wide == 1 && col+1 < cols {
				span = 2
			}
			fg, bg := t.cellColors(c, fg0, bg0)
			if selRow && col <= shi && col+span-1 >= slo {
				fg, bg = bg0, theme.Accent
			}
			if vis && row == cy && cx >= col && cx < col+span {
				fg, bg = bg, fg
			}
			x, y, w := r.X+pad+col*t.cellW, r.Y+pad+row*t.cellH, span*t.cellW
			if bg != bg0 {
				fillRect(p, x, y, w, t.cellH, bg)
			}
			if c.R != 0 && c.R != ' ' && c.A&vt.Hidden == 0 {
				// A glyph never leaves its own cell (two for a wide character),
				// whatever the font's metrics say: the damage of one cell is then
				// exact.
				if canClip {
					clr.PushClip(painter.Rect{X: x, Y: y, W: w, H: t.cellH})
				}
				t.drawText(p, x, y, runeText(c.R), fg)
				if canClip {
					clr.PopClip()
				}
			}
			if c.A&vt.Underline != 0 {
				fillRect(p, x, y+t.cellH-1, w, 1, fg)
			}
			if c.A&vt.Strike != 0 {
				fillRect(p, x, y+t.cellH/2, w, 1, fg)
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
	pad := t.padDev
	col := min(max((x-pad)/max(t.cellW, 1), 0), s.Cols()-1)
	row := min(max((y-pad)/max(t.cellH, 1), 0), s.Rows()-1)
	return s.ViewPos(row, col)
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
		rows := t.Screen().Rows()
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
		s := t.Screen()
		t.anchor, t.anchorTok = t.posAt(ev.X, ev.Y), numberingOf(s)
		t.selecting = true
		s.ClearSelection()
	case EventMouseDrag:
		s := t.Screen()
		if t.selecting && numberingOf(s) != t.anchorTok {
			t.selecting = false // the lines were renumbered under the anchor
		}
		if t.selecting {
			if p := t.posAt(ev.X, ev.Y); p != t.anchor {
				s.SetSelection(t.anchor, p)
			} else {
				s.ClearSelection()
			}
		}
	case EventMouseUp:
		t.selecting = false
	}
}

// termNumbering is what a Pos.Line and Pos.Col mean in the model: a drag
// anchor taken in one numbering names another cell (or none) in any other.
// vt v0.5.0 exposes no screen epoch, so it is rebuilt from what it does:
//   - ev: the lines evicted from the top (a history clear, a reset with history,
//     the scrollback limit) renumber every line;
//   - alt: the alternate screen has no history, so Lines() == Rows() there (and
//     on a main screen without history, where both numberings agree);
//   - cols, rows: the grid size.
//
// Not detected, for lack of an epoch: a switch to the other screen and back
// (or a reset of an empty history) inside ONE Write. The numbering is the same
// before and after, so the anchor still names a cell of the grid and the
// selection stays in range and ordered, but the content under it was replaced.
// A counter of screen switches and resets in vt would close it.
type termNumbering struct {
	ev         uint64
	alt        bool
	cols, rows int
}

func numberingOf(s *vt.Term) termNumbering {
	return termNumbering{
		ev:   s.Evicted(),
		alt:  s.Lines() == s.Rows(),
		cols: s.Cols(),
		rows: s.Rows(),
	}
}

// A11y reports the terminal as a textbox whose value is the visible text.
func (t *Terminal) A11y() A11yInfo {
	s := t.Screen()
	return A11yInfo{Role: RoleTextbox, Name: "Terminal", Disabled: t.Disabled().Get(),
		Value: s.Text(s.ViewPos(0, 0), s.ViewPos(s.Rows()-1, s.Cols()-1))}
}

var _ Accessible = (*Terminal)(nil)
