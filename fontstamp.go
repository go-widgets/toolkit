// SPDX-License-Identifier: BSD-3-Clause

package toolkit

import "reflect"

// fontStamp identifies the font a character grid resolved its cell from, so
// Draw can tell that the Font field or the global font changed since. It costs
// nothing to take for a font held by pointer, as every font of this package is.
type fontStamp struct {
	font    Font         // the font itself, when it is a pointer
	typ     reflect.Type // otherwise its type and two metrics: a value may
	adv, ht int          // not be comparable
}

func stampFont(f Font) fontStamp {
	typ := reflect.TypeOf(f)
	if typ.Kind() == reflect.Pointer {
		return fontStamp{font: f}
	}
	return fontStamp{typ: typ, adv: f.Advance(), ht: f.Height()}
}
