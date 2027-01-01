// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"math"
	"slices"
	"sort"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/findbar"
	tea "charm.land/bubbletea/v2"
)

// A search counts the matches in each part, and keeps only how many there are. That's enough
// to go from one to the next, and to say which of all of them one is. Where in its part a match
// is only matters for the current one, and is worked out again for it. What's marked is found
// as it's drawn, so that's only in the lines in sight.
//
// The counting is done apart from the program's loop, some parts at a time, from what's in
// sight on. So the first match is gone to before all of them are known.

const (
	// firstBatch is how many bytes are looked through before the first match can be gone to,
	// and nextBatch how many at a time after that. batchParts is how many parts at most.
	firstBatch = 1 << 20
	nextBatch  = 8 << 20
	batchParts = 1 << 14
	// lostAfter is when a batch is taken to be lost, such as when the program didn't run the
	// command for it.
	lostAfter = 5 * time.Second
	// stale is what's in place of a part's revision once it has to be looked through again.
	stale = math.MaxUint32
)

// finder is the search, and its bar.
type finder struct {
	keys  key.Keys[code.FindKeyMap]
	field *input.Text
	q     code.Query
	err   error
	shown bool  // the bar is there
	typed bool  // and keys go to it
	from  place // what was at the top when it began

	what *finding // or nil
	hits heights  // how many matches each unit has
	// seen is the revision of the part, counted from 1, that hits is right for, by unit.
	seen []uint32
	// The first span units are looked through from began on and around the end. It's next's
	// turn, and there are left to go. Those that changed since are in changed.
	next, left, span, began int
	changed                 []int
	sent                    time.Time // when the batch was sent that's on its way, or zero

	at    hit  // the current match
	seeks bool // goes to the first match, once there is one
	peeks []peek

	spot    spot // where the current one is, and what that was worked out for
	spotFor spotKey
	// shows is a text as it shows, and what it's of. Going to the next match in a long one
	// with colors would otherwise take them out again.
	shows    string
	showsFor spotKey
}

// hit is match k of a part.
type hit struct {
	e    *Entry // or nil for none
	i, k int
}

// peek is a part that was unfolded to show a match, and what was done to it before.
type peek struct {
	e           *Entry
	i           int
	fold, group fold
}

type spotKey struct {
	what *finding
	p    *part
	rev  uint32
	k    int
}

// foundMsg is what was found in some parts.
type foundMsg struct {
	m    *Model
	what *finding
	jobs []job
}

func (m *Model) newFinder() finder {
	return finder{
		keys: key.NewKeys(code.DefaultFindKeyMap()),
		field: findbar.NewField("find").OnChange(func(msg input.ChangeMsg) tea.Cmd {
			m.find.q.Text = msg.Value
			m.search()
			return m.Tick()
		}),
	}
}

// OpenFind opens the find bar under the conversation, with the last query, and puts the typing
// there. The / key does the same.
//
// As with everything else that changes the conversation, give [Model.Update] the message that
// it was for after that. The command it returns is what looks for the matches.
func (m *Model) OpenFind() *Model {
	s := &m.find
	s.from = m.here()
	m.stay() // what's being written would otherwise move what's read
	s.shown, s.typed = true, true
	s.field.SetValue(s.q.Text)
	m.Focus()
	s.field.Editor().SelectAll() // so that typing starts over
	m.search()
	return m
}

// CloseFind closes the find bar and ends the search.
func (m *Model) CloseFind() *Model {
	s := &m.find
	s.shown, s.typed = false, false
	m.focusFind()
	m.unpeek()
	s.peeks = nil // what's still in sight stays as it is
	m.drop()
	return m
}

// drop ends the search.
func (m *Model) drop() {
	s := &m.find
	if s.what != nil {
		s.what.over.Store(true)
	}
	s.what, s.at, s.seeks, s.changed, s.left = nil, hit{}, false, nil, 0
	s.shows, s.showsFor = "", spotKey{}
}

// FindOpen reports whether the find bar is shown. After enter, it's still shown, but the keys
// go to the conversation again.
func (m *Model) FindOpen() bool { return m.find.shown }

// Finding reports whether what's typed goes to the find bar.
func (m *Model) Finding() bool { return m.find.typed }

// Query returns what was last looked for.
func (m *Model) Query() code.Query { return m.find.q }

