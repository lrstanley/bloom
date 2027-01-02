// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/decimal"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
)

// Item is a row of a [Model].
type Item struct {
	// Key tells the item from the others when they're replaced. If it's empty, that's
	// Text. No two items should have the same one.
	Key string
	// Text is the item's label.
	Text string
	// Value is how long the bar is. Below zero, it goes the other way. An item whose value
	// isn't a number has none, and is the last.
	Value float64
	// Tone gives the bar a color that means something. Zero, which is [style.Neutral], is
	// the tone of [Model.Tone].
	Tone style.Tone
}

func (it *Item) key() string { return cmp.Or(it.Key, it.Text) }

// Ranked is an [Item] with its place in the list.
type Ranked struct {
	Item

	// Rank is the item's place, from 1.
	Rank int
}

// Order is how a [Model] sorts its items.
type Order uint8

const (
	// Descending puts the largest value first.
	Descending Order = iota
	// Ascending puts the smallest value first.
	Ascending
	// Unsorted leaves the items in the order they were given in.
	Unsorted
)

var orderNames = [...]string{"descending", "ascending", "unsorted"}

// String returns the order's name, such as "descending".
func (o Order) String() string {
	if int(o) < len(orderNames) {
		return orderNames[o]
	}
	return "order(" + strconv.Itoa(int(o)) + ")"
}

// compare returns which of two values is first.
func (o Order) compare(a, b float64) int {
	an, bn := math.IsNaN(a), math.IsNaN(b)
	switch {
	case o == Unsorted, an && bn:
		return 0
	case an:
		return 1
	case bn:
		return -1
	case o == Ascending:
		return cmp.Compare(a, b)
	}
	return cmp.Compare(b, a)
}

// entry is an item as it's drawn.
type entry struct {
	Item

	at    int // its place among the items as they were given
	place int // its place while the ranks hold
	// label and value are what's written, if the item shows.
	label, value string
	// to is the length of the bar as a part of the longest one, and from what it was before
	// the glide. They're below zero for a value that is.
	from, to float64
}

// sides is how far the bars go below zero and above it, as parts of the longest one.
type sides struct{ below, above float64 }

// at returns s on the way to next, once t of it has passed.
func (s sides) at(next sides, t float64) sides {
	if t >= 1 {
		return next
	}
	return sides{s.below + (next.below-s.below)*t, s.above + (next.above-s.above)*t}
}

// zero returns the cell that the bars above zero start at, of w cells.
func (s sides) zero(w int) int {
	if s.below <= 0 {
		return 0
	}
	z := max(int(math.Round(float64(w)*s.below/(s.below+s.above))), 1)
	if s.above > 0 {
		z = min(z, w-1)
	}
	return z
}

// span returns where a bar starts and ends in w cells, each of n parts. It starts or
// ends at the side of a cell, at zero. A bar that isn't zero shows, however short.
func (s sides) span(long float64, w, n int) (from, to int) {
	zero := s.zero(w) * n
	unit := math.Inf(1) // the parts of the longest bar, so that both sides have the same scale
	if s.below > 0 {
		unit = float64(zero) / s.below
	}
	if s.above > 0 {
		unit = min(unit, float64(w*n-zero)/s.above)
	}
	if long == 0 || w <= 0 || math.IsInf(unit, 1) {
		return zero, zero
	}
	parts := max(int(math.Round(math.Abs(long)*unit)), 1)
	if long < 0 {
		return max(zero-parts, 0), zero
	}
	return zero, min(zero+parts, w*n)
}

// allKey is the key of the row that shows all of the items. No label has it, as it isn't
// text.
const allKey = "\xffall"

// rows is the collection's source: the items in sight, and the row that shows all.
type rows struct{ m *Model }

func (r rows) Len() int {
	n := r.m.shown()
	if r.m.folds() {
		n++
	}
	return n
}

func (r rows) Item(i int) collection.Item {
	if i >= r.m.shown() {
		return collection.Item{Key: allKey, Text: r.m.moreText()}
	}
	e := &r.m.entries[i]
	return collection.Item{Key: e.key(), Text: e.label}
}

// folds reports whether there are more items than the top ones.
func (m *Model) folds() bool { return m.top > 0 && len(m.entries) > m.top }

// shown returns how many items there are rows for.
func (m *Model) shown() int {
	if m.folds() && !m.all {
		return m.top
	}
	return len(m.entries)
}

func (m *Model) moreText() string {
	if m.all {
		return "Show fewer ▴"
	}
	return "Show all " + strconv.Itoa(len(m.entries)) + " ▾"
}

// ranked returns the item of row i, and false for the row that shows all.
func (m *Model) ranked(i int) (Ranked, bool) {
	if i < 0 || i >= m.shown() {
		return Ranked{}, false
	}
	return Ranked{Item: m.entries[i].Item, Rank: i + 1}, true
}

// Set replaces the items. The cursor stays with its key. While the pointer is over the
// list, so do the ranks (see [Model]).
func (m *Model) Set(items ...Item) *Model {
	m.replace(items, nil)
	m.since = time.Time{}
	return m
}

