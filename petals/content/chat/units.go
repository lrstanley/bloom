// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// A conversation is a list of units, which are the names, the parts and the ends of its
// messages. There can be a great many, so only those in sight are ever laid out or measured.
// How tall the others are is estimated from how long their texts are.
//
// What's in sight is kept as a row of a unit, and not as a row of the whole. So nothing moves
// when a unit above turns out to be taller than was thought. Only the thumb of the scrollbar
// does, a little.

const (
	// keepViews is how many parts keep what was worked out to draw them. It's more than are in
	// sight, so that scrolling back and forth doesn't work it out again.
	keepViews = 192
	// endless is more than any terminal has. In a layout without an end, there's more.
	endless = 1 << 19
)

// laid is how the conversation was laid out last.
type laid struct {
	ctx    bloom.Context // of the last layout, to measure with
	sc     style.Scope
	st     *Styles
	looks  int
	lit    bool // it's drawn focused
	w, h   int  // of the text
	full   int  // how tall it is with the find bar
	first  int  // the unit at the top, and how many of its rows are above that
	cut    int
	last   int // the unit at the bottom
	behind int // about how many rows there are below
	blank  int // and how many at the bottom are empty
}

// places returns the units that are kept. The first few are where something is, and the others
// are -1 if they're gone.
func (m *Model) places() (at [7]*int, where int) {
	return [7]*int{&m.at.unit, &m.find.from.unit, &m.laid.first, &m.laid.last, &m.cur, &m.hover, &m.copied}, 4
}

// rebuild makes the units again, after messages were removed.
func (m *Model) rebuild() {
	n := 0
	for _, e := range m.entries {
		n += len(e.parts) + 2
	}
	keep := func(u int) (*Entry, int) {
		if u < 0 || u >= len(m.units) {
			return nil, 0
		}
		return m.units[u].e, u - m.units[u].e.first
	}
	places, where := m.places()
	var was [len(places)]struct {
		e  *Entry
		at int
	}
	for i, p := range places {
		was[i].e, was[i].at = keep(*p)
	}
	m.units = slices.Grow(m.units[:0], n)
	for i, e := range m.entries {
		e.index, e.first = i, len(m.units)
		m.units = append(m.units, unit{e: e, part: nameUnit})
		for j := range e.parts {
			m.units = append(m.units, unit{e: e, part: int32(j)}) //nolint:gosec // There are far fewer.
		}
		m.units = append(m.units, unit{e: e, part: endUnit})
	}
	for i, p := range places {
		switch e := was[i].e; {
		case e != nil && e.index >= 0:
			*p = min(e.first+was[i].at, e.end())
		case i < where:
			*p = min(*p, max(len(m.units)-1, 0))
		default:
			*p = -1
		}
	}
	m.seen = min(m.seen, len(m.entries))
	m.remeasure()
	m.again()
}

// append adds a unit at the end.
func (m *Model) append(u unit) {
	m.units = append(m.units, u)
	m.tall.add(m.estimate(len(m.units) - 1))
	if s := &m.find; s.what != nil {
		s.hits.add(0)
		s.seen = append(s.seen, 0)
		m.unseen(len(m.units) - 1)
	}
}

// pushed adds a unit for the part that was added to e.
func (m *Model) pushed(e *Entry) {
	if e.index < 0 {
		return
	}
	i := len(e.parts) - 1
	if e.index != len(m.entries)-1 {
		m.insert(e, i)
		e.regroup(i)
		return
	}
	end := len(m.units) - 1
	m.units = m.units[:end]
	m.tall.cut(end)
	if s := &m.find; s.what != nil {
		s.hits.cut(end)
		s.seen = s.seen[:end]
	}
	m.append(unit{e: e, part: int32(i)}) //nolint:gosec // There are far fewer.
	m.append(unit{e: e, part: endUnit})
	e.regroup(i)
}

