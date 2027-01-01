// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"context"
	"io/fs"
	"strings"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
)

// jumpMost is how many paths a jump finds, so that the root of a disk doesn't fill
// the memory.
const jumpMost = 1_000_000

// search finds the paths under a directory, those nearest to it first. It doesn't
// follow links, which can lead in circles or far away.
type search struct {
	fsys  fs.FS
	from  string
	skip  walk.Skip
	dirs  bool // find only directories
	shows func(name string) bool
	most  int
}

// run sends the paths it finds, until there are as many as it may find or ctx
// ends. Directories that can't be read are passed over.
func (w *search) run(ctx context.Context, send func(...finder.Item)) error {
	n := 0
	err := walk.Walk(ctx, w.fsys, w.from, walk.Options{Skip: w.skip}, func(found []walk.Entry) error {
		out := make([]finder.Item, 0, len(found))
		for i := range found {
			e := &found[i]
			if !e.IsDir() && (w.dirs || !w.shows(e.Name())) {
				continue
			}
			out = append(out, finder.Item{Key: e.Path, Text: w.label(e)})
			n++
			if n == w.most {
				send(out...)
				return fs.SkipAll
			}
		}
		send(out...)
		return nil
	})
	if ctx.Err() == nil {
		return nil //nolint:nilerr // the browser says why the directory can't be read
	}
	return err
}

// label returns the path of e from where the walk started, with a slash after a
// directory.
func (w *search) label(e *walk.Entry) string {
	label := e.Path
	if w.from != "." {
		label = label[len(w.from)+1:]
	}
	if label = Clean(label); e.IsDir() {
		label += "/"
	}
	return label
}

// Jump opens a search for a path anywhere under the current directory, as z
// does. A [finder.Model] takes the place of the rows until a path is chosen, or
// esc closes it.
func (m *Model) Jump() tea.Cmd {
	if m.jump != nil {
		return nil
	}
	w := &search{fsys: m.fsys, from: m.dir, skip: m.skip, dirs: m.picks == Dirs, shows: m.globs.shows, most: m.most}
	// It keeps the ID it's made with, so that what an earlier jump still sends
	// doesn't reach this one.
	m.jump = finder.New().
		StylesFunc(func(style.Scope) finder.Styles { return m.drawn.Jump }).
		KeyMap(m.jumpKeys()).
		Rebind(m.lookup).
		Matcher(matcher).
		Placeholder("Find a path").
		Empty("Nothing below here").
		OnMove(func(finder.MoveMsg) tea.Cmd { return nil }).
		OnPick(func(msg finder.PickMsg) tea.Cmd { return m.jumpTo(msg.Items[0]) }).
		OnCancel(func(finder.CancelMsg) tea.Cmd { m.closeJump(); return nil })
	m.focusRows()
	return m.jump.Load(w.run)
}

// jumpKeys returns the finder's keys, with the browser's own to go to a path and
// to close it. Esc closes it at once, also with a query.
func (m *Model) jumpKeys() finder.KeyMap {
	k, km := m.keys.Get(), finder.DefaultKeyMap()
	km.Pick, km.Cancel, km.Clear = k.JumpGo, k.JumpClose, key.Binding{}
	return km
}

// jumpTo goes to the path of it, and closes the search. It goes into a
// directory, and puts the cursor on a file.
func (m *Model) jumpTo(it finder.Item) tea.Cmd {
	m.closeJump()
	return m.open(it.Key, strings.HasSuffix(it.Text, "/"))
}

// closeJump closes the search, if it's open.
func (m *Model) closeJump() {
	if m.jump != nil {
		m.jump.Stop()
		m.jump = nil
	}
}
