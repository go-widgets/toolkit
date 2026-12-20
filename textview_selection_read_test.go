package toolkit

import "testing"

// caretReader returns a TextView on text whose caret subscribers read the
// selected text, the way a status bar showing "N selected" does. It returns the
// number of reads too, so a test cannot pass because nothing was read.
func caretReader(text string) (*TextView, *int) {
	tv := NewTextView(text)
	reads := 0
	read := func(int) {
		reads++
		tv.SelectionText()
	}
	tv.CursorLine().Subscribe(read)
	tv.CursorCol().Subscribe(read)
	return tv, &reads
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
		tv, reads := caretReader("hello\nworld")
		c.setup(tv)
		*reads = 0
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
// caret subscriber replaces the text before the selection is set.
func TestTextViewSelectAllAfterACaretObserverReplacedTheText(t *testing.T) {
	tv := NewTextView("hello\nworld")
	done := false
	tv.CursorLine().Subscribe(func(int) {
		if !done {
			done = true
			tv.SetText("x")
		}
	})
	tv.SelectAll()
	if !done {
		t.Fatal("the caret subscriber did not run")
	}
	if got := tv.Selection().Get(); got != (Selection{0, 0, 0, 1}) {
		t.Errorf("selection %+v, want the whole new text", got)
	}
}
