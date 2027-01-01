// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/match"
	tea "charm.land/bubbletea/v2"
)

// filter shows only the items that match what's typed.
type filter[T comparable] struct {
	in    *input.Text
	on    bool // the sidebar has one
	typed bool // it's open for typing
	query string
	hits  map[T][]int // the items that match, and where
	shown map[T]bool  // those, and the branches they're in
	best  *Item[T]    // the one that matches best, of those that aren't disabled
	score int         // how well it does
}

func (f *filter[T]) shows(v T) bool { return f.shown[v] }

func (s *Sidebar[T]) initFilter() {
	// The sidebar takes these itself.
	km := input.DefaultTextKeyMap()
	km.Submit, km.Clear = km.Submit.WithDisabled(true), km.Clear.WithDisabled(true)
	s.filter.in = input.NewText().KeyMap(km).Prefix(filterMark).Placeholder("filter").
		StylesFunc(func(style.Scope) input.Styles { return s.styles.Get().Filter }).
		OnChange(func(msg input.ChangeMsg) tea.Cmd { s.search(msg.Value); return nil })
	s.filter.in.Blur()
}

// Filterable sets whether the items can be filtered. The [KeyMap] Filter key opens a line at
// the top to type in, and so does a click on the "/" at the end of the first header. The
// line takes no room until then, unless no section has a title for the "/" to go after. It
// finds items in closed branches and sections too, and the rest of those with
// [Section.Peek]. Enter goes to the best match, the arrows move between them, and esc clears
// it. The rail has no room for the line, so there the key shows the whole sidebar over the
// page until the user goes to an item.
func (s *Sidebar[T]) Filterable(enabled bool) *Sidebar[T] {
	s.filter.on = enabled
	if !enabled {
		s.ClearFilter()
	}
	return s
}

// Filter shows only the items that match query, without opening the filter for typing. An
// item matches if its label and its [Item.Terms] have the letters of query in order, as in
// [bloomfx.dev/petals/collection.Fuzzy].
func (s *Sidebar[T]) Filter(query string) *Sidebar[T] {
	s.filter.in.SetValue(query)
	s.search(query)
	return s
}

// Query returns what the items are filtered by.
func (s *Sidebar[T]) Query() string { return s.filter.query }

// Filtered reports whether the sidebar shows only the items that match a query.
func (s *Sidebar[T]) Filtered() bool { return s.filter.query != "" }

// OpenFilter opens the filter for typing, as its key does, and gives the sidebar the focus.
func (s *Sidebar[T]) OpenFilter() tea.Cmd {
	if !s.filter.on {
		return nil
	}
	var cmd tea.Cmd
	if s.folded() {
		if _, ok := s.total(); !ok {
			return nil // there's no page to show it over
		}
		cmd = s.openPeek()
		s.peek.find = true
	}
	s.filter.typed = true
	return tea.Batch(cmd, s.menu.Close(), s.Focus(), s.filter.in.Focus())
}

// ClearFilter shows every item again, and closes the filter.
func (s *Sidebar[T]) ClearFilter() tea.Cmd {
	s.unfilter()
	if s.peek.find {
		return s.closePeek()
	}
	return nil
}

// unfilter is ClearFilter, but leaves the sidebar over the page if it was opened to filter
// the rail.
func (s *Sidebar[T]) unfilter() {
	s.filter.typed = false
	s.filter.in.Blur()
	if s.Filtered() {
		if r, ok := s.current(); ok && r.item != nil {
			s.moveTo(r.at())
		}
	}
	s.Filter("")
}

// search filters the items by query, with the keys on the best match.
func (s *Sidebar[T]) search(query string) {
	query = strings.TrimSpace(query)
	if query == s.filter.query {
		return
	}
	s.filter.query = query
	s.match()
	if !s.Filtered() {
		return
	}
	s.scrolled = false
	if it := s.filter.best; it != nil {
		s.moveTo(onItem(it.Value))
	}
}

// match finds the items that match the query.
func (s *Sidebar[T]) match() {
	f := &s.filter
	f.best = nil
	if f.query == "" {
		f.hits, f.shown = nil, nil
		return
	}
	f.hits, f.shown = map[T][]int{}, map[T]bool{}
	matches := match.Fuzzy(f.query)
	for i := range s.sections {
		f.find(s.sections[i].Items, matches)
	}
}

// find adds those of items that match, and reports whether there are any.
func (f *filter[T]) find(items []Item[T], matches match.Func) bool {
	found := false
	for _, it := range walkable(items) {
		name := it.name()
		score, pos, hit := matches(name, nil)
		if !hit && it.Terms != "" {
			score, _, hit = matches(name+" "+it.Terms, nil)
			pos = nil
		}
		under := f.find(it.Items, matches)
		if hit {
			f.hits[it.Value] = pos
			if !it.Disabled && (f.best == nil || score > f.score) {
				f.best, f.score = it, score
			}
		}
		if hit && !under {
			// A branch that matches by its own name shows all that's in it.
			f.showAll(it.Items)
		}
		if hit || under {
			f.shown[it.Value], found = true, true
		}
	}
	return found
}

func (f *filter[T]) showAll(items []Item[T]) {
	for _, it := range walkable(items) {
		f.shown[it.Value] = true
		f.showAll(it.Items)
	}
}

// filterMark is before what's typed in the filter, and is the button that opens it.
const filterMark = "/"

// filterRows is how many rows the filter takes over rows. Until it's open that's none, if
// one of them is a header, which then gets its button.
func (p *painter[T]) filterRows(height int, rows []row[T]) int {
	switch {
	case !p.filter.on || p.rail:
		return 0
	case p.filter.typed || p.Filtered():
		return 1
	}
	if i := slices.IndexFunc(rows, func(r row[T]) bool { return r.kind == headerRow }); i >= 0 {
		rows[i].find = true
		return 0
	}
	if height < roomy {
		return 0
	}
	return 1
}

// filterLine returns the line of the filter.
func (p *painter[T]) filterLine() bloom.Child {
	line := bloom.Auto(bloom.Row(bloom.Fixed(2, nil), bloom.Fill(p.filter.in)))
	return line.On(on.Down(func() tea.Cmd { return p.OpenFilter() }))
}

// filterKeys returns the keys of the filter, which come before the others.
func (s *Sidebar[T]) filterKeys() []key.Handler {
	km := s.keys.Get()
	return []key.Handler{
		key.Do(km.Filter, s.OpenFilter).When(func() bool { return s.filter.on && !s.filter.typed }),
		key.Do(km.ClearFilter, s.ClearFilter).When(func() bool { return s.filter.typed || s.Filtered() }),
	}
}
