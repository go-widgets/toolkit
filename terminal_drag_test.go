// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import (
	"strconv"
	"testing"
)

const dragCW, dragCH = 8, 12

// dragTerm is an 8 x 4 terminal with 30 lines of history, so the main screen
// numbers its rows from 27 and the alternate screen from 0.
func dragTerm() *Terminal {
	tm := NewTerminal(8, 4, 100)
	tm.SetPadding(0)
	tm.SetCellSize(dragCW, dragCH)
	tm.SetBounds(Rect{W: 8 * dragCW, H: 4 * dragCH})
	for i := 0; i < 30; i++ {
		tm.Write([]byte("hist" + strconv.Itoa(i) + "\r\n"))
	}
	return tm
}

// dragFrom presses the cell at (row, 0); dragTo moves the pressed mouse to
// (row, 3).
func dragFrom(tm *Terminal, row int) {
	tm.OnEvent(Event{Kind: EventClick, X: 0, Y: row*dragCH + 1})
}

func dragTo(tm *Terminal, row int) {
	tm.OnEvent(Event{Kind: EventMouseDrag, X: 3 * dragCW, Y: row*dragCH + 1})
}

func expectNoDrag(t *testing.T, tm *Terminal) {
	t.Helper()
	if _, _, ok := tm.Screen().Selection(); ok {
		a, b, _ := tm.Screen().Selection()
		t.Errorf("a selection %+v..%+v was made from a stale anchor (text %q)", a, b, tm.Selection())
	}
	if tm.selecting {
		t.Error("the drag is still in progress")
	}
}

// The press was on the last row of the main screen (line 33); the program
// enters the alternate screen, which has four lines: the anchor is below them.
func TestTerminalDragEndsWhenTheProgramEntersTheAlternateScreen(t *testing.T) {
	tm := dragTerm()
	dragFrom(tm, 3)
	tm.Write([]byte("\x1b[?1049h\x1b[HAAAAAAAA\r\nBBBBBBBB\r\nCCCCCCCC\r\nabcdefgh"))
	dragTo(tm, 3)
	expectNoDrag(t, tm)
	if tm.Copy() {
		t.Errorf("copied %q", ClipboardText())
	}
}

// The press was on row 2 of the alternate screen (line 2); the program leaves
// it, and line 2 is now a history line.
func TestTerminalDragEndsWhenTheProgramLeavesTheAlternateScreen(t *testing.T) {
	tm := dragTerm()
	tm.Write([]byte("\x1b[?1049h\x1b[Halt0\r\nalt1\r\nalt2"))
	dragFrom(tm, 2)
	tm.Write([]byte("\x1b[?1049l"))
	dragTo(tm, 3)
	expectNoDrag(t, tm)
}

// A resize that changes the number of columns renumbers nothing but moves the
// cells; the drag started before it is over.
func TestTerminalDragEndsWhenTheColumnsChange(t *testing.T) {
	tm := dragTerm()
	dragFrom(tm, 1)
	tm.SetBounds(Rect{W: 6 * dragCW, H: 4 * dragCH})
	dragTo(tm, 3)
	expectNoDrag(t, tm)
}

// The same for the rows.
func TestTerminalDragEndsWhenTheRowsChange(t *testing.T) {
	tm := dragTerm()
	dragFrom(tm, 1)
	tm.SetBounds(Rect{W: 8 * dragCW, H: 3 * dragCH})
	dragTo(tm, 2)
	expectNoDrag(t, tm)
}

// A reset drops the history: every line is renumbered.
func TestTerminalDragEndsWhenTheTerminalIsReset(t *testing.T) {
	tm := dragTerm()
	dragFrom(tm, 1)
	tm.Write([]byte("\x1bc"))
	dragTo(tm, 3)
	expectNoDrag(t, tm)
}

// Output that grows the history under a drag renumbers nothing: the drag goes
// on, and selects from the pressed cell.
func TestTerminalDragSurvivesOutputThatGrowsTheHistory(t *testing.T) {
	tm := dragTerm()
	dragFrom(tm, 0)
	tm.Write([]byte("more\r\nmore\r\n"))
	dragTo(tm, 2)
	a, b, ok := tm.Screen().Selection()
	if !ok || !tm.selecting {
		t.Fatalf("the drag ended (selection %+v..%+v ok=%v, selecting %v)", a, b, ok, tm.selecting)
	}
	if b.Before(a) {
		t.Errorf("selection %+v..%+v is inverted", a, b)
	}
}
