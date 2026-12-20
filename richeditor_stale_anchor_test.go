package toolkit

import (
	"testing"

	"github.com/go-richdoc/richdoc"
)

func staleAnchorDoc() *richdoc.Document {
	return richdoc.New().
		P(richdoc.Txt("one")).P(richdoc.Txt("two")).P(richdoc.Txt("three")).
		P(richdoc.Txt("four")).P(richdoc.Txt("five")).Doc()
}

// TestRichEditorShiftMoveAfterTheDocumentShrankStaysInTheDocument: the anchor is
// a (block, offset) pair; a host that replaces Doc() with a shorter document
// left it past the end, and the next Shift move built a selection that named
// blocks that no longer exist.
func TestRichEditorShiftMoveAfterTheDocumentShrankStaysInTheDocument(t *testing.T) {
	e := NewRichEditor(staleAnchorDoc())
	e.moveCaret(DocPos{4, 2}, false)
	e.Doc().Set(richdoc.New().P(richdoc.Txt("ab")).Doc())
	e.moveCaret(DocPos{0, 1}, true)
	sel := e.Selection().Get()
	if sel.End.Block > 0 || sel.Start.Block > 0 {
		t.Errorf("selection %+v names a block past the end of a 1-block document", sel)
	}
	mustNotPanic(t, "DeleteSelection", e.DeleteSelection)
}

// TestRichEditorMouseDragAfterTheDocumentShrankStaysInTheDocument: the drag path
// reads the same anchor.
func TestRichEditorMouseDragAfterTheDocumentShrankStaysInTheDocument(t *testing.T) {
	e := NewRichEditor(staleAnchorDoc())
	e.SetBounds(Rect{X: 0, Y: 0, W: 200, H: 200})
	e.moveCaret(DocPos{4, 2}, false)
	e.Doc().Set(richdoc.New().P(richdoc.Txt("ab")).Doc())
	e.OnEvent(Event{Kind: EventMouseDrag, X: 5, Y: 5})
	mustNotPanic(t, "DeleteSelection", e.DeleteSelection)
}

// TestRichEditorDeleteSelectionOfAStaleSelectionStaysInTheDocument: a selection
// left over from a longer document is pulled back before it is cut.
func TestRichEditorDeleteSelectionOfAStaleSelectionStaysInTheDocument(t *testing.T) {
	e := NewRichEditor(staleAnchorDoc())
	e.Selection().Set(DocSelection{Start: DocPos{0, 1}, End: DocPos{4, 2}})
	e.Doc().Set(richdoc.New().P(richdoc.Txt("ab")).Doc())
	mustNotPanic(t, "DeleteSelection", e.DeleteSelection)
}

// TestRichEditorAnchorInAnEmptiedDocumentIsTheOrigin: nothing is left to anchor to.
func TestRichEditorAnchorInAnEmptiedDocumentIsTheOrigin(t *testing.T) {
	e := NewRichEditor(staleAnchorDoc())
	e.moveCaret(DocPos{4, 2}, false)
	e.Doc().Set(richdoc.New().Doc())
	e.moveCaret(DocPos{}, true)
	if got := e.Selection().Get(); got.Start != (DocPos{}) || got.End != (DocPos{}) {
		t.Errorf("selection = %+v, want the origin on both ends", got)
	}
}

func staleSelectionEditor(newDoc string) *RichEditor {
	e := NewRichEditor(staleAnchorDoc())
	e.Selection().Set(DocSelection{Start: DocPos{4, 1}, End: DocPos{4, 3}})
	e.Caret().Set(DocPos{4, 3})
	e.Doc().Set(richdoc.New().P(richdoc.Txt(newDoc)).Doc())
	return e
}

func editorText(e *RichEditor) string {
	rs, _ := blockContent(e.editBlocks()[0])
	out := make([]rune, len(rs))
	for i, c := range rs {
		out[i] = c.r
	}
	return string(out)
}

// TestRichEditorKeysAfterTheDocumentShrankUnderASelectionStillEdit: the stale
// caret made Backspace, Delete and typing do nothing.
func TestRichEditorKeysAfterTheDocumentShrankUnderASelectionStillEdit(t *testing.T) {
	e := staleSelectionEditor("abcdef")
	e.OnEvent(Event{Kind: EventKeyDown, Code: "Backspace"})
	if got := editorText(e); got != "abcde" {
		t.Errorf("Backspace: %q, want %q (text that was never selected must stay)", got, "abcde")
	}
	e = staleSelectionEditor("a")
	e.OnEvent(Event{Kind: EventChar, Code: "x"})
	if got := editorText(e); got != "ax" {
		t.Errorf("typed char: %q, want %q", got, "ax")
	}
	e = staleSelectionEditor("a")
	e.OnEvent(Event{Kind: EventKeyDown, Code: "Delete"})
	if got := editorText(e); got != "a" {
		t.Errorf("Delete at the end: %q, want %q", got, "a")
	}
}

// TestRichEditorClampPosInAPastTheEndBlockGoesToTheEnd: a block that no longer
// exists maps to the end of the last one.
func TestRichEditorClampPosInAPastTheEndBlockGoesToTheEnd(t *testing.T) {
	d := richdoc.New().P(richdoc.Txt("ab")).P(richdoc.Txt("cde")).Doc()
	if got := clampPosIn(d, DocPos{9, 1}); got != (DocPos{1, 3}) {
		t.Errorf("clampPosIn past the end = %+v, want {1 3}", got)
	}
	if got := clampPosIn(d, DocPos{0, 9}); got != (DocPos{0, 2}) {
		t.Errorf("clampPosIn offset past the end = %+v, want {0 2}", got)
	}
}
