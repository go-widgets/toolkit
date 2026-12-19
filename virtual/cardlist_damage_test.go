package virtual

import (
	"testing"

	"github.com/go-widgets/mvvm"
	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// cardDamageList is a CardList of 30 rows of 20px in a 100x100 viewport (5 rows
// visible) with a counting damage sink. onSelect records the damage count seen
// when OnSelect runs, and how often it ran.
func cardDamageList() (c *CardList[int], s *countSink, seen *[]int) {
	m := mvvm.NewObservableList[int](intItems(30)...)
	c = NewCardList(m, nil, func(painter.Painter, *toolkit.Theme, toolkit.Rect, int, int, CardState) {})
	c.SetBounds(toolkit.Rect{W: 100, H: 100})
	s = &countSink{}
	c.SetDamageSink(s)
	seen = new([]int)
	c.OnSelect = func(int) { *seen = append(*seen, s.n) }
	return c, s, seen
}

// A click that moves the selection reports damage, and does so before OnSelect
// runs (so a handler that reads the frame sees it already owed).
func TestCardListClickReportsSelectionChange(t *testing.T) {
	c, s, seen := cardDamageList()
	c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, Y: 25}) // row 1
	if c.Selected != 1 || s.n < 1 {
		t.Fatalf("Selected=%d damage=%d, want 1 and >=1", c.Selected, s.n)
	}
	if len(*seen) != 1 || (*seen)[0] < 1 {
		t.Fatalf("OnSelect saw damage %v, want one call with >=1", *seen)
	}
}

// Clicking the card that is already selected adds no damage, yet OnSelect still
// fires exactly as it always did.
func TestCardListClickOnSelectedAddsNoDamage(t *testing.T) {
	c, s, seen := cardDamageList()
	c.Selected = 1
	c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, Y: 25})
	if s.n != 0 {
		t.Fatalf("damage = %d, want 0", s.n)
	}
	if len(*seen) != 1 {
		t.Fatalf("OnSelect ran %d times, want 1", len(*seen))
	}
}

// A key that moves the cursor reports damage before OnSelect; one that leaves it
// where it was reports nothing and still calls OnSelect.
func TestCardListKeyReportsOnlyARealMove(t *testing.T) {
	c, s, seen := cardDamageList()
	c.Selected = 0
	c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowDown"})
	if c.Selected != 1 || len(*seen) != 1 || (*seen)[0] < 1 {
		t.Fatalf("Selected=%d seen=%v, want 1 and one call with damage", c.Selected, *seen)
	}
	c.Selected = 0
	s.n = 0
	c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "ArrowUp"}) // stays at 0
	if c.Selected != 0 || s.n != 0 {
		t.Fatalf("Selected=%d damage=%d after a no-op key, want 0 and 0", c.Selected, s.n)
	}
	if len(*seen) != 2 {
		t.Fatalf("OnSelect ran %d times, want 2", len(*seen))
	}
}

// The ring is drawn inside the row Render, so a selection move drops cached row
// tiles: the next frame must not blit a tile carrying the old ring.
func TestCardListSelectionDropsCachedTiles(t *testing.T) {
	c, _, _ := cardDamageList()
	c.CacheKey = func(i, _ int) string { return "row" }
	c.rowCache = map[string]cachedRow{"x": {}}
	c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, Y: 25})
	if len(c.rowCache) != 0 {
		t.Fatalf("rowCache has %d tiles after a selection move, want 0", len(c.rowCache))
	}
	c.rowCache = map[string]cachedRow{"x": {}}
	c.OnEvent(toolkit.Event{Kind: toolkit.EventClick, Y: 25}) // same row
	if len(c.rowCache) != 1 {
		t.Fatalf("rowCache has %d tiles after a no-op click, want 1", len(c.rowCache))
	}
}

// Wheel scrolling reports its own damage through the embedded VirtualList, and a
// wheel step that cannot move reports none; Enter changes no pixels itself.
func TestCardListWheelAndActivateDamage(t *testing.T) {
	c, s, _ := cardDamageList()
	c.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: 1})
	if s.n < 1 {
		t.Fatalf("wheel down reported %d damage, want >=1", s.n)
	}
	c.ScrollOffset = 0
	s.n = 0
	c.OnEvent(toolkit.Event{Kind: toolkit.EventScroll, Delta: -1})
	if s.n != 0 {
		t.Fatalf("wheel up at the top reported %d damage, want 0", s.n)
	}
	c.Selected = 2
	fired := 0
	c.OnActivate = func(int) { fired++ }
	c.OnEvent(toolkit.Event{Kind: toolkit.EventKeyDown, Code: "Enter"})
	if fired != 1 || s.n != 0 {
		t.Fatalf("activate fired=%d damage=%d, want 1 and 0", fired, s.n)
	}
}