// insert adds the unit of part i to a message that isn't the last.
func (m *Model) insert(e *Entry, i int) {
	u := e.end() - 1
	m.units = slices.Insert(m.units, u, unit{e: e, part: int32(i)}) //nolint:gosec // There are far fewer.
	for _, after := range m.entries[e.index+1:] {
		after.first++
	}
	places, _ := m.places()
	for _, p := range places {
		if *p >= u {
			*p++
		}
	}
	clear(m.moving)
	m.tall.insert(u, m.estimate(u))
	s := &m.find
	switch {
	case s.what == nil:
	case s.left > 0: // it isn't through with all of them yet
		m.again()
	default:
		s.hits.insert(u, 0)
		s.seen = slices.Insert(s.seen, u, 0)
		for j, at := range s.changed {
			if at >= u {
				s.changed[j]++
			}
		}
		m.unseen(u)
	}
}

// remeasure has every unit measured again.
func (m *Model) remeasure() {
	m.epoch++
	m.holds = false
	clear(m.moving)
	m.tall.reset(len(m.units))
	m.tall.fill(m.estimate)
}

// changed has a unit measured again.
func (m *Model) changed(u int) {
	if u >= 0 && u < len(m.units) {
		m.units[u].epoch = 0
	}
}

// estimate returns about how many rows a unit has, without reading its text.
func (m *Model) estimate(u int) int {
	l := &m.laid
	if l.st == nil {
		return 1
	}
	x := &m.units[u]
	switch x.part {
	case nameUnit:
		return m.nameRows(u)
	case endUnit:
		return m.endRows(u)
	}
	p := x.of()
	if x.e.hides(int(x.part)) {
		return 0
	}
	n := m.gap(u)
	w := m.room(x.e, l.w)
	switch p.kind {
	case textPart:
		return n + p.size.rows(w)
	case reasoningPart:
		return n + 1 + m.estimateText(p, m.reasoning(p), w)
	case toolPart:
		d := m.detail(p)
		n += 1 + m.estimateText(p, d, w)
		if len(p.tool.Diff) > 0 && m.diffs(p) >= Preview {
			n += m.opts.DiffLines
		}
		return n
	case imagePart:
		return n + max(m.opts.PictureLines, 1)
	case noticePart, widgetPart:
	}
	return n + 1
}

func (m *Model) estimateText(p *part, d Detail, w int) int {
	switch {
	case d < Preview || p.size.lines == 0:
		return 0
	case d == Preview:
		return min(p.size.rows(w), m.opts.Lines+1)
	}
	return p.size.rows(w)
}

// rows returns how many rows a unit has now. It measures the unit if that has to be done.
func (m *Model) rows(u int) int {
	n := m.measured(u)
	if t := m.turning(u); t != nil {
		n = t.rows(n, m.laid.st.Open, m.now())
	}
	m.tall.set(u, n)
	return n
}

// turn is a unit on its way from one height to another.
type turn struct {
	*roll

	// was are the rows that it had, which still show as they get fewer.
	was []seg
	// What unfolds together does so as one, from top to bottom. over is how many of the rows
	// are in the units over this one, and own in this one.
	group     bool
	over, own int
}

// roll is where what unfolds or folds together is, and how many rows it will have.
type roll struct {
	redraw.Glide

	to int
}

// rows returns how many rows the unit has now, if it will have n.
func (t *turn) rows(n int, tr style.Transition, now time.Time) int {
	if !t.group {
		return int(t.At(float64(n), tr, now) + 0.5)
	}
	return min(max(int(t.At(float64(t.to), tr, now)+0.5)-t.over, 0), t.own)
}

// turning returns how unit u unfolds or folds, or nil if it doesn't.
func (m *Model) turning(u int) *turn {
	t := m.moving[u]
	if t != nil && !t.Moving(m.now()) {
		delete(m.moving, u)
		return nil
	}
	return t
}

// segsOf returns what's in unit u, which has n rows once it doesn't unfold or fold anymore, and
// how many rows that takes now.
func (m *Model) segsOf(u, n int) (segs []seg, rows int) {
	v := m.viewOf(m.units[u].of())
	t := m.turning(u)
	if t == nil || t.was == nil {
		return v.segs, n
	}
	was := int(m.units[u].gap)
	for i := range t.was {
		if t.was[i].kind == diffSeg && v.diff == nil {
			return v.segs, n // it has another one by now
		}
		was += t.was[i].rows
	}
	if was <= n {
		return v.segs, n
	}
	return t.was, was
}

