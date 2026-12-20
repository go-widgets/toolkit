package toolkit

import "testing"

// shrunkKeyTable is newKeyTable with the cursor on row 7 and the selection
// {7}, after Rows shrank to 3: Selected is left 4 rows past the end.
func shrunkKeyTable() *Table {
	tb := newKeyTable()
	tb.Selected().Set(7)
	tb.SetRowSelection(7)
	tb.Rows = tb.Rows[:3]
	return tb
}

// allBelow fails the test when SelectedRows holds an index that is no row.
func allBelow(t *testing.T, what string, tb *Table) {
	t.Helper()
	for _, r := range tb.SelectedRows() {
		if r >= len(tb.Rows) {
			t.Errorf("%s: selected row %d of %d: %s", what, r, len(tb.Rows), rowsOf(tb))
		}
	}
}

// TestTableShiftClickAfterShrinkAnchorsOnTheLastRow: the anchor was the raw
// Selected, so a range from row 7 to a click on row 1 selected [1..7] of a
// 3-row table.
func TestTableShiftClickAfterShrinkAnchorsOnTheLastRow(t *testing.T) {
	tb := shrunkKeyTable()
	tb.OnEvent(Event{Kind: EventClick, X: 10, Y: TableHeaderHeight + TableRowHeight + 1, Shift: true})
	allBelow(t, "Shift+click", tb)
	if got := rowsOf(tb); got != "[1 2]" {
		t.Errorf("Shift+click row 1: %s, want [1 2]", got)
	}
}

// TestTableShiftKeysAfterShrinkStayInsideTheRows: every Shift key, the anchor
// stale past the end.
func TestTableShiftKeysAfterShrinkStayInsideTheRows(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"ArrowUp", "[1 2]"},
		{"ArrowDown", "[2]"},
		{"Home", "[0 1 2]"},
		{"End", "[2]"},
		{"PageUp", "[0 1 2]"},
		{"PageDown", "[2]"},
	} {
		tb := shrunkKeyTable()
		tkey(tb, c.code, "shift")
		allBelow(t, "Shift-"+c.code, tb)
		if got := rowsOf(tb); got != c.want {
			t.Errorf("Shift-%s: %s, want %s", c.code, got, c.want)
		}
	}
}

// TestTableShiftKeyWithAMovingEndPastTheEnd: the moving end (extendTo) left
// past the end is already safe, because rovingIndex counts it as standing
// after the last row; this pins that.
func TestTableShiftKeyWithAMovingEndPastTheEnd(t *testing.T) {
	tb := newKeyTable()
	tb.Selected().Set(0)
	tb.SetRowSelection(0)
	tkey(tb, "End", "shift") // extendTo = 9
	tb.Rows = tb.Rows[:3]
	tkey(tb, "ArrowDown", "shift")
	allBelow(t, "Shift-ArrowDown", tb)
	if got := rowsOf(tb); got != "[0 1 2]" {
		t.Errorf("Shift-ArrowDown with the end past the rows: %s, want [0 1 2]", got)
	}
	tkey(tb, "ArrowUp", "shift")
	if got := rowsOf(tb); got != "[0 1]" {
		t.Errorf("Shift-ArrowUp then: %s, want [0 1]", got)
	}
}

// TestTableShiftClickWithNothingSelectedStillRangesFromTheTop: the clamp leaves
// -1 alone, so the documented "from the top" range still holds.
func TestTableShiftClickWithNothingSelectedStillRangesFromTheTop(t *testing.T) {
	tb := newKeyTable()
	tb.Rows = tb.Rows[:3]
	tb.OnEvent(Event{Kind: EventClick, X: 10, Y: TableHeaderHeight + TableRowHeight + 1, Shift: true})
	if got := rowsOf(tb); got != "[0 1]" {
		t.Errorf("Shift+click with no cursor: %s, want [0 1]", got)
	}
}
