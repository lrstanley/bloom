// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/internal/match"
	tea "charm.land/bubbletea/v2"
)

// item returns the menu row of option o, with key k.
func item[T comparable](k string, o *Option[T]) list.Item {
	return list.Item{Key: k, Title: o.Label, Detail: o.Detail, Disabled: o.Disabled, Reason: o.Why}
}

// rebuild fills the menu with the rows for the query. It puts the cursor on
// the value picked or on the first option, and sets the ghost text for the
// option under the cursor.
func (m *Combo[T]) rebuild() {
	q := m.query()
	m.f = nil
	if q != "" && !m.ghostOnly {
		m.f = m.matcher(q)
	}
	var items list.Items
	switch {
	case q == "":
		items = m.everything()
	case m.ghostOnly:
		// Show the options that complete what's typed, in the order they
		// were given.
		for i := range m.opts {
			if o := &m.opts[i]; match.HasPrefixFold(o.Label, q) && !m.skips(o) {
				items = append(items, item(m.okeys[i], o))
			}
		}
	case m.fresh():
		// Show the options in the order they were loaded.
		items = make(list.Items, 0, len(m.opts)+2)
		for i := range m.opts {
			if o := &m.opts[i]; !m.skips(o) {
				items = append(items, item(m.okeys[i], o))
			}
		}
	default:
		items = m.matches()
	}

	switch {
	case m.ghostOnly:
	case m.loading:
		items = append(items, list.Item{Key: keyLoading, Title: m.spinner.Text(), Disabled: true})
	case m.loadErr != nil:
		items = append(items, list.Item{Key: keyFailed, Title: m.loadErr.Error(), Disabled: true})
	}
	m.creates = ""
	if t := strings.TrimSpace(q); m.creatable && !m.ghostOnly && t != "" {
		if _, _, ok := m.exact(t); !ok {
			m.creates = t
			items = append(items, list.Item{Key: keyCreate, Title: t})
		}
	}
	m.list.SetSource(items)
	m.home()
	m.ghost()
}

// everything returns the rows of the recent options under their heading,
// then those of the other options in their groups, as in a select's menu.
func (m *Combo[T]) everything() list.Items {
	items := make(list.Items, 0, len(m.opts)+len(m.recent)+4)
	recent := make(map[T]bool, len(m.recent))
	for i := range m.recent {
		o := &m.recent[i]
		if m.skips(o) {
			continue
		}
		if len(items) == 0 {
			h := list.Heading("Recent")
			h.Key = keyRecent
			items = append(items, h)
		}
		recent[o.Value] = true
		items = append(items, item("r"+strconv.Itoa(i), o))
	}
	var prev *Option[T]
	for i := range m.opts {
		o := &m.opts[i]
		if recent[o.Value] || m.skips(o) {
			continue
		}
		if prev == nil || o.Group != prev.Group {
			if prev != nil || len(recent) > 0 {
				sep := list.Separator()
				sep.Key = "sep:" + strconv.Itoa(i)
				items = append(items, sep)
			}
			if o.Group != "" {
				h := list.Heading(o.Group)
				h.Key = "group:" + strconv.Itoa(i)
				items = append(items, h)
			}
		}
		prev = o
		items = append(items, item(m.okeys[i], o))
	}
	return items
}

