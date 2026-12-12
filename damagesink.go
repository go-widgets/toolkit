// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

// DamageSink receives the damage a widget reports about itself. r is in the
// widget's own Bounds() coordinates: its origin is the top-left corner of the
// widget's Bounds, so Rect{X: 0, Y: 0, W: 8, H: 8} is the widget's top-left 8x8
// block wherever the widget sits. The zero Rect means "the whole widget".
//
// A sink only RECORDS: nothing is painted when Damage is called. The host
// repaints what was reported at its next frame (the same deferred model as
// AppKit setNeedsDisplayInRect:, Qt QWidget::update and GTK
// gtk_widget_queue_draw), and several reports in one frame coalesce.
type DamageSink interface{ Damage(r Rect) }

// DamageReporter is implemented by widgets that report their own damage. The
// host calls SetDamageSink(sink) when the widget enters its scene and
// SetDamageSink(nil) when the widget leaves it. [Damager] is the ready-made
// implementation to embed.
type DamageReporter interface{ SetDamageSink(DamageSink) }

// Damager is embedded by a widget to report its own damage. Its zero value is
// "not hosted": MarkDirty and MarkDirtyRect are then one nil check, with no
// allocation, so a widget used outside a damage-aware host pays nothing.
//
// The method is named MarkDirty and not Damage because [Surface] already has a
// Damage field, and a widget embedding both would not compile.
type Damager struct{ sink DamageSink }

// SetDamageSink attaches the host's sink, or detaches it when s is nil. It makes
// every widget that embeds Damager a [DamageReporter].
func (d *Damager) SetDamageSink(s DamageSink) { d.sink = s }

// MarkDirty reports that the whole widget changed and must be repainted at the
// host's next frame. It is a no-op while the widget is not hosted.
func (d *Damager) MarkDirty() {
	if d.sink != nil {
		d.sink.Damage(Rect{})
	}
}

// MarkDirtyRect reports that only r, in the widget's own Bounds() coordinates,
// changed. It is a no-op while the widget is not hosted.
func (d *Damager) MarkDirtyRect(r Rect) {
	if d.sink != nil {
		d.sink.Damage(r)
	}
}
