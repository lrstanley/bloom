// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// openSearch opens the search dialog. The last query is still in it.
func (m *model) openSearch() tea.Cmd {
	if m.results == nil {
		m.results = m.newResults()
		m.query = m.newQuery()
	}
	return m.search.Show()
}

// newQuery returns the input that the query is typed into. It filters the
// results as the query changes, and shows the number of results after the
// query.
//
// The input captures text, so every letter types into it, but the app's
// priority ctrl+c still quits. The input leaves enter and the keys that move
// the cursor to the results, and esc to the dialog.
func (m *model) newQuery() *input.Text {
	km := input.DefaultTextKeyMap()
	km.Submit = km.Submit.WithDisabled(true)
	km.Clear = m.keys.search.Clear
	st := input.StylesFor(m.st.theme.On(style.Raised), input.Inline)
	st.Prefix, st.Suffix = m.st.accent, m.st.muted
	// Hide the clear button, and leave clearing to ctrl+u. A × beside the
	// count would look like part of it.
	st.Clear = ""
	return input.NewText().KeyMap(km).Styles(st).Clearable(true).
		Prefix("/").Suffix(strconv.Itoa(m.results.Len())).
		OnChange(func(msg input.ChangeMsg) tea.Cmd {
			m.results.Filter(strings.TrimSpace(msg.Value))
			m.query.Suffix(strconv.Itoa(m.results.Len()))
			return nil
		})
}

// newResults returns a collection of every function, which is filtered as the
// query is typed. Matching is fuzzy, with the best matches first. Where two
// functions match equally well, local functions come before others.
//
// The collection uses search's keys. Enter or a click jumps to the function
// under the cursor.
func (m *model) newResults() *collection.Model {
	k := m.keys.search
	km := collection.DefaultKeyMap()
	km.Up, km.Down, km.Activate = k.Up, k.Down, k.Pick
	// A query can match any part of an item's text: the function's name with
	// its package, for example fmt.Println or main.main, and then the package
	// path. Two functions can share a name, for example init, so each item's
	// key is its index in all.
	items := make(collection.Items, len(m.prog.all))
	for i, f := range m.prog.all {
		items[i] = collection.Item{Key: strconv.Itoa(i), Text: f.qualified() + " " + f.pkgPath}
	}
	return collection.New(items).
		KeyMap(km).
		Empty("no matches").
		Styles(m.st.results).
		Render(m.resultRow).
		OnActivate(func(e collection.Event) tea.Cmd {
			m.swapFrom = bloom.Top
			return tea.Batch(m.search.Hide(), m.jump(m.prog.all[e.Index]), m.swap.Play(0, 1))
		})
}

// searchHandlers returns the search dialog's bindings, for its layer. The
// query handles typing, and the results handle moving and picking.
func (m *model) searchHandlers() []key.Handler {
	return []key.Handler{key.Do(m.keys.search.Close, m.search.Hide)}
}

// resultRow returns the content of a result: its icon, its name, and its
// package path. The letters that the query matched are highlighted in both.
func (m *model) resultRow(r collection.Row) bloom.Child {
	f := m.prog.all[r.Index]
	icon, iconSt := m.st.icon(f)
	// The matches are indexes into the item's text: the package's name and a
	// dot, the function's name, then a space and the package path. The
	// package's name isn't shown, so skip matches in it.
	at, end := len(f.pkg)+1, len(f.pkg)+1+len(f.name)
	var name, path []int
	for _, p := range r.Matches {
		switch {
		case p >= at && p < end:
			name = append(name, p-at)
		case p > end:
			path = append(path, p-end-1)
		}
	}
	return bloom.Row(
		bloom.Text(icon+" ").Style(iconSt),
		bloom.Fill(bloom.Text(collection.Highlight(f.name, name, r.Ink.Text, r.Ink.Match)).Truncate()),
		bloom.Text(" "+collection.Highlight(f.pkgPath, path, r.Ink.Muted, r.Ink.Match)),
	)
}

// searchView is the search dialog: a query and the functions matching it.
func (m *model) searchView() bloom.Child {
	rows := min(max(m.results.Len(), 1), 12)
	return bloom.Box(m.st.dialog, bloom.Column(
		bloom.Fixed(1, m.query),
		bloom.Rule(lipgloss.NormalBorder()).Style(m.st.faint),
		bloom.Fixed(rows, m.results),
	))
}
