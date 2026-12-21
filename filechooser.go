// Copyright (c) 2026 the wasmdesk/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "github.com/go-widgets/painter"

// FileChooser is a directory-tree + file-list + path-entry composite.
// It does NO I/O — the host hands it a virtual root (a TreeNode tree
// representing directories) + a func that lists files in a given
// directory. Selection is reported via OnAccept.
//
// FileChooser is the canonical use-case for TreeView + ListBox + Entry
// composed together. It is what an "Open File…" dialog renders inside
// a wasmbox app that has no JS file picker access.
type FileChooser struct {
	Base
	Damager
	Root      *TreeNode
	ListFiles func(dir *TreeNode) []string
	OnAccept  func(path string)
	OnCancel  func()

	tree         *TreeView
	list         *ListBox
	pathEntry    *Entry
	openButton   *Button
	cancelButton *Button

	currentDir   *TreeNode
	selectedFile string
}

// Sizing constants.
const (
	FileChooserTreeRatio    = 35 // % of width for the tree pane
	FileChooserButtonStripH = 32
	FileChooserPathH        = 24
)

// NewFileChooser builds a FileChooser rooted at root with the given
// directory-listing func.
func NewFileChooser(root *TreeNode, listFiles func(dir *TreeNode) []string) *FileChooser {
	f := &FileChooser{
		Root:      root,
		ListFiles: listFiles,
	}
	f.tree = NewTreeView(root)
	f.list = NewListBox(nil)
	f.pathEntry = NewEntry("")
	f.openButton = NewButton(Tr("filechooser.open", "Open"), nil)
	f.cancelButton = NewButton(Tr("filechooser.cancel", "Cancel"), nil)

	f.tree.OnActivate = func(n *TreeNode) {
		f.currentDir = n
		f.list.Items = nil
		if f.ListFiles != nil {
			f.list.Items = f.ListFiles(n)
		}
		f.pathEntry.Text().Set(n.Label)
	}
	f.list.OnActivate = func(i int) {
		if i < 0 || i >= len(f.list.Items) {
			return
		}
		f.selectedFile = f.list.Items[i]
		dir := ""
		if f.currentDir != nil {
			dir = f.currentDir.Label
		}
		f.pathEntry.Text().Set(dir + "/" + f.selectedFile)
	}
	f.openButton.OnClick = func() {
		if f.OnAccept != nil {
			f.OnAccept(f.pathEntry.Text().Get())
		}
	}
	f.cancelButton.OnClick = func() {
		if f.OnCancel != nil {
			f.OnCancel()
		}
	}
	return f
}

// SetDamageSink attaches the host's sink and forwards the file list's and the
// path entry's damage to it, in the chooser's coordinates.
func (f *FileChooser) SetDamageSink(s DamageSink) {
	f.Damager.SetDamageSink(s)
	forwardDamage(f, f.list)
	forwardDamage(f, f.pathEntry)
}

// SetBounds positions the child widgets at the chosen split.
func (f *FileChooser) SetBounds(r Rect) {
	f.Base.SetBounds(r)
	pathY := r.Y + r.H - scaled(FileChooserButtonStripH) - scaled(FileChooserPathH)
	stripY := r.Y + r.H - scaled(FileChooserButtonStripH)
	bodyH := pathY - r.Y
	treeW := r.W * FileChooserTreeRatio / 100
	listW := r.W - treeW
	f.tree.SetBounds(Rect{X: r.X, Y: r.Y, W: treeW, H: bodyH})
	f.list.SetBounds(Rect{X: r.X + treeW, Y: r.Y, W: listW, H: bodyH})
	f.pathEntry.SetBounds(Rect{X: r.X, Y: pathY, W: r.W, H: scaled(FileChooserPathH)})
	bw := DialogButtonW
	gap := 8
	f.openButton.SetBounds(Rect{X: r.X + r.W - bw - gap, Y: stripY + 4, W: bw, H: scaled(FileChooserButtonStripH) - 8})
	f.cancelButton.SetBounds(Rect{X: r.X + r.W - 2*bw - 2*gap, Y: stripY + 4, W: bw, H: scaled(FileChooserButtonStripH) - 8})
}

// Draw paints the composite.
func (f *FileChooser) Draw(p painter.Painter, theme *Theme) {
	r := f.Bounds()
	fillRect(p, r.X, r.Y, r.W, r.H, theme.Background)
	f.tree.Draw(p, theme)
	f.list.Draw(p, theme)
	f.pathEntry.Draw(p, theme)
	f.openButton.Draw(p, theme)
	f.cancelButton.Draw(p, theme)
}

// OnEvent dispatches to the child widgets based on which one the event
// falls inside.
func (f *FileChooser) OnEvent(ev Event) {
	if f.Disabled().Get() {
		return
	}
	// ev is FileChooser-local; the sub-widgets carry absolute Bounds. Reconstruct
	// the absolute click to hit-test them, then hand each its own local frame via
	// translateEvent. The old code compared local ev directly to absolute child
	// bounds (and subtracted absolute origins), so the whole chooser went dead
	// whenever it wasn't at (0,0) — e.g. inside a dialog.
	r := f.Bounds()
	sx, sy := ev.X+r.X, ev.Y+r.Y
	for _, c := range []Widget{f.tree, f.list, f.pathEntry, f.openButton, f.cancelButton} {
		if c.HitTest(sx, sy) {
			c.OnEvent(translateEvent(ev, r, c.Bounds()))
			return
		}
	}
}

// Path returns the entry text — the current effective selection.
func (f *FileChooser) Path() string { return f.pathEntry.Text().Get() }
