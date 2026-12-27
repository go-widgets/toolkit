// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

// fileTreeView is what a [FileTree] shows besides its rows and the name being
// typed, which report themselves: the footer, the drop outline and the menu.
type fileTreeView struct {
	confirm, msg, dropDir string
	block, dropping, menu bool
}

func (f *FileTree) view() fileTreeView {
	dir, dropping := f.DropTarget()
	v := fileTreeView{confirm: f.confirm, dropping: dropping, menu: f.menu.Open().Get()}
	if dropping {
		v.dropDir = dir
	}
	if f.edit != nil {
		v.msg, v.block = f.edit.msg, f.edit.block
	}
	return v
}

// markIfChanged reports the whole widget when its view differs from before: the
// footer takes its height from the tree, so no smaller rectangle covers it.
func (f *FileTree) markIfChanged(before fileTreeView) {
	if f.view() != before {
		f.MarkDirty()
	}
}

// PaintBounds implements [PaintBounder]: the tree's Bounds, with the open
// context menu and its submenus, which may extend past them.
func (f *FileTree) PaintBounds() Rect {
	r := f.Bounds()
	if !f.menu.Open().Get() {
		return r
	}
	f.menu.Menu.SetBounds(f.menu.MenuBounds())
	return boundingRect(r, f.menu.Menu.extent())
}

// SetFocused records focus and, when it changed, reports the widget damaged (the
// focus ring).
func (f *FileTree) SetFocused(focused bool) {
	if f.Focused() != focused {
		f.focusState.SetFocused(focused)
		f.MarkDirty()
	}
}

// markIfToggled reports the widget damaged when the folder n opened or closed
// since was was read: the rows below it moved.
func (f *FileTree) markIfToggled(n *TreeNode, was bool) {
	if n.Expanded != was {
		f.MarkDirty()
	}
}
