// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"cmp"
	"image"
	"math"
	"strconv"
)

// Tiling is how the room of an item is split between those inside it.
type Tiling uint8

const (
	// Squarified keeps the tiles as close to square as it can, the largest at the top
	// left. When values change, tiles stay where they are for as long as they're still
	// about square.
	Squarified Tiling = iota
	// Sliced puts the items side by side in their order, in columns, those inside them
	// in rows, and so on by turns.
	Sliced
	// Strips puts the items in rows in their order, like words in a text, and keeps
	// them about square.
	Strips
	// Icicle puts the items side by side in their order, with those inside them right
	// below, so each level is a row. It shows how deep things are, like a flame graph.
	Icicle
	// Jigsaw lays the items along a line that winds through the room, so that each is
	// a piece of a puzzle rather than a rectangle. They keep their order, small ones
	// aren't thin, and a change of one only moves the others along.
	Jigsaw
)

var tilingNames = [...]string{"squarified", "sliced", "strips", "icicle", "jigsaw"}

// String returns the tiling's name, such as "squarified".
func (t Tiling) String() string {
	if int(t) < len(tilingNames) {
		return tilingNames[t]
	}
	return "tiling(" + strconv.Itoa(int(t)) + ")"
}

// Tilings returns every tiling, for example for a picker.
func Tilings() []Tiling { return []Tiling{Squarified, Sliced, Strips, Icicle, Jigsaw} }

// tiler splits a rectangle. Its places are whole numbers, and what it returns always
// covers the rectangle exactly.
type tiler struct {
	tiling Tiling
	aspect float64 // how much taller than wide a place is
	least  image.Point
	depth  int // for Sliced
}

// plan is how the room of an item was split: into rows, or columns if cols is set,
// which have as many items as breaks says.
type plan struct {
	keys   []string
	rest   bool // the last is the rest
	breaks []int
	cols   []bool
	score  float64 // see [tiler.score]
}

// worse is how much worse the shapes of the tiles get before they're laid out anew,
// rather than where they were.
const worse = 1.5

// lay splits r by values, which are above zero. It reports false if there isn't room
// for all of them.
func (t *tiler) lay(values []float64, r image.Rectangle) ([]image.Rectangle, plan, bool) {
	var p plan
	rects, ok := t.rows(values, r, func(values []float64, sum float64, r image.Rectangle) (int, bool) {
		n, col := t.next(values, sum, r)
		p.breaks, p.cols = append(p.breaks, n), append(p.cols, col)
		return n, col
	})
	p.score = t.score(rects)
	return rects, p, ok
}

// again splits r by values in the way of p. It reports false if that isn't good
// anymore.
func (t *tiler) again(p *plan, values []float64, r image.Rectangle) ([]image.Rectangle, bool) {
	row := -1
	rects, ok := t.rows(values, r, func([]float64, float64, image.Rectangle) (int, bool) {
		row++
		return p.breaks[row], p.cols[row]
	})
	return rects, ok && t.score(rects) <= p.score*worse
}

// rows splits r into rows or columns, each with as many of values as next says.
func (t *tiler) rows(
	values []float64, r image.Rectangle, next func(values []float64, sum float64, r image.Rectangle) (n int, col bool),
) ([]image.Rectangle, bool) {
	out := make([]image.Rectangle, 0, len(values))
	total := add(values)
	for len(values) > 0 {
		n, col := next(values, total, r)
		long, thick := r.Dx(), r.Dy()
		leastLong, leastThick := t.least.X, t.least.Y
		if col {
			long, thick, leastLong, leastThick = thick, long, leastThick, leastLong
		}
		if n*leastLong > long || thick < leastThick {
			return out, false
		}
		row := add(values[:n])
		if n < len(values) {
			most := thick - leastThick
			if most < leastThick {
				return out, false
			}
			thick = min(max(int(math.Round(float64(thick)*row/total)), leastThick), most)
		}
		from := 0
		for _, to := range cut(values[:n], long, leastLong) {
			if col {
				out = append(out, image.Rect(r.Min.X, r.Min.Y+from, r.Min.X+thick, r.Min.Y+to))
			} else {
				out = append(out, image.Rect(r.Min.X+from, r.Min.Y, r.Min.X+to, r.Min.Y+thick))
			}
			from = to
		}
		if col {
			r.Min.X += thick
		} else {
			r.Min.Y += thick
		}
		values, total = values[n:], total-row
	}
	return out, true
}

