// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"errors"
	"path"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/filekind"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
)

// slowAfter is how long reading a directory takes before the browser says that
// it's reading. Most take less, and would only flicker.
const slowAfter = 150 * time.Millisecond

// listing is what is known of a directory.
type listing struct {
	entries []Entry
	err     string // why it couldn't be read, or not all of it
	read    bool   // whether it has been, or it was tried
	loading bool
	slow    bool // whether to say that it's loading
	seq     int
	check   walk.Skip // which reasons to leave an entry out were looked for
	again   bool      // whether to read it again after this time
	opened  bool      // whether it was expanded in a tree, whose rows then have its own
}

type (
	dirMsg struct {
		id      bloom.ID
		dir     string
		seq     int
		entries []Entry
		check   walk.Skip
		orders  int // the order that entries are in
		err     error
	}
	slowMsg struct {
		id  bloom.ID
		dir string
		seq int
	}
)

// read reads the directory dir. What's known of it shows meanwhile.
func (m *Model) read(dir string) tea.Cmd {
	l := m.dirs[dir]
	if l == nil {
		l = &listing{}
		m.dirs[dir] = l
	}
	if l.loading {
		return nil
	}
	m.seq++
	l.loading, l.seq = true, m.seq
	id, seq, fsys, order, orders := m.id, m.seq, m.fsys, m.order, m.orders
	check := m.skip | usual // those cost little, and are ready once a key asks for them
	cmd := func() tea.Msg {
		entries, err := readDir(fsys, dir, order, check)
		return dirMsg{id, dir, seq, entries, check, orders, err}
	}
	if l.read {
		return cmd
	}
	return tea.Batch(cmd, tea.Tick(slowAfter, func(time.Time) tea.Msg { return slowMsg{id, dir, seq} }))
}

// readAround reads the current directory, and the one it's in if that shows.
func (m *Model) readAround() tea.Cmd {
	cmd := m.read(m.dir)
	if m.look == Miller && m.dir != "." {
		cmd = tea.Batch(cmd, m.read(path.Dir(m.dir)))
	}
	m.label()
	return cmd
}

// Refresh reads the directories on screen again, and the preview. Call it when
// the program has changed the filesystem, or knows that it changed. The cursor
// stays on its entry, or where it was if that's gone.
func (m *Model) Refresh() tea.Cmd {
	for _, l := range m.dirs {
		l.again = l.loading // a read that is going on may have missed the change
	}
	cmds := []tea.Cmd{m.readAround()}
	if m.look == Tree {
		for d := range m.dirs {
			if d != m.dir && within(m.dir, d) && m.dirs[d].opened {
				cmds = append(cmds, m.read(d))
			}
		}
	}
	m.refollow()
	return tea.Batch(cmds...)
}

// received stores a directory that was read.
func (m *Model) received(msg dirMsg) tea.Cmd {
	l := m.dirs[msg.dir]
	if l == nil || l.seq != msg.seq {
		return nil
	}
	again := l.again
	*l = listing{entries: msg.entries, read: true, check: msg.check, seq: msg.seq, opened: l.opened}
	if msg.err != nil {
		l.err = safe.Reason(msg.err)
	}
	if msg.orders != m.orders {
		sorted(l.entries, m.order)
	}
	unmarked, changed := false, false
	if msg.err == nil && len(m.marks) > 0 {
		found := make(map[string]Entry, len(l.entries))
		for _, e := range l.entries {
			found[e.Path] = e
		}
		for p := range m.marks {
			if path.Dir(p) != msg.dir {
				continue
			}
			e, ok := found[p]
			if ok && m.pickable(&e) {
				changed = changed || e.Size != m.marks[p].Size || e.Mode != m.marks[p].Mode
				m.marks[p] = e
				continue
			}
			delete(m.marks, p)
			unmarked = true
		}
	}

	branch := m.look == Tree && msg.dir != m.dir && l.opened
	var failed error
	if branch && l.err != "" && len(l.entries) == 0 {
		l.read = false // so that it can be tried again
		failed = errors.New(l.err)
	}
	if unmarked || branch || msg.dir == m.dir || m.look == Miller && msg.dir == path.Dir(m.dir) {
		m.show()
	} else {
		if changed {
			m.selectMarks()
		}
		if msg.dir == m.pv.entry.Path {
			m.showChild()
		}
	}
	if failed != nil || m.rows.Loading(msg.dir) || msg.err == nil && m.rows.Failed(msg.dir) != "" {
		m.rows.Loaded(msg.dir, failed)
	}
	if msg.dir == m.dir && !again {
		m.want = "" // if it isn't there now, it isn't anywhere
		if msg.check.Has(m.skip) {
			m.reveal = ""
		}
	}
	var cmd tea.Cmd
	if again {
		cmd = m.read(msg.dir)
	}
	if unmarked {
		cmd = tea.Batch(cmd, m.marked())
	}
	return cmd
}

// prune forgets the directories that aren't on the way to the current one, or
// in its tree, except keep.
func (m *Model) prune(keep string) {
	for d, l := range m.dirs {
		if !l.loading && d != keep && !within(d, m.dir) && (m.look != Tree || !within(m.dir, d)) {
			delete(m.dirs, d)
			m.rows.SetExpanded(d, false)
		}
	}
}

