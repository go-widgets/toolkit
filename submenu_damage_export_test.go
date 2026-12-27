// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

// ClickMenuRow clicks, through f.OnEvent, the middle of row of the menu depth
// submenus below f's open context menu. For the external damage tests.
func ClickMenuRow(f *FileTree, depth, row int) {
	m := f.menu.Menu
	m.SetBounds(f.menu.MenuBounds())
	r := m.Bounds()
	for range depth {
		m, r, _ = m.openSubmenu()
	}
	b := f.Bounds()
	f.OnEvent(Event{Kind: EventClick, X: r.X + 10 - b.X, Y: r.Y + m.RowTop(row) + m.RowHeight(row)/2 - b.Y})
}

// MenuRows is the number of rows of f's context menu.
func MenuRows(f *FileTree) int { return len(f.menu.Menu.Items) }
