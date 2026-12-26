// SPDX-License-Identifier: BSD-3-Clause

package scenetest_test

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
)

// A scene draws only what was reported, so a font assigned to a character grid
// must be taken up by the frame itself: the next Render refits the grid,
// without a MarkDirty from the host or a call to Draw from anywhere else.
func TestSceneTakesUpAFontAssignedToAGrid(t *testing.T) {
	term := toolkit.NewTerminal(3, 1, 0)
	var resized int
	term.OnResize = func(int, int) { resized++ }
	term.SetBounds(Rect{W: 100, H: 40})
	view := toolkit.NewTerminalView(4, 2)
	view.SetBounds(Rect{Y: 50, W: 100, H: 40})
	s := scene.New(newBox(Rect{W: 100, H: 100}, grey, term, view))
	p := painter.NewPixelPainter(make([]byte, 4*100*100), 100, 100)
	theme := toolkit.DefaultLight()
	s.Render(p, theme)
	tw, vw, n := term.CellWidth(), view.CellWidth(), resized
	if reg := s.Render(p, theme); len(reg.Rects()) != 0 {
		t.Fatalf("an unchanged font damaged %v", reg.Rects())
	}

	term.Font = toolkit.NewBitmapFont(2)
	view.Font = toolkit.NewBitmapFont(2)
	reg := s.Render(p, theme)
	if term.CellWidth() != 2*tw || view.CellWidth() != 2*vw || resized != n+1 {
		t.Fatalf("cells %d and %d wide, %d resizes; want %d, %d, 1", term.CellWidth(), view.CellWidth(), resized-n, 2*tw, 2*vw)
	}
	if len(reg.Rects()) == 0 {
		t.Fatal("no damage for the new cells")
	}
	if a := testing.AllocsPerRun(20, func() { term.CheckFields(); view.CheckFields() }); a != 0 {
		t.Fatalf("CheckFields allocates %v times", a)
	}
}
