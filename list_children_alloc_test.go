package toolkit

import "testing"

func childrenSnapshot(t *testing.T, lb *ListBox) []A11yInfo {
	t.Helper()
	var out []A11yInfo
	for _, c := range lb.Children() {
		out = append(out, c.(interface{ A11y() A11yInfo }).A11y())
	}
	return out
}

// TestSectionedChildrenZeroAllocs: the scene's per-frame accessibility walk
// calls Children() on a sectioned ListBox; in steady state it must not allocate
// (go-widgets/toolkit#672).
func TestSectionedChildrenZeroAllocs(t *testing.T) {
	lb := NewSectionedListBox(manySections()...)
	lb.SetBounds(Rect{W: 200, H: 90})
	lb.Children() // warm the cache
	if n := testing.AllocsPerRun(100, func() { _ = lb.Children() }); n != 0 {
		t.Fatalf("Children() allocs/run = %v, want 0", n)
	}
	// Selection, scroll and bounds changes alone must not allocate either.
	lb.Selected().Set(1)
	lb.ScrollTo(1)
	lb.SetBounds(Rect{X: 3, Y: 4, W: 210, H: 90})
	lb.Children()
	if n := testing.AllocsPerRun(100, func() { _ = lb.Children() }); n != 0 {
		t.Fatalf("Children() after selection/scroll/bounds change allocs/run = %v, want 0", n)
	}
}

// TestSectionedChildrenTracksChanges: the cache must never go stale.
func TestSectionedChildrenTracksChanges(t *testing.T) {
	lb := NewSectionedListBox(twoSections()...)
	lb.SetBounds(Rect{W: 200, H: 200})
	before := childrenSnapshot(t, lb)
	if len(before) != 6 {
		t.Fatalf("rows = %d, want 6", len(before))
	}

	// Edit an item in place (same shape).
	lb.Sections[0].Items[0] = "edited"
	if got := childrenSnapshot(t, lb); got[1].Name != "edited" {
		t.Errorf("item edit not reflected: %q", got[1].Name)
	}
	// Edit a title.
	lb.Sections[1].Title = "Renamed"
	if got := childrenSnapshot(t, lb); got[3].Name != "Renamed" {
		t.Errorf("title edit not reflected: %q", got[3].Name)
	}
	// Append an item.
	lb.Sections[1].Items = append(lb.Sections[1].Items, "extra")
	got := childrenSnapshot(t, lb)
	if len(got) != 7 || got[6].Name != "extra" {
		t.Errorf("appended item not reflected: %v", got)
	}
	// Drop a title: the header row disappears.
	lb.Sections[1].Title = ""
	if got := childrenSnapshot(t, lb); len(got) != 6 {
		t.Errorf("dropped title: rows = %d, want 6", len(got))
	}
	// Add a section.
	lb.Sections = append(lb.Sections, ListSection{Title: "Z", Items: []string{"z1"}})
	if got := childrenSnapshot(t, lb); len(got) != 8 || got[6].Name != "Z" {
		t.Errorf("added section not reflected: %v", got)
	}
	// Selection moves the "selected" marker.
	lb.Selected().Set(0)
	got = childrenSnapshot(t, lb)
	if got[1].Value != "selected" || got[2].Value != "" {
		t.Errorf("selected marker wrong: %v", got)
	}
	lb.Selected().Set(1)
	got = childrenSnapshot(t, lb)
	if got[1].Value != "" || got[2].Value != "selected" {
		t.Errorf("selected marker did not move: %v", got)
	}
	// Leaving sectioned mode returns nil.
	lb.Sections = nil
	if lb.Children() != nil {
		t.Error("flat ListBox Children() must be nil")
	}
}

// TestSectionedChildrenRebuildsDesyncedCache: a cache whose proxy slice no
// longer matches its rows is rebuilt, never indexed out of range.
func TestSectionedChildrenRebuildsDesyncedCache(t *testing.T) {
	lb := NewSectionedListBox(twoSections()...)
	lb.SetBounds(Rect{W: 200, H: 200})
	lb.Children()
	lb.kids = lb.kids[:1]
	if got := len(lb.Children()); got != 6 {
		t.Fatalf("Children() after a truncated cache = %d, want 6", got)
	}
}

// TestSectionedChildrenGeometry: proxy bounds follow bounds and scroll.
func TestSectionedChildrenGeometry(t *testing.T) {
	lb := NewSectionedListBox(manySections()...)
	lb.SetBounds(Rect{X: 5, Y: 7, W: 100, H: 60})
	kids := lb.Children()
	rh := lb.rowHeight()
	if b := kids[2].Bounds(); b != (Rect{X: 5, Y: 7 + 2*rh, W: 100, H: rh}) {
		t.Fatalf("bounds = %v", b)
	}
	lb.ScrollTo(1)
	lb.SetBounds(Rect{X: 9, Y: 7, W: 120, H: 60})
	if b := lb.Children()[2].Bounds(); b != (Rect{X: 9, Y: 7 + rh, W: 120, H: rh}) {
		t.Fatalf("bounds after scroll = %v", b)
	}
}

func BenchmarkSectionedChildren(b *testing.B) {
	lb := NewSectionedListBox(manySections()...)
	lb.SetBounds(Rect{W: 200, H: 90})
	lb.Children()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = lb.Children()
	}
}
