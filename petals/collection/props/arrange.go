// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Arrangement is how an inspector lays out its categories.
type Arrangement uint8

const (
	// Sections puts the categories under each other in one list, each with a header that
	// folds it.
	Sections Arrangement = iota
	// Flat puts all the settings in one list without headers. Each label starts with its
	// category's title.
	Flat
	// Split puts the categories at the left, and the settings of the one under the cursor
	// beside them. Where that's too narrow, the categories are tabs.
	Split
	// Tabbed puts the categories in tabs above the settings of one of them.
	Tabbed
)

var arrangementNames = [...]string{"sections", "flat", "split", "tabbed"}

// String returns the arrangement's name, such as "split".
func (a Arrangement) String() string {
	if int(a) < len(arrangementNames) {
		return arrangementNames[a]
	}
	return "arrangement(" + strconv.Itoa(int(a)) + ")"
}

// Arrangements returns every arrangement, in order.
func Arrangements() []Arrangement { return []Arrangement{Sections, Flat, Split, Tabbed} }

// paged reports whether the settings of only one category show at a time.
func (a Arrangement) paged() bool { return a == Split || a == Tabbed }

// loose is the title of the page for the settings that are in no category.
const loose = "General"

// between goes between the titles of a category and what's in it.
const between = " › "

type entryKind uint8

const (
	settingEntry entryKind = iota
	headerEntry            // of a category, which folds
	headingEntry           // the cursor passes over it
)

// entry is a row of the list.
type entry struct {
	kind entryKind
	key  string
	sec  *Section
	row  *Row
	text string // a heading's

	hits        []int // where the search found the label, as byte offsets
	first, last bool  // in a run of settings without a heading between them
}

// sizes are the widths of the columns, over all the settings so that they stay the same
// as the list narrows.
type sizes struct{ label, flat, key, def int }

// filtered reports whether only some of the settings show.
func (m *Model) filtered() bool { return m.query != "" || m.only }

// source is the entries as the list's items.
type source []entry

// Len implements [collection.Source].
func (s source) Len() int { return len(s) }

// Item implements [collection.Source].
func (s source) Item(i int) collection.Item {
	e := &s[i]
	return collection.Item{Key: e.key, Text: e.title(), Inert: e.kind == headingEntry}
}

func (e *entry) title() string {
	switch e.kind {
	case settingEntry:
		return e.row.label
	case headerEntry:
		return e.sec.title
	case headingEntry:
	}
	return e.text
}

// refresh finds what to show, after something changed that decides it.
func (m *Model) refresh() {
	fresh := m.entries == nil
	m.hits = map[*Section]int{}
	b := builder{m: m, all: match.Contains(m.query)}
	for w := range strings.FieldsSeq(m.query) {
		b.words = append(b.words, match.Contains(w))
	}
	pages := m.shownPages()
	if m.arrange.paged() {
		m.keepPage(pages)
	}
	if !m.arrange.paged() || m.filtered() {
		b.section(nil, looseRows(m.rows))
		for _, s := range m.secs {
			b.category(s)
		}
	} else if m.page == nil {
		b.section(nil, looseRows(m.rows))
	} else {
		b.section(m.page, nil)
	}
	b.end()
	m.entries = b.out
	m.list.SetSource(source(m.entries))
	m.syncPages(pages)
	if fresh {
		m.top()
	}
}

// measure finds the widths of the columns.
func (m *Model) measure() {
	m.sizes, m.described = sizes{}, false
	for _, r := range m.rows {
		m.described = m.described || r.help != ""
		w := ansi.StringWidth(r.label)
		if r.tag != "" {
			w += 1 + ansi.StringWidth(r.tag)
		}
		m.sizes.label = max(m.sizes.label, w)
		if s := r.sec.root(); s != nil {
			w += ansi.StringWidth(s.title + between)
		}
		m.sizes.flat = max(m.sizes.flat, w)
		m.sizes.key = max(m.sizes.key, ansi.StringWidth(r.key))
		if r.c.HasValue() {
			m.sizes.def = max(m.sizes.def, min(ansi.StringWidth(r.text(r.def)), maxDefault))
		}
	}
}

// maxDefault is how many cells of a default show beside a setting.
const maxDefault = 16

// builder makes the entries.
type builder struct {
	m     *Model
	all   match.Func   // finds the query
	words []match.Func // find each word of it
	out   []entry
	run   int // where the run of settings began
}

func looseRows(rows []*Row) []*Row {
	var out []*Row
	for _, r := range rows {
		if r.sec == nil {
			out = append(out, r)
		}
	}
	return out
}

// end ends a run of settings.
func (b *builder) end() {
	if b.run < len(b.out) {
		b.out[b.run].first, b.out[len(b.out)-1].last = true, true
	}
	b.run = len(b.out)
}

