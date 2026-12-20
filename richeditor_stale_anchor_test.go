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
