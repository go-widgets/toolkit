package toolkit

import (
	"fmt"
	"testing"
)

func keyDown(code string) func(*TextView) {
	return func(tv *TextView) { tv.OnEvent(Event{Kind: EventKeyDown, Code: code}) }
}

func typed(s string) func(*TextView) {
	return func(tv *TextView) { tv.OnEvent(Event{Kind: EventChar, Code: s}) }
}

func checkTextAndCaret(t *testing.T, tv *TextView, text string, line, col int) {
	t.Helper()
	if got := tv.Text().Get(); got != text {
		t.Errorf("text = %q, want %q", got, text)
	}
	if l, c := tv.CursorLine().Get(), tv.CursorCol().Get(); l != line || c != col {
		t.Errorf("caret = %d,%d, want %d,%d", l, c, line, col)
	}
}

// A TextView that no constructor and no SetText gave a line is an empty text:
// it can be typed into, pasted into and navigated.
func TestZeroTextViewTakesEveryEdit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		do        func(*TextView)
		text      string
		line, col int
	}{
		{"type", typed("a"), "a", 0, 1},
		{"paste", func(tv *TextView) { tv.Paste("ab") }, "ab", 0, 2},
		{"paste two lines", func(tv *TextView) { tv.Paste("a\nbc") }, "a\nbc", 1, 2},
		{"paste a newline", func(tv *TextView) { tv.Paste("\n") }, "\n", 1, 0},
		{"Enter", keyDown("Enter"), "\n", 1, 0},
		{"Backspace", keyDown("Backspace"), "", 0, 0},
		{"ArrowLeft", keyDown("ArrowLeft"), "", 0, 0},
		{"ArrowRight", keyDown("ArrowRight"), "", 0, 0},
		{"ArrowUp", keyDown("ArrowUp"), "", 0, 0},
		{"ArrowDown", keyDown("ArrowDown"), "", 0, 0},
		{"Home", keyDown("Home"), "", 0, 0},
		{"End", keyDown("End"), "", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tv := &TextView{}
			mustNotPanic(t, tc.name, func() { tc.do(tv) })
			checkTextAndCaret(t, tv, tc.text, tc.line, tc.col)
			mustNotPanic(t, "undo, then typing", func() {
				tv.Undo()
				typed("z")(tv)
			})
			checkTextAndCaret(t, tv, "z", 0, 1)
		})
	}
}

// The first line of a zero view is a change the gutter may show.
func TestZeroTextViewReportsItsFirstLine(t *testing.T) {
	tv := &TextView{}
	tv.SetBounds(Rect{W: 100, H: 40})
	var sink countingSink
	tv.SetDamageSink(&sink)
	keyDown("End")(tv)
	if sink != 1 {
		t.Errorf("%d reports for the first line, want 1", sink)
	}
	keyDown("End")(tv)
	if sink != 1 {
		t.Errorf("%d reports after a key that changes nothing, want still 1", sink)
	}
}

type countingSink int

func (s *countingSink) Damage(Rect) { *s++ }

