package toolkit

import "testing"

// TestTableShrinkInTheMiddleOfAnExtensionKeepsTheMovingEndInside: the cursor on
// row 7, Shift+Up (moving end 6), Rows shrinks to 3, Shift+Up again. The moving
// end stayed 6, rovingIndex read it as "after the last row" and Up landed back
// on row 2: the range was [2] instead of [1 2].
func TestTableShrinkInTheMiddleOfAnExtensionKeepsTheMovingEndInside(t *testing.T) {
	tb := newKeyTable()
	tb.Selected().Set(7)
	tb.SetRowSelection(7)
	tkey(tb, "ArrowUp", "shift")
	tb.Rows = tb.Rows[:3]
	tkey(tb, "ArrowUp", "shift")
	allBelow(t, "Shift-ArrowUp", tb)
	if got := rowsOf(tb); got != "[1 2]" {
		t.Errorf("Shift-ArrowUp after the shrink: %s, want [1 2]", got)
	}
}

// TestListBoxShrinkInTheMiddleOfAnExtensionKeepsTheMovingEndInside is the same
// scenario on ListBox.
func TestListBoxShrinkInTheMiddleOfAnExtensionKeepsTheMovingEndInside(t *testing.T) {
	l := newKeyList()
	l.Selected().Set(7)
	l.SetSelection(7)
	key(l, "ArrowUp", "shift")
	l.Items = l.Items[:3]
	key(l, "ArrowUp", "shift")
	listAllBelow(t, "Shift+ArrowUp", l)
	if got := selectionOf(l); got != "[1 2]" {
		t.Errorf("Shift+ArrowUp after the shrink: %s, want [1 2]", got)
	}
}
