// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

type recSink struct{ got []Rect }

func (s *recSink) Damage(r Rect) { s.got = append(s.got, r) }

func TestDamagerNotHostedIsNoOpAndFree(t *testing.T) {
	var d Damager
	d.MarkDirty()
	d.MarkDirtyRect(Rect{X: 1, Y: 2, W: 3, H: 4})
	if n := testing.AllocsPerRun(100, func() {
		d.MarkDirty()
		d.MarkDirtyRect(Rect{X: 1, Y: 2, W: 3, H: 4})
	}); n != 0 {
		t.Fatalf("unhosted Damager allocates %.1f objs/op, want 0", n)
	}
}

func TestDamagerReportsToItsSinkUntilDetached(t *testing.T) {
	var d Damager
	var r DamageReporter = &d
	s := &recSink{}
	r.SetDamageSink(s)
	d.MarkDirty()
	d.MarkDirtyRect(Rect{X: 1, Y: 2, W: 3, H: 4})
	want := []Rect{{}, {X: 1, Y: 2, W: 3, H: 4}}
	if len(s.got) != 2 || s.got[0] != want[0] || s.got[1] != want[1] {
		t.Fatalf("sink got %v, want %v", s.got, want)
	}
	r.SetDamageSink(nil)
	d.MarkDirty()
	if len(s.got) != 2 {
		t.Fatalf("a detached Damager still reported: %v", s.got)
	}
}