// CursorLine and CursorCol are the host's to set. A caret outside the text is
// brought back into it by the next key or character, which then acts from there.
func TestCaretOutsideTheTextIsSettledByTheNextKey(t *testing.T) {
	const text = "ab\ncde"
	type result struct {
		text      string
		line, col int
	}
	for _, at := range []struct {
		line, col int
		want      map[string]result
	}{
		{99, 0, map[string]result{ // the end of the text
			"x": {"ab\ncdex", 1, 4}, "Enter": {"ab\ncde\n", 2, 0}, "Backspace": {"ab\ncd", 1, 2},
			"ArrowLeft": {text, 1, 2}, "ArrowRight": {text, 1, 3}, "ArrowUp": {text, 0, 2},
			"ArrowDown": {text, 1, 3}, "Home": {text, 1, 0}, "End": {text, 1, 3},
		}},
		{0, 99, map[string]result{ // the end of its line
			"x": {"abx\ncde", 0, 3}, "Enter": {"ab\n\ncde", 1, 0}, "Backspace": {"a\ncde", 0, 1},
			"ArrowLeft": {text, 0, 1}, "ArrowRight": {text, 1, 0}, "ArrowUp": {text, 0, 2},
			"ArrowDown": {text, 1, 2}, "Home": {text, 0, 0}, "End": {text, 0, 2},
		}},
		{-5, -5, map[string]result{ // the start of the text
			"x": {"xab\ncde", 0, 1}, "Enter": {"\nab\ncde", 1, 0}, "Backspace": {text, 0, 0},
			"ArrowLeft": {text, 0, 0}, "ArrowRight": {text, 0, 1}, "ArrowUp": {text, 0, 0},
			"ArrowDown": {text, 1, 0}, "Home": {text, 0, 0}, "End": {text, 0, 2},
		}},
	} {
		for key, want := range at.want {
			t.Run(fmt.Sprintf("%d,%d/%s", at.line, at.col, key), func(t *testing.T) {
				tv := NewTextView(text)
				tv.CursorLine().Set(at.line)
				tv.CursorCol().Set(at.col)
				do := keyDown(key)
				if key == "x" {
					do = typed(key)
				}
				mustNotPanic(t, key, func() { do(tv) })
				checkTextAndCaret(t, tv, want.text, want.line, want.col)
			})
		}
	}
}

// Undo goes back to the settled caret, not to the one outside the text.
func TestUndoDoesNotBringBackACaretOutsideTheText(t *testing.T) {
	for name, do := range map[string]func(*TextView){
		"type":  typed("x"),
		"paste": func(tv *TextView) { tv.Paste("x") },
		"paste over a selection": func(tv *TextView) {
			tv.SetSelection(Selection{0, 0, 0, 1})
			tv.Paste("x")
		},
		"Enter":        keyDown("Enter"),
		"replace text": func(tv *TextView) { tv.ReplaceText("xyz") },
		"delete the selection": func(tv *TextView) {
			tv.SetSelection(Selection{0, 0, 0, 1})
			tv.DeleteSelection()
		},
		"input method commit":      func(tv *TextView) { tv.ReplaceInput(0, 1, "x") },
		"input method composition": func(tv *TextView) { tv.SetMarkedInput("x", 1, 1, 0, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			tv := NewTextView("ab")
			tv.CursorCol().Set(99)
			do(tv)
			if tv.Text().Get() == "ab" {
				t.Fatal("the edit did nothing")
			}
			tv.Undo()
			checkTextAndCaret(t, tv, "ab", 0, 2)
		})
	}
	for name, do := range map[string]func(*TextView){
		"zero, type":  typed("x"),
		"zero, paste": func(tv *TextView) { tv.Paste("x") },
	} {
		t.Run(name, func(t *testing.T) {
			tv := &TextView{}
			do(tv)
			tv.Undo()
			checkTextAndCaret(t, tv, "", 0, 0)
			if len(tv.lines) != 1 {
				t.Errorf("%d lines after undo, want 1", len(tv.lines))
			}
		})
	}
}

// The host may call Undo and Redo itself, with no key before them to settle the
// caret: the state each one records for the other has its caret in the text too.
func TestUndoAndRedoRecordTheCaretInsideTheText(t *testing.T) {
	tv := NewTextView("ab")
	typed("x")(tv)
	out := func() { tv.CursorLine().Set(99); tv.CursorCol().Set(99) }
	out()
	tv.Undo()
	checkTextAndCaret(t, tv, "ab", 0, 0)
	tv.Redo()
	checkTextAndCaret(t, tv, "xab", 0, 3)
	tv.Undo()
	out()
	tv.Redo()
	tv.Undo()
	checkTextAndCaret(t, tv, "ab", 0, 2)
}

