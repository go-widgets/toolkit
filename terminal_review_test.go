// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"slices"
	"strings"
	"testing"
)

// The model clears a selection when a cell inside it changes: the highlight it
// held (columns 0-2) is damaged, beyond the written cell and the cursor.
func TestTerminalClearedSelectionDamagesItsWholeHighlight(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("xyz\x1b[H"))
	tm.Screen().SetSelection(tm.Screen().ViewPos(0, 0), tm.Screen().ViewPos(0, 2))
	s.got = nil
	tm.Write([]byte("Q"))
	if tm.Selection() != "" {
		t.Fatalf("selection %q survived", tm.Selection())
	}
	expectRects(t, s, Rect{X: 0, Y: 0, W: 24, H: 12})
}

// A real click and drag through OnEvent report the highlight they make and
// the one they drop.
func TestTerminalMouseSelectionIsReportedThroughOnEvent(t *testing.T) {
	tm, s := hostedTerm()
	tm.Write([]byte("abcdefgh\r\nijklmnop"))
	s.got = nil
	tm.OnEvent(Event{Kind: EventClick, X: 8, Y: 0})
	expectRects(t, s)
	tm.OnEvent(Event{Kind: EventMouseDrag, X: 24, Y: 0})
	expectRects(t, s, Rect{X: 8, Y: 0, W: 24, H: 12})
	tm.OnEvent(Event{Kind: EventMouseUp, X: 24, Y: 0})
	tm.OnEvent(Event{Kind: EventClick, X: 40, Y: 12}) // drops the old highlight
	expectRects(t, s, Rect{X: 8, Y: 0, W: 24, H: 12})
}

// Output while scrolled back moves the model's view; the offset observable
// tells its subscribers at once (reading ScrollOffset() would resync it).
func TestTerminalWriteNotifiesTheOffsetObservable(t *testing.T) {
	tm, _ := hostedTerm()
	tm.Write([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6"))
	obs := tm.ScrollOffset()
	var seen []int
	obs.Subscribe(func(v int) { seen = append(seen, v) })
	tm.ScrollBy(2)
	seen = nil
	tm.Write([]byte("\r\n7"))
	if !slices.Equal(seen, []int{3}) {
		t.Fatalf("notifications %v, want [3]", seen)
	}
}

// ESC[201~ cannot be rebuilt into a live terminator: nested ones leave no ESC,
// and a real U+FFFD is text.
func TestSanitizePasteNestedTerminatorAndReplacementCharacter(t *testing.T) {
	got := SanitizePaste("a\x1b[2\x1b[201~01~b")
	if strings.ContainsRune(got, 0x1b) || got != "a[201~b" {
		t.Errorf("nested terminator -> %q, want a[201~b", got)
	}
	if got := SanitizePaste("x\uFFFDy\xffz"); got != "x\uFFFDyz" {
		t.Errorf("replacement character -> %q, want x\\uFFFDyz", got)
	}
}
