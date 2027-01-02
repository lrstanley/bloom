// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"cmp"
	"slices"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/safe"
	"github.com/charmbracelet/x/ansi"
)

// Span is something that took time, such as a call, a query or a step of a build.
type Span struct {
	// Key tells the span from the others. It's what the Parent of those that it made is, and
	// what the cursor stays with when there are new spans.
	Key string
	// Parent is the key of the span that made this one. Without one, or if it isn't there,
	// the span is at the top.
	Parent string
	// Name is what's on the bar, such as "GET /api/checkout". Spans of one lane with the same
	// name are the same call.
	Name string
	// Lane is where the span ran, such as a service or a thread. Without one, it's in the lane of
	// the span that made it.
	Lane string
	// Start is when it began, from the start of the trace, and Duration how long it took.
	Start, Duration time.Duration
	// Tone is for a span that's out of the ordinary, such as [style.Danger] for one that
	// failed. It shows however far the trace is zoomed out.
	Tone style.Tone
}

// End returns when the span ended.
func (s Span) End() time.Duration { return s.Start + s.Duration }

// Call is a span, with what the trace says about it.
type Call struct {
	Span

	// Self is how long the span worked itself, rather than wait for those that it made.
	Self time.Duration
	// Count is how many spans are the same call, and Total how long all of them took. In
	// [Flame], they're those that were made the same way, which are all in one bar.
	Count int
	Total time.Duration
}

// entry is a span, and where it is among the others.
type entry struct {
	Span

	label  string
	wide   int // of the label, in cells
	given  int32
	parent int32
	lane   int32
	call   int32
	depth  int32
	self   time.Duration
}

// call is all of the spans of one lane with the same name.
type call struct {
	total, self time.Duration
	spans       []int32
}

// wait is when a span waited for those it made, with how much it waited before that.
type wait struct{ from, to, before float64 }

// graph is the spans of a trace, by when they start. One that made others is before them if they
// start at the same time.
type graph struct {
	spans []entry
	index map[string]int32
	lanes []string
	calls []call
	slow  []int32 // the calls by how long they worked themselves, the longest first

	// kids holds the spans that each span made, from off to the off of the next one. Those at
	// the top come last, as if a span after the last made them.
	kids, off []int32

	first, last, least float64 // in nanoseconds

	method ansi.Method // how the terminal measures text, as of the last layout
}

// of returns the spans that span i made, in order.
func (g *graph) of(i int32) []int32 { return g.kids[g.off[i]:g.off[i+1]] }

// tops returns the spans that none made.
func (g *graph) tops() []int32 { return g.of(int32(len(g.spans))) } //nolint:gosec // it's a count of spans

// newGraph links the spans. Lanes are in the order that they first come in.
func newGraph(spans []Span, method ansi.Method) *graph {
	g := &graph{spans: make([]entry, len(spans))}
	byKey := make(map[string]int32, len(spans))
	for i := range spans {
		k := spans[i].Key
		if _, taken := byKey[k]; !taken && k != "" {
			byKey[k] = int32(i) //nolint:gosec // it's a count of spans
		}
	}
	for i := range spans {
		e := &g.spans[i]
		e.Span, e.given, e.lane = spans[i], int32(i), -1 //nolint:gosec // it's a count of spans
		e.Duration = max(e.Duration, 0)
		e.label = safe.Line(e.Name)
		e.parent = -1
		if p, ok := byKey[e.Parent]; ok && e.Parent != "" {
			e.parent = p
		}
	}
	g.measure(method)
	g.nest()
	g.name()
	g.sort()
	g.family()
	g.add()
	return g
}

// measure works out how wide the names of the spans are.
func (g *graph) measure(method ansi.Method) {
	g.method = method
	for i := range g.spans {
		g.spans[i].wide = method.StringWidth(g.spans[i].label)
	}
}

// nest works out how deep each span is. A span that made itself, through others or not, has none
// that made it instead.
func (g *graph) nest() {
	const unknown, going = -1, -2
	for i := range g.spans {
		g.spans[i].depth = unknown
	}
	var up []int32
	for i := range g.spans {
		up = up[:0]
		at := int32(i) //nolint:gosec // it's a count of spans
		for at >= 0 && g.spans[at].depth == unknown {
			g.spans[at].depth = going
			up = append(up, at)
			at = g.spans[at].parent
		}
		depth := int32(0)
		switch {
		case at < 0:
		case g.spans[at].depth == going:
			g.spans[up[len(up)-1]].parent = -1
		default:
			depth = g.spans[at].depth + 1
		}
		for _, j := range slices.Backward(up) {
			g.spans[j].depth = depth
			depth++
		}
	}
}