// An edit that no key settles first records a zero view as it is, with no line.
func TestZeroTextViewUndoesAnInputMethodEdit(t *testing.T) {
	for name, do := range map[string]func(*TextView){
		"commit":       func(tv *TextView) { tv.ReplaceInput(-1, -1, "x") },
		"composition":  func(tv *TextView) { tv.SetMarkedInput("x", 1, 1, -1, -1) },
		"replace text": func(tv *TextView) { tv.ReplaceText("x") },
	} {
		t.Run(name, func(t *testing.T) {
			tv := &TextView{}
			mustNotPanic(t, name, func() { do(tv) })
			if got := tv.Text().Get(); got != "x" {
				t.Fatalf("text = %q, want x", got)
			}
			mustNotPanic(t, "undo, then typing", func() {
				tv.Undo()
				checkTextAndCaret(t, tv, "", 0, 0)
				typed("z")(tv)
			})
			checkTextAndCaret(t, tv, "z", 0, 1)
		})
	}
}

// An input method gives offsets in the text it saw. OnHistory runs before they are
// used and may have replaced that text: they are read again in the new one.
func TestInputMethodEditAfterOnHistoryReplacesTheText(t *testing.T) {
	for name, do := range map[string]func(*TextView){
		"commit":      func(tv *TextView) { tv.ReplaceInput(4, 6, "x") },
		"composition": func(tv *TextView) { tv.SetMarkedInput("x", 1, 1, 4, 6) },
	} {
		for text, want := range map[string]string{"": "x", "abc": "abcx", "éééééé": "ééééx"} {
			t.Run(name+"/"+text, func(t *testing.T) {
				tv := NewTextView("abcdef")
				tv.OnHistory = func(bool) { tv.OnHistory = nil; tv.SetText(text) }
				mustNotPanic(t, name, func() { do(tv) })
				checkTextAndCaret(t, tv, want, 0, len([]rune(want)))
			})
		}
	}
}

// "Here" is the selection, also when the caret that stands at its start is outside
// the text.
func TestInputMethodEditReplacesTheSelectionOfACaretOutsideTheText(t *testing.T) {
	for name, do := range map[string]func(*TextView){
		"commit":      func(tv *TextView) { tv.ReplaceInput(-1, -1, "x") },
		"composition": func(tv *TextView) { tv.SetMarkedInput("x", 1, 1, -1, -1) },
	} {
		for _, tc := range []struct {
			caret  int
			sel    Selection
			anchor int
			text   string
			col    int
		}{
			{-5, Selection{0, 0, 0, 2}, 2, "x\ncd", 1},
			{99, Selection{0, 2, 1, 1}, 4, "abxd", 3},
			{99, Selection{0, 0, 0, 2}, 0, "x\ncd", 1},  // the caret at the end
			{0, Selection{-5, -5, 0, 2}, 2, "x\ncd", 1}, // the selection starts outside the text
		} {
			t.Run(fmt.Sprintf("%s/%d/%v", name, tc.caret, tc.sel), func(t *testing.T) {
				tv := NewTextView("ab\ncd")
				tv.SetSelection(tc.sel)
				tv.CursorLine().Set(0)
				tv.CursorCol().Set(tc.caret)
				if a, _ := tv.InputSelection(); a != tc.anchor {
					t.Errorf("anchor = %d, want %d", a, tc.anchor)
				}
				do(tv)
				checkTextAndCaret(t, tv, tc.text, 0, tc.col)
			})
		}
	}
}

// Settling the line notifies; a subscriber that shortens the text then must not
// leave the column outside the new line.
func TestSettlingTheCaretSurvivesASubscriberThatReplacesTheText(t *testing.T) {
	tv := NewTextView("ab\ncdefgh")
	tv.CursorLine().Set(99)
	done := false
	tv.CursorLine().Subscribe(func(int) {
		if !done {
			done = true
			tv.SetText("k")
		}
	})
	mustNotPanic(t, "typing", func() { typed("x")(tv) })
	if !done {
		t.Fatal("settling the caret did not notify")
	}
	if l, c := tv.CursorLine().Get(), tv.CursorCol().Get(); l != 0 || c < 0 || c > len(tv.Text().Get()) {
		t.Errorf("caret = %d,%d outside %q", l, c, tv.Text().Get())
	}
}

