// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"cmp"
	"slices"
	"sort"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	"github.com/charmbracelet/x/ansi"
)

// box is a bar: a span, or with [Flame], all of the spans that were made the same way.
type box struct {
	from, to float64 // along the axis, in nanoseconds
	span     int32   // the one it is, or the longest of them
	up       int32   // the box of what made it, or -1
	row      int32   // or -1 if it's folded away
	lane     int32
	call     int32
	count    int32
	tone     style.Tone
	waits    [2]int32 // which of the waits are its own
	self     time.Duration
	total    time.Duration
}

func (b *box) size() float64 { return b.to - b.from }

// row is a line of the chart.
type row struct {
	lane  int32
	first bool // it's the first of its lane
	// folded is set for the only row of a lane that's folded, and for a span of [Waterfall]
	// whose calls are. kids is set if there's something to fold.
	folded, kids bool
	// summary is set if it's all of a lane that's folded.
	summary bool
	depth   int32
	// boxes are in order, and none are at the same time, unless it's a summary.
	boxes []int32
}

// scene is where everything is in one look.
type scene struct {
	look  Look
	g     *graph
	boxes []box
	boxOf []int32 // by span
	waits []wait
	rows  []row
	whole camera.View
	least float64
	side  int // how wide the names beside the bars are
}

const (
	marker = 2 // the width of what says whether something is folded
	indent = 2
)

// arrange lays out the spans of g. folded has the names of the lanes that are, or with
// [Waterfall], the spans.
func arrange(g *graph, look Look, folded func(i int32) bool) *scene {
	s := &scene{look: look, g: g, boxOf: make([]int32, len(g.spans))}
	s.whole = camera.View{Lo: g.first, Size: g.last - g.first}
	s.least = g.least
	if look == Flame {
		s.flame()
	} else {
		s.boxes = make([]box, len(g.spans))
		for i := range g.spans {
			e, at := &g.spans[i], int32(i) //nolint:gosec // it's a count of spans
			s.boxOf[i] = at
			s.boxes[i] = box{
				from: float64(e.Start), to: float64(e.End()), span: at, up: e.parent, row: -1,
				lane: e.lane, call: e.call, count: 1, tone: e.Tone, self: e.self, total: e.Duration,
			}
			b := &s.boxes[i]
			b.waits[0] = int32(len(s.waits)) //nolint:gosec // there are fewer than spans
			before := 0.0
			g.waits(at, func(from, to time.Duration) {
				s.waits = append(s.waits, wait{float64(from), float64(to), before})
				before += float64(to - from)
			})
			b.waits[1] = int32(len(s.waits)) //nolint:gosec // there are fewer than spans
		}
		if look == Waterfall {
			s.waterfall(folded)
		} else {
			s.lanes(folded)
		}
	}
	if s.whole.Size <= 0 {
		s.whole.Size = float64(time.Microsecond)
	}
	// Any closer, and there's nothing more to see.
	const closest = 100 // nanoseconds
	s.least = min(max(s.least, closest), s.whole.Size)
	return s
}

// lanes gives each lane as many rows as it has spans at the same time. A span is below the one
// that made it, if that's in the same lane.
func (s *scene) lanes(folded func(int32) bool) {
	g := s.g
	by := make([][]int32, len(g.lanes))
	for i := range s.boxes {
		by[s.boxes[i].lane] = append(by[s.boxes[i].lane], int32(i)) //nolint:gosec // it's a count of spans
	}
	for l, of := range by {
		lane := int32(l) //nolint:gosec // there are fewer than spans
		s.side = max(s.side, marker+ansi.StringWidth(g.lanes[l]))
		base := len(s.rows)
		if folded(lane) {
			s.rows = append(s.rows, row{lane: lane, first: true, folded: true, kids: true, summary: true, boxes: of})
			continue
		}
		var free slots
		for _, i := range of {
			b := &s.boxes[i]
			at := free.take(s.below(b, base), b.from, b.to)
			if base+at == len(s.rows) {
				s.rows = append(s.rows, row{lane: lane, first: at == 0})
			}
			r := &s.rows[base+at]
			b.row = int32(base + at) //nolint:gosec // it's a count of rows
			r.boxes = append(r.boxes, i)
		}
		s.rows[base].kids = len(s.rows) > base+1
	}
}

// below returns the first row that b can be in, counted from that of its lane: the one below the
// nearest span that made it, in the same lane and still going.
func (s *scene) below(b *box, base int) int {
	const far = 64 // a call that goes through more lanes than that before it's back is rare
	for up, n := b.up, 0; up >= 0 && n < far; up, n = s.boxes[up].up, n+1 {
		if o := &s.boxes[up]; o.lane == b.lane && o.row >= 0 {
			if o.to > b.from || o.from == b.from {
				return int(o.row) - base + 1
			}
			return 0
		}
	}
	return 0
}

// slots are the rows of a lane, with when each is free again. It's a tree over the rows, each
// node of which has the soonest of those below it, so that many spans at once aren't slow.
type slots struct {
	soonest []float64
	size    int // how many rows there's room for, a power of two
	used    int
}

// take returns the first row from least on that's free at from, and takes it until to.
func (t *slots) take(least int, from, to float64) int {
	at := t.find(1, 0, t.size, min(least, t.used), from)
	if at < 0 {
		at = t.used
	}
	if at == t.size {
		t.grow()
	}
	t.used = max(t.used, at+1)
	// A span without a duration still takes room.
	i := at + t.size
	for t.soonest[i] = max(to, from+1); i > 1; {
		i /= 2
		t.soonest[i] = min(t.soonest[2*i], t.soonest[2*i+1])
	}
	return at
}

