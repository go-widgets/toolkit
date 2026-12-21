// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
)

// Entry is a single-line text input. Receives focus on click, edits its
// text via EventKeyDown (Backspace, ArrowLeft/Right, Home, End, Enter) +
// EventChar (printable runes). A 1-pixel vertical cursor renders at the
// cursor offset when Focused.
//
// The reactive contents live on the [Entry.Text] Observable: a host binds
// it (or subscribes) instead of reading a plain field, and every edit
// publishes through it — so there is no OnChange callback, a Set is the
// only way in and it is MVVM by construction. The cursor rune index and the
// in-flight IME preview are internal editing state.
//
// The widget treats the text as a rune index space so multi-byte UTF-8
// characters move the cursor by one position even when they take several
// bytes on the wire.
type Entry struct {
	Base
	focusState
	Damager
	OnSubmit func(text string)

	// Placeholder is shown in the muted tone when the text is empty and no IME
	// composition is in flight (a hint like "search…" or "client id").
	Placeholder string

	// AccessibleName is the field's accessible name ("Email address"), reported
	// as A11yInfo.Name. Placeholder is a visual hint, not a name.
	AccessibleName string

	// Mask, when non-zero, is the rune each character is displayed as (e.g. '•')
	// instead of the real text — for secrets/passwords. Text/Value keep the real
	// contents for the program; nothing else sees them: the accessibility value
	// is the masked text, and Ctrl+C / Ctrl+X do not put the secret on the
	// clipboard (HTML's password state: "obscure the value so that people
	// other than the user cannot see it" — an accessibility tree and a
	// clipboard are read by other software).
	Mask rune

	// text is the committed contents, reactive via the Text() accessor.
	text *mvvm.Observable[string]
	// cursor is the caret rune index in [0, len(runes)].
	cursor int
	// composition holds the in-progress IME preview string (dead-key output, CJK
	// candidate, …). Non-empty while an IME composition is active; cleared on
	// EventCompositionEnd. The preview is NOT part of the text until the host
	// commits it via EventChar, so the text always reflects only committed input.
	composition string
	// pre is the cursor and underline segments that came with composition when it
	// was set through [Entry.SetPreedit]; used only while it describes it.
	pre preeditMeta
	// scrollX is the horizontal scroll offset in device pixels: how far the text
	// is shifted left under the field so a caret past the right edge stays in view.
	// Recomputed each Draw to follow the caret and clamped so the text never
	// scrolls past either end; an unfocused field resets to 0 (reads from the
	// start). Text is clipped to the field, so a value wider than the field no
	// longer spills past its border.
	scrollX int
	// caretHidden suppresses the caret while true, even when focused: the seam a
	// host blinks it through (see SetCaretVisible). Zero value keeps it visible.
	caretHidden bool
	// caret is the stroke rectangle (local coordinates, the zero Rect when none)
	// the last Draw or caret report left painted; caretKnown is false until a
	// Draw has seen the field, and after a draw that cannot be described by one
	// stroke (an IME preview), so the next caret change reports the whole field.
	caret      Rect
	caretKnown bool

	// seen is the public fields as of the previous CheckFields (fieldcheck.go).
	seen entryFields
}

// entryPadX is the left inset in LOGICAL pixels between the field border and the
// text baseline column. Routed through [scaled] at every use so the gap grows
// with HiDPI and touch [Density] instead of staying a fixed 4 device pixels
// while the glyphs around it double; at [DensityCompact] and MetricScale 1 it is
// its literal 4, byte-identical to the pre-density field.
const entryPadX = 4

// HitRect is the Entry's interactive tap target: its drawn [Widget.Bounds] with
// each axis clamped up to the touch minimum and centred, so a single-line field
// only a glyph-row tall still offers a finger the platform's 44-logical-pixel
// reach under [DensityTouch]. At [DensityCompact] it equals Bounds byte-for-byte
// (the clamp is a pass-through), leaving desktop hit-testing unchanged.
func (e *Entry) HitRect() Rect { return touchHitRect(e.Bounds()) }

// NewEntry builds an Entry with initial text + cursor parked at end.
func NewEntry(initial string) *Entry {
	r := []rune(initial)
	e := &Entry{cursor: len(r)}
	e.initText(initial)
	return e
}

