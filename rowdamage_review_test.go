// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"errors"
	"testing"
)

// Each whole-widget report below is the only thing that repaints the change:
// removing it leaves stale pixels, so the tests pin it one by one.

func TestTableFoldingAndReorderingReportWholeWidget(t *testing.T) {
	cases := map[string]func(*Table){
		"toggleGroup": func(tb *Table) {
			tb.GroupBy = 0
			tb.toggleGroup("a1")
		},
		"toggleExpand": func(tb *Table) { tb.toggleExpand(2) },
		"sort":         func(tb *Table) { tb.SortByColumn(1, false) },
		"arrangeGroups": func(tb *Table) {
			tb.GroupBy = 1
			tb.ArrangeGroups()
		},
		"dragleave": nil, // below: it needs a drop indicator first
	}
	for name, do := range cases {
		tb, s := damagedTable(8)
		tb.SetBounds(Rect{W: 200, H: scaled(TableHeaderHeight) + 20*tb.rowH()})
		if name == "dragleave" {
			tb.Reorderable = true
			tb.OnEvent(Event{Kind: EventDragMove, Y: scaled(TableHeaderHeight) + 3*tb.rowH()})
			s.got = nil
			tb.OnEvent(Event{Kind: EventDragLeave})
		} else {
			s.got = nil
			do(tb)
		}
		if !isWhole(s.got) {
			t.Errorf("%s reported %v, want the whole widget", name, s.got)
		}
	}
}

func TestTableRejectedEditReportsItsRow(t *testing.T) {
	tb, s := damagedTable(5)
	tb.Columns[0].Editable = true
	tb.Columns[0].Validate = func(string) error { return errors.New("no") }
	tb.BeginEdit(2, 0)
	s.got = nil
	tb.CommitEdit()
	if tb.EditError() == nil {
		t.Fatal("the edit was not rejected")
	}
	if want := []Rect{tableRowAt(tb, 2)}; !rectsMatch(s.got, want) {
		t.Fatalf("a rejected edit reported %v, want %v", s.got, want)
	}
}

// A grouped table builds its line list once per selection move, however many
// rows it has: the move used to rebuild it for each geometry question (82
// allocations at 200 rows, growing with the rows).
func TestGroupedTableSelectionMoveAllocsDoNotGrowWithRows(t *testing.T) {
	allocs := func(rows int) float64 {
		tb, _ := damagedTable(rows)
		tb.GroupBy = 0
		tb.SetBounds(Rect{W: 200, H: scaled(TableHeaderHeight) + 10*tb.rowH()})
		i := 0
		return testing.AllocsPerRun(50, func() {
			i++
			tb.Selected().Set(i % 5)
		})
	}
	small, large := allocs(200), allocs(2000)
	if large > small+1 {
		t.Fatalf("allocations grow with the rows: %v at 200, %v at 2000", small, large)
	}
	if small > 4 {
		t.Fatalf("a grouped selection move allocates %v times, want a handful", small)
	}
}

// An unhosted grouped table must not build its line list for a selection move
// that nobody listens to.
func TestUnhostedGroupedTableSelectionMoveDoesNotAllocate(t *testing.T) {
	tb, _ := damagedTable(200)
	tb.GroupBy = 0
	tb.SetBounds(Rect{W: 200, H: scaled(TableHeaderHeight) + 10*tb.rowH()})
	tb.SetDamageSink(nil)
	i := 0
	if a := testing.AllocsPerRun(50, func() {
		i++
		tb.Selected().Set(i % 5)
	}); a != 0 {
		t.Fatalf("an unhosted selection move allocated %v times", a)
	}
}

// Draw clamps a stale ScrollRow itself; that frame already paints the clamped
// window, so the clamp must not report damage (one extra full frame).
func TestTreeDrawClampDoesNotReportDamage(t *testing.T) {
	tv, _, s := damagedTree(30)
	tv.SetBounds(Rect{W: 120, H: 60})
	tv.ScrollRow().Set(5)
	tv.Root.Children = tv.Root.Children[:2] // the list shrinks under the scroll
	s.got = nil
	tv.Draw(newP(makeSurface(120, 60), 120), DefaultLight())
	if tv.ScrollRow().Get() == 5 {
		t.Fatal("Draw did not clamp the stale scroll")
	}
	if len(s.got) != 0 {
		t.Fatalf("TreeView Draw reported %v", s.got)
	}

	tt, kids, s2 := damagedTreeTable(30)
	tt.SetBounds(Rect{W: 120, H: 80})
	tt.ScrollRow().Set(5)
	tt.Root = kids[:2]
	s2.got = nil
	tt.Draw(newP(makeSurface(120, 80), 120), DefaultLight())
	if tt.ScrollRow().Get() == 5 {
		t.Fatal("Draw did not clamp the stale scroll")
	}
	if len(s2.got) != 0 {
		t.Fatalf("TreeTable Draw reported %v", s2.got)
	}
}
