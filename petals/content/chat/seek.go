// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/internal/seek"
	"charm.land/lipgloss/v2"
)

// Finder is a [Prose] in which [Model.Find] can find something. In one that isn't, it goes to
// the text that has the match, and marks nothing in it.
//
// What's found has to be in the text as it was written too. Count isn't called for one that
// doesn't have the longest word of what's looked for.
type Finder interface {
	Prose
	// Count returns how many matches of re there are in text once it's shown, and all of it
	// was written. It doesn't use the text that was set, and is called from several goroutines
	// at once.
	Count(text string, re *regexp.Regexp) int
	// Mark marks the matches of re in the text that was set, and match at, counted from 0, as
	// the current one. None is if at is -1, and nothing is marked if re is nil.
	Mark(re *regexp.Regexp, at int)
	// RowOf returns the row that match i starts on, in the width last measured for.
	RowOf(i int) int
}

// finding is what's looked for. Only over changes once it's made.
type finding struct {
	q      code.Query
	re     *regexp.Regexp
	needle seek.Needle
	exact  bool // each place with the needle is a match
	// word is the longest word of the needle. Markup can be between words, but is rarely in
	// the middle of one.
	word seek.Needle
	over atomic.Bool // nobody waits for what's found anymore
}

// newFinding returns what finds q, or nil if that's empty.
func newFinding(q code.Query) (*finding, error) {
	re, err := q.Compile()
	if re == nil || err != nil {
		return nil, err
	}
	f := &finding{q: q, re: re}
	if q.Regexp {
		return f, nil
	}
	cased := seek.Exact(q.Text, q.Case)
	f.needle = seek.For(q.Text, cased)
	f.exact = !q.Word && f.needle.Known() && !strings.Contains(q.Text, "\n")
	longest := ""
	for w := range strings.FieldsFuncSeq(q.Text, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}) {
		if len(w) > len(longest) {
			longest = w
		}
	}
	if longest != "" {
		f.word = seek.For(longest, cased)
	}
	return f, nil
}

// within reports whether what g finds is in everything that f does.
func (f *finding) within(g *finding) bool {
	if f.q.Regexp || g.q.Regexp || g.q.Word && !f.q.Word {
		return false
	}
	if g.q.Word {
		return f.q == g.q
	}
	a, b := f.q.Text, g.q.Text
	if !seek.Exact(b, g.q.Case) {
		return strings.Contains(strings.ToLower(a), strings.ToLower(b))
	}
	return seek.Exact(a, f.q.Case) && strings.Contains(a, b)
}

// in calls fn with each match in a line, until it returns false.
func (f *finding) in(line string, fn func(start, end int) bool) {
	if !f.needle.In(line) {
		return
	}
	if f.exact && f.needle.Covers(line) {
		f.needle.Each(line, func(at int) bool { return fn(at, at+len(f.q.Text)) })
		return
	}
	for _, m := range f.re.FindAllStringIndex(line, -1) {
		if m[1] > m[0] && !fn(m[0], m[1]) { // an empty match can't be seen
			return
		}
	}
}

// each calls fn with each match in a text, until it returns false.
func (f *finding) each(s string, fn func(line, start, end int) bool) {
	num, from, more := 0, 0, true
	// read looks through the line that starts at from.
	read := func() {
		line, _, _ := strings.Cut(s[from:], "\n")
		f.in(line, func(a, b int) bool { more = fn(num, a, b); return more })
		from += len(line) + 1
		num++
	}
	if f.needle.Covers(s) {
		f.needle.Each(s, func(at int) bool {
			if at < from {
				return true // that line was read
			}
			if i := strings.LastIndexByte(s[from:at], '\n'); i >= 0 {
				num += strings.Count(s[from:from+i+1], "\n")
				from += i + 1
			}
			read()
			return more && !f.over.Load()
		})
		return
	}
	for from <= len(s) && more && !f.over.Load() {
		read()
	}
}

// count returns how many matches there are in a text.
func (f *finding) count(s string) (n int) {
	if f.exact && f.needle.Covers(s) {
		return f.needle.Count(s)
	}
	f.each(s, func(int, int, int) bool { n++; return true })
	return n
}

// seenText returns a text as it shows, without what colors it.
func seenText(s string) string {
	if !strings.ContainsAny(s, "\x1b\r\b\a\v\f\x00\x7f") {
		return s
	}
	var buf bloom.Buffer
	_, _ = buf.WriteString(s)
	var b strings.Builder
	for i := range buf.Len() {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(buf.Text(i))
	}
	return b.String()
}

