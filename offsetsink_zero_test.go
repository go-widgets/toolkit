// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "testing"

type countSink struct{ n int }

func (s *countSink) Damage(Rect) { s.n++ }

func TestOffsetSinkNilParentIsNoOp(t *testing.T) {
	var typedParent *offsetHost
	sub := &offsetHost{}
	sub.SetBounds(Rect{X: 1, Y: 1, W: 2, H: 2})
	for name, o := range map[string]OffsetSink{
		"zero value":        {},
		"nil parent":        {Child: sub},
		"typed-nil parent":  {Parent: typedParent, Child: sub},
		"typed-nil both":    {Parent: typedParent, Child: typedParent},
		"nil parent, child": {Parent: nil, Child: nil},
	} {
		mustNotPanic(t, name, func() {
			o.Damage(Rect{})
			o.Damage(Rect{X: 1, Y: 2, W: 3, H: 4})
		})
	}
}

// mustNotPanic fails the test with an assertion, not a crash, when f panics.
func mustNotPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: Damage panicked: %v", name, r)
		}
	}()
	f()
}

func TestOffsetSinkNilChildReportsWholeComposite(t *testing.T) {
	var typedChild *offsetHost
	for name, child := range map[string]interface{ Bounds() Rect }{
		"nil child":       nil,
		"typed-nil child": typedChild,
	} {
		host := &offsetHost{}
		host.SetBounds(Rect{X: 20, Y: 20, W: 70, H: 50})
		s := &recSink{}
		host.SetDamageSink(s)
		o := OffsetSink{Parent: host, Child: child}
		mustNotPanic(t, name, func() {
			o.Damage(Rect{})
			o.Damage(Rect{X: 2, Y: 3, W: 4, H: 5})
		})
		if len(s.got) != 2 || s.got[0] != (Rect{}) || s.got[1] != (Rect{}) {
			t.Fatalf("%s: got %v, want two whole-composite reports", name, s.got)
		}
	}
}

func TestOffsetSinkZeroValueIsFree(t *testing.T) {
	var typedParent *offsetHost
	host := &offsetHost{}
	host.SetBounds(Rect{X: 20, Y: 20, W: 70, H: 50})
	cs := &countSink{}
	host.SetDamageSink(cs)
	cases := map[string]OffsetSink{
		"zero":             {},
		"typed-nil parent": {Parent: typedParent},
		"nil child":        {Parent: host},
	}
	for name, o := range cases {
		if n := testing.AllocsPerRun(100, func() { o.Damage(Rect{X: 1, Y: 1, W: 1, H: 1}) }); n != 0 {
			t.Fatalf("%s: %.1f allocs/op, want 0", name, n)
		}
	}
	if cs.n == 0 {
		t.Fatal("the nil-child case never reached the parent's sink")
	}
}
