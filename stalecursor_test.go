// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"math"
	"testing"
)

// A cursor past the end of a list that shrank counts as standing just after the
// last row: every navigation key lands inside the list.
func TestRovingIndexFromACursorPastTheEnd(t *testing.T) {
	const n, page = 10, 3
	for _, cur := range []int{n, n + 1, 27, math.MaxInt} {
		for _, tc := range []struct {
			code string
			want int
		}{
			{"ArrowUp", 9},
			{"ArrowDown", 9},
			{"PageUp", 7},
			{"PageDown", 9},
			{"Home", 0},
			{"End", 9},
		} {
			if got, ok := rovingIndex(cur, n, page, tc.code); !ok || got != tc.want {
				t.Errorf("rovingIndex(%d, %d, %d, %q) = %d,%v, want %d,true", cur, n, page, tc.code, got, ok, tc.want)
			}
		}
		if got, ok := rovingIndex(cur, n, page, "ArrowLeft"); ok || got != cur {
			t.Errorf("a key that does not navigate: got %d,%v, want %d,false", got, ok, cur)
		}
	}
}

// ArrowUp after the rows were cut under the cursor selects the last row that
// remains, in a ListBox and in a Table.
func TestArrowUpAfterTheRowsShrank(t *testing.T) {
	l := NewListBox([]string{"a", "b", "c"})
	l.SetBounds(Rect{W: 100, H: 100})
	l.Selected().Set(7)
	l.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowUp"})
	if got := l.Selected().Get(); got != 2 {
		t.Errorf("ListBox: Selected = %d, want 2", got)
	}

	tb := NewTable([]TableColumn{{Title: "A", Width: 80}}, [][]string{{"1"}, {"2"}, {"3"}})
	tb.SetBounds(Rect{W: 100, H: 200})
	tb.Selected().Set(7)
	tb.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowUp"})
	if got := tb.Selected().Get(); got != 2 {
		t.Errorf("Table: Selected = %d, want 2", got)
	}
}
