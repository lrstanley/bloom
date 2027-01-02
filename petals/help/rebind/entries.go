// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"cmp"
	"slices"
	"strings"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/capital"
	"bloomfx.dev/petals/internal/match"
	tea "charm.land/bubbletea/v2"
)

// named is a title from [Model.Group].
type named struct{ prefix, title string }

// group is the bindings of a widget.
type group struct {
	prefix, title string
	closed        bool
	rows          []*row
	hits          int // how many of them are shown
}

// row is a binding.
type row struct {
	b    key.Binding // with its default keys
	g    *group
	keys []string // what it has now
	set  bool     // the keymap has keys for it
	// clash is the other bindings that have a key of this one, by the key.
	clash map[string][]string
	waits []wait // its keys that start a sequence of another binding
}

// wait is a key that runs only once no other key follows, since a sequence starts with it.
type wait struct {
	short, long *row // what has the key, and what has the sequence
	key, seq    string
}

func (r *row) differs() bool { return !slices.Equal(r.keys, r.b.Keys) }

// entry is a row of the list: a binding, or the title of a widget if row is nil.
type entry struct {
	g     *group
	row   *row
	label []int // where the search found the label, and the ID, as byte offsets
	id    []int
}

func (e *entry) key() string {
	if e.row == nil {
		return "group:" + e.g.prefix
	}
	return e.row.b.ID
}

// sizes are the widths of the columns, over all the bindings so that they stay the same as
// the list narrows.
type sizes struct{ label, id int }

// source is the entries as the list's items.
type source []entry

// Len implements [collection.Source].
func (s source) Len() int { return len(s) }

// Item implements [collection.Source].
func (s source) Item(i int) collection.Item {
	e := &s[i]
	if e.row == nil {
		return collection.Item{Key: e.key(), Text: e.g.title}
	}
	return collection.Item{Key: e.key(), Text: e.row.b.Label}
}

// read makes the groups from the registered bindings.
func (m *Model) read() {
	m.groups, m.rows, m.byID = nil, nil, map[string]*row{}
	byPrefix := map[string]*group{}
	for _, b := range key.Registered() {
		if b.Disabled || m.only != nil && !m.only(b) {
			continue
		}
		prefix, _, _ := strings.Cut(b.ID, ".")
		g := byPrefix[prefix]
		if g == nil {
			g = &group{prefix: prefix, title: capital.First(prefix)}
			if i := m.nameOf(prefix); i < len(m.named) {
				g.title = m.named[i].title
			}
			byPrefix[prefix] = g
			m.groups = append(m.groups, g)
		}
		r := &row{b: b, g: g}
		g.rows = append(g.rows, r)
		m.byID[b.ID] = r
	}
	slices.SortStableFunc(m.groups, func(a, b *group) int {
		return cmp.Or(m.nameOf(a.prefix)-m.nameOf(b.prefix), strings.Compare(a.prefix, b.prefix))
	})
	for _, g := range m.groups {
		m.rows = append(m.rows, g.rows...)
	}

	m.scopes = nil
	for _, bs := range key.Scopes() {
		bs = slices.DeleteFunc(bs, func(b key.Binding) bool { return m.byID[b.ID] == nil })
		if len(bs) > 1 {
			m.scopes = append(m.scopes, bs)
		}
	}
}

// conflicts returns the keys that listed bindings have in common with the keys in over, by ID,
// each once.
func (m *Model) conflicts(over map[string][]string) []key.Conflict {
	var out []key.Conflict
	same := func(a, b key.Binding) bool { return a.ID == b.ID }
	for _, scope := range m.scopes {
		bs := make([]key.Binding, len(scope))
		for i, b := range scope {
			if keys, ok := over[b.ID]; ok {
				b.Keys = keys
			}
			bs[i] = b
		}
		for _, c := range key.Conflicts(bs...) {
			if !slices.ContainsFunc(out, func(o key.Conflict) bool {
				return o.Key == c.Key && o.Prefix == c.Prefix && slices.EqualFunc(o.Bindings, c.Bindings, same)
			}) {
				out = append(out, c)
			}
		}
	}
	return out
}

// nameOf returns the index in named of prefix, or how many there are if it isn't there.
func (m *Model) nameOf(prefix string) int {
	if i := slices.IndexFunc(m.named, func(n named) bool { return n.prefix == prefix }); i >= 0 {
		return i
	}
	return len(m.named)
}

// measure finds the widths of the columns.
func (m *Model) measure() {
	m.sizes = sizes{}
	for _, r := range m.rows {
		m.sizes.label = max(m.sizes.label, m.method.StringWidth(r.b.Label))
		m.sizes.id = max(m.sizes.id, m.method.StringWidth(r.b.ID))
	}
}

