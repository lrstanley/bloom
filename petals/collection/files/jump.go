// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"context"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	tea "charm.land/bubbletea/v2"
)

const (
	// jumpMost is how many paths a jump finds.
	jumpMost = 50_000
	// jumpFirst is how long the search runs before it shows what it found. Each
	// time after that is twice as long, because all the paths are matched
	// again.
	jumpFirst = 60 * time.Millisecond
)

// jump is a search for a path anywhere under the current directory.
type jump struct {
	list  *list.Model
	found []found
	stop  context.CancelFunc
	walk  *walk
	more  bool // whether the search is still going
}

// found is a path that a jump found.
type found struct {
	path, label string // the label is relative to where the jump started
}

// jumpMsg has what a step of the search found, and what the next one needs.
type jumpMsg struct {
	id    bloom.ID
	walk  *walk
	found []found
	more  bool
	ctx   context.Context //nolint:containedctx // it's passed on to the next step
	d     time.Duration
}

// walk finds the paths under a directory, those nearest to it first. It doesn't
// follow links, which can lead in circles or far away.
type walk struct {
	fsys   fs.FS
	from   string
	hidden bool
	dirs   bool // find only directories
	shows  func(name string) bool

	queue []string
	n     int // how many it has found
}

// step looks for more paths for d. It returns them, and whether there can be
// more. Directories that can't be read are passed over.
func (w *walk) step(ctx context.Context, d time.Duration) ([]found, bool) {
	var out []found
	for end := time.Now().Add(d); len(w.queue) > 0 && w.n < jumpMost; {
		if ctx.Err() != nil {
			return nil, false
		}
		dir := w.queue[0]
		w.queue = w.queue[1:]
		des, _ := fs.ReadDir(w.fsys, dir)
		for _, de := range des {
			e := Entry{Path: join(dir, de.Name()), Name: de.Name(), Mode: de.Type()}
			if !fs.ValidPath(e.Path) || !w.hidden && e.Hidden() {
				continue
			}
			if e.IsDir() {
				w.queue = append(w.queue, e.Path)
			} else if w.dirs || !w.shows(e.Name) {
				continue
			}
			label := e.Path
			if w.from != "." {
				label = label[len(w.from)+1:]
			}
			if label = Clean(label); e.IsDir() {
				label += "/"
			}
			out = append(out, found{e.Path, label})
			w.n++
			if w.n == jumpMost {
				return out, false
			}
		}
		if time.Now().After(end) {
			break
		}
	}
	return out, len(w.queue) > 0
}

// Jump opens a search for a path anywhere under the current directory, as z
// does. The list of paths takes the place of the rows until one is chosen, or
// esc closes it.
func (m *Model) Jump() tea.Cmd {
	if m.jump != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &walk{
		fsys: m.fsys, from: m.dir, hidden: m.hidden, dirs: m.picks == Dirs,
		shows: m.globs.shows, queue: []string{m.dir},
	}
	j := &jump{stop: cancel, walk: w, more: true}
	j.list = list.New(nil).SetID(m.id.Sub("jump")).
		StylesFunc(func(style.Scope) list.Styles { return m.drawn.Jump }).
		KeyMap(list.KeyMap{}). // enter and esc are the browser's while it's open
		Rebind(m.lookup).
		Matcher(matcher).
		Empty("Looking…", "").NoMatch("No path matches").
		ActivateOnDoubleClick(true).
		OnMove(func(list.Event) tea.Cmd { return nil }).
		OnActivate(func(list.Event) tea.Cmd { return m.jumpGo() }).
		OpenFilter()
	m.jump = j
	m.focusRows()
	return j.next(ctx, m.id, jumpFirst)
}

// next returns the command that looks for d, and then goes on.
func (j *jump) next(ctx context.Context, id bloom.ID, d time.Duration) tea.Cmd {
	w := j.walk
	return func() tea.Msg {
		out, more := w.step(ctx, d)
		return jumpMsg{id, w, out, more, ctx, d}
	}
}

// jumped adds what a step of the search found.
func (m *Model) jumped(msg jumpMsg) tea.Cmd {
	j := m.jump
	if j == nil || j.walk != msg.walk {
		return nil
	}
	j.found, j.more = append(j.found, msg.found...), msg.more
	j.list.SetSource(list.Of(j.found, func(f found) list.Item {
		return list.Item{Key: f.path, Title: f.label}
	}))
	if !msg.more {
		j.list.Empty("Nothing below here", "")
		return nil
	}
	return j.next(msg.ctx, m.id, 2*msg.d)
}

// jumpGo goes to the path under the cursor, and closes the search. It goes into
// a directory, and puts the cursor on a file.
func (m *Model) jumpGo() tea.Cmd {
	it, p, ok := m.jump.list.Cursor()
	if !ok {
		return nil
	}
	m.closeJump()
	return m.open(p, strings.HasSuffix(it.Title, "/"))
}

// closeJump closes the search, if it's open.
func (m *Model) closeJump() {
	if m.jump != nil {
		m.jump.stop()
		m.jump = nil
	}
}

// count returns how many paths the search has found, for the footer.
func (j *jump) count() string {
	s := strconv.Itoa(len(j.found)) + " paths"
	if len(j.found) == 1 {
		s = "1 path"
	}
	switch {
	case j.more:
		return s + ", looking…"
	case len(j.found) >= jumpMost:
		return s + ", and more that aren't listed"
	}
	return s
}