// OnHistory and the subscribers run in the middle of an edit. One that moves the
// caret out of the text, or replaces the text, must not make the rest of the edit
// index outside it, and typing on brings the caret back inside.
func TestEditsSurviveAHostThatActsInTheMiddle(t *testing.T) {
	acts := map[string]func(*TextView){
		"column out":   func(tv *TextView) { tv.CursorCol().Set(99) },
		"line out":     func(tv *TextView) { tv.CursorLine().Set(99) },
		"before start": func(tv *TextView) { tv.CursorLine().Set(-5); tv.CursorCol().Set(-5) },
		"empty text":   func(tv *TextView) { tv.SetText("") },
	}
	hooks := map[string]func(*TextView, func()){
		"OnHistory": func(tv *TextView, act func()) { tv.OnHistory = func(bool) { act() } },
		"Text":      func(tv *TextView, act func()) { tv.Text().Subscribe(func(string) { act() }) },
		"line":      func(tv *TextView, act func()) { tv.CursorLine().Subscribe(func(int) { act() }) },
		"column":    func(tv *TextView, act func()) { tv.CursorCol().Subscribe(func(int) { act() }) },
	}
	edits := map[string]func(*TextView){
		"type":  typed("x"),
		"paste": func(tv *TextView) { tv.Paste("x\nyz") },
		"paste over a selection": func(tv *TextView) {
			tv.SetSelection(Selection{0, 3, 1, 4})
			tv.Paste("x")
		},
		"cut": func(tv *TextView) {
			tv.SetSelection(Selection{0, 3, 1, 4})
			tv.CutSelection()
		},
		"Enter":      keyDown("Enter"),
		"Backspace":  keyDown("Backspace"),
		"ArrowLeft":  keyDown("ArrowLeft"),
		"ArrowRight": keyDown("ArrowRight"),
		"ArrowUp":    keyDown("ArrowUp"),
		"ArrowDown":  keyDown("ArrowDown"),
		"End":        keyDown("End"),

		"input method commit here":      func(tv *TextView) { tv.ReplaceInput(-1, -1, "x") },
		"input method commit at":        func(tv *TextView) { tv.ReplaceInput(8, 12, "x") },
		"input method composition here": func(tv *TextView) { tv.SetMarkedInput("xy", 1, 2, -1, -1) },
		"input method composition at":   func(tv *TextView) { tv.SetMarkedInput("xy", 1, 2, 8, 12) },
	}
	for hook, install := range hooks {
		for what, act := range acts {
			for edit, do := range edits {
				// From the last two the host acts while the caret is being settled.
				for _, at := range [][2]int{{0, 0}, {0, 6}, {1, 0}, {1, 4}, {2, 0}, {99, 99}, {0, -5}} {
					t.Run(fmt.Sprintf("%s/%s/%s/%v", hook, what, edit, at), func(t *testing.T) {
						tv := NewTextView("abcdef\nghijkl\nmn")
						tv.CursorLine().Set(at[0])
						tv.CursorCol().Set(at[1])
						done := false
						install(tv, func() {
							if !done {
								done = true
								act(tv)
							}
						})
						mustNotPanic(t, edit, func() { do(tv) })
						// The host may act after the edit's last write, or only on the
						// first character; the second one finds it quiet.
						mustNotPanic(t, "the next characters", func() { typed("z")(tv); typed("z")(tv) })
						l, c := tv.CursorLine().Get(), tv.CursorCol().Get()
						if wl, wc := tv.clampedPos(l, c); wl != l || wc != c {
							t.Errorf("caret = %d,%d outside %q", l, c, tv.Text().Get())
						}
					})
				}
			}
		}
	}
}

