package toolkit

import "testing"

// A composite that holds a self-reporting widget as a private field (not a scene
// node: it has no Children() for it) must forward that widget's damage to its own
// sink, in its own coordinates, and stop forwarding once detached.

type dmgChild interface {
	Bounds() Rect
	SetBounds(Rect)
	MarkDirty()
}

// checkForwarded marks child dirty and asserts the composite's sink got exactly
// the child's rectangle in the composite's coordinates; after SetDamageSink(nil)
// it asserts nothing more arrives.
func checkForwarded(t *testing.T, name string, parent damageHost, s *recSink, child dmgChild) {
	t.Helper()
	pb := parent.Bounds()
	child.SetBounds(Rect{X: pb.X + 7, Y: pb.Y + 5, W: 40, H: 12})
	s.got = nil
	child.MarkDirty()
	want := Rect{X: 7, Y: 5, W: 40, H: 12}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("%s: child damage reached the composite sink as %v, want [%v]", name, s.got, want)
	}
	parent.SetDamageSink(nil)
	s.got = nil
	child.MarkDirty()
	if len(s.got) != 0 {
		t.Fatalf("%s: damage after detach: %v", name, s.got)
	}
}

func TestFileChooserForwardsChildDamage(t *testing.T) {
	root := &TreeNode{Label: "root"}
	f := NewFileChooser(root, func(*TreeNode) []string { return nil })
	f.SetBounds(Rect{X: 10, Y: 20, W: 400, H: 300})
	for name, child := range map[string]dmgChild{"list": f.list, "pathEntry": f.pathEntry} {
		s := &recSink{}
		f.SetDamageSink(s)
		checkForwarded(t, "FileChooser."+name, f, s, child)
	}
}

// forwardDamage ignores a nil or typed-nil child without panicking, attaches an
// OffsetSink while the parent is hosted, and removes the child's sink (not just
// silences it) once the parent has none.
func TestForwardDamageAttachAndDetach(t *testing.T) {
	f := NewFileChooser(&TreeNode{Label: "root"}, func(*TreeNode) []string { return nil })
	forwardDamage(f, nil)
	forwardDamage(f, (*Entry)(nil))
	e := NewEntry("")
	f.SetDamageSink(&recSink{})
	forwardDamage(f, e)
	if _, ok := e.DamageSink().(OffsetSink); !ok {
		t.Fatalf("hosted parent: child sink = %T, want OffsetSink", e.DamageSink())
	}
	f.SetDamageSink(nil)
	forwardDamage(f, e)
	if e.DamageSink() != nil {
		t.Fatalf("unhosted parent: child sink = %T, want nil", e.DamageSink())
	}
}

func TestColumnBrowserForwardsChildDamage(t *testing.T) {
	cv := newSampleBrowser(600, 300)
	cv.SetBounds(Rect{X: 10, Y: 20, W: 600, H: 300})
	s := &recSink{}
	cv.SetDamageSink(s)
	checkForwarded(t, "ColumnBrowser.list0", cv, s, cv.cols[0].list)
	// a column built while hosted is wired at creation
	s2 := &recSink{}
	cv.SetDamageSink(s2)
	cv.SetRoot("root")
	checkForwarded(t, "ColumnBrowser.rebuilt", cv, s2, cv.cols[0].list)
}

func TestAgendaForwardsEditorDamage(t *testing.T) {
	a := NewAgenda([]AgendaEvent{{Title: "x", Day: 0, StartMin: 540, EndMin: 600}})
	a.SetBounds(Rect{X: 10, Y: 20, W: 500, H: 400})
	s := &recSink{}
	a.SetDamageSink(s)
	a.EditEvent(0)
	if len(s.got) == 0 {
		t.Fatal("opening the editor reported no damage")
	}
	checkForwarded(t, "Agenda.editEntry", a, s, a.editEntry)
}