// category adds the category s.
func (b *builder) category(s *Section) {
	m := b.m
	if !s.visible() {
		return
	}
	b.end()
	at := len(b.out)
	head := m.arrange == Sections
	if head {
		b.out = append(b.out, entry{kind: headerEntry, key: s.key, sec: s})
		b.run++
	}
	if head && s.closed && !m.filtered() {
		return
	}
	b.section(s, nil)
	b.end()
	if len(b.out) == at+1 && head && (m.filtered() || len(s.items) == 0) {
		b.out, b.run = b.out[:at], at // nothing in it is shown
	}
}

// section adds the settings of s, and then the groups in it. rows are its settings if
// s is nil.
func (b *builder) section(s *Section, rows []*Row) {
	m := b.m
	if s != nil {
		if !s.visible() {
			return
		}
		for _, it := range s.items {
			if r, ok := it.(*Row); ok {
				rows = append(rows, r)
			}
		}
	}
	titled := false
	for _, r := range rows {
		hits, ok := b.find(r)
		if !ok {
			continue
		}
		if text := b.heading(s); !titled && text != "" {
			b.end()
			b.out = append(b.out, entry{kind: headingEntry, key: "heading:" + s.keyOr(loose), sec: s, text: text})
			b.run++
		}
		titled = true
		m.hits[s.root()]++
		b.out = append(b.out, entry{key: r.key, row: r, hits: hits})
	}
	if s == nil {
		return
	}
	for _, it := range s.items {
		if sub, ok := it.(*Section); ok {
			b.section(sub, nil)
		}
	}
}

func (s *Section) keyOr(other string) string {
	if s == nil {
		return other
	}
	return s.key
}

// heading returns the heading over the settings of s, or "" for none. In pages,
// a search finds settings in all of them, so the heading says which.
func (b *builder) heading(s *Section) string {
	switch {
	case b.m.arrange == Flat:
		return ""
	case b.m.arrange.paged() && b.m.filtered():
		if s == nil {
			return loose
		}
		return s.path()
	case s == nil || s.up == nil:
		return ""
	}
	return strings.TrimPrefix(s.path(), s.root().title+between)
}

// path returns the titles down to s.
func (s *Section) path() string {
	if s.up == nil {
		return s.title
	}
	return s.up.path() + between + s.title
}

// find reports whether r is shown, and where its label has the words of the search.
func (b *builder) find(r *Row) (hits []int, ok bool) {
	if !r.shown() || b.m.only && !r.set {
		return nil, false
	}
	if len(b.words) == 0 {
		return nil, true
	}
	text := strings.Join([]string{r.label, r.key, r.help, r.terms, r.tag}, "\n")
	if r.sec != nil {
		text += "\n" + r.sec.path()
	}
	if _, _, found := b.all(text, nil); !found {
		return nil, false
	}
	for _, word := range b.words {
		_, hits, _ = word(r.label, hits)
	}
	return hits, true
}

// shownPages returns the categories that are pages. One that's nil is for the settings
// that are in none.
func (m *Model) shownPages() []*Section {
	var out []*Section
	if len(looseRows(m.rows)) > 0 {
		out = append(out, nil)
	}
	for _, s := range m.secs {
		if s.visible() {
			out = append(out, s)
		}
	}
	return out
}

func (m *Model) keepPage(pages []*Section) {
	if slices.Contains(pages, m.page) {
		return
	}
	m.page = nil
	if len(pages) > 0 {
		m.page = pages[0]
	}
}

func titleOf(s *Section) string {
	if s == nil {
		return loose
	}
	return s.title
}

// syncPages gives the categories' list and tabs what the settings say about them.
func (m *Model) syncPages(pages []*Section) {
	if !m.arrange.paged() {
		return
	}
	items, tabs, at := make(collection.Items, len(pages)), make([]nav.Tab[int], len(pages)), 0
	for i, s := range pages {
		items[i] = collection.Item{Key: s.keyOr(loose), Text: titleOf(s)}
		tabs[i] = nav.Tab[int]{Value: i, Label: titleOf(s), Badge: m.pageNote(s)}
		if s != nil && s.icon != "" {
			tabs[i].Label = s.icon + " " + s.title
		}
		if m.query == "" && m.pageSet(s) > 0 {
			tabs[i].Tone = modifiedTone
		}
		if s == m.page {
			at = i
		}
	}
	m.pages.SetSource(items)
	m.pages.SetCursor(m.page.keyOr(loose))
	m.tabs.SetTabs(tabs...)
	m.tabs.Select(at)
}

// pageSet returns how many settings of page s are set.
func (m *Model) pageSet(s *Section) int {
	if s == nil {
		return countSet(looseRows(m.rows))
	}
	return s.set()
}