// filtered reports whether only some of the bindings show.
func (m *Model) filtered() bool { return m.query != "" || m.onlyBound }

// reread takes in the keys of the keymap, and finds which of them conflict.
func (m *Model) reread() {
	m.version = m.km.Version()
	over := m.km.Overrides()
	for _, r := range m.rows {
		r.keys, r.set = over[r.b.ID]
		if !r.set {
			r.keys = r.b.Keys
		}
		r.clash, r.waits = nil, nil
	}
	m.clashes = 0
	for _, c := range m.conflicts(over) {
		switch {
		case c.Prefix:
			for _, w := range m.waits(c) {
				w.short.waits = append(w.short.waits, w)
			}
		case m.noteClash(c):
			m.clashes++
		}
	}
	m.refresh()
}

// refresh finds what to show, after something changed that decides it.
func (m *Model) refresh() {
	m.entries = nil
	s := parse(m.query)
	for _, g := range m.groups {
		at := len(m.entries)
		m.entries = append(m.entries, entry{g: g})
		g.hits = 0
		for _, r := range g.rows {
			e, ok := s.find(r)
			if !ok && !m.stay[r.b.ID] || m.onlyBound && !r.set {
				continue
			}
			g.hits++
			if !g.closed || m.filtered() {
				m.entries = append(m.entries, e)
			}
		}
		if g.hits == 0 {
			m.entries = m.entries[:at]
		}
	}
	m.list.SetSource(source(m.entries))
	m.keepPick()
}

// noteClash tells the bindings of c about each other. It reports false if they all take
// turns.
func (m *Model) noteClash(c key.Conflict) bool {
	found := false
	for _, b := range c.Bindings {
		r := m.byID[b.ID]
		if others := m.others(r, c); len(others) > 0 {
			if r.clash == nil {
				r.clash = map[string][]string{}
			}
			for _, id := range others {
				if !slices.Contains(r.clash[c.Key], id) {
					r.clash[c.Key] = append(r.clash[c.Key], id)
				}
			}
			found = true
		}
	}
	return found
}

// others returns the bindings of c that r can't share a key with.
func (m *Model) others(r *row, c key.Conflict) []string {
	var out []string
	for _, b := range c.Bindings {
		o := m.byID[b.ID]
		if o == r || slices.ContainsFunc(o.b.Keys, func(k string) bool { return has(r.b.Keys, k) }) {
			continue // those that share one by default take turns
		}
		out = append(out, b.ID)
	}
	return out
}

// waits returns what the key of c, which is a prefix, has to wait for. Bindings whose default
// keys are like that too are left out, since the program means them to be.
func (m *Model) waits(c key.Conflict) []wait {
	var out []wait
	for _, s := range c.Bindings {
		short := m.byID[s.ID]
		if !has(s.Keys, c.Key) {
			continue
		}
		for _, l := range c.Bindings {
			long := m.byID[l.ID]
			if long == short || slices.ContainsFunc(long.b.Keys, func(k string) bool {
				return slices.ContainsFunc(short.b.Keys, func(p string) bool { return key.HasPrefix(k, p) })
			}) {
				continue
			}
			for _, k := range l.Keys {
				if k = normal(k); k != c.Key && key.HasPrefix(k, c.Key) {
					out = append(out, wait{short: short, long: long, key: c.Key, seq: k})
				}
			}
		}
	}
	return out
}

// normal returns the key or sequence k with single spaces.
func normal(k string) string { return strings.Join(strings.Fields(k), " ") }

// has reports whether k is one of keys.
func has(keys []string, k string) bool { return index(keys, k) >= 0 }

func index(keys []string, k string) int {
	k = normal(k)
	return slices.IndexFunc(keys, func(o string) bool { return normal(o) == k })
}

// search is a query, as the user typed it.
type search struct {
	key   string // in quotes: the bindings that have this very key
	words []match.Func
}

// parse reads a query: words, and a key in quotes before them.
func parse(query string) search {
	var s search
	if rest, ok := strings.CutPrefix(query, `"`); ok {
		s.key, query = rest, ""
		// The quote itself is a key as well.
		if end := strings.LastIndex(rest, `"`); end > 0 {
			s.key, query = rest[:end], rest[end+1:]
		}
		s.key = normal(s.key)
	}
	for w := range strings.FieldsSeq(query) {
		s.words = append(s.words, match.Contains(w))
	}
	return s
}

