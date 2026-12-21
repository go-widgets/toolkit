package toolkit

// localRowRect is the widget-local rectangle of a row band whose top edge is y
// (widget-local), w wide and h tall, cut to the widget's bounds b. It reports
// false when nothing of the band lies inside b. Table, TreeView and TreeTable
// share it so every row report is clipped the same way.
func localRowRect(b Rect, y, w, h int) (Rect, bool) {
	w = min(w, b.W)
	h = min(h, b.H-y)
	if y < 0 || w <= 0 || h <= 0 {
		return Rect{}, false
	}
	return Rect{X: 0, Y: y, W: w, H: h}, true
}
