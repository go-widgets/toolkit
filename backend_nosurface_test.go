// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// A back-end that does not say where its surface is keeps the whole of r.
func TestWallpaperSpansWithoutASurface(t *testing.T) {
	p := &translatingBlits{PixelPainter: surface(64, 64)}
	p.PushTranslate(-1000, -1000)
	defer func() {
		if v := recover(); v != nil {
			t.Fatalf("a back-end with no surface bounds: %v", v)
		}
	}()
	if xlo, xhi, ylo, yhi := wallpaperSpans(p, Rect{W: 200, H: 100}); xlo != 0 || xhi != 200 || ylo != 0 || yhi != 100 {
		t.Errorf("spans %d %d %d %d, want 0 200 0 100", xlo, xhi, ylo, yhi)
	}
}