// initText creates the text observable and wires it to the damage sink: a Set
// from anywhere (a binding, SetText, an edit) repaints the field, which is the
// only region the text can change.
func (e *Entry) initText(initial string) {
	e.text = mvvm.NewObservable(initial)
	e.text.Subscribe(func(string) { e.MarkDirty() })
}

// SetFocused records focus and, when it changed, reports the field damaged (the
// border colour, the caret and the ring change).
func (e *Entry) SetFocused(focused bool) {
	if e.focused != focused {
		e.focused = focused
		e.MarkDirty()
	}
}

// Text is the entry's committed contents as a shared [mvvm.Observable]: a host
// binds it two-way (or subscribes) instead of touching a field, and every edit
// Sets it — so a Set is the only way to change the text and there is no separate
// change callback. Lazily created so a bare &Entry{} works.
func (e *Entry) Text() *mvvm.Observable[string] {
	if e.text == nil {
		e.initText("")
	}
	return e.text
}

// SetText replaces the whole contents programmatically and parks the caret at
// the end (the same place [NewEntry] leaves it), mirroring how a host that
// drives the value itself expects the field to read next. It goes through the
// Text() Observable — so subscribers/bindings fire — rather than touching a
// field, keeping the widget MVVM-only. For interactive editing the host feeds
// events to OnEvent instead; this is the programmatic-set seam.
func (e *Entry) SetText(s string) {
	e.cursor = len([]rune(s))
	e.Text().Set(s)
	e.MarkDirty() // the caret moved even when the text did not change
}

// Value returns the entry's current text. It is the accessor
// FormField.Value uses (via the unexported valueGetter interface) to
// pull an Entry's contents without depending on the Text observable
// directly, so a FormField wrapping an Entry can be validated.
func (e *Entry) Value() string { return e.Text().Get() }

// display is the text as rendered: each rune replaced by Mask when Mask is set
// (secret fields), else the text verbatim. Value/Text keep the real contents.
func (e *Entry) display() string {
	t := e.Text().Get()
	if e.Mask == 0 {
		return t
	}
	runes := []rune(t)
	for i := range runes {
		runes[i] = e.Mask
	}
	return string(runes)
}

