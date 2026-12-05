// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

// TestFitRasterIntoBoxHugeValues: the cross-multiplication of a raster and a
// box side must not wrap. On a 32-bit int, 3000*2^30 wraps; the arithmetic is
// int64.
func TestFitRasterIntoBoxHugeValues(t *testing.T) {
	const big = 1 << 30
	// a 3000x1000 raster in a big x big box is width-bound: h = 1000*big/3000
	w, h := fitRasterInto(3000, 1000, big, big)
	if w != big || h != big/3 {
		t.Errorf("wide raster: %dx%d, want %dx%d", w, h, big, big/3)
	}
	w, h = fitRasterInto(1000, 3000, big, big)
	if w != big/3 || h != big {
		t.Errorf("tall raster: %dx%d, want %dx%d", w, h, big/3, big)
	}
	if w, h = fitRasterInto(100000, 1, 1, 1); w != 1 || h != 1 {
		t.Errorf("degenerate: %dx%d, want 1x1 (never zero)", w, h)
	}
}
