// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"slices"
	"strings"

	"bloomfx.dev/petals/collection"
	"github.com/charmbracelet/x/ansi"
)

// sep separates a row's values in its text for the filter. A query that
// doesn't contain a tab can therefore match only within one value.
const sep = "\t"

// measured is the default number of rows that a column's natural width is
// measured from (see [Model.Measure]).
const measured = 2000

// entry is a line of the table as shown, either a row or a group's heading.
// For a row, row is its index in the rows given, and group its group. For a
// heading, row is -1, group is the group's name, and size is how many rows
// it has.
type entry struct {
	row   int
	group string
	size  int
}

// groupPrefix starts the key of a group's heading. Its NUL bytes keep it from
// matching a row's key.
const groupPrefix = "\x00group\x00"

// groupKey returns the key of the heading of group g.
func groupKey(g string) string { return groupPrefix + g }

// groupOf returns the group whose heading has key k, and whether k is a
// heading's key.
func groupOf(k string) (string, bool) { return strings.CutPrefix(k, groupPrefix) }

// rowKeys returns ks without the keys of group headings. It changes ks in
// place.
func rowKeys(ks []string) []string {
	return slices.DeleteFunc(ks, func(k string) bool { _, ok := groupOf(k); return ok })
}

// measure works out each column's natural width: the width of its widest
// value in the rows sampled, or of its footer if that's wider. It's 0 for a
// column with a fixed width.
func (m *Model[T]) measure() {
	m.natural = slices.Grow(m.natural[:0], len(m.cols))[:len(m.cols)]
	n := len(m.data)
	if m.sample > 0 {
		n = min(n, m.sample)
	}
	for c := range m.cols {
		col := &m.cols[c]
		w := 0
		if col.width == 0 {
			for i := range n {
				w = max(w, m.method.StringWidth(col.value(m.data[i])))
			}
			if col.footer != nil {
				w = max(w, m.method.StringWidth(col.footer(m.data[:n])))
			}
		}
		m.natural[c] = w
	}
	if m.nest != nil {
		m.measureNest(n)
	}
}

// measureWith measures the values again if the terminal measures text in another way
// than it did in the last layout.
func (m *Model[T]) measureWith(method ansi.Method) {
	if method != m.method {
		m.method = method
		m.measure()
	}
}

// arrange puts the rows in the order shown, sorted and grouped, and gives
// them to the collection.
func (m *Model[T]) arrange() {
	m.view, m.heads = m.view[:0], m.heads[:0]
	if m.nest != nil {
		m.arrangeNest()
	} else {
		m.arrangeFlat()
	}
	// Stop editing a cell whose row is gone.
	if m.edit != nil && !slices.ContainsFunc(m.view, func(e entry) bool {
		return e.row >= 0 && m.keyOf(e.row) == m.edit.key
	}) {
		m.CancelEdit()
	}
	m.texts = slices.Grow(m.texts[:0], len(m.data))[:len(m.data)]
	clear(m.texts)
	m.foot = footCache[T]{}
	m.rows.PauseFollow(m.comparison() != nil)
	switch {
	case m.nest != nil:
		m.rows.SetSource(level[T]{m, m.nest.top})
	case m.group == nil:
		m.rows.SetSource(source[T]{m})
	default:
		open := make([]string, 0, len(m.heads))
		for _, h := range m.heads {
			if g := m.view[h].group; !m.folded[g] {
				open = append(open, groupKey(g))
			}
		}
		m.rows.SetSourceExpanded(groups[T]{m}, open...)
	}
	m.sh.Counted()
}

// comparison returns how the column that the table is sorted by compares rows, or
// nil while they're in the order given.
func (m *Model[T]) comparison() func(a, b T) int {
	if m.sortCol < 0 || m.sortCol >= len(m.cols) {
		return nil
	}
	return m.cols[m.sortCol].compare
}

// sort sorts order, which holds indexes of rows, by the column the table is
// sorted by. Rows that are equal keep their order.
func (m *Model[T]) sort(order []int) {
	compare := m.comparison()
	if compare == nil {
		return
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if m.desc {
			return compare(m.data[b], m.data[a])
		}
		return compare(m.data[a], m.data[b])
	})
}

// arrangeFlat puts rows that don't nest in the order shown, sorted and
// grouped.
func (m *Model[T]) arrangeFlat() {
	order := make([]int, len(m.data))
	for i := range order {
		order[i] = i
	}
	m.sort(order)
	if m.group == nil {
		for _, i := range order {
			m.view = append(m.view, entry{row: i})
		}
	} else {
		// The groups go in the order each first appears in the rows given, so they
		// stay in place when the rows are sorted. Rows are sorted only within
		// their group.
		var names []string
		members := map[string][]int{}
		groups := make([]string, len(m.data))
		for i := range m.data {
			groups[i] = m.group(m.data[i])
			if _, ok := members[groups[i]]; !ok {
				names = append(names, groups[i])
				members[groups[i]] = nil
			}
		}
		for _, i := range order {
			members[groups[i]] = append(members[groups[i]], i)
		}
		for _, g := range names {
			m.heads = append(m.heads, len(m.view))
			m.view = append(m.view, entry{row: -1, group: g, size: len(members[g])})
			for _, i := range members[g] {
				m.view = append(m.view, entry{row: i, group: g})
			}
		}
	}
}

