// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"strconv"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// FollowMode is the end of the rows that new rows are added at, for
// [Model.Follow].
type FollowMode uint8

const (
	// FollowNone doesn't follow new rows.
	FollowNone FollowMode = iota
	// FollowEnd follows rows that are added after the last one, as in a log.
	FollowEnd
	// FollowStart follows rows that are added before the first one, as in a feed
	// with the newest first.
	FollowStart
)

var followModeNames = [...]string{"none", "end", "start"}

// String returns the mode's name, such as "end".
func (m FollowMode) String() string {
	if int(m) < len(followModeNames) {
		return followModeNames[m]
	}
	return "follow(" + strconv.Itoa(int(m)) + ")"
}

// tail is the state of [Model.Follow].
type tail struct {
	mode FollowMode
	// on is whether the newest row is kept in sight, or while following is paused,
	// whether it will be again afterwards. Each frame says so anew, by where it
	// showed the rows, unless something else has decided it since, such as a
	// scroll. That holds until the rows are next laid out, which is while the
	// model's drawn is unset.
	on bool
	// from is the last frame that on was taken from, or that was on screen when
	// the rows were laid out after something else decided it. due is set while a
	// layout has to scroll to the newest row, which is until it's on screen, and
	// edge is whether the current layout does.
	from      *bloom.Frame
	due, edge bool
	paused    bool // set by [Model.PauseFollow]

	// built is the rows that the last layout built. marks is those that the
	// frame on screen shows, by key, as how far each is from the row at the top.
	// top is where the row at the top is now, which is below 0 if it's gone.
	built []builtRow
	marks map[string]int
	top   int
	// first is the row that will be at the top once the rows are laid out. room
	// is how many lines fit, or 0 before the first frame, and covered is how
	// many of those are beneath headings (see [Model.Sticky]).
	first, room, covered int

	// key is the key of the newest row when the rows were last given, or "" if
	// that isn't known, such as after Follow was set while paused, and at is
	// where it was. past is how many rows were past it, which are its parents or
	// rows that the cursor can't rest on. added is how many rows have been added
	// since following stopped.
	key      string
	at, past int
	added    int
}

// builtRow is a row that was laid out, and the key of its item.
type builtRow struct {
	at  int
	key string
}

// built notes that row j, with key k, was laid out.
func (m *Model) built(j int, k string) {
	if m.tail.mode != FollowNone {
		m.tail.built = append(m.tail.built, builtRow{j, k})
	}
}

// Follow keeps the newest row in sight as [Model.SetSource] adds rows, for as
// long as it's in sight, as tail -f does. mode says which end rows are added at.
// The default is [FollowNone]. Turning it on moves the cursor to the newest row.
//
// Scrolling away from the newest row stops it, and the rows in sight then stay
// where they are, also when rows are added or removed above them. Coming back to
// the newest row starts it again. [Model.Following] reports which it is,
// [Model.Added] how many rows were added since it stopped, and [Model.Newest]
// goes back.
//
// A cursor on the newest row moves along to each new one, without running
// OnMove. On any other row, it stays on its item. The rows then scroll until it
// would go out of sight, or in a [Model.Free] collection, on past it.
//
// Rows are told apart by their keys, so each [Item] needs a key of its own that
// stays the same as rows come and go. An index is no such key.
//
// New rows can't be followed while they land anywhere, such as among the matches
// of a filter that puts the best first (see [Model.KeepOrder]). Following pauses
// until the filter is cleared. For rows that the program sorts, use
// [Model.PauseFollow].
func (m *Model) Follow(mode FollowMode) *Model {
	t := &m.tail
	if mode == t.mode {
		return m
	}
	m.sync(m.onScreen()) // the rows stay where the frame shows them
	*t = tail{mode: mode, paused: t.paused, built: t.built[:0]}
	if mode != FollowNone {
		m.refollow(true, false)
	}
	return m
}

