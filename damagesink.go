// Copyright (c) 2026 the go-widgets/toolkit authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package toolkit

import "reflect"

// DamageSink receives the damage a widget reports about itself. r is in the
// widget's own Bounds() coordinates: its origin is the top-left corner of the
// widget's Bounds, so Rect{X: 0, Y: 0, W: 8, H: 8} is the widget's top-left 8x8
// block wherever the widget sits. The zero Rect means "the whole widget". A
// widget that implements [PaintBounder] may also report rectangles outside its
// Bounds and within its PaintBounds, in the same coordinates (negative ones are
// left of or above the widget); a report is otherwise clipped to the Bounds.
//
// A sink only RECORDS: nothing is painted when Damage is called. The host
// repaints what was reported at its next frame (the same deferred model as
// AppKit setNeedsDisplayInRect:, Qt QWidget::update and GTK
// gtk_widget_queue_draw), and several reports in one frame coalesce.
//
// Like a Scene, a sink is not safe for concurrent use: Damage must be called
// from the UI thread (the one that lays out, draws and renders), never from a
// timer or worker goroutine; post the change to the UI thread first.
type DamageSink interface{ Damage(r Rect) }

// PaintBounder is implemented by widgets that may paint outside their Bounds,
// such as a [FileTree] whose context menu opens past its edge. PaintBounds is
// the rectangle the widget may paint in, in the same coordinates as Bounds(). A
// scene host reads it on every frame, so it must not allocate, and repaints both
// what the widget painted last frame and what it may paint now.
//
// The Bounds are always part of what is repainted: an empty PaintBounds means
// nothing beyond them, and one that does not contain them adds to them. The
// scene clamps coordinates to +-2^29. Ancestors that translate or clip the
// widget still do, and PaintBounds does not enlarge what counts as opaque. It
// affects damage only, not where the host delivers clicks.
type PaintBounder interface{ PaintBounds() Rect }

// DamageReporter is implemented by widgets that report their own damage. The
// host calls SetDamageSink(sink) when the widget enters its scene and
// SetDamageSink(nil) when the widget leaves it, but only if DamageSink() still
// returns its own sink: a widget moved to another scene keeps the new host's
// sink. [Damager] is the ready-made implementation to embed.
type DamageReporter interface {
	// SetDamageSink attaches the host's sink, or detaches it when s is nil.
	SetDamageSink(s DamageSink)
	// DamageSink returns the sink currently attached, nil if none. A host uses
	// it to detach only a sink it installed itself (compare-and-detach).
	DamageSink() DamageSink
}

// FieldChecker is an optional interface for a [DamageReporter] whose PUBLIC
// FIELDS change how it looks: assigning `entry.Placeholder = "x"` runs no widget
// code, so nothing could report it. A scene host calls CheckFields once per
// frame, before it paints, for every widget it hosts; the widget compares the
// appearance-affecting fields with the copy it kept at the previous call and
// calls MarkDirty when one differs. The first call only records the baseline.
//
// CheckFields must not allocate in the steady state and must be cheap: it runs
// on every frame for every hosted widget. Like [DamageSink] it is for the UI
// thread only. It adds no obligation to [DamageReporter], which is unchanged.
//
// Limits of the comparison, which an implementation documents for its fields:
// a slice field is compared by length and first-element address, so writing an
// element in place is NOT seen; a func field is compared only against nil, so
// replacing one func by another is NOT seen. In both cases the caller calls
// MarkDirty. A child of a composite that the scene cannot reach through
// Children() is not polled either: the composite must poll it itself.
type FieldChecker interface{ CheckFields() }

// Damager is embedded by a widget to report its own damage. Its zero value is
// "not hosted": MarkDirty and MarkDirtyRect are then one nil check, with no
// allocation, so a widget used outside a damage-aware host pays nothing.
//
// Embed exactly one Damager per widget, at the shallowest depth: when a widget
// embeds a Damager of its own AND another self-reporting widget (which embeds a
// Damager too), Go promotes the shallower one, and the inner widget then reports
// to a sink nobody attaches; two Damagers at the same depth make the selector
// ambiguous and the outer type silently stops being a [DamageReporter]. A widget
// that wraps another reporting widget must forward SetDamageSink and DamageSink
// to it explicitly.
//
// A Damager is for the UI thread only (see [DamageSink]).
//
// The method is named MarkDirty and not Damage because [Surface] already has a
// Damage field, and a widget embedding both would not compile.
type Damager struct{ sink DamageSink }