// measured is rows for a unit that doesn't unfold or fold anymore.
func (m *Model) measured(u int) int {
	x := &m.units[u]
	switch x.part {
	case nameUnit:
		return m.nameRows(u)
	case endUnit:
		return m.endRows(u)
	}
	if x.e.hides(int(x.part)) {
		return 0
	}
	p := x.of()
	gap := m.gap(u)
	v := m.viewOf(p)
	if x.epoch != m.epoch || x.rev != p.rev || int(x.gap) != gap || v.segs == nil || v.waits || p.kind == widgetPart {
		x.epoch, x.rev, x.gap = m.epoch, p.rev, int8(gap) //nolint:gosec // It's a few lines.
		m.measure(x.e, int(x.part), v)
	}
	return gap + v.rows
}

// hides reports whether nothing of part i shows.
func (e *Entry) hides(i int) bool {
	p, m := e.parts[i], e.m
	switch p.kind {
	case textPart:
		return p.text == "" || !p.tail && p.size.lines == p.size.bytes+1 // it's only newlines
	case reasoningPart:
		return m.reasoning(p) == Hidden
	case toolPart:
		if m.detail(p) == Hidden {
			return true
		}
		first, n := e.group(i)
		return n > 1 && first != i && !m.unfolded(e.parts[first])
	case imagePart, noticePart, widgetPart:
	}
	return false
}

// gap returns how many empty rows there are over a part. It goes by the options and not by
// what's unfolded, so that nothing moves away from the pointer when something is.
func (m *Model) gap(u int) int {
	x := &m.units[u]
	for i := int(x.part) - 1; i >= 0; i-- {
		if x.e.hides(i) {
			continue
		}
		if a, b := x.e.parts[i], x.of(); a.folds() && b.folds() && !m.roomy(a) && !m.roomy(b) {
			return 0
		}
		return m.laid.st.PartGap
	}
	return 0
}

// folds reports whether the part is a line that what's under it can be folded in.
func (p *part) folds() bool { return p.kind == toolPart || p.kind == reasoningPart }

// roomy reports whether a part that folds has something under its line by default, or will
// have once it came back.
func (m *Model) roomy(p *part) bool {
	switch {
	case m.all:
		return true
	case p.kind == reasoningPart:
		return m.opts.Reasoning == Full
	case m.opts.Diffs >= Preview && (p.tool.Kind == Edit || len(p.tool.Diff) > 0):
		return true
	case !m.returns(p):
		return len(p.tool.Images) > 0 && m.opts.detail(p.tool) >= Preview
	}
	return m.opts.detail(p.tool) >= Preview
}

// detail returns how much shows of a call.
func (m *Model) detail(p *part) Detail { return m.folded(p, m.opts.detail(p.tool)) }

// diffs returns how much shows of what a call changed.
func (m *Model) diffs(p *part) Detail { return m.folded(p, m.opts.Diffs) }

// reasoning returns how much shows of a thought.
func (m *Model) reasoning(p *part) Detail {
	d := m.opts.Reasoning
	if d == Preview && !p.tail {
		d = Brief
	}
	return m.folded(p, d)
}

// folded returns how much shows of something in p that has d by the options, with what the
// user did to p.
func (m *Model) folded(p *part, d Detail) Detail {
	switch {
	case d == Hidden:
	case p.fold == opened, p.fold == unset && m.all:
		return Full
	case p.fold == closed:
		return Brief
	}
	return d
}

// viewOf returns what it takes to draw p. Making it can push out that of another part.
func (m *Model) viewOf(p *part) *view {
	if p.view == nil {
		p.view = &view{}
		m.kept = append(m.kept, p)
	}
	p.view.used = m.frame
	return p.view
}

// forget drops what it takes to draw all parts but the n that were drawn last.
func (m *Model) forget(n int) {
	if len(m.kept) <= n {
		return
	}
	slices.SortFunc(m.kept, func(a, b *part) int { return int(b.view.used) - int(a.view.used) }) //nolint:gosec // Frames are close.
	for n < len(m.kept) && m.kept[n].view.used == m.frame && n > 0 {
		n++ // it's in sight
	}
	for _, p := range m.kept[n:] {
		p.view = nil
	}
	clear(m.kept[n:])
	m.kept = m.kept[:n]
}