// Find looks for q, and goes to the first match in or below what's in sight, as if it was typed
// in the find bar. It returns an error if q is a regular expression that isn't valid. See
// [Model.OpenFind] for what it takes to run.
//
// It finds what's said, thought, called and changed, and what came back from tools, also where
// that's folded. It doesn't find what the options hide, or what's in a [Widget]. A match is
// within a line, or within a paragraph of Markdown.
func (m *Model) Find(q code.Query) error {
	s := &m.find
	s.q, s.from = q, m.here()
	s.field.SetValue(q.Text)
	m.search()
	return s.err
}

// Matches returns the number of the current match, counted from 1, or 0 if there's none, and
// how many there are. They get more until all of the conversation was looked through.
func (m *Model) Matches() (at, total int) {
	s := &m.find
	if s.what == nil {
		return 0, 0
	}
	if u, ok := m.unitOf(s.at); ok {
		at = s.hits.above(u) + s.at.k + 1
	}
	return at, s.hits.total()
}

// NextMatch goes to the next match, around the end of the conversation, and reports whether
// there is one. What it's in is unfolded while it's the current one.
func (m *Model) NextMatch() bool { return m.stepMatch(1) }

// PrevMatch goes to the match before, around the start of the conversation, and reports
// whether there is one.
func (m *Model) PrevMatch() bool { return m.stepMatch(-1) }

// FindKeyMap sets the keys of the find bar. Those for replacing do nothing.
func (m *Model) FindKeyMap(km code.FindKeyMap) *Model { m.find.keys.Set(km); return m }

// here returns what's at the top.
func (m *Model) here() place {
	if m.laid.st == nil {
		return m.at
	}
	return place{m.laid.first, m.laid.cut}
}

// focusFind has the field take the keys while it's typed in.
func (m *Model) focusFind() {
	if m.find.typed && (m.focus != nil || m.focused) {
		m.find.field.Focus()
	} else {
		m.find.field.Blur()
	}
}

// unitOf returns the unit that a match is in, if it's still there.
func (m *Model) unitOf(h hit) (int, bool) {
	if h.e == nil || h.e.index < 0 {
		return 0, false
	}
	return h.e.first + 1 + h.i, true
}

// hitAt returns match n of all of them.
func (m *Model) hitAt(n int) hit {
	u, k := m.find.hits.at(n)
	return hit{m.units[u].e, int(m.units[u].part), k}
}

// search begins to look for the query, and goes to the first match once it's found.
func (m *Model) search() {
	s := &m.find
	was := s.what
	what, err := newFinding(s.q)
	m.drop()
	if s.err = err; what == nil {
		if was != nil {
			m.goTo(s.from)
		}
		return
	}
	// Where there was no match, there's none of a longer text either.
	narrower := was != nil && len(s.seen) == len(m.units) && what.within(was)
	for u := range s.seen {
		if narrower && s.hits.rows[u] > 0 {
			s.seen[u] = 0
		}
	}
	s.what, s.seeks = what, true
	m.sweep(narrower)
}

// again looks through everything again, after the conversation was changed as a whole.
func (m *Model) again() {
	s := &m.find
	if s.what == nil {
		return
	}
	s.what.over.Store(true)
	s.what, _ = newFinding(s.q) // it's the same
	if s.at.e != nil && s.at.e.index < 0 {
		s.at = hit{}
	}
	m.sweep(false)
}

// sweep has every unit looked through, or with keep only those that aren't seen.
func (m *Model) sweep(keep bool) {
	s, n := &m.find, len(m.units)
	if !keep {
		s.seen = append(s.seen[:0], make([]uint32, n)...)
	}
	s.hits.reset(n)
	s.next, s.left, s.span = min(max(s.from.unit, 0), max(n-1, 0)), n, n
	s.began, s.changed, s.sent = s.next, s.changed[:0], time.Time{}
}

// done reports whether everything was looked through.
func (s *finder) done() bool { return s.left == 0 && len(s.changed) == 0 && s.sent.IsZero() }

// unseen has a part looked through again, since it changed.
func (m *Model) unseen(u int) {
	if s := &m.find; s.what != nil && u >= 0 && u < len(s.seen) && s.seen[u] != stale {
		s.seen[u] = stale
		s.changed = append(s.changed, u)
	}
}