// SetDamageSink attaches the host's sink, or detaches it when s is nil. A typed
// nil (a nil pointer wrapped in the interface) is treated as nil. It makes every
// widget that embeds Damager a [DamageReporter].
func (d *Damager) SetDamageSink(s DamageSink) {
	if s != nil {
		if isNilPointer(s) {
			s = nil
		}
	}
	d.sink = s
}

// DamageSink returns the sink currently attached, nil when the widget is not
// hosted.
func (d *Damager) DamageSink() DamageSink { return d.sink }

// MarkDirty reports that the whole widget changed and must be repainted at the
// host's next frame. It is a no-op while the widget is not hosted.
func (d *Damager) MarkDirty() {
	if d.sink != nil {
		d.sink.Damage(Rect{})
	}
}

// MarkDirtyRect reports that only r changed, in the widget's local coordinates
// (origin at the top-left corner of its Bounds(), not at the parent's: the
// scene adds the origin back). It is a no-op while the widget is not hosted.
func (d *Damager) MarkDirtyRect(r Rect) {
	if d.sink != nil {
		d.sink.Damage(r)
	}
}

// isNilPointer reports whether v, a non-nil interface, wraps a nil pointer.
func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

// OffsetSink is the sink a composite hands to ONE of its self-reporting
// sub-widgets. It moves the sub-widget's report into the composite's own
// coordinates (adding the offset of Child.Bounds() from Parent.Bounds()) and
// forwards it to whatever sink is attached to Parent at that moment, so it
// stays valid when the scene attaches or detaches the composite.
//
// The zero Rect ("the whole sub-widget") is turned into the sub-widget's full
// rectangle BEFORE the offset is added: offset on its own would turn it into a
// non-zero origin with no size, which a scene drops. A sub-widget with no size
// yet reports the whole composite.
//
// The zero value is "not hosted", like a zero [Damager]: a nil Parent (an
// untyped nil or a typed nil pointer) makes Damage a no-op, and a nil Child
// (same two forms) reports the whole composite, as for a sub-widget with no
// size. OffsetSink itself allocates nothing in either case (the parent's sink
// may, when it receives the whole-composite report). Like [Damager.SetDamageSink]
// it recognises a nil interface and a nil pointer; a nil value of another kind
// (a map or func type with methods) is not handled.
type OffsetSink struct {
	Parent interface {
		DamageReporter
		Bounds() Rect
	}
	Child interface{ Bounds() Rect }
}

// damageHost is what a composite offers [forwardDamage]: it reports damage and
// has bounds.
type damageHost interface {
	DamageReporter
	Bounds() Rect
}

// forwardDamage wires the self-reporting child c of the composite parent: while
// the parent is hosted (its sink is non-nil) the child reports through an
// [OffsetSink] into the parent's coordinates, otherwise it is detached. A nil c
// (or a typed nil pointer) is ignored. A composite calls it from its own
// SetDamageSink and again whenever it creates or replaces a child.
func forwardDamage(parent damageHost, c DamageReporter) {
	if c == nil || isNilPointer(c) {
		return
	}
	if parent.DamageSink() == nil {
		c.SetDamageSink(nil)
		return
	}
	c.SetDamageSink(OffsetSink{Parent: parent, Child: c.(interface{ Bounds() Rect })})
}

// Damage implements [DamageSink].
func (o OffsetSink) Damage(r Rect) {
	if o.Parent == nil || isNilPointer(o.Parent) {
		return
	}
	dst := o.Parent.DamageSink()
	if dst == nil {
		return
	}
	if o.Child == nil || isNilPointer(o.Child) {
		dst.Damage(Rect{})
		return
	}
	pb, cb := o.Parent.Bounds(), o.Child.Bounds()
	if r == (Rect{}) {
		r = Rect{W: cb.W, H: cb.H}
		if r.W <= 0 || r.H <= 0 {
			dst.Damage(Rect{})
			return
		}
	}
	r.X += cb.X - pb.X
	r.Y += cb.Y - pb.Y
	dst.Damage(r)
}