// settle finds what's in sight when h rows are.
//
// The row at the top stays there for as long as it can. If what's below it gets shorter, the
// rows at the bottom are empty until something fills them, for example once a thought is over
// and only its line is left. Otherwise all that's in sight would go down, and up again with
// the next text.
func (m *Model) settle(h int) {
	l, n := &m.laid, len(m.units)
	if n == 0 {
		l.first, l.cut, l.last, l.behind, l.blank = 0, 0, 0, 0, 0
		return
	}
	if m.holds || !m.follow {
		u := min(m.at.unit, n-1)
		// Once a unit is shorter than it was, its row may be gone.
		row := min(m.at.row, max(m.rows(u)-1, 0))
		at, i := -row, u
		for ; i < n && at < h; i++ {
			at += m.rows(i)
			l.last = i
		}
		for i < n && at == h && m.rows(i) == 0 {
			i++ // such as the end of the last message, which has nothing in it
		}
		fits := i == n && at <= h
		// Something that folds can be too tall still, and fit once it has.
		soon := !fits && m.holds && len(m.moving) > 0 && m.ends()
		if fits && m.holds || !fits && !m.follow || soon {
			l.first, l.cut, l.behind, l.blank = u, row, max(m.tall.total()-m.tall.above(l.last+1)+at-h, 0), max(h-at, 0)
			m.follow = m.follow || fits && len(m.moving) == 0 && !m.find.shown && m.find.at.e == nil
			return
		}
	}
	// The end is in sight, so what's there fills the rows from the bottom.
	m.follow = true
	at, u := 0, n
	for u > 0 && at < h {
		u--
		at += m.rows(u)
	}
	l.first, l.cut, l.last, l.behind, l.blank = u, max(at-h, 0), n-1, 0, max(h-at, 0)
	m.at, m.holds = place{l.first, l.cut}, true
}

// Scroll scrolls by rows, down or for a negative number up, and reports whether that changed
// anything. Once it's at the end, what's added to the conversation stays in sight.
func (m *Model) Scroll(rows int) bool {
	l := &m.laid
	if l.st == nil || len(m.units) == 0 || rows == 0 || rows > 0 && m.follow {
		return false
	}
	u, row := l.first, l.cut+rows
	for row < 0 && u > 0 {
		u--
		row += m.rows(u)
	}
	row = max(row, 0)
	for u < len(m.units)-1 && row >= m.rows(u) {
		row -= m.rows(u)
		u++
	}
	return m.goTo(place{u, row})
}

// goTo puts a row at the top, and reports whether another one was.
func (m *Model) goTo(at place) bool {
	l, was := &m.laid, place{m.laid.first, m.laid.cut}
	followed := m.follow
	// Rows at the bottom that are empty get fewer as it scrolls up.
	m.holds = followed && m.holds && (at.unit < l.first || at.unit == l.first && at.row < l.cut)
	if l.st == nil {
		m.at, m.follow, m.seen = at, false, len(m.entries) // for the first layout
		return true
	}
	m.at, m.follow = at, false
	m.follow = m.ends()
	m.holds = m.holds || !m.follow
	if followed && !m.follow {
		m.seen = len(m.entries)
	}
	m.settle(l.h)
	return was != place{l.first, l.cut}
}

// ends reports whether the end is in sight from where the conversation is, once everything
// has unfolded.
func (m *Model) ends() bool {
	at := 0
	if u := m.at.unit; u < len(m.units) {
		at = -min(m.at.row, max(m.measured(u)-1, 0)) // as in [Model.settle]
	}
	for u := m.at.unit; u < len(m.units); u++ {
		if at += m.measured(u); at > m.laid.h {
			return false
		}
	}
	return true
}

// stay keeps what's at the top there while something below it changes, also once it's longer
// than what's in sight. Otherwise a conversation at its end would move up what the user clicked
// on.
func (m *Model) stay() {
	if l := &m.laid; l.st != nil && m.follow {
		m.at, m.follow, m.holds = place{l.first, l.cut}, false, true
		m.seen = len(m.entries)
	}
}

