// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"math"
	"sort"

	"bloomfx.dev/petals/internal/camera"
)

// eighths is how many parts of a cell the end of a bar can be at.
const eighths = 8

// tiny is the length, in eighths, from which on a span always has a bar of its own.
const tiny = 2 * eighths

// block is what's drawn as one: a bar, or several that are too short and too close to each other
// to tell apart. What's a block depends only on how far the chart is zoomed in, so it stays the
// same while it moves.
type block struct {
	first, last int // of the row's boxes
	x, to       int // in eighths of a cell from the left
}

func (b block) merged() bool { return b.last > b.first }

// cells returns the first cell of a block, and the one after its last.
func (b block) cells() (from, to int) {
	return floorDiv(b.x, eighths), floorDiv(b.to-1, eighths) + 1
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// linked reports whether box i of a row is in one block with the next, if there are so many
// eighths to a nanosecond.
func (s *scene) linked(r *row, i int, scale float64) bool {
	if i < 0 || i+1 >= len(r.boxes) {
		return false
	}
	a, b := &s.boxes[r.boxes[i]], &s.boxes[r.boxes[i+1]]
	return a.size()*scale < tiny && b.size()*scale < tiny && (b.from-a.to)*scale < eighths
}

// run returns the first and the last box of the block that box i of a row is in.
func (s *scene) run(r *row, i int, scale float64) (first, last int) {
	first, last = i, i
	for s.linked(r, first-1, scale) {
		first--
	}
	for s.linked(r, last, scale) {
		last++
	}
	return first, last
}

// after returns the first box of a row that ends after t.
func (s *scene) after(r *row, t float64) int {
	return sort.Search(len(r.boxes), func(i int) bool { return s.boxes[r.boxes[i]].to > t })
}

// blocks appends what's in sight of a row to out, with w cells for v. Each block has at least an
// eighth of a cell, and there's always something between two of them.
func (s *scene) blocks(out []block, r *row, v camera.View, w int) []block {
	scale := float64(w*eighths) / v.Size
	at := func(t float64) int {
		// What's far out of sight doesn't matter, but could be too large for a number.
		const far = tiny + eighths
		return int(math.Round(min(max((t-v.Lo)*scale, -far), float64(w*eighths+far))))
	}
	start := len(out)
	// The one before can still show, because it's never too short to see.
	for i := max(s.after(r, v.Lo)-1, 0); i < len(r.boxes); {
		first, last := s.run(r, i, scale)
		from, to := s.boxes[r.boxes[first]].from, s.boxes[r.boxes[last]].to
		if from >= v.Hi() {
			break
		}
		i = last + 1
		b := block{first: first, last: last, x: at(from), to: at(to)}
		b.to = max(b.to, b.x+1)
		if b.to <= 0 {
			continue
		}
		if n := len(out); n > start && (b.x <= out[n-1].to || floorDiv(out[n-1].to-1, eighths) == floorDiv(b.x, eighths)) {
			// A cell can't have the end of one and the start of the next, so they meet where the
			// nearest cell starts, with as much between them as there is.
			prev := &out[n-1]
			gap := min(max(b.x-prev.to, 1), eighths-1)
			b.x = int(math.Round(float64(prev.to+b.x)/2/eighths)) * eighths
			if b.x <= prev.x+gap {
				b.x = max((floorDiv(prev.to-1, eighths)+1)*eighths, prev.to+1)
			} else {
				prev.to = b.x - gap
			}
			b.to = max(b.to, b.x+1)
		}
		if b.x < w*eighths {
			out = append(out, b)
		}
	}
	return out
}

// nearest returns which box of a row from first to last is the nearest to t.
func (s *scene) nearest(r *row, first, last int, t float64) int {
	i := min(max(s.after(r, t), first), last)
	if i > first {
		a, b := &s.boxes[r.boxes[i-1]], &s.boxes[r.boxes[i]]
		if t-a.to < b.from-t {
			return i - 1
		}
	}
	return i
}
