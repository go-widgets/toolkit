// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

// Package scenetest holds the correctness oracle for self-reported damage (see
// go-widgets/toolkit#662): a helper that proves a widget tree repaints exactly
// what changed, without the application ever calling Invalidate.
package scenetest

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	"github.com/go-widgets/toolkit/scene"
)

// SelfReportOracle runs script against two renderings of root and asserts that
// they are pixel-identical after the initial frame and after every step:
//
//   - an incremental one: root wrapped in a [scene.HostRoot] and rendered through
//     RenderDamaged into ONE framebuffer that persists across steps;
//   - a reference: a full immediate-mode Draw (background fill, then the tree)
//     into a fresh, cleared framebuffer.
//
// Each element of script mutates the model (adds or removes a widget, sets a
// value, moves a widget...). The script MUST NOT call Invalidate: damage has to
// come from the widgets reporting themselves, so a widget that forgets to report
// leaves its stale pixels in the persisted buffer and fails here, naming the
// step. root is laid out to fill a w x h surface. th may be nil for the default
// light theme.
//
// The oracle verifies the tree it is given: it lays root out once, before the
// first frame, and from then on only the script changes it, so the reference
// Draw and the incremental frames see the very same widgets. A tree is
// therefore consumed by one call; build a fresh one per scenario. The three
// modes of #662 section 5 are scenarios of this one function: a widget at the
// top level, a widget inside a scrolled ScrollView, and widgets added or
// removed by a script step.
//
// It returns the number of steps that produced no damage at all, so a caller can
// assert that a mutation which should be visible was not silently dropped.
func SelfReportOracle(t testing.TB, root toolkit.Widget, w, h int, th *toolkit.Theme, script []func()) (quiet int) {
	t.Helper()
	if th == nil {
		th = toolkit.DefaultLight()
	}
	full := scene.Rect{X: 0, Y: 0, W: w, H: h}
	root.SetBounds(full) // the only time the oracle touches the tree's geometry
	host := scene.NewHostRoot(root)
	host.SetBounds(full)

	persisted := make([]byte, 4*w*h)
	pp := painter.NewPixelPainter(persisted, w, h)
	fresh := make([]byte, 4*w*h)
	fp := painter.NewPixelPainter(fresh, w, h)

	check := func(label string) bool {
		clear(fresh)
		fp.FillRect(full, th.Background)
		root.Draw(fp, th)
		if !bytes.Equal(persisted, fresh) {
			t.Errorf("%s: incremental framebuffer differs from a full Draw (%d px differ)",
				label, differing(persisted, fresh))
			return false
		}
		return true
	}

	host.RenderDamaged(pp, th)
	if !check("initial frame") {
		return quiet
	}
	for i, step := range script {
		step()
		if len(host.RenderDamaged(pp, th)) == 0 {
			quiet++
		}
		if !check(fmt.Sprintf("step %d", i)) {
			return quiet
		}
	}
	return quiet
}

// differing counts the pixels (4-byte groups) on which a and b disagree.
func differing(a, b []byte) int {
	n := 0
	for i := 0; i+3 < len(a); i += 4 {
		if !bytes.Equal(a[i:i+4], b[i:i+4]) {
			n++
		}
	}
	return n
}