// PauseFollow sets whether [Model.Follow] is paused, which is while new rows can
// land anywhere, for example because the program sorts them by something else
// than their age. While paused, the collection acts as if it weren't set. If it
// was following, it starts again afterwards, unless the cursor was moved or the
// rows were scrolled in the meantime.
//
// Call it before giving the collection the rows in their new order.
func (m *Model) PauseFollow(paused bool) *Model {
	t := &m.tail
	if paused == t.paused {
		return m
	}
	t.on = m.willFollow()
	t.paused = paused
	clear(t.marks) // the rows in sight say nothing of where they are in another order
	if m.follows() {
		m.drawn = false
		if t.on {
			// The cursor didn't leave the newest rows. It's only where the other
			// order has it, so count it as in sight.
			t.first = max(m.cur-t.covered, 0)
		}
	}
	return m
}

// Following reports whether [Model.Follow] is keeping the newest row in sight.
func (m *Model) Following() bool {
	if !m.follows() {
		return false
	}
	t := &m.tail
	m.track(m.onScreen())
	switch {
	case m.loose, m.cur < 0:
		return t.on
	case m.curKey == t.key:
		return true // the cursor is kept in sight, and it's on the newest row
	}
	return t.on && m.fits(t.first)
}

// Added returns how many rows were added since [Model.Follow] stopped following,
// such as for a label that says "12 new". It's 0 while it follows or is paused.
// Headings and separators don't count, nor do rows that a filter hid as they were
// added.
func (m *Model) Added() int {
	if !m.follows() || m.Following() {
		return 0
	}
	return m.tail.added
}

// Newest moves the cursor to the newest row and has [Model.Follow] follow from
// there. While that's paused, it only has it follow once it no longer is. It
// returns what the move sends, as [Model.MoveTo] does.
func (m *Model) Newest() tea.Cmd {
	t := &m.tail
	if t.mode == FollowNone {
		return nil
	}
	if !m.follows() {
		m.refollow(true, false)
		return nil
	}
	m.track(m.onScreen())
	t.on, t.added, m.drawn = true, 0, false
	t.first = m.edge()
	m.loose = false
	if j := m.newest(); j >= 0 {
		return m.MoveTo(j, 1)
	}
	return nil
}

// follows reports whether new rows can be followed: [Model.Follow] is set, and
// nothing pauses it.
func (m *Model) follows() bool {
	ranked := m.match != nil && !m.keepOrder && m.flat
	return m.tail.mode != FollowNone && !m.tail.paused && !ranked
}

// willFollow is [Model.Following], or while that's paused, whether it starts
// again afterwards.
func (m *Model) willFollow() bool {
	if m.follows() {
		return m.Following()
	}
	return m.tail.on
}

// newest returns the newest row that the cursor can rest on, or -1. With
// [FollowStart], rows are also added at the start of the first branch while it's
// expanded, so the newest is inside it.
func (m *Model) newest() int {
	if m.tail.mode == FollowEnd {
		if j, ok := m.nearestFrom(m.count()-1, -1); ok {
			return j
		}
		return -1
	}
	j, ok := m.nearestFrom(0, 1)
	if !ok {
		return -1
	}
	for {
		r := m.rowAt(j)
		k, more := m.nearestFrom(j+1, 1)
		if !r.has(rowExpanded) || !more || !m.inside(k, j) {
			return j
		}
		j = k
	}
}

// edge returns the row that is at the top while the newest row is in sight, if
// each row is as tall as those in the frame on screen.
func (m *Model) edge() int {
	t := &m.tail
	if t.mode == FollowStart {
		return 0
	}
	cols := m.columnsNow()
	return m.firstOf(max(m.lineCount(cols)-t.room, 0), cols)
}

// fits reports whether the cursor is in sight with row first at the top.
func (m *Model) fits(first int) bool {
	t, cols := &m.tail, m.columnsNow()
	at, top := m.lineOf(m.cur, cols), m.lineOf(first, cols)
	return t.room == 0 || at < top+t.room && (top == 0 || at >= top+t.covered)
}