func TestAgendaSidebarForwardsEditorDamage(t *testing.T) {
	sb := NewAgendaSidebar([]AgendaCalendar{{Name: "Home"}})
	sb.SetBounds(Rect{X: 10, Y: 20, W: 200, H: 400})
	s := &recSink{}
	sb.SetDamageSink(s)
	sb.EditName(0)
	if len(s.got) == 0 {
		t.Fatal("opening the editor reported no damage")
	}
	e := sb.editEntry
	checkForwarded(t, "AgendaSidebar.editEntry", sb, s, e)
	// closing the editor repaints the row
	s2 := &recSink{}
	sb.SetDamageSink(s2)
	sb.CancelEdit()
	if len(s2.got) == 0 {
		t.Fatal("closing the editor reported no damage")
	}
}

func TestFileTreeForwardsEditorDamage(t *testing.T) {
	f := NewFileTree([]FileEntry{{Path: "a.txt"}})
	f.SetBounds(Rect{X: 10, Y: 20, W: 300, H: 400})
	s := &recSink{}
	f.SetDamageSink(s)
	f.BeginRename("a.txt")
	if f.edit == nil {
		t.Fatal("rename did not open")
	}
	checkForwarded(t, "FileTree.edit.entry", f, s, f.edit.entry)
	s2 := &recSink{}
	f.SetDamageSink(s2)
	f.cancelEdit()
	if len(s2.got) == 0 {
		t.Fatal("closing the editor reported no damage")
	}
}

func TestSpreadsheetForwardsEditorDamage(t *testing.T) {
	sp := NewSpreadsheet(3, 3)
	sp.SetBounds(Rect{X: 10, Y: 20, W: 300, H: 200})
	s := &recSink{}
	sp.SetDamageSink(s)
	sp.openEditor("1")
	if sp.editor == nil {
		t.Fatal("editor did not open")
	}
	checkForwarded(t, "Spreadsheet.editor", sp, s, sp.editor)
}

func TestMarkdownEditorForwardsSourceDamage(t *testing.T) {
	m := NewMarkdownEditor("# hi")
	m.SetBounds(Rect{X: 10, Y: 20, W: 400, H: 200})
	s := &recSink{}
	m.SetDamageSink(s)
	sr := m.sourceRect()
	s.got = nil
	m.Source.MarkDirty()
	want := Rect{X: sr.X - 10, Y: sr.Y - 20, W: sr.W, H: sr.H}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("source damage reached the sink as %v, want [%v]", s.got, want)
	}
	// a replaced Source is wired on the next event, the old one detached
	old := m.Source
	m.Source = NewTextView("new")
	m.OnEvent(Event{Kind: EventKeyDown, Code: "Shift"})
	s.got = nil
	old.MarkDirty()
	m.Source.MarkDirty()
	if len(s.got) != 1 {
		t.Fatalf("after replacing Source: %v, want exactly the new Source's report", s.got)
	}
	// the preview pane repaints when the source text changes
	s.got = nil
	m.Source.SetText("changed")
	m.syncPreview()
	pr := m.previewRect()
	wantP := Rect{X: pr.X - 10, Y: pr.Y - 20, W: pr.W, H: pr.H}
	found := false
	for _, r := range s.got {
		found = found || r == wantP
	}
	if !found {
		t.Fatalf("preview pane not damaged: %v, want %v among them", s.got, wantP)
	}
	m.SetDamageSink(nil)
	s.got = nil
	m.Source.MarkDirty()
	if len(s.got) != 0 {
		t.Fatalf("damage after detach: %v", s.got)
	}
}

// reachable collects every widget below w through Children().
func reachable(w Widget, seen map[Widget]bool) {
	if seen[w] {
		return
	}
	seen[w] = true
	if c, ok := w.(interface{ Children() []Widget }); ok {
		for _, k := range c.Children() {
			reachable(k, seen)
		}
	}
}