// probe returns the command that looks through some more parts, or nil if there are none, or if
// it's busy with some.
func (m *Model) probe() tea.Cmd {
	s := &m.find
	now := m.now()
	if s.what == nil || !s.sent.IsZero() && now.Sub(s.sent) < lostAfter && s.sent.Sub(now) < lostAfter {
		return nil
	}
	if !s.sent.IsZero() {
		m.sweep(false) // what was on its way is lost
	}
	var (
		jobs  []job
		size  int
		limit = nextBatch
		prose [3]Finder // of each role
	)
	if s.left == s.span {
		limit = firstBatch
	}
	take := func(u int) {
		j, ok := m.job(u, &prose)
		if !ok {
			s.hits.set(u, 0)
			s.seen[u] = 0 // there can be something later
			return
		}
		if s.seen[u] != j.rev+1 {
			s.seen[u] = 0
			jobs = append(jobs, j)
			size += j.size()
		}
	}
	for _, u := range s.changed {
		take(u)
	}
	s.changed = s.changed[:0]
	for ; s.left > 0 && size < limit && len(jobs) < batchParts; s.left-- {
		take(s.next)
		s.next = (s.next + 1) % s.span
	}
	if len(jobs) == 0 {
		m.sought()
		return nil
	}
	s.sent = now
	what := s.what
	return func() tea.Msg {
		what.scan(jobs)
		return foundMsg{m, what, jobs}
	}
}

// took takes what was found in a batch.
func (m *Model) took(msg foundMsg) {
	s := &m.find
	if msg.what != s.what {
		return // it's for an older query
	}
	s.sent = time.Time{}
	for i := range msg.jobs {
		j := &msg.jobs[i]
		u, ok := m.unitOf(hit{e: j.e, i: j.i})
		if !ok {
			continue
		}
		s.hits.set(u, j.n)
		if s.seen[u] != stale {
			s.seen[u] = j.rev + 1
		}
	}
	m.sought()
}

// sought goes to the first match, if that's still to be done and there is one by now.
func (m *Model) sought() {
	s := &m.find
	if u, ok := m.unitOf(s.at); ok && s.at.k >= int(s.hits.rows[u]) && s.seen[u] == m.units[u].of().rev+1 {
		s.at = hit{} // the text that it was in changed
	}
	if !s.seeks || m.laid.st == nil || len(m.units) == 0 {
		return
	}
	if h, ok := m.firstHit(); ok {
		s.seeks = false
		m.toHit(h)
	} else if s.left == 0 && s.sent.IsZero() {
		s.seeks = false
		m.goTo(s.from)
	}
}

// firstHit returns the first match from where the search began, if it's known which that is.
func (m *Model) firstHit() (hit, bool) {
	s := &m.find
	from := min(max(s.from.unit, 0), len(m.units)-1)
	before, total := s.hits.above(from), s.hits.total()
	if n := int(s.hits.rows[from]); n > 0 && s.from.row > 0 {
		// Those above what was in sight come last.
		all := make([]spot, 0, n)
		m.spots(hit{e: m.units[from].e, i: int(m.units[from].part)}, func(sp spot) bool {
			all = append(all, sp)
			return len(all) < n
		})
		below := func(sp spot) bool {
			row, _ := m.rowOfSpot(from, sp)
			return row >= s.from.row
		}
		// There can be a great many in a text, and their rows are in order. In a diff they
		// aren't, if it has both texts side by side.
		rest := slices.IndexFunc(all, func(sp spot) bool { return sp.in != inArg && sp.in != inDiff })
		if rest < 0 {
			rest = len(all)
		}
		k := slices.IndexFunc(all[:rest], below)
		if k < 0 {
			k = rest + sort.Search(len(all)-rest, func(i int) bool { return below(all[rest+i]) })
		}
		before += k
	}
	if total == 0 {
		return hit{}, false
	}
	if before >= total {
		return m.hitAt(0), s.left == 0 // it's around the end, unless there are more by then
	}
	// There can be one before it, if that's still to be looked through.
	u, _ := s.hits.at(before)
	return m.hitAt(before), s.left == 0 || u < s.span && (u-s.began+s.span)%s.span < s.span-s.left
}

// stepMatch goes to the match after the current one, or for a by of -1 to the one before.
func (m *Model) stepMatch(by int) bool {
	s := &m.find
	if s.what == nil || m.laid.st == nil {
		return false
	}
	at, total := m.Matches()
	if total == 0 {
		s.seeks = s.seeks || !s.done()
		return false
	}
	s.seeks = false
	if at > 0 {
		m.toHit(m.hitAt((at - 1 + by + total) % total))
		return true
	}
	s.from = m.here()
	h, _ := m.firstHit()
	if by < 0 {
		u, _ := m.unitOf(h)
		h = m.hitAt((s.hits.above(u) + h.k + total - 1) % total)
	}
	m.toHit(h)
	return true
}