// keepNewest stores which row is the newest, to find those added after it.
func (m *Model) keepNewest() {
	t := &m.tail
	t.key, t.at, t.past = "", m.newest(), 0
	if t.at >= 0 {
		t.key, t.past = m.keyAt(t.at), m.past(t.at)
	}
}

// past returns how many rows are past row j, toward the end that new rows are
// added at. Headings and separators don't count.
func (m *Model) past(j int) int {
	from, to := j+1, m.count()
	if m.tail.mode == FollowStart {
		from, to = 0, min(j, m.count())
	}
	n := 0
	for i := max(from, 0); i < to; i++ {
		if r := m.rowAt(i); !r.has(rowInert) {
			n++
		}
	}
	return n
}

// countAdded counts the rows that are newer than the newest was. near is about
// where that one is now, if kept says that any of the rows around it are left.
func (m *Model) countAdded(near int, kept bool) {
	t := &m.tail
	if t.key == "" {
		return
	}
	j := m.findNear(t.key, near)
	switch {
	case j >= 0:
	case t.mode == FollowStart:
		j = near + 1 // it's gone, and the row there now was next to it
		if !kept {
			j = m.count() // they all are
		}
	default:
		j = near - 1
		if !kept {
			j = -1
		}
	}
	t.added += max(m.past(j)-t.past, 0)
}

// track takes from f, the frame on screen, whether the newest row is in sight,
// and which rows are. It does so once for each frame.
func (m *Model) track(f *bloom.Frame) {
	t := &m.tail
	if f == nil || !m.drawn || f == t.from || !m.follows() {
		return
	}
	t.from, t.due = f, false
	v, ok := f.List(m.listID)
	if !ok || v.Visible == 0 {
		return // the rows aren't on screen, so leave it as it was
	}
	cols := m.columnsIn(f)
	t.on = v.AtEnd()
	if t.mode == FollowStart {
		t.on = v.First == 0
	}
	if t.on {
		t.added = 0
	}

	t.room, t.covered = v.Visible, v.Covered
	if r, drawn := f.Rect(m.listID); drawn && v.First == 0 && v.Visible >= v.Count {
		t.room = max(t.room, r.Dy()) // there's room for more
	}
	t.top = m.firstOf(v.First, cols)
	t.first = t.top
	if t.marks == nil {
		t.marks = make(map[string]int, v.Visible)
	}
	clear(t.marks)
	end := m.firstOf(v.First+v.Visible, cols)
	if v.First+v.Visible >= v.Count {
		end = m.count()
	}
	for _, b := range t.built {
		if b.at >= t.top && b.at < end && b.key != "" {
			t.marks[b.key] = b.at - t.top
		}
	}

	// The frame shows where the rows ended up, so scroll from there.
	m.pinned = false
	if m.loose && m.lineOf(m.off, cols) != v.First {
		m.off = t.top
	}
}

// startLayout has the layout that is starting scroll to the newest row, if it
// has to. That is after rows were added or the size changed, but not when the
// rows themselves change, for example because one is opened. Those in sight
// then stay where they are.
func (m *Model) startLayout(ctx bloom.Context) {
	t := &m.tail
	if t.mode == FollowNone {
		return
	}
	f := ctx.Frame()
	if !m.drawn {
		t.from, t.due = f, true
	} else {
		m.track(f)
	}
	t.built = t.built[:0]
	t.edge = t.on && m.follows() && (t.due || m.resized(ctx, f))
}

// resized reports whether the rows have another size than in frame f.
func (m *Model) resized(ctx bloom.Context, f *bloom.Frame) bool {
	r, ok := f.Rect(m.listID)
	w := ctx.Width()
	if !m.noScrollbar {
		w--
	}
	return ok && (r.Dy() != ctx.Height() || r.Dx() != w)
}

// scrolled notes that the rows were scrolled to line top, where most is the
// furthest they go.
func (m *Model) scrolled(top, most int) {
	t := &m.tail
	if !m.follows() {
		t.on = false
		return
	}
	t.on = top >= most
	if t.mode == FollowStart {
		t.on = top <= 0
	}
	if t.on {
		t.added = 0
	}
	t.first, m.drawn = m.off, false
}