// Draw paints the border, fill, text + (when Focused) a 1-px cursor
// stroke at the cursor's pixel position. The text is horizontally scrolled to
// keep the caret in view and clipped to the field, so a value wider than the
// field scrolls under it instead of spilling past the border.
func (e *Entry) Draw(p painter.Painter, theme *Theme) {
	r := e.Bounds()
	border := theme.Border
	if e.focused {
		border = theme.Accent
	}
	fillRoundRect(p, r.X, r.Y, r.W, r.H, buttonRadius, theme.Surface)
	strokeRoundRect(p, r.X, r.Y, r.W, r.H, buttonRadius, border)
	textY := r.Y + (r.H-e.glyphHeight())/2
	shown := e.display()
	pad := scaled(entryPadX)

	// Fit the caret in the inner (padded) width, scrolling the text left when it
	// runs past the right edge. The composition preview sits at the caret, so it
	// counts toward the caret's effective x for the fit.
	runes := []rune(shown)
	if e.cursor > len(runes) {
		e.cursor = len(runes)
	}
	innerW := r.W - 2*pad
	caretW := e.textWidth(string(runes[:e.cursor]))
	comp := e.composition
	if e.Mask != 0 {
		comp = "" // a preview already showing when Mask was set is never drawn
	}
	compW := 0
	if comp != "" {
		compW = e.textWidth(comp)
	}
	totalW := e.textWidth(shown)
	if caretW+compW > totalW {
		totalW = caretW + compW
	}
	e.scrollX = clampEntryScroll(e.scrollX, caretW+compW, totalW, innerW, e.focused)

	// Clip the text to the inner content rect so the overflow scrolls under the
	// border rather than over it. Backends that cannot clip (a cell grid never
	// needs to here) degrade to the old unclipped draw, as List/Carousel do.
	tx := r.X + pad - e.scrollX
	clr, canClip := p.(painter.Clipper)
	if canClip {
		clr.PushClip(Rect{X: r.X + pad, Y: r.Y, W: innerW, H: r.H})
	}
	e.caret, e.caretKnown = Rect{}, comp == ""
	if shown == "" && comp == "" && e.Placeholder != "" {
		e.drawText(p, r.X+pad, textY, e.Placeholder, theme.SurfaceAlt)
	} else {
		e.drawText(p, tx, textY, shown, theme.OnSurface)
	}
	if e.focused {
		// Caret x measured from the shown text up to the cursor, so it lands
		// correctly under a proportional / CJK font (not a fixed advance),
		// then shifted by the same scroll offset as the text.
		cx := tx + caretW
		if comp != "" {
			// IME composition preview: render the pending string in
			// the muted SurfaceAlt tone right at the cursor, ghosted +
			// underlined so the user sees dead-key / CJK candidates
			// without them entering the text. Mirrors TextView's
			// treatment. Unlike TextView (multi-line, cursor pinned to
			// CursorCol), Entry pushes its single caret past the
			// preview's pixel width so it visually tracks where the
			// next committed rune will land.
			pre := e.pre.view(comp)
			_, cx = e.drawPreedit(p, theme, cx, textY, pre)
			if pre.Cursor < 0 {
				cx = -1 // the input method shows no caret of its own
			}
		}
		if cx >= 0 && !e.caretHidden {
			fillRect(p, cx, textY-1, 1, e.glyphHeight()+2, theme.OnSurface)
			if comp == "" {
				e.caret = e.caretStrokeRect(cx - r.X)
				if e.caret != e.caretStrokeBox(cx-r.X) {
					// Part of the stroke was painted outside the text area, where
					// a painter that does not clip leaves it: the remembered rect
					// does not cover it, so the next change reports the whole field.
					e.caretKnown = false
				}
			}
		}
	}
	if canClip {
		clr.PopClip()
	}
	e.drawFocusRing(p, theme, r)
}

// clampEntryScroll returns a horizontal scroll offset (device pixels, ≥0) that
// keeps the caret at caretW visible inside an innerW-wide viewport over text
// totalW wide, never scrolling past either end. A field that is not focused, or
// whose text fits, reads from the start (offset 0); a focused field follows the
// caret, revealing the tail when it runs off the right and the head when it comes
// back to the left.
//
// The caret is a 1 px column drawn AT caretW-s, so the viewport it must stay in is
// innerW-1 wide: a caret on column innerW would sit in the padding, outside the
// clip the text is drawn in.
func clampEntryScroll(cur, caretW, totalW, innerW int, focused bool) int {
	v := innerW - 1
	if v <= 0 || totalW <= v || !focused {
		return 0
	}
	s := cur
	if caretW-s < 0 { // caret fell off the left: pin it to the left edge
		s = caretW
	}
	if caretW-s > v { // caret ran off the right: pin it to the right edge
		s = caretW - v
	}
	if m := totalW - v; s > m { // never scroll past the text's end
		s = m
	}
	if s < 0 {
		s = 0
	}
	return s
}

// caretIndexAt returns the rune index in shown nearest the pixel position localX
// (measured from the text's own left, i.e. after the pad and scroll offset are
// removed). A click left of the first glyph parks at 0; one past the last glyph
// parks at the end; in between it snaps to whichever rune boundary the click is
// closer to, so a click lands where the eye expects. It lives on Base so every
// single-line text widget (Entry, SearchEntry) maps a click to a caret the same
// way, measured with that widget's own font.
func (b *Base) caretIndexAt(shown string, localX int) int {
	runes := []rune(shown)
	if localX <= 0 {
		return 0
	}
	for i := 0; i < len(runes); i++ {
		left := b.textWidth(string(runes[:i]))
		right := b.textWidth(string(runes[:i+1]))
		if localX < (left+right)/2 {
			return i
		}
	}
	return len(runes)
}