// Page scrolls by so many times what's in sight, such as 1, or -0.5 for up by half of it.
func (m *Model) Page(n float64) bool {
	rows := int(n * float64(max(m.laid.h-1, 1)))
	if rows == 0 {
		rows = 1
		if n < 0 {
			rows = -1
		}
	}
	return m.Scroll(rows)
}

// ScrollToTop goes to the first message.
func (m *Model) ScrollToTop() { m.goTo(place{}) }

// ScrollToEnd goes to the end, and stays there as more is added.
func (m *Model) ScrollToEnd() {
	m.follow, m.holds, m.seen = true, false, len(m.entries)
	if m.laid.st != nil {
		m.settle(m.laid.h)
	}
}

// ScrollTo goes to message i.
func (m *Model) ScrollTo(i int) {
	if i >= 0 && i < len(m.entries) {
		m.goTo(place{m.entries[i].first, 0})
	}
}

// AtEnd reports whether the end is in sight. More that's added then stays in sight too.
func (m *Model) AtEnd() bool { return m.follow }

// Unseen returns how many messages were added since the end went out of sight.
func (m *Model) Unseen() int {
	if m.follow {
		return 0
	}
	return len(m.entries) - m.seen
}

// show scrolls so that the first rows of a unit are in sight. A message above goes to the top,
// and anything else a third down.
func (m *Model) show(u int) {
	l := &m.laid
	lead := l.h / 3
	if u <= l.first && m.isMessage(u) {
		lead = 0
	}
	m.bring(u, 0, min(m.rows(u), max(l.h/2, 1)), lead)
}

// bring scrolls so that n rows of a unit from one on are in sight. If they aren't yet, lead
// rows go above them.
func (m *Model) bring(u, row, n, lead int) {
	l := &m.laid
	if u > l.first || u == l.first && row >= l.cut {
		at := row - l.cut
		for i := l.first; i < u && at < l.h; i++ {
			at += m.rows(i)
		}
		// The button that goes to the end can be on the last row.
		if (at+n < l.h || at+n == l.h && m.ends()) && (at > 0 || m.pin() == nil) {
			if !m.follow {
				m.at = place{l.first, l.cut} // and not where it was before something got shorter
			}
			return
		}
	}
	to := place{u, row - lead}
	for to.row < 0 && to.unit > 0 {
		to.unit--
		to.row += m.rows(to.unit)
	}
	m.goTo(place{to.unit, max(to.row, 0)})
}

// fastFrame, textFrame and slowFrame are how often what moves is drawn: what slides, text, and
// how long something has taken.
const (
	fastFrame = time.Second / 60
	textFrame = time.Second / 30
	slowFrame = time.Second
	// revealIn is about how long text takes to show after it came in. It evens out text that
	// comes in bursts.
	revealIn = 160 * time.Millisecond
)

// ticks are the messages that have the conversation drawn again.
type ticks struct {
	n    int
	due  time.Time // when the one that was asked for comes, or zero
	last time.Time
}

// tickMsg is tick n of a conversation.
type tickMsg struct {
	m *Model
	n int
}

// motion returns how much can move.
func (m *Model) motion() anim.MotionLevel {
	level := anim.Motion()
	if t := m.laid.sc.Theme(); t != nil {
		level = max(level, t.MotionLevel())
	}
	return level
}

// smooth reports whether text shows a little after it came in.
func (m *Model) smooth() bool { return m.opts.Effects > Still && m.motion() == anim.Full }

// turns reports whether spinners do. They stay in place, so less motion has them too.
func (m *Model) turns() bool { return m.opts.Effects > Still && m.motion() != anim.Off }

// pace returns how soon something looks different, or 0 if nothing does by itself.
func (m *Model) pace(now time.Time) time.Duration {
	for u, g := range m.moving {
		if g.Moving(now) {
			return fastFrame
		}
		delete(m.moving, u)
	}
	switch {
	case m.comes(now):
		return fastFrame
	case len(m.late) > 0:
		return textFrame
	case m.open == 0 && len(m.live) == 0:
		return 0
	case m.turns() && m.laid.st != nil && m.goesOn():
		if m.opts.Effects == Lively && m.motion() == anim.Full {
			return textFrame
		}
		return max(m.laid.st.Spin.Every, textFrame)
	}
	// For how long it's been. What goes on can also have come in sight since, such as when the
	// terminal got larger.
	return slowFrame
}