// entryOf returns the entry for item i of src, which is one of the sources
// the table gives the collection. It returns false if there is none.
func (m *Model[T]) entryOf(src collection.Source, i int) (entry, bool) {
	switch s := src.(type) {
	case level[T]:
		if i < 0 || i >= len(s.rows) {
			return entry{}, false
		}
		return entry{row: s.rows[i]}, true
	case members[T]:
		i += s.start
	case groups[T]:
		if i < 0 || i >= len(m.heads) {
			return entry{}, false
		}
		i = m.heads[i]
	case source[T]:
	default:
		return entry{}, false
	}
	if i < 0 || i >= len(m.view) {
		return entry{}, false
	}
	return m.view[i], true
}

// entryAt returns the entry of the row with key k, and whether there is one.
// It checks the row under the cursor first, to avoid a search.
func (m *Model[T]) entryAt(k string) (entry, bool) {
	if e, at, ok := m.cursorEntry(); ok && at == k {
		return e, true
	}
	i := slices.IndexFunc(m.view, func(e entry) bool { return e.row >= 0 && m.keyOf(e.row) == k })
	if i < 0 {
		return entry{}, false
	}
	return m.view[i], true
}

// cursorEntry returns the entry and the key of the row or heading under the
// cursor. ok is false when there is none.
func (m *Model[T]) cursorEntry() (e entry, k string, ok bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return entry{}, "", false
	}
	e, ok = m.entryOf(r.Source, r.Index)
	return e, r.Key, ok
}

// text returns row i's text for the filter: its values, separated by sep.
func (m *Model[T]) text(i int) string {
	if t := m.texts[i]; t != "" || len(m.cols) == 0 {
		return t
	}
	var b strings.Builder
	for c := range m.cols {
		if c > 0 {
			b.WriteString(sep)
		}
		b.WriteString(m.cols[c].value(m.data[i]))
	}
	// An empty string marks a row that hasn't been read yet. A row with several
	// empty values still has its separators, so it isn't empty. A row with a
	// single empty value is read again each time.
	m.texts[i] = b.String()
	return m.texts[i]
}

// itemText returns row i's text for the collection under the table. The
// collection needs the text only to match a query or to type ahead. Without
// either, itemText returns an empty string. The collection reads every row
// each time the rows change, and this way it reads only their keys.
func (m *Model[T]) itemText(i int) string {
	if m.rows.Query() == "" && !m.typeahead {
		return ""
	}
	return m.text(i)
}

// cellMatches returns the filter's matches that fall in the row's value for
// column c. pos holds the matches as byte offsets into the row's text. The
// result holds byte offsets into the value.
func (m *Model[T]) cellMatches(row, c int, pos []int) []int {
	if len(pos) == 0 {
		return nil
	}
	start := 0
	for k := range c {
		start += len(m.cols[k].value(m.data[row])) + len(sep)
	}
	end := start + len(m.cols[c].value(m.data[row]))
	var out []int
	for _, p := range pos {
		if p >= start && p < end {
			out = append(out, p-start)
		}
	}
	return out
}

// groups is the source for a table with groups, in the order shown. Each
// heading is a branch and its rows are the branch's children, so the cursor
// can rest on the heading and the group can be folded.
type groups[T any] struct{ m *Model[T] }

func (s groups[T]) Len() int { return len(s.m.heads) }

func (s groups[T]) Item(i int) collection.Item {
	h := s.m.heads[i]
	e := s.m.view[h]
	// The heading has no text, so the filter never matches it. It shows only
	// above rows that match, and the table draws its name itself.
	return collection.Item{Key: groupKey(e.group), Children: members[T]{s.m, h + 1, e.size}}
}

// members is the source for one group's rows. They are the n entries from
// start in the table's view.
type members[T any] struct {
	m        *Model[T]
	start, n int
}

func (s members[T]) Len() int { return s.n }

func (s members[T]) Item(i int) collection.Item {
	r := s.m.view[s.start+i].row
	return collection.Item{Key: s.m.keyOf(r), Text: s.m.itemText(r)}
}

// source is the source for a table without groups, in the order shown.
type source[T any] struct{ m *Model[T] }

func (s source[T]) Len() int { return len(s.m.view) }

// Flat reports that no row is inert or has others in it, so that the collection
// doesn't go through them all to find out each time rows are added.
func (s source[T]) Flat() bool { return true }

func (s source[T]) Item(i int) collection.Item {
	r := s.m.view[i].row
	return collection.Item{Key: s.m.keyOf(r), Text: s.m.itemText(r)}
}