// OnEvent handles focus, keyboard navigation, character insertion +
// delete.
func (e *Entry) OnEvent(ev Event) {
	focused, cursor, comp := e.focused, e.cursor, e.composition
	e.onEvent(ev)
	switch {
	case e.focused != focused || e.composition != comp:
		// the border colour, the ring or the IME preview changed: the field
		e.MarkDirty()
	case e.cursor != cursor:
		// only the caret stroke moved (a text change reports itself, whole,
		// through the Text() observable)
		e.reportCaretChange(false)
	}
}

func (e *Entry) onEvent(ev Event) {
	// A Disabled entry ignores typing, IME, paste, cut, delete and submit, and the
	// click that would focus it. Caret keys and copy stay, as in a native
	// disabled field.
	if e.Disabled().Get() && (ev.Kind == EventClick || editsText(ev)) {
		return
	}
	runes := []rune(e.Text().Get())
	// A host that Sets Text() directly (a two-way binding pushing a
	// ViewModel value) leaves the caret where the old text had it. Clamp it
	// to the new text before editing, or a Backspace after a shorter value
	// arrived would slice past the end and panic.
	if e.cursor > len(runes) {
		e.cursor = len(runes)
	}
	switch ev.Kind {
	case EventClick:
		e.focused = true
		// Place the caret under the click, mapping the click x back through the
		// left pad and the current scroll offset into the text's own pixel space.
		// ev.X is WIDGET-LOCAL (the package convention, and what every container
		// delivers): subtracting Bounds().X again put the caret at 0 for any
		// Entry not at the surface's left edge — a click in a form field could
		// not place the caret, and typing went in front of the old value.
		pad := scaled(entryPadX)
		e.cursor = e.caretIndexAt(e.display(), ev.X-pad+e.scrollX)
	case EventKeyDown:
		switch ev.Code {
		case "Backspace":
			if e.cursor > 0 {
				runes = append(runes[:e.cursor-1], runes[e.cursor:]...)
				e.cursor--
				e.Text().Set(string(runes))
			}
		case "ArrowLeft":
			if e.cursor > 0 {
				e.cursor--
			}
		case "ArrowRight":
			if e.cursor < len(runes) {
				e.cursor++
			}
		case "Home":
			e.cursor = 0
		case "End":
			e.cursor = len(runes)
		case "Enter":
			if e.OnSubmit != nil {
				e.OnSubmit(e.Text().Get())
			}
		case "Ctrl+C":
			// Entry has no selection concept: Ctrl+C copies the whole
			// value, mirroring "select all + copy". A masked entry's secret
			// never reaches the clipboard.
			if t := e.Text().Get(); t != "" && e.Mask == 0 {
				SetClipboardText(t)
			}
		case "Ctrl+X":
			if e.Text().Get() != "" && e.Mask == 0 {
				SetClipboardText(e.Text().Get())
				e.cursor = 0
				e.Text().Set("")
			}
		case "Ctrl+V":
			paste := []rune(ClipboardText())
			if len(paste) > 0 {
				runes = append(runes[:e.cursor], append(paste, runes[e.cursor:]...)...)
				e.cursor += len(paste)
				e.Text().Set(string(runes))
			}
		}
	case EventChar:
		// If an IME composition was in flight, the incoming char is
		// the commit result — clear the preview BEFORE inserting so
		// the buffer + display stay consistent.
		e.composition = ""
		ch := []rune(ev.Code)
		if len(ch) == 0 {
			return
		}
		runes = append(runes[:e.cursor], append(ch, runes[e.cursor:]...)...)
		e.cursor += len(ch)
		e.Text().Set(string(runes))
	case EventCompositionStart, EventCompositionUpdate:
		// Preview only — do NOT touch the text. Repaint responsibility
		// lies with the host, who typically calls Draw after each
		// composition event.
		//
		// A masked entry keeps no preview at all: the preview is the secret in
		// clear (drawn at the caret) and there is nothing to mask it into that
		// helps the person. Password fields turn IME composition off for the
		// same reason; the toolkit cannot tell the platform to, so it drops the
		// preview. The committed EventChar still inserts, and is masked.
		if e.Mask == 0 {
			e.composition = ev.Code
		}
	case EventCompositionEnd:
		// Cancel / commit-without-follow-up: drop the preview. When
		// the host follows up with EventChar (commit path), the
		// EventChar arm above will re-clear + insert.
		e.composition = ""
	}
}