// find reports whether the search finds r, and where.
func (s *search) find(r *row) (entry, bool) {
	e := entry{g: r.g, row: r}
	if s.key != "" && !slices.ContainsFunc(r.keys, func(k string) bool { return key.HasPrefix(k, s.key) }) {
		return e, false
	}
	if len(s.words) == 0 {
		return e, true
	}
	texts := []string{r.b.Label, r.b.ID, r.g.title}
	for _, k := range r.keys {
		texts = append(texts, k, key.Format(k))
	}
	text := strings.Join(texts, "\n")
	for _, word := range s.words {
		if _, _, ok := word(text, nil); !ok {
			return e, false
		}
		_, e.label, _ = word(r.b.Label, e.label)
		_, e.id, _ = word(r.b.ID, e.id)
	}
	slices.Sort(e.label)
	slices.Sort(e.id)
	return e, true
}

// at returns the entry under the cursor, or nil.
func (m *Model) at() *entry {
	r, ok := m.list.Cursor()
	if !ok || r.Index >= len(m.entries) {
		return nil
	}
	return &m.entries[r.Index]
}

// current returns the binding under the cursor, or nil.
func (m *Model) current() *row {
	if e := m.at(); e != nil {
		return e.row
	}
	return nil
}

// top moves the cursor to the first binding, and the list to its start.
func (m *Model) top() {
	m.list.Home()
	for i := range m.entries {
		if m.entries[i].row != nil {
			m.list.SetCursor(m.entries[i].key())
			break
		}
	}
	m.moved()
}

// moved runs after the cursor moved.
func (m *Model) moved() {
	if id, _ := m.Cursor(); m.busyWith() != "" && m.busyWith() != id {
		m.cancel()
	}
	m.pick = 0
}

// keepPick has the picked key be one that's there.
func (m *Model) keepPick() {
	n := 0
	if r := m.current(); r != nil {
		n = len(r.keys)
	}
	m.pick = min(max(m.pick, 0), n)
}

// find shows only the bindings that have each word of query.
func (m *Model) find(query string) {
	query = strings.TrimSpace(query)
	if query == m.query && m.stay == nil {
		return
	}
	at, _ := m.Cursor()
	if at != "" {
		m.before = at
	}
	if query == "" && at == "" {
		at = m.before
	}
	m.query, m.stay = query, nil
	m.refresh()
	if query != "" {
		m.top() // to the first that it found
	} else {
		m.SetCursor(at)
	}
}

// Search shows only the bindings that have each word of query in their label, ID, keys or
// widget. A key in quotes finds the bindings that have that very key, or a sequence that
// starts with it. It doesn't open the search for typing. An empty query shows them all.
func (m *Model) Search(query string) *Model {
	m.search.SetValue(query)
	m.find(query)
	return m
}

// Query returns what the bindings are searched for.
func (m *Model) Query() string { return m.query }

// OpenSearch opens the search for typing, as its key does, and focuses the editor.
func (m *Model) OpenSearch() tea.Cmd {
	m.cancel()
	m.setMode(searchMode)
	if !m.Focused() {
		return m.Focus()
	}
	return nil
}

// ClearSearch closes the search, and shows every binding again. The cursor stays on its
// binding.
func (m *Model) ClearSearch() tea.Cmd {
	m.cancel()
	m.setMode(rowsMode)
	m.search.SetValue("")
	m.find("")
	m.OnlyModified(false)
	return nil
}

// OnlyModified sets whether only the bindings that are rebound show.
func (m *Model) OnlyModified(on bool) *Model {
	if on == m.onlyBound {
		return m
	}
	at, _ := m.Cursor()
	m.onlyBound = on
	m.refresh()
	if at == "" || !m.SetCursor(at) {
		m.top()
	}
	return m
}

// stepWidget goes to the widget n after the one the cursor is in.
func (m *Model) stepWidget(n int) tea.Cmd {
	e := m.at()
	if e == nil {
		return nil
	}
	at := slices.Index(m.groups, e.g)
	for i := at + n; i >= 0 && i < len(m.groups); i += n {
		if m.groups[i].hits > 0 {
			m.list.SetCursor((&entry{g: m.groups[i]}).key())
			m.moved()
			return nil
		}
	}
	return nil
}

// nextClash goes to the next binding that has a key in common with another, and from the last
// one to the first. A search that leaves them all out is cleared.
func (m *Model) nextClash() tea.Cmd {
	if m.clashes == 0 {
		return nil
	}
	at := -1
	if r := m.current(); r != nil {
		at = slices.Index(m.rows, r)
	}
	var next []*row
	for i := range m.rows {
		if r := m.rows[(at+1+i)%len(m.rows)]; len(r.clash) > 0 {
			next = append(next, r)
		}
	}
	for _, r := range next {
		if m.SetCursor(r.b.ID) {
			return nil
		}
	}
	return m.show(next[0].b.ID)
}

// show moves the cursor to a binding, and clears a search that leaves it out.
func (m *Model) show(id string) tea.Cmd {
	m.cancel()
	if !m.SetCursor(id) {
		m.ClearSearch()
		m.SetCursor(id)
	}
	return nil
}
