package toolkit

import "testing"

// readSelectionOnCaretMoves makes every caret move of tv read the selected text,
// the way a status bar showing "N selected" does. It returns the number of
// reads, so a test cannot pass because nothing was read.
func readSelectionOnCaretMoves(tv *TextView) *int {
	reads := 0
	read := func(int) {
		reads++
		tv.SelectionText()
	}
	tv.CursorLine().Subscribe(read)
	tv.CursorCol().Subscribe(read)
	return &reads
}

// TestTextViewCaretObserverReadsTheSelectionDuringAnEdit: an edit changes the
// lines, then moves the caret, and only its sync clamps the selection. A caret
// subscriber runs in between and used to slice past the line.
func TestTextViewCaretObserverReadsTheSelectionDuringAnEdit(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(tv *TextView)
		edit  func(tv *TextView)
		want  string
	}{
		{"Enter", func(tv *TextView) {
			tv.CursorCol().Set(2)
			tv.SetSelection(Selection{0, 4, 0, 5})
		}, func(tv *TextView) { tv.splitLine() }, "he\nllo\nworld"},
		{"Backspace", func(tv *TextView) {
			tv.CursorLine().Set(1)
			tv.SetSelection(Selection{1, 2, 1, 4})
		}, func(tv *TextView) { tv.backspace() }, "helloworld"},
		{"DeleteSelection", func(tv *TextView) {
			tv.CursorLine().Set(1)
			tv.CursorCol().Set(5)
			tv.SetSelection(Selection{0, 3, 1, 5})
		}, func(tv *TextView) { tv.DeleteSelection() }, "hel"},
		{"Undo", func(tv *TextView) {
			tv.pushUndo()
			tv.insertText("12345678\nabc")
			tv.SetSelection(Selection{0, 7, 1, 8})
		}, func(tv *TextView) { tv.Undo() }, "hello\nworld"},
		{"Redo", func(tv *TextView) {
			tv.SetSelection(Selection{0, 1, 1, 5})
			tv.DeleteSelection()
			tv.Undo()
			tv.SetSelection(Selection{1, 1, 1, 5})
		}, func(tv *TextView) { tv.Redo() }, "h"},
	} {
		tv := NewTextView("hello\nworld")
		c.setup(tv)
		reads := readSelectionOnCaretMoves(tv)
		mustNotPanic(t, c.name, func() { c.edit(tv) })
		if *reads == 0 {
			t.Errorf("%s: no caret subscriber ran, the case proves nothing", c.name)
		}
		if got := tv.Text().Get(); got != c.want {
			t.Errorf("%s: text %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTextViewSelectionOutsideTheTextIsReadInside: SetSelection stores what the
// host gives it. Reading and deleting use the part that exists.
func TestTextViewSelectionOutsideTheTextIsReadInside(t *testing.T) {
	for _, c := range []struct {
		name       string
		sel        Selection
		read, left string
	}{
		{"inside", Selection{0, 1, 1, 2}, "ello\nwo", "hrld"},
		{"end line past the text", Selection{1, 2, 9, 0}, "rld", "hello\nwo"},
		{"start column past the line", Selection{0, 9, 1, 2}, "\nwo", "hellorld"},
		{"both ends past the text", Selection{7, 1, 9, 3}, "", "hello\nworld"},
		{"negative", Selection{-1, -4, 0, 2}, "he", "llo\nworld"},
		{"end before start", Selection{1, 2, 0, 1}, "ello\nwo", "hrld"},
	} {
		tv := NewTextView("hello\nworld")
		tv.SetSelection(c.sel)
		mustNotPanic(t, c.name+": SelectionText", func() {
			if got := tv.SelectionText(); got != c.read {
				t.Errorf("%s: SelectionText %q, want %q", c.name, got, c.read)
			}
		})
		mustNotPanic(t, c.name+": DeleteSelection", tv.DeleteSelection)
		if got := tv.Text().Get(); got != c.left {
			t.Errorf("%s: left %q, want %q", c.name, got, c.left)
		}
	}
}

// TestTextViewWithoutLinesHasNoSelectedText: a zero TextView has no line to
// clamp onto.
func TestTextViewWithoutLinesHasNoSelectedText(t *testing.T) {
	tv := &TextView{}
	tv.SetSelection(Selection{0, 0, 2, 3})
	mustNotPanic(t, "SelectionText", func() {
		if got := tv.SelectionText(); got != "" {
			t.Errorf("SelectionText %q, want empty", got)
		}
	})
	mustNotPanic(t, "DeleteSelection", tv.DeleteSelection)
	if tv.CanUndo() {
		t.Error("deleting nothing left an undo step")
	}
}

// TestTextViewSelectAllKeepsTheCaretInAReplacedText: a Selection subscriber that
// replaces the text runs inside SelectAll. The caret was set after it, from the
// old text, and stayed past the new one.
func TestTextViewSelectAllKeepsTheCaretInAReplacedText(t *testing.T) {
	tv := NewTextView("hello\nworld")
	done := false
	tv.Selection().Subscribe(func(Selection) {
		if !done {
			done = true
			tv.SetText("x")
		}
	})
	tv.SelectAll()
	if l, c := tv.CursorLine().Get(), tv.CursorCol().Get(); l != 0 || c > 1 {
		t.Errorf("caret (%d,%d) is outside \"x\"", l, c)
	}
	mustNotPanic(t, "typing", func() { tv.insertText("y") })
}

// TestTextViewSelectAllAfterACaretObserverReplacedTheText is the other order: a
// caret subscriber replaces the text before the selection is set. The column was
// taken from the old text and the selection stopped at its line count.
func TestTextViewSelectAllAfterACaretObserverReplacedTheText(t *testing.T) {
	for _, c := range []struct {
		text string
		want Selection
	}{
		{"x", Selection{0, 0, 0, 1}},
		{"a\nb\nlonger", Selection{0, 0, 2, 6}},
	} {
		for _, on := range []string{"line", "column"} {
			tv := NewTextView("hello\nworld")
			done := false
			replace := func(int) {
				if !done {
					done = true
					tv.SetText(c.text)
				}
			}
			if on == "line" {
				tv.CursorLine().Subscribe(replace)
			} else {
				tv.CursorCol().Subscribe(replace)
			}
			tv.SelectAll()
			if !done {
				t.Fatalf("%s: the caret subscriber did not run", on)
			}
			if got := tv.Selection().Get(); got != c.want {
				t.Errorf("%s, %q: selection %+v, want the whole new text", on, c.text, got)
			}
			l, col := tv.CursorLine().Get(), tv.CursorCol().Get()
			if cl, cc := tv.clampedPos(l, col); cl != l || cc != col {
				t.Errorf("%s: caret (%d,%d) is outside %q", on, l, col, c.text)
			}
			mustNotPanic(t, on+": typing", func() { tv.insertText("y") })
		}
	}
}

// TestTextViewPasteOverASelectionOutsideTheTextIsUndoable: the paste deletes the
// selection, which records the undo step, or records it itself. A selection
// wholly outside the text has nothing to delete, and must not pass for one that
// has: the paste then recorded no step and kept a stale redo.
func TestTextViewPasteOverASelectionOutsideTheTextIsUndoable(t *testing.T) {
	tv := NewTextView("hello")
	tv.Paste("1")
	tv.Undo()
	tv.SetSelection(Selection{0, 5, 0, 9})
	if tv.HasSelection() {
		t.Error("HasSelection is true for a selection that covers no text")
	}
	before := tv.Text().Get()
	tv.Paste("X")
	pasted := tv.Text().Get()
	if pasted == before {
		t.Fatalf("the paste changed nothing: %q", pasted)
	}
	tv.Redo()
	if got := tv.Text().Get(); got != pasted {
		t.Errorf("redo after the paste gave %q, want %q", got, pasted)
	}
	tv.Undo()
	if got := tv.Text().Get(); got != before {
		t.Errorf("undo gave %q, want %q", got, before)
	}
}