// goesOn reports whether anything that's in sight is still going on.
func (m *Model) goesOn() bool {
	l := &m.laid
	for u := l.first; !m.follow && u <= min(l.last, len(m.units)-1); u++ {
		x := &m.units[u]
		if p := x.of(); p != nil && p.tail || x.part == endUnit && x.e.open {
			return true
		}
	}
	return m.follow
}

// Tick returns the command that has the conversation drawn again once something in it has
// moved, and that goes on with a search, or nil if there's neither. [Model.Update] does so too,
// so it's only needed if messages are added after that, or outside of the program's Update.
func (m *Model) Tick() tea.Cmd { return tea.Batch(m.probe(), m.redraw()) }

// redraw returns the command that has what moves drawn again.
func (m *Model) redraw() tea.Cmd {
	now := m.now()
	d := m.pace(now)
	if d == 0 {
		return nil
	}
	if due := m.tick.due; !now.Add(d).Before(due) && now.Before(due.Add(time.Second)) {
		return nil // one is on its way
	}
	m.tick.n++
	m.tick.due = now.Add(d)
	msg := tickMsg{m, m.tick.n}
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// ticked moves on what moves.
func (m *Model) ticked() {
	now := m.now()
	d := min(now.Sub(m.tick.last), 2*textFrame)
	m.tick.due, m.tick.last = time.Time{}, now
	m.late = slices.DeleteFunc(m.late, func(p *part) bool {
		p.late -= min(max(int(int64(p.late)*int64(d)/int64(revealIn)), 2), p.late)
		p.rev++
		return p.late == 0
	})
}

// wrote has text that was added to p show in a moment.
func (m *Model) wrote(p *part, text string) {
	if !m.smooth() || m.laid.st == nil || !m.follow && m.at.unit > 0 {
		return
	}
	if p.late == 0 {
		m.late = append(m.late, p)
	}
	p.late += len(text)
}

// reveal shows all text at once.
func (m *Model) reveal() {
	for _, p := range m.late {
		p.late = 0
		p.rev++
	}
	m.late = m.late[:0]
}

// glides reports whether unit u is in sight, and has to get taller or shorter bit by bit.
func (m *Model) glides(u int) bool {
	l := &m.laid
	return l.st != nil && m.opts.Effects > Still && l.st.Open.Move && l.st.Open.Enabled() && u >= l.first && u <= l.last
}

// glideFrom has a unit go from as many rows as it has to as many as it's about to have.
func (m *Model) glideFrom(u int) {
	if !m.glides(u) {
		return
	}
	t := &turn{roll: &roll{}, was: m.had(u)}
	t.Start(float64(m.tall.rows[u]), m.laid.st.Open, m.now())
	m.moving[u] = t
}

// had returns what's in a unit as it was last measured.
func (m *Model) had(u int) []seg {
	if p := m.units[u].of(); p != nil && p.view != nil {
		return slices.Clone(p.view.segs)
	}
	return nil
}

// glideGroup runs fn, which shows n units from u on or hides them, and has them unfold or fold
// as one.
func (m *Model) glideGroup(u, n int, closes bool, fn func()) {
	if !m.glides(u) {
		fn()
		return
	}
	r, turns, now := &roll{}, make([]turn, n), 0
	for i := range turns {
		t := &turns[i]
		t.roll, t.group = r, true
		if now += int(m.tall.rows[u+i]); closes {
			t.was, t.own = m.had(u+i), m.measured(u+i)
		}
	}
	fn()
	over := 0
	for i := range turns {
		t := &turns[i]
		rows := m.measured(u + i)
		r.to += rows
		if !closes {
			t.own = rows
		}
		t.over = over
		over += t.own
		m.moving[u+i] = t
	}
	r.Start(float64(now), m.laid.st.Open, m.now())
}