// What such an edit gives, where the host only moved the caret.
func TestAnEditContinuesFromTheCaretTheHostMoved(t *testing.T) {
	t.Run("paste over a selection", func(t *testing.T) {
		tv := NewTextView("abcdef\nghijkl")
		tv.SetSelection(Selection{0, 3, 1, 4})
		done := false
		tv.Text().Subscribe(func(string) {
			if !done {
				done = true
				tv.CursorCol().Set(99)
			}
		})
		mustNotPanic(t, "paste", func() { tv.Paste("x") })
		checkTextAndCaret(t, tv, "abcklx", 0, 6)
	})
	for name, tc := range map[string]struct {
		do        func(*TextView)
		text      string
		line, col int
	}{
		"type":      {typed("x"), "ab\ncdx", 1, 3},
		"Backspace": {keyDown("Backspace"), "ab\nc", 1, 1},
		"Enter":     {keyDown("Enter"), "ab\ncd\n", 2, 0},
	} {
		t.Run(name, func(t *testing.T) {
			tv := NewTextView("ab\ncd")
			tv.CursorCol().Set(1)
			tv.OnHistory = func(bool) { tv.CursorLine().Set(99) }
			mustNotPanic(t, name, func() { tc.do(tv) })
			checkTextAndCaret(t, tv, tc.text, tc.line, tc.col)
		})
	}
}

// The completion popup reads the word before the caret, so it settles it too.
func TestCompletionSettlesTheCaret(t *testing.T) {
	trigger := Event{Kind: EventKeyDown, Code: "Ctrl+Space"}
	enter := Event{Kind: EventKeyDown, Code: "Enter"}
	source := func([]string, int, int) []CompletionItem {
		return []CompletionItem{{Label: "alpha"}, {Label: "alps"}}
	}

	t.Run("open", func(t *testing.T) {
		c := NewCodeEditor("x\nal")
		c.CompletionSource = source
		c.CursorLine().Set(99)
		mustNotPanic(t, "open", func() { c.OnEvent(trigger) })
		if !c.CompletionActive() {
			t.Fatal("the popup did not open")
		}
		mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
		checkTextAndCaret(t, c.TextView, "x\nalpha", 1, 5)
	})

	open := func(t *testing.T, text string) *CodeEditor {
		c := NewCodeEditor(text)
		c.CompletionSource = source
		c.CursorLine().Set(0)
		c.CursorCol().Set(len(text))
		c.OnEvent(trigger)
		if !c.CompletionActive() {
			t.Fatal("the popup did not open")
		}
		return c
	}
	t.Run("caret moved out while open", func(t *testing.T) {
		c := open(t, "foo al")
		c.CursorCol().Set(99)
		mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
		checkTextAndCaret(t, c.TextView, "foo alpha", 0, 9)
	})
	t.Run("text replaced while open", func(t *testing.T) {
		c := open(t, "foo al")
		c.SetText("al")
		c.CursorCol().Set(2) // SetText put the caret at the start
		mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
		checkTextAndCaret(t, c.TextView, "alpha", 0, 5)
	})
	t.Run("OnHistory moves the caret", func(t *testing.T) {
		c := open(t, "foo al")
		c.OnHistory = func(bool) { c.CursorLine().Set(99) }
		mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
		checkTextAndCaret(t, c.TextView, "foo alpha", 0, 9)
	})
	t.Run("OnHistory replaces the text", func(t *testing.T) {
		c := open(t, "foo al")
		c.OnHistory = func(bool) { c.OnHistory = nil; c.SetText("") }
		mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
		checkTextAndCaret(t, c.TextView, "alpha", 0, 5)
	})
	t.Run("selection out of the list", func(t *testing.T) {
		for sel, want := range map[int]string{99: "alps", -3: "alpha"} {
			c := open(t, "al")
			c.CompletionSelection().Set(sel)
			mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
			checkTextAndCaret(t, c.TextView, want, 0, len(want))
		}
	})
	t.Run("a subscriber moves the selection out of the list", func(t *testing.T) {
		for sel, want := range map[int]string{5: "alps", -3: "alpha"} {
			c := open(t, "al")
			c.CompletionSelection().Set(99)
			done := false
			c.CompletionSelection().Subscribe(func(int) {
				if !done {
					done = true
					c.CompletionSelection().Set(sel)
				}
			})
			mustNotPanic(t, "accept", func() { c.OnEvent(enter) })
			if !done {
				t.Fatal("accepting did not notify")
			}
			checkTextAndCaret(t, c.TextView, want, 0, len(want))
		}
	})
}
