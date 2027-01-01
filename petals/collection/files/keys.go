// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the browser's own keys. Those that move the cursor, mark entries and
// filter are those of [bloomfx.dev/petals/collection/tree].
type KeyMap struct {
	// Enter goes into the directory under the cursor, and Up to the directory
	// that the current one is in. In a [Tree], directories expand in place
	// instead of Enter, and the arrows expand and collapse them, so only
	// backspace goes up.
	Enter, Up key.Binding
	// Pick picks what's marked, or what's under the cursor if nothing is.
	// PickHere picks the current directory. It works only if directories can be
	// picked.
	Pick, PickHere key.Binding
	// ClearMarks takes all marks off, in every directory.
	ClearMarks key.Binding

	// Hidden shows or hides the files whose names start with a dot, and Ignored
	// those that a .gitignore file ignores. Generated hides or shows those that a
	// program wrote, which it tells by a .gitattributes file or the comment at
	// their top.
	Hidden, Ignored, Generated key.Binding
	// Jump opens the search for a path below the current directory. While it's
	// open, JumpGo goes to the path under the cursor, and JumpClose closes it.
	Jump, JumpGo, JumpClose key.Binding
	// Bookmarks lists the bookmarks. Bookmark adds the current directory to
	// them, or takes it out.
	Bookmarks, Bookmark key.Binding
	// Refresh reads the directories on screen again.
	Refresh key.Binding

	// Preview shows or hides the preview. PreviewUp and PreviewDown scroll it.
	// ShowContents shows the contents of a file that are concealed.
	Preview, PreviewUp, PreviewDown, ShowContents key.Binding
}

// DefaultKeyMap returns the default keys. Their IDs are in the package's
// documentation.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Enter:      key.New("files.enter", "open directory", "right", "l").WithHelp("→/l").WithOrder(-1),
		Up:         key.New("files.up", "parent directory", "left", "h", "backspace").WithHelp("←/h").WithOrder(-1),
		Pick:       key.New("files.pick", "pick", "o"),
		PickHere:   key.New("files.pick-here", "pick this directory", "O"),
		ClearMarks: key.New("files.clear-marks", "clear marks", "esc").WithSecondary(),

		Hidden:    key.New("files.hidden", "hidden files", "."),
		Ignored:   key.New("files.ignored", "ignored files", "i").WithSecondary(),
		Generated: key.New("files.generated", "generated files", "I").WithSecondary(),
		Jump:      key.New("files.jump", "jump to a path", "z"),
		JumpGo:    key.New("files.jump-go", "go there", "enter"),
		JumpClose: key.New("files.jump-close", "close", "esc"),
		Bookmarks: key.New("files.bookmarks", "bookmarks", "b"),
		Bookmark:  key.New("files.bookmark", "bookmark this directory", "B").WithSecondary(),
		Refresh:   key.New("files.refresh", "read again", "r").WithSecondary(),

		Preview:      key.New("files.preview", "preview", "p").WithSecondary(),
		PreviewUp:    key.New("files.preview-up", "scroll preview up", "K").WithSecondary(),
		PreviewDown:  key.New("files.preview-down", "scroll preview down", "J").WithSecondary(),
		ShowContents: key.New("files.show-contents", "show contents", "v"),
	}
}

// Register the keys, so that a [key.Map] knows the browser's IDs.
var _ = key.Register(DefaultKeyMap())

// handlers returns the bindings for the browser's node. Keys reach the rows and
// the filter in it before these.
func (m *Model) handlers() []key.Handler {
	k := m.keys.Get()
	browsing := func(also func() bool) func() bool {
		return func() bool { return m.jump == nil && !m.rows.Filtering() && (also == nil || also()) }
	}
	do := func(fn func()) func() tea.Cmd { return func() tea.Cmd { fn(); return nil } }
	hs := []key.Handler{
		key.Do(k.Enter, m.enter).When(browsing(func() bool { e, ok := m.Cursor(); return m.look != Tree && ok && e.IsDir() && m.why(&e) == "" })),
		key.Do(k.Up, m.Up).When(browsing(func() bool { return m.dir != "." })),
		key.Do(k.Pick, m.Pick).When(browsing(func() bool { e, ok := m.Cursor(); return len(m.marks) > 0 || ok && m.pickable(&e) })),
		key.Do(k.PickHere, m.pickHere).When(browsing(func() bool { return m.picks != Files })),
		key.Do(k.ClearMarks, m.ClearMarks).When(browsing(func() bool { return len(m.marks) > 0 })),
		key.Do(k.Hidden, func() tea.Cmd { return m.toggle(walk.Hidden) }).When(browsing(nil)),
		key.Do(k.Ignored, func() tea.Cmd { return m.toggle(walk.Ignored) }).When(browsing(nil)),
		key.Do(k.Generated, func() tea.Cmd { return m.toggle(generated) }).When(browsing(nil)),
		key.Do(k.Jump, m.Jump).When(browsing(nil)),
		key.Do(k.Bookmarks, m.openBookmarks).When(browsing(nil)),
		key.Do(k.Bookmark, m.toggleBookmark).When(browsing(nil)),
		key.Do(k.Refresh, m.Refresh).When(browsing(nil)),
		key.Do(k.ShowContents, m.ShowContents).When(browsing(func() bool { return m.pv.hidden })),
	}
	if m.look != Single {
		scrolls := browsing(func() bool { return m.pv.buf != nil })
		hs = append(hs,
			key.Do(k.Preview, do(func() { m.HidePreview(!m.noPreview) })).When(browsing(nil)),
			key.Do(k.PreviewUp, func() tea.Cmd { return m.scrollPreview(-1) }).When(scrolls),
			key.Do(k.PreviewDown, func() tea.Cmd { return m.scrollPreview(1) }).When(scrolls),
		)
	}
	return append(hs, m.extra...)
}
