// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"slices"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
)

// redrawn returns the part of opDraw o that can differ from what p, the op in
// its place in the last frame, drew. Both are at the same place.
func (o *op) redrawn(p *op) image.Rectangle {
	area := o.covers()
	d, ok := o.draw.(Incremental)
	if !ok || area.Empty() {
		return area
	}
	return d.Changed(p.draw, image.Rectangle{Max: o.rect.Size()}).Add(o.rect.Min).Intersect(area)
}

// covers returns the cells that o can draw on.
func (o *op) covers() image.Rectangle {
	if o.kind == opClear || o.kind == opEffects {
		return o.rect
	}
	return o.rect.Intersect(o.clip)
}

// diff compares the frame's ops with those of the last frame, which also was
// w×h. It reports whether they draw the same.
//
// If they don't, it sets r.changed to the rows that the ops that differ draw
// on, in this frame or the last one. partial then reports whether the frame is
// right once [renderer.executeChanged] drew those, and the other rows stay as
// they are. That takes that every op draws on a row by what is in that row
// alone. Most do. An effect that isn't known to is applied to all of its rows
// if it is to one, and the whole frame is drawn again for what can depend on
// any other cell: an effect pass with such effects, a selection, a picture that
// the terminal draws, and an open tooltip, which is on the canvas.
//
// samePlaced is whether the cursors are where they were.
func (r *renderer) diff(w, h int, samePlaced bool) (same, partial bool) {
	r.changed = slices.Grow(r.changed[:0], h)[:h]
	clear(r.changed)
	if len(r.ops) == len(r.prevOps) {
		same = true
		for i := range r.ops {
			same = r.diffOp(&r.ops[i], &r.prevOps[i]) && same
		}
		if same {
			return true, false
		}
	} else {
		// Something was added or removed. What is before and after it is
		// still drawn in the same order.
		ops, prev := r.ops, r.prevOps
		for len(ops) > 0 && len(prev) > 0 && ops[0].equal(&prev[0]) {
			ops, prev = ops[1:], prev[1:]
		}
		for len(ops) > 0 && len(prev) > 0 && ops[len(ops)-1].equal(&prev[len(prev)-1]) {
			ops, prev = ops[:len(ops)-1], prev[:len(prev)-1]
		}
		for i := range ops {
			r.markRows(ops[i].covers())
		}
		for i := range prev {
			r.markRows(prev[i].covers())
		}
	}
	size := image.Rect(0, 0, w, h)
	if r.topOnCanvas || len(r.pics) > 0 || len(r.prevPics) > 0 || !rowwiseOps(r.ops, size) || !rowwiseOps(r.prevOps, size) {
		return false, false
	}
	if !samePlaced && r.inPass(r.placed) {
		// Whether the effects hide a cursor is found as they are applied.
		for i := range r.placed {
			c := &r.placed[i].c
			r.markRows(image.Rect(c.X, c.Y, c.X+1, c.Y+1))
		}
	}
	for grown := true; grown; {
		grown = false
		for i := range r.ops {
			if o := &r.ops[i]; o.kind == opEffects && !rowwise(o.effects) {
				grown = r.completeRows(o.rect) || grown
			}
		}
	}
	return false, slices.Contains(r.changed, false)
}

// diffOp compares o with p, the op at the same index in the last frame, and
// marks the rows that differ. It reports whether there are none.
func (r *renderer) diffOp(o, p *op) bool {
	if o.kind == opDraw && p.kind == opDraw && o.rect == p.rect && o.clip == p.clip {
		part := o.redrawn(p)
		r.markRows(part)
		return part.Empty()
	}
	if o.equal(p) {
		return true
	}
	r.markRows(o.covers())
	r.markRows(p.covers())
	return false
}

// markRows marks the rows of rect as changed.
func (r *renderer) markRows(rect image.Rectangle) {
	if rect.Empty() {
		return
	}
	for y := max(rect.Min.Y, 0); y < min(rect.Max.Y, len(r.changed)); y++ {
		r.changed[y] = true
	}
}