// job is a part to look through, with what's read of it. Nothing that's in it changes, so
// that can be done while the program goes on.
type job struct {
	e   *Entry
	i   int // which of its parts
	rev uint32
	n   int // how many matches there are

	arg   string // what a tool was called with
	text  string // or what it says. prose draws it, unless that's nil.
	prose Finder
	think bool // it's what the agent thinks
	diff  []diff.File
}

// job returns what there is to look through in unit u. ok is false if that's nothing.
func (m *Model) job(u int, prose *[3]Finder) (j job, ok bool) {
	x := &m.units[u]
	p := x.of()
	if p == nil {
		return j, false
	}
	j.e, j.i, j.rev = x.e, int(x.part), p.rev
	switch p.kind {
	case textPart:
		r := min(x.e.role, System)
		if prose[r] == nil {
			prose[r], _ = m.format(x.e.role).(Finder)
		}
		j.text, j.prose = p.text, prose[r]
	case reasoningPart:
		if m.opts.Reasoning == Hidden {
			return j, false
		}
		j.text, j.think = p.text, true
	case toolPart:
		if m.opts.detail(p.tool) == Hidden {
			return j, false
		}
		j.arg = argOf(p.tool)
		if m.opts.Diffs != Hidden {
			j.diff = p.tool.Diff
		}
		if m.returns(p) {
			j.text = p.text
		}
	case noticePart:
		j.arg = clean(p.note.Text)
	case imagePart, widgetPart:
	}
	return j, j.arg != "" || j.text != "" || len(j.diff) > 0
}

// argOf returns what shows of what a tool was called with, once it's unfolded.
func argOf(t *Tool) string {
	if t.Kind == Run {
		return strings.TrimRight(t.Arg, "\n")
	}
	return clean(t.Arg)
}

// returns reports whether what came back from a call shows, and not only what it changed.
func (m *Model) returns(p *part) bool {
	return len(p.tool.Diff) == 0 || p.tool.Status == Failed || m.opts.Diffs == Hidden
}

// size returns about how many bytes there are to read.
func (j *job) size() int {
	n := len(j.arg) + len(j.text) + 64
	for i := range j.diff {
		for k := range j.diff[i].Hunks {
			n += 64 * len(j.diff[i].Hunks[k].Lines)
		}
	}
	return n
}

// scan counts the matches in each job.
func (f *finding) scan(jobs []job) {
	var next atomic.Int64
	var wg sync.WaitGroup
	const some = 16
	for range min(runtime.GOMAXPROCS(0), 8, len(jobs)/some+1) {
		wg.Go(func() {
			for {
				to := int(next.Add(some))
				for i := to - some; i < min(to, len(jobs)); i++ {
					if f.over.Load() {
						return
					}
					jobs[i].n = f.countIn(&jobs[i])
				}
				if to >= len(jobs) {
					return
				}
			}
		})
	}
	wg.Wait()
}

func (f *finding) countIn(j *job) int {
	n := 0
	if j.arg != "" {
		n = f.count(seenText(j.arg))
	}
	for i := range j.diff {
		for line := range j.diff[i].Lines() {
			n += f.count(line)
		}
	}
	switch {
	case j.text == "":
	case j.prose == nil:
		n += f.count(j.shown())
	case f.word.In(j.text):
		n += j.prose.Count(j.text, f.re)
	}
	return n
}

// shown returns the text as it shows, if nothing else draws it.
func (j *job) shown() string {
	if j.think {
		return seenText(thought(j.text))
	}
	return seenText(j.text)
}

// thought returns what the agent thinks without the markup that it has at times.
func thought(s string) string { return strings.ReplaceAll(s, "**", "") }

// spot is where in its part a match is.
type spot struct {
	in spotKind
	n  int // which match it is of those in there, if that says where it is
	// Otherwise, it's from start to end on a line.
	line, start, end int
}

// spotKind is what of a part a match is in.
type spotKind uint8

const (
	nowhere spotKind = iota
	inArg
	inText
	inProse
	inDiff
)

// spotOf returns where a match is in its part.
func (m *Model) spotOf(h hit) spot {
	s, p := &m.find, h.e.parts[h.i]
	at := spotKey{s.what, p, p.rev, h.k}
	if s.spotFor != at {
		k := h.k
		s.spotFor, s.spot = at, spot{}
		m.spots(h, func(sp spot) bool {
			if k == 0 {
				s.spot = sp
			}
			k--
			return k >= 0
		})
	}
	return s.spot
}

