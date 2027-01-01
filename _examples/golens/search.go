// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/finder"
	tea "charm.land/bubbletea/v2"
)

// openSearch opens the search dialog. The last query is still in it.
func (m *model) openSearch() tea.Cmd {
	if m.finder == nil {
		m.finder = m.newFinder()
	}
	return m.search.Show()
}

// newFinder returns a finder of every function. Where two functions match equally well,
// local functions come before others. Enter or a double click jumps to one.
func (m *model) newFinder() *finder.Model {
	km := finder.DefaultKeyMap()
	km.Clear = km.Clear.WithDisabled(true) // esc closes the dialog, and keeps the query
	km.Pick.Label = "jump to"
	// A query can match any part of an item's text: the function's name with
	// its package, for example fmt.Println or main.main, and then the package
	// path. Two functions can share a name, for example init, so each item's
	// key is its index in all.
	items := make([]finder.Item, len(m.prog.all))
	local := make(map[string]bool)
	for i, f := range m.prog.all {
		items[i] = finder.Item{Key: strconv.Itoa(i), Text: f.qualified() + " " + f.pkgPath}
		local[items[i].Text] = f.local()
	}
	return finder.New(items...).Inline(12).KeyMap(km).
		Matcher(func(query string) collection.MatchFunc { return localFirst(collection.Fuzzy(query), local) }).
		Styles(finder.StylesFor(m.st.theme.On(style.Raised), collection.Inverted)).
		Render(m.resultRow).
		OnCancel(func(finder.CancelMsg) tea.Cmd { return m.search.Hide() }).
		OnPick(func(msg finder.PickMsg) tea.Cmd {
			i, _ := strconv.Atoi(msg.Items[0].Key)
			m.swapFrom = bloom.Top
			return tea.Batch(m.search.Hide(), m.jump(m.prog.all[i]), m.swap.Play(0, 1))
		})
}

// localFirst returns match with the texts in local ahead of others that match equally well.
// The finder would otherwise put the shorter text first.
func localFirst(match collection.MatchFunc, local map[string]bool) collection.MatchFunc {
	return func(text string, pos []int) (int, []int, bool) {
		score, pos, ok := match(text, pos)
		score *= 2
		if local[text] {
			score++
		}
		return score, pos, ok
	}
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
func (m *model) searchView() bloom.Child { return bloom.Box(m.st.dialog, m.finder) }
