// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package virtual

import (
	"math"
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// A cursor past the end of a model that shrank counts as standing just after
// the last card: every navigation key lands inside the model.
func TestSelectMoveFromACursorPastTheEnd(t *testing.T) {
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
			if got, ok := selectMove(cur, n, page, tc.code); !ok || got != tc.want {
				t.Errorf("selectMove(%d, %d, %d, %q) = %d,%v, want %d,true", cur, n, page, tc.code, got, ok, tc.want)
			}
		}
	}
}

// After the model shrinks below Selected, OnSelect must only ever receive an
// index a handler can look up in the model.
func TestCardListOnSelectStaysInsideAShrunkModel(t *testing.T) {
	for _, code := range []string{"ArrowUp", "ArrowDown", "PageUp", "PageDown"} {
		m := mvvm.NewObservableList[int](intItems(3)...)
		c := NewCardList(m, nil, func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int, CardState) {})
		c.SetBounds(toolkit.Rect{W: 100, H: 100})
		c.Selected = 7 // left over from a longer model
		var got []int
		c.OnSelect = func(row int) { got = append(got, row) }
		c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: code})
		if len(got) != 1 || got[0] < 0 || got[0] >= m.Len() {
			t.Errorf("%s: OnSelect received %v, want one index in [0, %d)", code, got, m.Len())
		}
	}
}
