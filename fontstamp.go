// SPDX-License-Identifier: BSD-3-Clause

package toolkit

import "reflect"

// fontStamp identifies the font a character grid resolved its cell from, so
// CheckFields and Draw can tell that the Font field or the global font changed
// since. It costs no allocation. A font held by pointer, as every font of this
// package is, is told apart by identity; one held by value, which may not be
// comparable, by its type and the cell a grid takes from it. Not seen, and so
// left to SetFont: a font mutated in place behind its pointer, and a value font
// replaced by another of the same type and cell.
type fontStamp struct {
	font    Font         // the font itself, when it is a pointer
	typ     reflect.Type // otherwise its type and the cell a grid
	adv, ht int          // takes from it
}

func stampFont(f Font) fontStamp {
	typ := reflect.TypeOf(f)
	if typ.Kind() == reflect.Pointer {
		return fontStamp{font: f}
	}
	return fontStamp{typ: typ, adv: gridCellAdvance(f), ht: gridCellHeight(f)}
}