// next returns how many of values go in the next row of r, or in a column.
func (t *tiler) next(values []float64, sum float64, r image.Rectangle) (n int, col bool) {
	w, h := float64(r.Dx()), float64(r.Dy())*t.aspect
	switch t.tiling {
	case Sliced:
		return len(values), t.depth%2 != 0
	case Icicle:
		return len(values), false
	case Squarified:
		col = w >= h
	case Strips, Jigsaw:
	}
	long, most := w, r.Dx()/t.least.X
	if col {
		long, most = h, r.Dy()/t.least.Y
	}
	// Add items for as long as the shape of the worst in the row gets better.
	area, worst := w*h/sum, math.Inf(1)
	row, low, high := 0.0, math.Inf(1), 0.0
	for _, v := range values[:min(len(values), max(most, 1))] {
		row, low, high = row+v, min(low, v), max(high, v)
		thick := row * area / long
		shape := max(high*area/thick/thick, thick*thick/(low*area))
		if shape > worst {
			break
		}
		worst = shape
		n++
	}
	return max(n, 1), col
}

// score returns how far from square rects are on average, by area, from 1.
func (t *tiler) score(rects []image.Rectangle) float64 {
	total, area := 0.0, 0.0
	for _, r := range rects {
		w, h := float64(r.Dx()), float64(r.Dy())*t.aspect
		total += w * h * max(w/h, h/w)
		area += w * h
	}
	return total / max(area, 1)
}

// cut splits a length by values, and returns where each part ends. No part is shorter
// than least, for which there must be room. The others make way for those that would be,
// each by its size.
func cut(values []float64, length, least int) []int {
	total, room := add(values), float64(length)
	short := make([]bool, len(values))
	for more := true; more; {
		more = false
		for i, v := range values {
			if !short[i] && v*room < float64(least)*total {
				short[i], more = true, true
				total, room = total-v, room-float64(least)
			}
		}
	}
	out := make([]int, len(values))
	at := 0.0
	for i, v := range values {
		if short[i] || total <= 0 {
			at += float64(least)
		} else {
			at += v / total * room
		}
		out[i] = int(math.Round(at))
	}
	out[len(out)-1] = length
	return out
}

func add(values []float64) (total float64) {
	for _, v := range values {
		total += v
	}
	return total
}

// curve returns every place in w×h, in an order in which each is beside the one before
// it, and near those before that. It's a Hilbert curve for any rectangle, after Jakub
// Červený's gilbert. In some with an odd side, it takes a diagonal step or two.
func curve(w, h int) []image.Point {
	out := make([]image.Point, 0, w*h)
	if w >= h {
		wind(&out, image.Point{}, image.Pt(w, 0), image.Pt(0, h))
	} else {
		wind(&out, image.Point{}, image.Pt(0, h), image.Pt(w, 0))
	}
	return out
}

// wind adds the places of the rectangle at p that a and b span, going along a.
func wind(out *[]image.Point, p, a, b image.Point) {
	w, h := abs(a.X+a.Y), abs(b.X+b.Y)
	da, db := image.Pt(cmp.Compare(a.X, 0), cmp.Compare(a.Y, 0)), image.Pt(cmp.Compare(b.X, 0), cmp.Compare(b.Y, 0))
	if h == 1 || w == 1 {
		step := da
		if h != 1 {
			step = db
		}
		for range max(w, h) {
			*out = append(*out, p)
			p = p.Add(step)
		}
		return
	}
	// Halves round down, also for a way that goes back.
	a2, b2 := image.Pt(a.X>>1, a.Y>>1), image.Pt(b.X>>1, b.Y>>1)
	w2, h2 := abs(a2.X+a2.Y), abs(b2.X+b2.Y)
	if 2*w > 3*h {
		if w2%2 != 0 && w > 2 {
			a2 = a2.Add(da)
		}
		wind(out, p, a2, b)
		wind(out, p.Add(a2), a.Sub(a2), b)
		return
	}
	if h2%2 != 0 && h > 2 {
		b2 = b2.Add(db)
	}
	wind(out, p, b2, a2)
	wind(out, p.Add(b2), a, b.Sub(b2))
	wind(out, p.Add(a.Sub(da)).Add(b2.Sub(db)), image.Point{}.Sub(b2), image.Point{}.Sub(a.Sub(a2)))
}

func abs(v int) int { return max(v, -v) }
