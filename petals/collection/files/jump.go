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
	tea "charm.land/bubbletea/v2"
)

// jumpMost is how many paths a jump finds.
const jumpMost = 50_000

// walk finds the paths under a directory, those nearest to it first. It doesn't
// follow links, which can lead in circles or far away.
type walk struct {
	fsys   fs.FS
	from   string
	hidden bool
	dirs   bool // find only directories
	shows  func(name string) bool
}

// run sends the paths it finds, until there are jumpMost of them or ctx ends.
// Directories that can't be read are passed over.
func (w *walk) run(ctx context.Context, send func(...finder.Item)) error {
	n := 0
	for queue := []string{w.from}; len(queue) > 0 && n < jumpMost; {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir := queue[0]
		queue = queue[1:]
		des, _ := fs.ReadDir(w.fsys, dir)
		out := make([]finder.Item, 0, len(des))
		for _, de := range des {
			e := Entry{Path: join(dir, de.Name()), Name: de.Name(), Mode: de.Type()}
			if !fs.ValidPath(e.Path) || !w.hidden && e.Hidden() {
				continue
			}
			if e.IsDir() {
				queue = append(queue, e.Path)
			} else if w.dirs || !w.shows(e.Name) {
				continue
			}
			out = append(out, finder.Item{Key: e.Path, Text: w.label(&e)})
			n++
			if n == jumpMost {
				break
			}
		}
		send(out...)
	}
	return nil
}

// label returns the path of e from where the walk started, with a slash after a
// directory.
func (w *walk) label(e *Entry) string {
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
	w := &walk{fsys: m.fsys, from: m.dir, hidden: m.hidden, dirs: m.picks == Dirs, shows: m.globs.shows}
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
