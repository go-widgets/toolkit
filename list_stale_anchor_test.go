package toolkit

import "testing"

// shrunkKeyList is newKeyList with the cursor on row 7 and the selection {7},
// after Items shrank to 3: Selected is left 4 rows past the end.
func shrunkKeyList() *ListBox {
	l := newKeyList()
	l.Selected().Set(7)
	l.SetSelection(7)
	l.Items = l.Items[:3]
	return l
}

// listAllBelow fails the test when the selection is empty or holds an index
// that is no row.
func listAllBelow(t *testing.T, what string, l *ListBox) {
	t.Helper()
	sel := l.SelectedIndices()
	if len(sel) == 0 {
		t.Errorf("%s: the selection is empty", what)
	}
	for _, r := range sel {
		if r < 0 || r >= len(l.Items) {
			t.Errorf("%s: selected row %d of %d: %s", what, r, len(l.Items), selectionOf(l))
		}
	}
}

// TestListBoxShiftClickAfterShrinkAnchorsOnTheLastRow: SelectRange clamps its
// far end, so the click was already right on base; this pins it now that the
// caller hands SelectRange the clamped anchor.
func TestListBoxShiftClickAfterShrinkAnchorsOnTheLastRow(t *testing.T) {
	l := shrunkKeyList()
	l.OnEvent(Event{Kind: EventClick, Y: 30, Shift: true}) // row 1
	listAllBelow(t, "Shift+click", l)
	if got := selectionOf(l); got != "[1 2]" {
		t.Errorf("Shift+click row 1: %s, want [1 2]", got)
	}
}

// TestListBoxShiftKeysAfterShrinkStayInsideTheRows: every Shift key, the
// anchor stale past the end.
func TestListBoxShiftKeysAfterShrinkStayInsideTheRows(t *testing.T) {
	for _, code := range []string{"ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown"} {
		l := shrunkKeyList()
		key(l, code, "shift")
		listAllBelow(t, "Shift+"+code, l)
	}
}

// TestListBoxShiftArrowUpAfterShrinkRangesFromTheLastRow pins the value, not
// only the bound: the anchor is the last row. On base the range came out as
// [2] instead of [1 2].
func TestListBoxShiftArrowUpAfterShrinkRangesFromTheLastRow(t *testing.T) {
	l := shrunkKeyList()
	key(l, "ArrowUp", "shift")
	if got := selectionOf(l); got != "[1 2]" {
		t.Errorf("Shift+ArrowUp: %s, want [1 2]", got)
	}
}

// TestListBoxShiftKeyOnAnEmptiedListDoesNothing: no row to anchor on, no panic,
// and the anchor is left where it was.
func TestListBoxShiftKeyOnAnEmptiedListDoesNothing(t *testing.T) {
	for _, code := range []string{"ArrowDown", "End", "PageDown"} {
		l := shrunkKeyList()
		l.Items = nil
		key(l, code, "shift")
		l.OnEvent(Event{Kind: EventClick, Y: 10, Shift: true})
		if l.Selected().Get() != 7 {
			t.Errorf("Shift+%s on an empty list moved the anchor to %d", code, l.Selected().Get())
		}
	}
}

// TestListBoxShiftKeyWithNothingSelectedAnchorsOnTheFirstRow: -1 keeps its
// meaning, the first row becomes the anchor.
func TestListBoxShiftKeyWithNothingSelectedAnchorsOnTheFirstRow(t *testing.T) {
	l := newKeyList()
	key(l, "ArrowDown", "shift")
	if got := selectionOf(l); got != "[0 1]" {
		t.Errorf("Shift+ArrowDown from nothing: %s, want [0 1]", got)
	}
	if l.Selected().Get() != 0 {
		t.Errorf("anchor %d, want 0", l.Selected().Get())
	}
}

// TestListBoxExportedSettersAreNotClamped: only the Shift callers clamp.
func TestListBoxExportedSettersAreNotClamped(t *testing.T) {
	l := shrunkKeyList()
	l.Selected().Set(7)
	if l.Selected().Get() != 7 {
		t.Errorf("Selected().Set(7) read back %d", l.Selected().Get())
	}
	l.SelectRange(7, 1)
	if got := selectionOf(l); got != "[1 2]" {
		t.Errorf("SelectRange(7, 1) on 3 rows: %s, want [1 2] (unchanged behaviour)", got)
	}
}