// Composites that expose their reporting children through Children() need no
// forwarding: the scene hosts those children as nodes and their damage arrives
// on its own. This pins that claim so a refactor that hides a child fails here.
func TestChildrenExposedComposites(t *testing.T) {
	in := NewInspector([]InspectorRow{{ID: "n", Label: "N", Kind: InspectorText}})
	seen := map[Widget]bool{}
	reachable(in, seen)
	found := false
	for w := range seen {
		_, ok := w.(*Entry)
		found = found || ok
	}
	if !found {
		t.Error("Inspector exposes no Entry through Children()")
	}
}

// An editor opened while the composite is not yet hosted must start forwarding
// the moment it is: removing the forwardDamage call from SetDamageSink leaves
// the attach-first tests above green, these are what fail.
func checkHostedLate(t *testing.T, name string, host damageHost, child dmgChild) {
	t.Helper()
	s := &recSink{}
	host.SetDamageSink(s)
	pb := host.Bounds()
	child.SetBounds(Rect{X: pb.X + 7, Y: pb.Y + 5, W: 40, H: 12})
	s.got = nil
	child.MarkDirty()
	want := Rect{X: 7, Y: 5, W: 40, H: 12}
	if len(s.got) != 1 || s.got[0] != want {
		t.Fatalf("%s: editor opened before hosting reported %v, want [%v]", name, s.got, want)
	}
}

func TestEditorOpenedBeforeHostingForwards(t *testing.T) {
	a := NewAgenda([]AgendaEvent{{Title: "x", Day: 0, StartMin: 540, EndMin: 600}})
	a.SetBounds(Rect{X: 10, Y: 20, W: 500, H: 400})
	a.EditEvent(0)
	checkHostedLate(t, "Agenda", a, a.editEntry)

	sb := NewAgendaSidebar([]AgendaCalendar{{Name: "Home"}})
	sb.SetBounds(Rect{X: 10, Y: 20, W: 200, H: 400})
	sb.EditName(0)
	checkHostedLate(t, "AgendaSidebar", sb, sb.editEntry)

	f := NewFileTree([]FileEntry{{Path: "a.txt"}})
	f.SetBounds(Rect{X: 10, Y: 20, W: 300, H: 400})
	f.BeginRename("a.txt")
	checkHostedLate(t, "FileTree", f, f.edit.entry)

	sp := NewSpreadsheet(3, 3)
	sp.SetBounds(Rect{X: 10, Y: 20, W: 300, H: 200})
	sp.openEditor("1")
	checkHostedLate(t, "Spreadsheet", sp, sp.editor)

	tb := NewTable([]TableColumn{{Title: "A", Editable: true}}, [][]string{{"v"}})
	tb.SetBounds(Rect{X: 10, Y: 20, W: 300, H: 200})
	tb.BeginEdit(0, 0)
	checkHostedLate(t, "Table", tb, tb.editor.(textCellEditor).Entry)
}

func TestTableForwardsCellEditorDamage(t *testing.T) {
	tb := NewTable([]TableColumn{{Title: "A", Editable: true}}, [][]string{{"v"}})
	tb.SetBounds(Rect{X: 10, Y: 20, W: 300, H: 200})
	s := &recSink{}
	tb.SetDamageSink(s)
	tb.BeginEdit(0, 0)
	if tb.editor == nil || len(s.got) == 0 {
		t.Fatal("opening the cell editor reported no damage")
	}
	checkForwarded(t, "Table.editor", tb, s, tb.editor.(textCellEditor).Entry)
	s2 := &recSink{}
	tb.SetDamageSink(s2)
	tb.CancelEdit()
	if len(s2.got) == 0 {
		t.Fatal("closing the cell editor reported no damage")
	}
}

// A hosted MarkdownEditor runs forwardSource every Draw and OnEvent: the steady
// state must not allocate.
func TestMarkdownEditorForwardSourceSteadyStateAllocs(t *testing.T) {
	m := NewMarkdownEditor("# hi")
	m.SetBounds(Rect{X: 10, Y: 20, W: 400, H: 200})
	m.SetDamageSink(&recSink{})
	if n := testing.AllocsPerRun(100, m.forwardSource); n != 0 {
		t.Fatalf("hosted forwardSource allocates %v per call, want 0", n)
	}
}