// pageNote returns the count that goes after the title of page s: how many of its
// settings a search found, or how many are set.
func (m *Model) pageNote(s *Section) string {
	n := m.pageSet(s)
	if m.query != "" {
		n = m.hits[s]
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// top moves the cursor to the first setting, and the list to its start.
func (m *Model) top() {
	if m.edit == nil { // or else it would end here, rather than in sync, which saves it
		m.list.Home()
	}
	for i := range m.entries {
		if m.entries[i].kind == settingEntry {
			m.list.SetCursor(m.entries[i].key)
			return
		}
	}
}

// turnTo shows page i, from its start.
func (m *Model) turnTo(i int) tea.Cmd {
	pages := m.shownPages()
	if i < 0 || i >= len(pages) {
		return nil
	}
	cmd := m.endEdit(true)
	s := pages[i]
	if m.filtered() {
		m.page = s
		m.cursorIn(s)
		m.syncPages(pages)
		return cmd
	}
	if s != m.page {
		m.page = s
		m.refresh()
		m.top()
	}
	return cmd
}

// goTo goes to category s, or to the settings that are in none if it's nil.
func (m *Model) goTo(s *Section) tea.Cmd {
	switch {
	case m.arrange.paged():
		for at, p := range m.shownPages() {
			if p == s {
				return m.turnTo(at)
			}
		}
	case s == nil:
		m.top()
		return m.moved()
	case m.arrange == Sections && m.list.SetCursor(s.key):
		return m.moved()
	case m.cursorIn(s):
		return m.moved()
	}
	return nil
}

// cursorIn moves the cursor to the first setting of s that's shown. It reports false if there
// is none.
func (m *Model) cursorIn(s *Section) bool {
	for i := range m.entries {
		if e := &m.entries[i]; e.kind == settingEntry && e.row.sec.root() == s {
			return m.list.SetCursor(e.key)
		}
	}
	return false
}

// stepPage goes to the category n after the one the cursor is in.
func (m *Model) stepPage(n int) tea.Cmd {
	pages := m.shownPages()
	at := slices.Index(pages, m.section())
	if at < 0 {
		return nil
	}
	for i := at + n; i >= 0 && i < len(pages); i += n {
		if !m.filtered() || m.hits[pages[i]] > 0 {
			return m.goTo(pages[i])
		}
	}
	return nil
}

// section returns the category that the cursor is in.
func (m *Model) section() *Section {
	e := m.at()
	switch {
	case e == nil || m.part == pagesPart:
		return m.page
	case e.kind == settingEntry:
		return e.row.sec.root()
	}
	return e.sec.root()
}

// at returns the entry under the cursor, or nil.
func (m *Model) at() *entry {
	row, ok := m.list.Cursor()
	if !ok || row.Index >= len(m.entries) {
		return nil
	}
	return &m.entries[row.Index]
}

// current returns the setting under the cursor, or nil.
func (m *Model) current() *Row {
	if e := m.at(); e != nil && e.kind == settingEntry {
		return e.row
	}
	return nil
}

// find shows only the settings that have each word of query.
func (m *Model) find(query string) {
	query = strings.TrimSpace(query)
	if query == m.query {
		return
	}
	at := m.current()
	if m.query == "" {
		m.before = at
	}
	if query == "" && at == nil {
		at = m.before
	}
	m.query = query
	m.refresh()
	if query != "" {
		m.top() // to the first that it found
	} else if at != nil {
		m.showRow(at)
		m.list.SetCursor(at.key)
	}
}

// Search shows only the settings that have each word of query in their label, key,
// description, terms or category. It doesn't open the search for typing. An empty query
// shows them all.
func (m *Model) Search(query string) *Model {
	m.search.SetValue(query)
	m.find(query)
	return m
}

// Query returns what the settings are searched for.
func (m *Model) Query() string { return m.query }

// OpenSearch opens the search for typing, as its key does, and focuses the inspector.
func (m *Model) OpenSearch() tea.Cmd {
	if !m.searchable {
		return nil
	}
	cmd := m.setPart(searchPart)
	if !m.Focused() {
		cmd = tea.Batch(cmd, m.Focus())
	}
	return cmd
}

// ClearSearch closes the search, and shows every setting again. The cursor stays on its
// setting.
func (m *Model) ClearSearch() tea.Cmd {
	cmd := m.setPart(rowsPart)
	m.search.SetValue("")
	m.find("")
	m.OnlyModified(false)
	return cmd
}

// OnlyModified sets whether only the settings that are set show.
func (m *Model) OnlyModified(on bool) *Model {
	if on == m.only {
		return m
	}
	at := m.current()
	m.only = on
	m.refresh()
	if at != nil && !on {
		m.showRow(at)
		m.list.SetCursor(at.key)
	}
	return m
}