// name numbers the lanes and the calls of the spans.
func (g *graph) name() {
	type id struct {
		lane int32
		name string
	}
	lanes, calls := map[string]int32{}, map[id]int32{}
	var up []int32
	for i := range g.spans {
		up = up[:0]
		at := int32(i) //nolint:gosec // it's a count of spans
		for g.spans[at].lane < 0 && g.spans[at].Lane == "" && g.spans[at].parent >= 0 {
			up = append(up, at)
			at = g.spans[at].parent
		}
		lane := g.spans[at].lane
		if lane < 0 {
			name := g.spans[at].Lane
			was, known := lanes[name]
			if lane = was; !known {
				lane = int32(len(g.lanes)) //nolint:gosec // there are fewer than spans
				lanes[name] = lane
				g.lanes = append(g.lanes, safe.Line(name))
			}
			g.spans[at].lane = lane
		}
		for _, j := range up {
			g.spans[j].lane = lane
		}
		k := id{lane, g.spans[i].Name}
		c, ok := calls[k]
		if !ok {
			c = int32(len(g.calls)) //nolint:gosec // there are fewer than spans
			calls[k] = c
			g.calls = append(g.calls, call{})
		}
		g.spans[i].call = c
	}
}

// sort puts the spans in order, and has the parents follow.
func (g *graph) sort() {
	order := make([]int32, len(g.spans))
	for i := range order {
		order[i] = int32(i) //nolint:gosec // it's a count of spans
	}
	slices.SortStableFunc(order, func(a, b int32) int {
		x, y := &g.spans[a], &g.spans[b]
		return cmp.Or(cmp.Compare(x.Start, y.Start), cmp.Compare(x.depth, y.depth), cmp.Compare(y.Duration, x.Duration))
	})
	to := make([]int32, len(order))
	sorted := make([]entry, len(order))
	for i, from := range order {
		to[from] = int32(i) //nolint:gosec // it's a count of spans
		sorted[i] = g.spans[from]
	}
	g.index = make(map[string]int32, len(sorted))
	for i := range sorted {
		e := &sorted[i]
		if e.parent >= 0 {
			e.parent = to[e.parent]
		}
	}
	g.spans = sorted
	// Of two with the same key, the one given first counts.
	for _, i := range to {
		if k := sorted[i].Key; k != "" {
			if _, taken := g.index[k]; !taken {
				g.index[k] = i
			}
		}
	}
}

// family lists what each span made. Those that start at the same time are as they were given.
func (g *graph) family() {
	n := len(g.spans)
	g.off, g.kids = make([]int32, n+2), make([]int32, n)
	by := func(i int) int {
		if p := g.spans[i].parent; p >= 0 {
			return int(p)
		}
		return n
	}
	for i := range g.spans {
		g.off[by(i)+1]++
	}
	for i := range n + 1 {
		g.off[i+1] += g.off[i]
	}
	next := slices.Clone(g.off)
	for i := range g.spans {
		p := by(i)
		g.kids[next[p]] = int32(i) //nolint:gosec // it's a count of spans
		next[p]++
	}
	for i := range n + 1 {
		slices.SortFunc(g.of(int32(i)), func(a, b int32) int { //nolint:gosec // it's a count of spans
			x, y := &g.spans[a], &g.spans[b]
			return cmp.Or(cmp.Compare(x.Start, y.Start), cmp.Compare(x.given, y.given))
		})
	}
}

// add works out how long the spans worked themselves, and adds up the calls.
func (g *graph) add() {
	for i := range g.spans {
		e := &g.spans[i]
		e.self = e.Duration
		g.waits(int32(i), func(from, to time.Duration) { e.self -= to - from }) //nolint:gosec // it's a count of spans
		c := &g.calls[e.call]
		c.total += e.Duration
		c.self += e.self
		c.spans = append(c.spans, int32(i)) //nolint:gosec // it's a count of spans

		from, to := float64(e.Start), float64(e.End())
		if i == 0 {
			g.first, g.last = from, to
		}
		g.first, g.last = min(g.first, from), max(g.last, to)
		if d := float64(e.Duration); d > 0 && (g.least == 0 || d < g.least) {
			g.least = d
		}
	}
	g.slow = make([]int32, len(g.calls))
	for i := range g.slow {
		g.slow[i] = int32(i) //nolint:gosec // there are fewer than spans
	}
	slices.SortStableFunc(g.slow, func(a, b int32) int { return cmp.Compare(g.calls[b].self, g.calls[a].self) })
}

// waits calls fn with each time that span i waited for any of those it made.
func (g *graph) waits(i int32, fn func(from, to time.Duration)) {
	e := &g.spans[i]
	var from, to time.Duration
	open := false
	for _, k := range g.of(i) {
		kid := &g.spans[k]
		a, b := max(kid.Start, e.Start), min(kid.End(), e.End())
		switch {
		case b <= a:
		case !open:
			from, to, open = a, b, true
		case a <= to:
			to = max(to, b)
		default:
			fn(from, to)
			from, to = a, b
		}
	}
	if open {
		fn(from, to)
	}
}