// completeRows marks all rows of rect if some are, and reports whether that
// marked any.
func (r *renderer) completeRows(rect image.Rectangle) bool {
	from, to := max(rect.Min.Y, 0), min(rect.Max.Y, len(r.changed))
	if from >= to {
		return false
	}
	rows := r.changed[from:to]
	if !slices.Contains(rows, true) || !slices.Contains(rows, false) {
		return false
	}
	r.markRows(rect)
	return true
}

// executeChanged draws the rows of the w×h frame that diff found changes in.
func (r *renderer) executeChanged(w, h int) {
	for y := 0; y < h; y++ {
		if !r.changed[y] {
			continue
		}
		rows := image.Rect(0, y, w, y+1)
		for ; rows.Max.Y < h && r.changed[rows.Max.Y]; y++ {
			rows.Max.Y++
		}
		r.canvas.ClearArea(rows)
		r.executeIn(rows, false)
	}
}

// cut returns the part of o that is in rows, or nil if there is none. It is
// valid until the next call.
func (r *renderer) cut(o *op, rows image.Rectangle) *op {
	if o.kind == opEffects && !rowwise(o.effects) {
		if o.rect.Overlaps(rows) {
			return o // all of it is in them
		}
		return nil
	}
	p := &r.part
	*p = *o
	switch o.kind {
	case opClear, opEffects, opPush:
		p.rect = inRows(o.rect, rows)
	case opPop:
		p.rect, p.clip = inRows(o.rect, rows), o.clip.Intersect(rows)
	case opBlit, opStretch, opDraw, opPicture, opSelect:
		// Where the rect is says what goes in which row.
		if p.clip = o.clip.Intersect(rows); p.clip.Empty() {
			return nil
		}
	}
	if !p.rect.Overlaps(rows) {
		return nil
	}
	return p
}

// inRows returns the part of r in the rows of the frame that rows covers. It stays
// as wide if it's partly off the screen, as an effect can depend on that.
func inRows(r, rows image.Rectangle) image.Rectangle {
	r.Min.Y, r.Max.Y = max(r.Min.Y, rows.Min.Y), min(r.Max.Y, rows.Max.Y)
	return r
}

// rowwiseOps reports whether what each of ops draws on a row of the frame, whose
// bounds are size, depends on nothing but that row, or can be drawn whole
// on its own.
func rowwiseOps(ops []op, size image.Rectangle) bool {
	for i := range ops {
		switch o := &ops[i]; o.kind {
		case opSelect:
			return false
		case opPop:
			if !o.from.Empty() || !o.sub.Empty() || o.rect != ops[o.push].rect || !rowwise(o.effects) {
				return false
			}
			if slices.ContainsFunc(o.effects, func(e fx.Effect) bool { return keepsAll(e, o.rect, size) }) {
				return false
			}
		case opBlit, opStretch, opClear, opDraw, opPicture, opEffects, opPush:
		}
	}
	return true
}

// rowwise reports whether each of effects changes a row by what is in that row
// alone, so that they can be applied to some of the rows that they are for.
// bloom's own do, and [fx.Rowwise] tells for the others.
func rowwise(effects []fx.Effect) bool {
	for _, e := range effects {
		switch e.(type) {
		case solid, unsolid, cutout, reversed, keepCells:
		default:
			if !fx.Rowwise(e) {
				return false
			}
		}
	}
	return true
}

// keepsAll reports whether e keeps all rows of a layer at rect, and not only those
// that are drawn: if some are off the screen, or if what it kept before is of
// another size.
func keepsAll(e fx.Effect, rect, size image.Rectangle) bool {
	k, ok := e.(keepCells)
	return ok && (!rect.In(size) || image.Pt(k.kept.Width(), k.kept.Height()) != rect.Size())
}

// applyRowwise applies effects, for which rowwise is true, to s for progress t.
// s holds the rows from top on of what they are for. None of them move cells, so
// unlike in [applyEffects], reduced motion doesn't matter.
func applyRowwise(s *canvas.Surface, effects []fx.Effect, t float64, top int) {
	for _, e := range effects {
		if k, ok := e.(keepCells); ok {
			k.keep(s, top)
			continue
		}
		e.Apply(s, t)
	}
}
