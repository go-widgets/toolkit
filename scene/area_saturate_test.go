// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package scene

import (
	"math"
	"testing"
)

// Area saturates instead of wrapping: the first two cases exceed a 32-bit int
// (run under GOARCH=386), the last two a 64-bit one.
func TestRegionSetAreaSaturates(t *testing.T) {
	atMost := func(v uint64) int { return int(min(v, uint64(math.MaxInt))) }
	side := func(v int) Rect { return Rect{W: v, H: v} }
	cases := map[string]struct {
		rects []Rect
		want  int
	}{
		"product past 32 bits": {[]Rect{side(1 << 16)}, atMost(1 << 32)},
		"sum past 32 bits":     {[]Rect{side(1 << 15), {X: 1 << 20, W: 1 << 15, H: 1 << 15}}, atMost(1 << 31)},
		"largest product":      {[]Rect{{W: math.MaxInt, H: 2}}, math.MaxInt},
		"largest sum":          {[]Rect{{W: math.MaxInt, H: 1}, {Y: 10, W: 1, H: 1}}, math.MaxInt},
		"exactly the maximum":  {[]Rect{{W: math.MaxInt - 1, H: 1}, {Y: 10, W: 1, H: 1}}, math.MaxInt},
		"one below":            {[]Rect{{W: math.MaxInt - 2, H: 1}, {Y: 10, W: 1, H: 1}}, math.MaxInt - 1},
	}
	for name, c := range cases {
		var rs RegionSet
		for _, r := range c.rects {
			rs.Add(r)
		}
		if got := rs.Area(); got != c.want {
			t.Errorf("%s: Area = %d, want %d", name, got, c.want)
		}
	}
}