// find looks below node n, which has the rows from lo up to hi.
func (t *slots) find(n, lo, hi, least int, from float64) int {
	if hi <= least || lo >= t.used || t.soonest[n] > from {
		return -1
	}
	if hi-lo == 1 {
		return lo
	}
	mid := (lo + hi) / 2
	if at := t.find(2*n, lo, mid, least, from); at >= 0 {
		return at
	}
	return t.find(2*n+1, mid, hi, least, from)
}

func (t *slots) grow() {
	old := *t
	t.size = max(2*old.size, 4)
	t.soonest = make([]float64, 2*t.size)
	copy(t.soonest[t.size:], old.soonest[min(old.size, len(old.soonest)):])
	for i := t.size - 1; i > 0; i-- {
		t.soonest[i] = min(t.soonest[2*i], t.soonest[2*i+1])
	}
}

// waterfall gives each span a row, below the one that made it.
func (s *scene) waterfall(folded func(int32) bool) {
	g := s.g
	stack := slices.Clone(g.tops())
	slices.Reverse(stack)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		e, kids := &g.spans[i], g.of(i)
		r := row{lane: e.lane, first: true, depth: e.depth, kids: len(kids) > 0, boxes: []int32{i}}
		r.folded = r.kids && folded(i)
		s.boxes[i].row = int32(len(s.rows)) //nolint:gosec // it's a count of rows
		s.rows = append(s.rows, r)
		s.side = max(s.side, marker+indent*int(e.depth)+e.wide)
		if r.folded {
			continue
		}
		for _, k := range slices.Backward(kids) {
			stack = append(stack, k)
		}
	}
}

// flame puts the spans that were made the same way in one box, which is as wide as all of them
// took. What they made is below them, the longest first.
func (s *scene) flame() {
	g := s.g
	type path struct{ up, call int32 }
	at := map[path]int32{}
	kids := [][]int32{}
	var tops []int32
	queue := slices.Clone(g.tops())
	for n := 0; n < len(queue); n++ {
		i := queue[n]
		e := &g.spans[i]
		up := int32(-1)
		if e.parent >= 0 {
			up = s.boxOf[e.parent]
		}
		b, ok := at[path{up, e.call}]
		if !ok {
			b = int32(len(s.boxes)) //nolint:gosec // there are fewer than spans
			at[path{up, e.call}] = b
			s.boxes = append(s.boxes, box{span: i, up: up, lane: e.lane, call: e.call})
			kids = append(kids, nil)
			if up >= 0 {
				s.boxes[b].row = s.boxes[up].row + 1
				kids[up] = append(kids[up], b)
			} else {
				tops = append(tops, b)
			}
		}
		s.boxOf[i] = b
		o := &s.boxes[b]
		o.count++
		o.total += e.Duration
		o.self += e.self
		o.tone = max(o.tone, e.Tone)
		if e.Duration > g.spans[o.span].Duration {
			o.span = i
		}
		queue = append(queue, g.of(i)...)
	}
	// What a box made is after it, so going back adds up all of that first. Calls at the same
	// time can take longer together than what made them.
	size := make([]float64, len(s.boxes))
	for b := range slices.Backward(s.boxes) {
		size[b] = max(size[b], float64(s.boxes[b].total))
		if up := s.boxes[b].up; up >= 0 {
			size[up] += size[b]
		}
	}
	place := func(of []int32, from float64) float64 {
		slices.SortStableFunc(of, func(a, b int32) int { return cmp.Compare(size[b], size[a]) })
		for _, b := range of {
			s.boxes[b].from, s.boxes[b].to = from, from+size[b]
			from += size[b]
		}
		return from
	}
	s.whole = camera.View{Size: place(tops, 0)}
	s.least = s.whole.Size
	// Row by row, so that each is in order.
	for line := tops; len(line) > 0; {
		depth := int32(len(s.rows)) //nolint:gosec // it's a count of rows
		s.rows = append(s.rows, row{boxes: line, depth: depth})
		var next []int32
		for _, b := range line {
			o := &s.boxes[b]
			end := place(kids[b], o.from)
			o.waits[0] = int32(len(s.waits)) //nolint:gosec // there are fewer than spans
			if end > o.from {
				s.waits = append(s.waits, wait{from: o.from, to: end})
			}
			o.waits[1] = int32(len(s.waits)) //nolint:gosec // there are fewer than spans
			if o.size() > 0 {
				s.least = min(s.least, o.size())
			}
			next = append(next, kids[b]...)
		}
		line = next
	}
}

// waited returns how long a box waited from its start until t.
func (s *scene) waited(b *box, t float64) float64 {
	ws := s.waits[b.waits[0]:b.waits[1]]
	i := sort.Search(len(ws), func(i int) bool { return ws[i].to > t })
	if i == len(ws) {
		if i == 0 {
			return 0
		}
		last := &ws[i-1]
		return last.before + last.to - last.from
	}
	return ws[i].before + max(t-ws[i].from, 0)
}

// work returns how much of the time from lo to hi a box worked itself, from 0 to 1. All of it has
// to be in the box.
func (s *scene) work(b *box, lo, hi float64) float64 {
	if hi <= lo {
		return 1
	}
	return min(max(1-(s.waited(b, hi)-s.waited(b, lo))/(hi-lo), 0), 1)
}

// call returns what a box is, for the program.
func (s *scene) call(i int32) Call {
	b := &s.boxes[i]
	c := Call{Span: s.g.spans[b.span].Span, Self: b.self, Count: int(b.count), Total: b.total}
	if s.look != Flame {
		of := &s.g.calls[b.call]
		c.Count, c.Total = len(of.spans), of.total
	}
	return c
}
