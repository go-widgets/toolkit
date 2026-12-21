package toolkit

import (
	"strconv"
	"testing"
)

// staleOptions returns n distinct labels.
func staleOptions(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "option " + strconv.Itoa(i)
	}
	return out
}

// stalePalette returns an open palette of 8 commands with the last one selected,
// then cut to keep commands. ran receives the index of every command that runs.
func stalePalette(keep int, ran *[]int) *CommandPalette {
	cmds := make([]PaletteCommand, 8)
	for i, label := range staleOptions(len(cmds)) {
		cmds[i] = PaletteCommand{Label: label, Action: func() { *ran = append(*ran, i) }}
	}
	c := NewCommandPalette(cmds)
	c.SetBounds(Rect{W: 400, H: 400})
	c.Open()
	c.SetSelected(len(cmds) - 1)
	c.Commands = cmds[:keep]
	return c
}

// After Commands shrank, one arrow brings the selection back onto a row and Enter
// runs that row's command.
func TestCommandPaletteArrowAfterCommandsShrank(t *testing.T) {
	for _, code := range []string{"ArrowUp", "ArrowDown"} {
		var ran []int
		c := stalePalette(3, &ran)
		c.OnEvent(Event{Kind: EventKeyDown, Code: code})
		if got := c.Selected(); got != 2 {
			t.Errorf("%s: Selected = %d, want 2, the last row", code, got)
		}
		c.OnEvent(Event{Kind: EventKeyDown, Code: "Enter"})
		if len(ran) != 1 || ran[0] != 2 {
			t.Errorf("%s then Enter ran %v, want [2]", code, ran)
		}
	}
}

// With every command gone an arrow pins the selection to 0.
func TestCommandPaletteArrowAfterCommandsEmptied(t *testing.T) {
	for _, code := range []string{"ArrowUp", "ArrowDown"} {
		var ran []int
		c := stalePalette(0, &ran)
		c.OnEvent(Event{Kind: EventKeyDown, Code: code})
		if got := c.Selected(); got != 0 {
			t.Errorf("%s: Selected = %d, want 0", code, got)
		}
	}
}

// An arrow on an emptied list also resets the scroll, so commands that come back
// before the next Draw show the selected first row.
func TestCommandPaletteArrowOnEmptiedListResetsScroll(t *testing.T) {
	cmds := make([]PaletteCommand, 40)
	for i, label := range staleOptions(len(cmds)) {
		cmds[i] = PaletteCommand{Label: label}
	}
	c := NewCommandPalette(cmds)
	c.Open()
	c.SetSelected(len(cmds) - 1)
	if c.scroll == 0 {
		t.Fatal("setup: the last command needs a scrolled list")
	}
	c.Commands = nil
	c.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowUp"})
	c.Commands = cmds
	if c.selected != 0 || c.scroll != 0 {
		t.Errorf("selected, scroll = %d, %d, want 0, 0", c.selected, c.scroll)
	}
}

// After Options shrank the last row is the one shown highlighted, so ArrowUp
// leaves it at the first press and ArrowDown stays on it.
func TestComboBoxArrowAfterOptionsShrank(t *testing.T) {
	for _, tc := range []struct {
		code, want string
	}{
		{"ArrowUp", "option 1"},
		{"ArrowDown", "option 2"},
	} {
		c := NewComboBox(staleOptions(8))
		c.SetBounds(Rect{W: 200, H: 24})
		for range 8 {
			c.OnEvent(Event{Kind: EventKeyDown, Code: "ArrowDown"})
		}
		if c.highlight != 7 {
			t.Fatalf("setup: highlight = %d, want 7", c.highlight)
		}
		c.Options = staleOptions(3)
		c.OnEvent(Event{Kind: EventKeyDown, Code: tc.code})
		c.OnEvent(Event{Kind: EventKeyDown, Code: "Enter"})
		if got := c.Text().Get(); got != tc.want {
			t.Errorf("%s then Enter picked %q, want %q", tc.code, got, tc.want)
		}
	}
}

// With every option gone both arrows leave the highlight at 0, so options that
// come back start from the first one.
func TestComboBoxArrowAfterOptionsEmptied(t *testing.T) {
	for _, code := range []string{"ArrowUp", "ArrowDown"} {
		c := NewComboBox(staleOptions(8))
		c.highlight = 7
		c.Options = nil
		c.OnEvent(Event{Kind: EventKeyDown, Code: code})
		if c.highlight != 0 {
			t.Errorf("%s: highlight = %d, want 0", code, c.highlight)
		}
	}
}