// cursorMoved has following not start again after a pause, because the cursor was
// moved in the meantime.
func (m *Model) cursorMoved() {
	if !m.follows() {
		m.tail.on = false
	}
}

// given is the state of the rows before [Model.SetSource] replaces them.
type given struct {
	// on is whether the newest row is followed, which it is from when there are no
	// rows. newest is whether the cursor is on it.
	on, newest, loose bool
	off, cur          int // the row to scroll from, and the cursor's row
	curKey            string
}

// beforeRows returns the state of the rows that are about to be replaced. It
// doesn't read them, because the program may have changed them in place.
func (m *Model) beforeRows() given {
	if !m.follows() {
		return given{}
	}
	m.sync(m.onScreen())
	t, empty := &m.tail, m.count() == 0
	return given{
		on: empty || m.Following(), newest: m.cur < 0 || m.curKey == t.key || t.on && t.key == "", loose: m.loose && !empty,
		off: m.firstOf(m.offset(), m.columnsNow()), cur: m.cur, curKey: m.curKey,
	}
}

// afterRows follows the rows that were added, or keeps those in sight where they
// are.
func (m *Model) afterRows(was given) {
	t := &m.tail
	if !m.follows() {
		return
	}
	delta, found := m.shifted()
	if !found {
		clear(t.marks)
	}

	on, newest := was.on, m.newest()
	switch {
	case newest < 0:
	case was.newest:
		m.place(newest, 1)
	case m.curKey != was.curKey && found:
		// The cursor's item is gone, so stay as near as there is to where it was,
		// rather than as far from the first row.
		m.place(was.cur+delta, 1)
	}
	m.loose = was.loose
	if on && !was.newest && !m.loose && !m.fits(m.edge()) {
		// The cursor would go out of sight.
		if m.free {
			m.loose = true
		} else {
			on = false
		}
	}

	t.on = on
	if on {
		t.added = 0
	} else {
		m.countAdded(t.at+delta, found)
	}
	m.keepNewest()
	m.off = min(max(was.off+delta, 0), max(m.count()-1, 0))
	m.pinned, m.drawn = !m.loose, false

	// Another item is under the pointer if the rows scroll. Bloom notices only
	// after the next frame.
	first := m.off
	if on {
		first = m.edge()
	}
	if m.hover >= 0 && found && !m.gridded() {
		if m.hover += first - t.first; m.hover < 0 || m.hover >= m.count() {
			m.hover = -1
		}
	}
	t.first = first
}

// shifted returns how many rows further down those in sight are since the rows
// were replaced. It returns false if none of them are left. It looks where they
// were first, and then ever further from there, so that it's quick however many
// rows there are.
func (m *Model) shifted() (int, bool) {
	t := &m.tail
	if len(t.marks) == 0 {
		return 0, false
	}
	delta := 0
	j := m.search(t.top, func(k string) bool {
		i, ok := t.marks[k]
		delta = -i
		return ok
	})
	if j < 0 {
		return 0, false
	}
	delta += j - t.top
	t.top += delta
	return delta, true
}

// refollow follows the newest row after the rows were put in another order, if
// will is set. Otherwise, it starts from where the rows are now. paused is
// whether following was paused before.
func (m *Model) refollow(will, paused bool) {
	t := &m.tail
	if t.mode == FollowNone {
		return
	}
	clear(t.marks)
	t.on = will
	if !m.follows() {
		if will && t.paused {
			t.key = "" // once it starts again, the cursor goes on from any row
		}
		return
	}
	m.drawn = false
	switch {
	case will:
		t.added = 0
		if j := m.newest(); j >= 0 {
			m.place(j, 1)
		}
		t.first = m.edge()
	case paused:
		m.countAdded(t.at, false)
	}
	m.keepNewest()
}

// unfolded notes which row is the newest after branches were expanded or
// collapsed, because the rows that this shows aren't new.
func (m *Model) unfolded() {
	if m.follows() {
		m.keepNewest()
	}
}
