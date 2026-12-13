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
	if r.DamageSink() != DamageSink(s) {
		t.Fatalf("DamageSink() = %v, want the attached sink", r.DamageSink())
	}
	r.SetDamageSink(nil)
	d.MarkDirty()
	if len(s.got) != 2 {
		t.Fatalf("a detached Damager still reported: %v", s.got)
	}
	if r.DamageSink() != nil {
		t.Fatalf("DamageSink() after detach = %v, want nil", r.DamageSink())
	}
}

func TestDamagerTypedNilSinkIsNil(t *testing.T) {
	var d Damager
	var typed *recSink
	d.SetDamageSink(typed)
	if d.DamageSink() != nil {
		t.Fatalf("a typed-nil sink was kept: %v", d.DamageSink())
	}
	d.MarkDirty() // would nil-dereference if the typed nil had been kept
	d.MarkDirtyRect(Rect{X: 1, Y: 1, W: 1, H: 1})
}

type offsetHost struct {
	Base
	Damager
}

func TestOffsetSink(t *testing.T) {
	host, sub := &offsetHost{}, &offsetHost{}
	host.SetBounds(Rect{X: 20, Y: 20, W: 70, H: 50})
	sub.SetBounds(Rect{X: 30, Y: 35, W: 20, H: 10})
	o := OffsetSink{Parent: host, Child: sub}

	func() { // parent not hosted: dropped, no panic
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("an unhosted parent panicked: %v", r)
			}
		}()
		o.Damage(Rect{W: 1, H: 1})
	}()

	s := &recSink{}
	host.SetDamageSink(s)
	o.Damage(Rect{})
	o.Damage(Rect{X: 2, Y: 3, W: 4, H: 5})
	sub.SetBounds(Rect{X: 30, Y: 35})
	o.Damage(Rect{})
	want := []Rect{{X: 10, Y: 15, W: 20, H: 10}, {X: 12, Y: 18, W: 4, H: 5}, {}}
	if len(s.got) != len(want) {
		t.Fatalf("got %v, want %v", s.got, want)
	}
	for i := range want {
		if s.got[i] != want[i] {
			t.Fatalf("report %d = %v, want %v", i, s.got[i], want[i])
		}
	}
}