// spots calls fn with where each match is in the part that h is in, until it returns false.
// Only what draws a text in its own way knows how many there are in it, so those go on without
// an end.
func (m *Model) spots(h hit, fn func(spot) bool) {
	var prose [3]Finder
	j, _ := m.job(h.e.first+1+h.i, &prose)
	what, more := m.find.what, true
	in := func(kind spotKind, text string) {
		what.each(text, func(line, start, end int) bool {
			more = fn(spot{in: kind, line: line, start: start, end: end})
			return more
		})
	}
	if j.arg != "" {
		in(inArg, seenText(j.arg))
	}
	if more && len(j.diff) > 0 {
		for n := range what.countIn(&job{diff: j.diff}) {
			if !fn(spot{in: inDiff, n: n}) {
				return
			}
		}
	}
	if more && j.text != "" && j.prose == nil {
		s, p := &m.find, h.e.parts[h.i]
		if of := (spotKey{what: s.what, p: p, rev: p.rev}); s.showsFor != of {
			s.shows, s.showsFor = j.shown(), of
		}
		in(inText, s.shows)
		return
	}
	for n := 0; more && j.text != ""; n++ {
		more = fn(spot{in: inProse, n: n})
	}
}

// current returns where the current match is, if it's in p.
func (m *Model) current(p *part) spot {
	h := m.find.at
	if m.find.what == nil || h.e == nil || h.e.index < 0 || h.e.parts[h.i] != p {
		return spot{}
	}
	return m.spotOf(h)
}

// rowOfSpot returns which row of unit u a match in it is on. ok is false if it doesn't show, and
// the row is then the one nearest to where it would be. So in a text, that of a match is never
// above that of one before it.
func (m *Model) rowOfSpot(u int, sp spot) (row int, ok bool) {
	x, gap := &m.units[u], m.gap(u)
	if x.e.hides(int(x.part)) {
		return gap, false
	}
	m.measured(u)
	v := m.viewOf(x.of())
	at := gap
	row = gap
	for i := range v.segs {
		s := &v.segs[i]
		on, end, shows := 0, 0, false
		switch {
		case s.kind == headSeg && sp.in == inArg && s.flow != nil:
			on, end, shows = s.flow.rowAt(sp.line, sp.start), s.flow.rowAt(sp.line, sp.end-1), true
		case s.kind == headSeg && sp.in == inArg, s.kind == noticeSeg:
			shows = true
		case s.kind == outputSeg && sp.in == inText:
			shows = true
			switch l := sp.line - s.first; {
			case l < 0:
				on = -1
			case l >= s.flow.buf.Len():
				on = s.rows
			default:
				on, end = s.flow.rowAt(l, sp.start)-s.from, s.flow.rowAt(l, sp.end-1)-s.from
			}
		case s.kind == diffSeg && sp.in == inDiff:
			v.diff.Mark(m.find.what.re, sp.n)
			on, shows = v.diff.RowOf(sp.n), true
		case s.kind == proseSeg:
			switch prose := v.prose.(type) {
			case Finder:
				prose.Mark(m.find.what.re, sp.n)
				on, shows = prose.RowOf(sp.n), true
			case *plain:
				on, shows = prose.flow.rowAt(sp.line, sp.start), true
			default:
				shows = true
			}
		}
		if shows && on >= 0 && max(on, end) < s.rows {
			return at + on, true
		}
		if shows {
			return at + min(max(on, -1), s.rows-1), false // -1 is the line that says how much is before
		}
		if s.kind == headSeg || s.kind == diffSeg && sp.in == inText {
			row = at + s.rows - 1 // it's under that
		}
		at += s.rows
	}
	return row, false
}

// matching returns what's marked in something of p that finds it by itself: what to look for, or
// nil, and which of the matches is the current one, or -1.
func (m *Model) matching(p *part, in spotKind) (re *regexp.Regexp, at int) {
	f := m.find.what
	if f == nil {
		return nil, -1
	}
	if sp := m.current(p); sp.in == in {
		return f.re, sp.n
	}
	return f.re, -1
}

// marked returns s in a style, with the matches in it marked. The one at sp is the current one
// if that's in it.
func (m *Model) marked(s string, look lipgloss.Style, sp spot) string {
	f, st := m.find.what, m.laid.st
	if f == nil || s == "" {
		return look.Render(s)
	}
	var b strings.Builder
	done := 0
	f.in(s, func(from, to int) bool {
		if from > done {
			b.WriteString(look.Render(s[done:from]))
		}
		hit := st.Match
		if sp.in == inArg && sp.start == from {
			hit = st.MatchCurrent
		}
		b.WriteString(hit.Render(s[from:to]))
		done = to
		return true
	})
	if done < len(s) {
		b.WriteString(look.Render(s[done:]))
	}
	return b.String()
}