// matches returns the rows of the options that match what's typed, best
// match first. The list's own filter isn't used because it would hide the
// rows that aren't options. Recent options are matched only if they are
// among the options.
func (m *Combo[T]) matches() list.Items {
	type hit struct{ i, score int }
	hits := make([]hit, 0, len(m.opts))
	var buf []int
	for i := range m.opts {
		score, pos, ok := m.f(m.opts[i].Label, buf[:0])
		buf = pos
		if ok && !m.skips(&m.opts[i]) {
			hits = append(hits, hit{i, score})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	// Leave room for the rows that rebuild adds after the options.
	items := make(list.Items, 0, len(hits)+2)
	for _, h := range hits {
		items = append(items, item(m.okeys[h.i], &m.opts[h.i]))
	}
	return items
}

// skips reports whether the menu leaves out o.
func (m *Combo[T]) skips(o *Option[T]) bool { return m.skip != nil && m.skip(o.Value) }

// lit returns the positions in label that match what's typed. It's called
// only for the rows in sight.
func (m *Combo[T]) lit(label string) []int {
	if m.f == nil {
		return nil
	}
	_, pos, _ := m.f(label, nil)
	return pos
}

// home puts the cursor on the value picked if the menu shows every option,
// or else on the first option.
func (m *Combo[T]) home() {
	if m.query() == "" && m.has {
		for _, k := range []string{m.keyOf(m.picked.Value, m.recent, "r"), m.keyOf(m.picked.Value, m.opts, "o")} {
			if k != "" && m.list.SetCursor(k) {
				m.list.SetSelected(k)
				return
			}
		}
	}
	m.list.SetSelected()
	m.list.Collection().Home()
}

// keyOf returns the key of the row of the first option in opts with value v,
// or empty if there is none. prefix is the start of the key.
func (m *Combo[T]) keyOf(v T, opts []Option[T], prefix string) string {
	for i := range opts {
		if opts[i].Value == v {
			return prefix + strconv.Itoa(i)
		}
	}
	return ""
}

// option returns the option of the row with key k, or nil.
func (m *Combo[T]) option(k string) *Option[T] {
	if len(k) < 2 {
		return nil
	}
	i, err := strconv.Atoi(k[1:])
	if err != nil || i < 0 {
		return nil
	}
	switch {
	case k[0] == 'o' && i < len(m.opts):
		return &m.opts[i]
	case k[0] == 'r' && i < len(m.recent):
		return &m.recent[i]
	}
	return nil
}

// index returns the index of o among the options, where k is the key of its
// row. It returns -1 for a recent option that isn't among them.
func (m *Combo[T]) index(k string, o *Option[T]) int {
	if k[0] == 'o' {
		i, _ := strconv.Atoi(k[1:])
		return i
	}
	for i := range m.opts {
		if m.opts[i].Value == o.Value {
			return i
		}
	}
	return -1
}

// exact returns the option whose label is s, ignoring case and spaces around
// s, and its index. It looks through the options first, then the recent
// options, for which the index is -1. It skips options that can't be picked.
func (m *Combo[T]) exact(s string) (Option[T], int, bool) {
	if s = strings.TrimSpace(s); s == "" {
		return Option[T]{}, -1, false
	}
	for i, o := range m.opts {
		if !o.Disabled && strings.EqualFold(o.Label, s) {
			return o, i, true
		}
	}
	for _, o := range m.recent {
		if !o.Disabled && strings.EqualFold(o.Label, s) {
			return o, -1, true
		}
	}
	return Option[T]{}, -1, false
}

// cursor returns the key of the row under the menu's cursor, or empty.
func (m *Combo[T]) cursor() string {
	if _, k, ok := m.list.Cursor(); ok {
		return k
	}
	return ""
}

// pickable reports whether the row under the cursor can be picked. That is
// so for an option that isn't disabled, and for the row that creates
// what's typed.
func (m *Combo[T]) pickable() bool {
	k := m.cursor()
	if k == keyCreate {
		return true
	}
	o := m.option(k)
	return o != nil && !o.Disabled
}

// ghost sets the ghost text to the rest of the label of the option under the
// cursor, if the label starts with what's typed. There is no ghost text
// while the menu is closed, unless the combo suggests with ghost text alone.
func (m *Combo[T]) ghost() {
	q := m.query()
	if q == "" || (!m.ghostOnly && !m.menu.IsOpen()) {
		m.in.SetSuggestion("")
		return
	}
	o := m.option(m.cursor())
	if o == nil || o.Disabled {
		m.in.SetSuggestion("")
		return
	}
	n, ok := match.PrefixFold(o.Label, q)
	if !ok || n >= len(o.Label) {
		m.in.SetSuggestion("")
		return
	}
	// What's typed keeps its case, and the rest is in the label's case.
	m.in.SetSuggestion(q + o.Label[n:])
}

// step moves the cursor by n rows. If the menu is closed, it opens the menu
// if n is positive, and does nothing otherwise.
func (m *Combo[T]) step(n int) tea.Cmd {
	if !m.listing() {
		if n > 0 {
			return m.Open()
		}
		return nil
	}
	m.moved = true
	cmd := m.list.Collection().Step(n)
	m.ghost()
	return cmd
}

// listing reports whether the keys that move go through the options. They do
// while the menu is open. In a combo that suggests with ghost text alone,
// they do while something is typed.
func (m *Combo[T]) listing() bool {
	return m.menu.IsOpen() || (m.ghostOnly && m.query() != "")
}

// accept picks the option whose ghost text shows.
func (m *Combo[T]) accept() tea.Cmd {
	if m.in.Ghost() == "" {
		return nil
	}
	return m.activate(m.cursor())
}

// activate picks the row with key k, which is an option or the row that
// creates what's typed.
func (m *Combo[T]) activate(k string) tea.Cmd {
	if k == keyCreate {
		return m.create()
	}
	o := m.option(k)
	if o == nil || o.Disabled {
		return nil
	}
	return m.pick(*o, m.index(k, o))
}

// pick picks o, option i, for the user. It closes the menu, and sends the
// change if the value or its text is another one.
func (m *Combo[T]) pick(o Option[T], i int) tea.Cmd {
	changed := !m.has || m.picked.Value != o.Value || m.committed != o.Label
	m.remember(o)
	m.take(o)
	closed := m.menu.Close()
	if !changed {
		return closed
	}
	return tea.Batch(closed, m.changed(i))
}

// remember puts o first among the recent options.
func (m *Combo[T]) remember(o Option[T]) {
	if m.keep == 0 {
		return
	}
	m.recent = slices.DeleteFunc(m.recent, func(r Option[T]) bool { return r.Value == o.Value })
	m.recent = slices.Insert(m.recent, 0, o)
	m.recent = m.recent[:min(len(m.recent), m.keep)]
	m.measure()
}

// commit settles what's typed, if it has been edited since it was last
// picked or taken:
//
//   - The label of an option that can be picked picks that option.
//   - In a free text combo, any other text becomes the value.
//   - In a strict combo, any other text is replaced by the label of the
//     value picked before, and empty text clears the value.
func (m *Combo[T]) commit() tea.Cmd {
	if !m.filtering {
		return nil
	}
	t := m.in.Value()
	if o, i, ok := m.exact(t); ok {
		return m.pick(o, i)
	}
	switch {
	case m.strict && (strings.TrimSpace(t) != "" || !m.has):
		// The text isn't an option, or it's empty and nothing was picked, so
		// nothing changes.
		m.reset(m.committed)
		return nil
	case m.strict:
		t = ""
	case !m.has && t == m.committed:
		m.reset(t)
		return nil
	}
	m.drop(t)
	return m.changed(-1)
}

// create sends what's typed, for the program to add an option for it. A free
// text combo also takes the text as its value.
func (m *Combo[T]) create() tea.Cmd {
	t := strings.TrimSpace(m.in.Value())
	if t == "" {
		return nil
	}
	cmds := []tea.Cmd{m.menu.Close()}
	if !m.strict {
		m.drop(t)
		cmds = append(cmds, m.changed(-1))
	} else {
		// The field keeps what's typed until the program picks the option
		// it adds.
		m.filtering = false
		m.rebuild()
	}
	msg := CreateMsg{ID: m.ID(), Text: t}
	if m.onCreate != nil {
		cmds = append(cmds, m.onCreate(msg))
	} else {
		cmds = append(cmds, func() tea.Msg { return msg })
	}
	return tea.Batch(cmds...)
}

// changed sends the combo's value after the user changed it. i is the index
// of the option picked, or -1 for none.
func (m *Combo[T]) changed(i int) tea.Cmd {
	msg := ChangeMsg[T]{ID: m.ID(), Index: i, Value: m.picked.Value, Text: m.committed}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}