// To is [Model.Set], but the bars glide to their new lengths, and new ones grow from
// nothing. Run the command that it returns, which draws the frames of that.
func (m *Model) To(items ...Item) tea.Cmd {
	now, tr := m.now(), m.styles.Get().Glide
	if !tr.Enabled() || !tr.Move {
		m.Set(items...)
		return nil
	}
	t := redraw.Progress(tr, m.since, now)
	wasSides := m.wasSides.at(m.sides, t)
	was := make(map[string]float64, len(m.entries))
	for i := range m.entries {
		was[m.entries[i].key()] = m.entries[i].length(t)
	}
	left := m.since.Add(tr.Duration).Sub(now) // of the glide it takes over from
	moves := m.replace(items, was)
	if m.wasSides = wasSides; !moves {
		return nil
	}
	m.since = now
	return redraw.Frames(left, tr.Duration)
}

// length returns how long the bar is once t of the glide has passed.
func (e *entry) length(t float64) float64 {
	if t >= 1 {
		return e.to
	}
	return e.from + (e.to-e.from)*t
}

// replace replaces the items. For a glide, was has the lengths that the bars start from. It
// reports whether any of them has a way to go.
func (m *Model) replace(items []Item, was map[string]float64) (moves bool) {
	var places map[string]int
	if m.over {
		places = make(map[string]int, len(m.entries))
		for i := range m.entries {
			places[m.entries[i].key()] = i
		}
	}
	m.entries = make([]entry, len(items))
	for i := range items {
		m.entries[i] = entry{Item: items[i], at: i}
	}
	m.measure()
	if was != nil {
		for i := range m.entries {
			e := &m.entries[i]
			e.from = was[e.key()]
			moves = moves || e.from != e.to
		}
	}
	m.sort(places)
	return moves
}

// measure works out the lengths of the bars.
func (m *Model) measure() {
	high, low := 0.0, 0.0
	for i := range m.entries {
		if v := m.entries[i].Value; !math.IsInf(v, 0) && !math.IsNaN(v) {
			high, low = max(high, v), max(low, -v)
		}
	}
	most := max(high, low)
	if m.most > 0 {
		most, high, low = m.most, m.most, min(low, m.most)
	}
	for i := range m.entries {
		e := &m.entries[i]
		switch v := e.Value; {
		case math.IsInf(v, 1):
			e.to, high = 1, most
		case math.IsInf(v, -1):
			e.to, low = -1, most
		case most > 0 && !math.IsNaN(v):
			e.to = min(max(v/most, -1), 1)
		default:
			e.to = 0
		}
	}
	if most > 0 {
		high, low = high/most, low/most
	}
	m.sides = sides{below: low, above: high}
}

// sort puts the items in order. Those in places stay in the order of that, with the others
// after them.
func (m *Model) sort(places map[string]int) {
	for i := range m.entries {
		e := &m.entries[i]
		e.place = len(places)
		if at, ok := places[e.key()]; ok {
			e.place = at
		}
	}
	slices.SortFunc(m.entries, func(a, b entry) int {
		if c := cmp.Compare(a.place, b.place); c != 0 {
			return c
		}
		if c := m.order.compare(a.Value, b.Value); c != 0 {
			return c
		}
		return cmp.Compare(a.at, b.at)
	})
	m.load()
}

// load writes the items that show, and gives them to the collection.
func (m *Model) load() {
	m.tones = [8]bool{}
	for i := range m.shown() {
		e := &m.entries[i]
		e.label, e.value = safe.Line(e.Text), "–"
		if !math.IsNaN(e.Value) {
			e.value = safe.Line(m.format(e.Value))
		}
		m.tones[int(e.Tone)%len(m.tones)] = true
	}
	m.size()
	m.rows.SetSource(rows{m})
	if !m.placed && !m.rows.Focused() && !m.scrolled() && len(m.entries) > 0 {
		// No one has seen the cursor yet, so it doesn't go along with its item, which could
		// take the top of the list out of sight.
		m.rows.SetCursor(m.entries[0].key())
	}
}

// size works out how wide the labels and the values that show are.
func (m *Model) size() {
	m.labels, m.values = 0, 0
	for i := range m.shown() {
		e := &m.entries[i]
		m.labels = max(m.labels, m.method.StringWidth(e.label))
		m.values = max(m.values, m.method.StringWidth(e.value))
	}
}

// scrolled reports whether the first row is out of sight.
func (m *Model) scrolled() bool {
	if m.frame == nil {
		return false
	}
	v, ok := m.rows.Scrolled(m.frame())
	return ok && v.First > 0
}

// hover is called when the pointer comes onto the list and when it leaves.
func (m *Model) hover(over bool) tea.Cmd {
	if m.over = over; !over {
		m.sort(nil)
	}
	return nil
}

// Number is the default of [Model.Format]. It writes all digits of v, rounded to a
// hundredth, such as "18,420" or "0.25".
func Number(v float64) string {
	if math.IsInf(v, 0) {
		if v < 0 {
			return "-∞"
		}
		return "∞"
	}
	v = decimal.Round(v, 2)
	return decimal.Group(decimal.Text(v, decimal.Places(v)), ",")
}