// toHit makes h the current match, unfolds what it's in, and scrolls to it.
func (m *Model) toHit(h hit) {
	m.find.at = h
	u, ok := m.unitOf(h)
	if !ok {
		return
	}
	m.stay() // what unfolds would otherwise push up what's over it
	row := m.bare(u, h)
	m.bring(u, row, 1, m.laid.h/3)
	m.follow, m.holds = false, true // it stays in sight, whatever is written
	m.unpeek()
}

// bare unfolds what hides a match, and returns the row that it's on.
func (m *Model) bare(u int, h hit) int {
	e, i := h.e, h.i
	p := e.parts[i]
	if row, ok := m.rowOfSpot(u, m.spotOf(h)); ok {
		return row
	}
	if first, n := e.group(i); n > 1 && !m.unfolded(e.parts[first]) {
		m.peek(e, first)
		e.parts[first].group = opened
		for j := range n {
			m.changed(e.first + 1 + first + j)
			delete(m.moving, e.first+1+first+j)
		}
		if row, ok := m.rowOfSpot(u, m.spotOf(h)); ok {
			return row
		}
	}
	if p.folds() && p.fold != opened {
		m.peek(e, i)
		p.fold = opened
		m.changed(u)
		delete(m.moving, u)
	}
	row, _ := m.rowOfSpot(u, m.spotOf(h))
	return row
}

// peek notes what part i was like before it's unfolded.
func (m *Model) peek(e *Entry, i int) {
	s := &m.find
	if !slices.ContainsFunc(s.peeks, func(p peek) bool { return p.e == e && p.i == i }) {
		s.peeks = append(s.peeks, peek{e, i, e.parts[i].fold, e.parts[i].group})
	}
}

// unpeek folds what was unfolded for a match again, once it's out of sight.
func (m *Model) unpeek() {
	s, l := &m.find, &m.laid
	s.peeks = slices.DeleteFunc(s.peeks, func(k peek) bool {
		if k.e.index < 0 {
			return true
		}
		p, u := k.e.parts[k.i], k.e.first+1+k.i
		n := 1
		if first, all := k.e.group(k.i); first == k.i {
			n = all
		}
		if at, ok := m.unitOf(s.at); u <= l.last && u+n > l.first || ok && at >= u && at < u+n {
			return false
		}
		// The user can have folded it since.
		if p.fold == opened {
			p.fold = k.fold
		}
		if p.group == opened {
			p.group = k.group
		}
		for v := u; v < u+n; v++ {
			m.changed(v)
			m.tall.set(v, m.estimate(v))
		}
		return true
	})
}

// findHandlers returns the keys of the bar, which go before those of its field.
func (m *Model) findHandlers() []key.Handler {
	s := &m.find
	km := s.keys.Get()
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return m.Tick() })
	}
	option := func(b key.Binding, set *bool) key.Handler {
		return do(b, func() { *set = !*set; m.search() })
	}
	return []key.Handler{
		do(km.Next, func() { m.NextMatch() }),
		do(km.Prev, func() { m.PrevMatch() }),
		do(km.Done, func() {
			s.typed = false
			m.focusFind()
			if s.q.Text == "" {
				m.CloseFind()
			}
		}),
		option(km.Case, &s.q.Case),
		option(km.Word, &s.q.Word),
		option(km.Regexp, &s.q.Regexp),
		do(km.Close, func() { m.CloseFind() }),
	}
}

func (m *Model) findBar() bloom.Child {
	s, st := &m.find, m.laid.st
	s.field.Intercept(m.findHandlers()...)
	at, n := m.Matches()
	busy := s.what != nil && (s.left > 0 || !s.sent.IsZero() && s.seeks)
	if busy {
		at = 0 // there can be more before it
	}
	bar := findbar.Bar{
		ID: m.id, Field: s.field,
		OnField: func() { s.typed = true; m.focusFind() },
		Look: findbar.Look{
			Sign: st.FindSign, Label: st.FindLabel, Option: st.FindOption, OptionOn: st.FindOptionOn,
			Count: st.FindCount, Error: st.FindError,
		},
		Err: s.err, At: at, Total: n, Busy: busy,
		Case: &s.q.Case, Word: &s.q.Word, Regexp: &s.q.Regexp,
		Changed: func() tea.Cmd { m.search(); return m.Tick() },
		Move: func(next bool) tea.Cmd {
			if next {
				m.NextMatch()
			} else {
				m.PrevMatch()
			}
			return m.Tick()
		},
		Close: func() { m.CloseFind() },
	}
	return bloom.Box(st.Find, bar.Row())
}
