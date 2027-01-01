// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"slices"
	"strings"

	"bloomfx.dev/petals/internal/edits"
)

// around is how many lines around a change [Compare] puts in its hunk.
const around = 3

// Compare finds what changed between the texts of a file. oldName and newName are its names
// before and after, which are usually the same. An empty one is for a file that wasn't
// there. The hunks have three lines around each change. [CompareContext] sets how many.
func Compare(oldName, newName, before, after string) File {
	return CompareContext(oldName, newName, before, after, around)
}

// CompareContext is [Compare] with up to lines unchanged lines around each change.
// Changes with no more than twice as many between them are in one hunk.
func CompareContext(oldName, newName, before, after string, lines int) File {
	f := File{Old: oldName, New: newName}
	if strings.IndexByte(before, 0) >= 0 || strings.IndexByte(after, 0) >= 0 {
		f.Binary = before != after
		return f
	}
	t := &texts{before: split(before), after: split(after)}
	f.text = t
	es := edits.Anchored(t.before, t.after)
	slide(es, t)
	lines = max(lines, 0)
	for i := 0; i < len(es); {
		j := i + 1
		for j < len(es) && es[j].FromA-es[j-1].ToA <= 2*lines {
			j++
		}
		f.Hunks = append(f.Hunks, t.hunk(es[i:j], lines))
		i = j
	}
	return f
}

// hunk returns the hunk of the edits es, which are close to each other.
func (t *texts) hunk(es []edits.Edit, lines int) Hunk {
	last := es[len(es)-1]
	lead := min(es[0].FromA, lines)
	from, to := es[0].FromA-lead, min(last.ToA+lines, len(t.before))
	at := es[0].FromA
	if es[0].ToA > at && opens(t.before[at].Text) {
		at++ // it's in what this line starts
	}
	h := Hunk{Section: t.section(at)}
	add := func(op Op, ls []Line) {
		for _, l := range ls {
			l.Op = op
			h.Lines = append(h.Lines, l)
		}
	}
	at = from
	for _, e := range es {
		add(Same, t.before[at:e.FromA])
		add(Removed, t.before[e.FromA:e.ToA])
		add(Added, t.after[e.FromB:e.ToB])
		at = e.ToA
	}
	add(Same, t.before[at:to])
	a, b := h.Counts()
	h.Old, h.New = number(from, a), number(es[0].FromB-lead, b)
	return h
}

// section returns the line that names what's at line i: the last one before that starts with
// a letter. Git does the same, but for the start of the hunk.
func (t *texts) section(i int) string {
	for i--; i >= 0; i-- {
		s := t.before[i].Text
		if s != "" && (s[0]|0x20 >= 'a' && s[0]|0x20 <= 'z' || s[0] == '_' || s[0] == '$') {
			return strings.TrimRight(s[:min(len(s), 80)], " \t\r{(")
		}
	}
	return ""
}

// opens reports whether a line starts a block.
func opens(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && strings.IndexByte("{([:", s[len(s)-1]) >= 0
}

// slide moves edits that only add or only remove lines to where they read best. If a
// function is added after another, for example, both "}" could be the new one. This picks
// the one that goes with its function.
func slide(es []edits.Edit, t *texts) {
	for i := range es {
		e := &es[i]
		lines, from, to := t.before, e.FromA, e.ToA
		switch {
		case e.FromA == e.ToA:
			lines, from, to = t.after, e.FromB, e.ToB
		case e.FromB != e.ToB:
			continue
		}
		// It must not touch the edits beside it.
		up, down := from, len(lines)-to
		if i > 0 {
			up = e.FromA - es[i-1].ToA - 1
		}
		if i < len(es)-1 {
			down = es[i+1].FromA - e.ToA - 1
		}
		best, score, n := 0, fit(lines, from, to), to-from
		for d := 1; d <= down && lines[from+d-1] == lines[to+d-1]; d++ {
			if s := fit(lines, from+d, to+d); s >= score {
				best, score = d, s
			}
		}
		for d := 1; d <= min(up, 10*n+100) && lines[from-d] == lines[to-d]; d++ {
			if s := fit(lines, from-d, to-d); s > score {
				best, score = -d, s
			}
		}
		e.FromA, e.ToA, e.FromB, e.ToB = e.FromA+best, e.ToA+best, e.FromB+best, e.ToB+best
	}
}

// fitLines is how many blank lines are looked past for what a block starts with.
const fitLines = 100

// fit says how well lines[from:to] read as something that was added or removed at once. It
// should start where a block does, and have blank lines around it.
func fit(lines []Line, from, to int) int {
	blank := func(i int) bool { return i < 0 || i >= len(lines) || strings.TrimSpace(lines[i].Text) == "" }
	score := 0
	if blank(from - 1) {
		score += 2
	}
	for _, i := range [...]int{from, to - 1, to} {
		if blank(i) {
			score++
		}
	}
	i := from + slices.IndexFunc(lines[from:min(to, from+fitLines)], func(l Line) bool { return strings.TrimSpace(l.Text) != "" })
	if i < from {
		return score
	}
	s := lines[i].Text
	if rest := strings.TrimLeft(s, " \t"); strings.IndexByte(")]}", rest[0]) >= 0 {
		score -= 4 // the end of a block that isn't a part of it
	}
	for _, c := range s {
		switch c {
		case ' ':
			score -= 2
		case '\t':
			score -= 8
		default:
			return score
		}
	}
	return score
}