// show fills the rows, and the panes beside them, from what's been read.
func (m *Model) show() {
	clear(m.shown)
	want := m.want // moving the cursor forgets it
	var items tree.Items
	if l := m.dirs[m.dir]; l != nil {
		i := slices.IndexFunc(l.entries, func(e Entry) bool { return e.Path == m.reveal })
		if i >= 0 && l.check.Has(m.skip) {
			m.skip &^= l.entries[i].Skip
			m.reveal = ""
		}
		items = m.items(l, m.look == Tree, func(e *Entry) { m.shown[e.Path] = *e })
	}
	m.rows.SetSource(items)
	switch {
	case want != "" && m.rows.SetCursor(want):
		m.want, m.fresh = "", false
	case m.fresh && m.rows.Len() > 0:
		// The rows would otherwise keep the cursor where it was in the last
		// directory.
		m.rows.Collection().Home()
		m.want, m.fresh = want, false
	}
	m.selectMarks()

	var above tree.Items
	if m.look == Miller && m.dir != "." {
		if l := m.dirs[path.Dir(m.dir)]; l != nil {
			above = m.items(l, false, nil)
		}
	}
	m.parent.SetSource(above)
	m.parent.SetCursor(m.dir)
	m.showChild()
	m.label()
}

// showChild fills the preview of the directory under the cursor, if it's on one.
func (m *Model) showChild() {
	if !m.pv.on || !m.pv.entry.IsDir() {
		return
	}
	var items tree.Items
	text, hint := "", ""
	if l := m.dirs[m.pv.entry.Path]; l != nil {
		items = m.items(l, false, nil)
		text, hint = m.nothing(l)
	}
	m.child.SetSource(items).Empty(text, hint)
}

// label says where the browser is, and why there are no rows.
func (m *Model) label() {
	m.crumbs.SetCrumbs(m.path()...)
	l := m.dirs[m.dir]
	if l == nil {
		l = &listing{}
	}
	m.rows.Empty(m.nothing(l))
	if l = m.dirs[m.pv.entry.Path]; m.pv.on && m.pv.entry.IsDir() && l != nil {
		m.child.Empty(m.nothing(l))
	}
}

// nothing returns what to say in place of the rows of l, if it has none.
func (m *Model) nothing(l *listing) (text, hint string) {
	switch {
	case l.err != "":
		return "Can't be read", l.err
	case l.slow:
		return "Reading…", ""
	case !l.read:
		return "", ""
	case len(l.entries) == 0:
		return "Empty directory", ""
	}
	for _, t := range m.toggles() {
		if t.key.Enabled() && slices.ContainsFunc(l.entries, func(e Entry) bool {
			return e.Skip&m.skip&t.skip != 0
		}) {
			return "Only " + t.name + " files", t.key.HelpKey() + " shows them"
		}
	}
	return "No files match", ""
}

// path returns the breadcrumbs of the current directory.
func (m *Model) path() []nav.Crumb[string] {
	out := []nav.Crumb[string]{{Value: ".", Label: m.root}}
	if m.dir == "." {
		return out
	}
	for i := 0; i <= len(m.dir); i++ {
		if i == len(m.dir) || m.dir[i] == '/' {
			p := m.dir[:i]
			out = append(out, nav.Crumb[string]{Value: p, Label: Clean(path.Base(p))})
		}
	}
	return out
}

// shows reports whether e shows, with the options as they are.
func (m *Model) shows(e *Entry) bool {
	return e.Skip&m.skip == 0 && (e.IsDir() || m.globs.shows(e.Name))
}

// items returns the rows of l. In a tree, the directories that were expanded have
// the rows of what has been read of them. each runs with each entry, if it isn't
// nil.
func (m *Model) items(l *listing, nested bool, each func(e *Entry)) tree.Items {
	out := make(tree.Items, 0, len(l.entries))
	for i := range l.entries {
		e := &l.entries[i]
		if !m.shows(e) {
			continue
		}
		if each != nil {
			each(e)
		}
		it := tree.Item{Key: e.Path, Text: e.Label(), Reason: m.why(e)}
		it.Disabled = it.Reason != "" || m.picks == Dirs && !e.IsDir()
		if nested && e.IsDir() && !it.Disabled {
			if sub := m.dirs[e.Path]; sub != nil && sub.read && sub.opened {
				it.Children = m.items(sub, true, each)
			} else {
				it.Lazy = true
			}
		}
		switch {
		case m.icons != nil:
			it.Icon, it.Tone = m.icons(*e)
		case !it.Lazy && (it.Children == nil || it.Children.Len() == 0): // a branch has an arrow
			it.Icon, it.Tone = PlainIcons(*e)
		}
		if e.Link != "" {
			it.Detail = "→ " + Clean(e.Link)
		}
		if e.Mode.IsRegular() && e.Err == "" {
			it.Hint = feedback.Bytes(float64(e.Size))
		}
		out = append(out, it)
	}
	return out
}

// PlainIcons returns the glyph of an entry, and its tone. They are in any font:
// ▸ for a directory, ◆ for a program or source code, ◇ for an image, video or
// sound, and ○ for anything else.
func PlainIcons(e Entry) (glyph string, tone style.Tone) {
	switch {
	case e.Err != "":
		return "✗", style.Danger
	case e.IsDir():
		return filekind.Dir, filekind.DirTone
	case !e.Mode.IsRegular():
		return "○", style.Warning
	}
	glyph, tone = filekind.Icon(e.Name)
	if tone == style.Neutral && e.Mode&0o111 != 0 {
		return "◆", style.Success
	}
	return glyph, tone
}
