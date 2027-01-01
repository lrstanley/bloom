// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

// link is a line from the end of one task to the start of another, which waits for it.
type link struct{ from, to int }

// bucket is how many lines share a list of the links that go through them.
const bucket = 32

// connect finds the links, and which lines they go through.
func (m *Model) connect() {
	m.links, m.through = m.links[:0], make([][]int32, m.lines/bucket+1)
	for i := range m.tasks {
		e := &m.tasks[i]
		for _, k := range e.After {
			from, ok := m.index[k]
			if !ok || from == i || !e.planned || !m.tasks[from].planned {
				continue
			}
			a, b := m.tasks[from].line, e.line
			for at := min(a, b) / bucket; at <= max(a, b)/bucket; at++ {
				m.through[at] = append(m.through[at], int32(len(m.links))) //nolint:gosec // there are fewer
			}
			m.links = append(m.links, link{from, i})
		}
	}
}

// late reports whether the second task of l starts before the first has ended. A milestone can
// be on the day that what it waits for ends.
func (m *Model) late(l link) bool {
	a, b := &m.tasks[l.from], &m.tasks[l.to]
	end := a.to
	if a.Milestone || b.Milestone {
		end--
	}
	return b.from < end
}

// The ways that a line goes from a cell.
const (
	up uint8 = 1 << iota
	down
	left
	right
)

var lineGlyphs = [...]string{
	0: " ", up: "│", down: "│", up | down: "│", left: "─", right: "─", left | right: "─",
	up | left: "╯", up | right: "╰", down | left: "╮", down | right: "╭",
	up | down | left: "┤", up | down | right: "├", left | right | up: "┴", left | right | down: "┬",
	up | down | left | right: "┼",
}

// rank is which of two lines in a cell is on top.
type rank uint8

const (
	linkPlain rank = iota
	linkOn
	linkLate // also under the cursor, as that's where the user moves a task too early
)

// joint is a cell of the lines between tasks.
type joint struct {
	ways  uint8
	rank  rank
	arrow string // in place of the line
}

// trace adds what's on line y of the links to the cells of p.
func (p *painter) trace(y int) {
	m := p.m
	for _, n := range m.through[y/bucket] {
		l := m.links[n]
		a, b := &m.tasks[l.from], &m.tasks[l.to]
		if y < min(a.line, b.line) || y > max(a.line, b.line) {
			continue
		}
		r := linkPlain
		switch {
		case m.late(l):
			r = linkLate
		case l.from == m.sel || l.to == m.sel:
			r = linkOn
		}
		_, out := p.bar(a)
		in, end := p.bar(b)
		p.route(y, a.line, b.line, out, in, end, r)
	}
}

// route adds line y of a link, from cell out on line a to a bar on line b that goes from cell in
// to end.
func (p *painter) route(y, a, b, out, in, end int, r rank) {
	if a == b {
		if in > out {
			p.across(out, in-1, r)
			p.join(in-1, 0, "▸", r)
		}
		return
	}
	on, back, head, last := down, up, "▾", b-1-p.look.half()
	if b < a {
		on, back, head, last = up, down, "▴", b+1+p.look.half()
	}
	switch {
	case y == a:
		p.join(out, left|on, "", r)
	case y != b:
		// It goes into the bar from above or from below if it's in its way.
		arrow := ""
		if y == last && in <= out && out < end {
			arrow = head
		}
		p.join(out, up|down, arrow, r)
	case in > out:
		p.join(out, back|right, "", r)
		if in-1 > out {
			p.across(out+1, in-1, r)
			p.join(in-1, 0, "▸", r)
		}
	case end <= out:
		p.join(out, back|left, "", r)
		if end < out {
			p.across(end+1, out, r)
			p.join(end, 0, "◂", r)
		}
	}
}

// across adds a line from cell x to the one before end.
func (p *painter) across(x, end int, r rank) {
	for x = max(x, 0); x < min(end, len(p.joints)); x++ {
		p.join(x, left|right, "", r)
	}
}

func (p *painter) join(x int, ways uint8, arrow string, r rank) {
	if x < 0 || x >= len(p.joints) {
		return
	}
	j := &p.joints[x]
	j.ways |= ways
	if arrow != "" {
		j.arrow = arrow
	}
	j.rank = max(j.rank, r)
}
