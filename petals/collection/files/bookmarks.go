// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"cmp"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// BookmarkMsg is sent when the user adds or removes a bookmark, unless
// [Model.OnBookmark] is set. The program can save them, and give them to
// [Model.Bookmarks] the next time.
type BookmarkMsg struct {
	ID bloom.ID
	// Bookmarks are all the ones there are now.
	Bookmarks []Bookmark
}

// Bookmarks sets the directories that the menu of bookmarks lists, in place of
// those there are.
func (m *Model) Bookmarks(bs ...Bookmark) *Model {
	m.bookmarks = make([]Bookmark, len(bs))
	for i, b := range bs {
		m.bookmarks[i] = Bookmark{Path: rooted(b.Path), Label: b.Label}
	}
	return m
}

// OnBookmark sets fn to run when the user adds or removes a bookmark. Without
// it, the browser sends a [BookmarkMsg].
func (m *Model) OnBookmark(fn func(BookmarkMsg) tea.Cmd) *Model { m.onBookmark = fn; return m }

// bookmarked returns which bookmark the current directory is, or -1.
func (m *Model) bookmarked() int {
	return slices.IndexFunc(m.bookmarks, func(b Bookmark) bool { return b.Path == m.dir })
}

// toggleBookmark bookmarks the current directory, or removes its bookmark.
func (m *Model) toggleBookmark() tea.Cmd {
	if i := m.bookmarked(); i >= 0 {
		m.bookmarks = slices.Delete(m.bookmarks, i, i+1)
	} else {
		m.bookmarks = append(m.bookmarks, Bookmark{Path: m.dir})
	}
	return emit(BookmarkMsg{ID: m.id, Bookmarks: slices.Clone(m.bookmarks)}, m.onBookmark)
}

// openBookmarks opens the menu of bookmarks, or closes it.
func (m *Model) openBookmarks() tea.Cmd {
	if m.menu.IsOpen() {
		return m.menu.Close()
	}
	items := make([]menu.Item, 0, len(m.bookmarks)+2)
	for _, b := range m.bookmarks {
		label := Clean(b.Path)
		if b.Path == "." {
			label = m.root
		}
		items = append(items, menu.Item{
			Label: cmp.Or(b.Label, label),
			Run:   func() tea.Cmd { return m.Go(b.Path) },
		})
	}
	if len(items) > 0 {
		items = append(items, menu.Separator())
	}
	label := "Bookmark this directory"
	if m.bookmarked() >= 0 {
		label = "Remove this bookmark"
	}
	items = append(items, menu.Item{Label: label, Binding: m.keys.Get().Bookmark, Run: m.toggleBookmark})
	return m.menu.SetItems(items...).Open()
}
