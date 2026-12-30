// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command treetable is a tour of the treetable petal, as a disk usage tool.
//
//   - Each directory shows the size of everything inside it, and a bar for
//     how much of its parent it takes up. Sorting keeps every file in its
//     directory.
//   - Enter, or a click on its arrow, opens a directory. Right opens one and
//     then steps into it, and left goes back out. The directories that the top
//     row is in stay above it.
//   - Typing after / filters the files, keeps the directories they're in, and
//     adds up the matches in the footer.
//   - Space marks files, or a directory with everything in it. d deletes what's
//     marked, or what's under the cursor, and the sizes and shares follow.
//
// Keys: the arrows (or h, j, k and l) move, and open and close directories. z
// folds a directory and Z folds them all. s sorts by the next column and S
// reverses the order, space marks, / filters, and d deletes. v changes the
// look, r puts back what was deleted, and q quits.
package main

import (
	"fmt"
	"os"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/collection/treetable"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Delete, Look, Restore, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Delete:  key.New("app.delete", "delete", "d"),
		Look:    key.New("app.look", "look", "v"),
		Restore: key.New("app.restore", "restore", "r"),
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// file is a row of the table: a file with a size, or a directory with files.
type file struct {
	path, name, owner string
	size              float64
	updated           time.Duration
	files             []*file
}

func dir(name, owner string, updated time.Duration, files ...*file) *file {
	return &file{name: name + "/", owner: owner, updated: updated, files: files}
}

const day = 24 * time.Hour

// The files' owners.
const (
	mara  = "mara"
	joel  = "joel"
	priya = "priya"
	tomas = "tomas"
)

// disk returns the files on the disk, with their paths filled in.
func disk() []*file {
	files := []*file{
		dir("node_modules", mara, 2*day,
			dir("typescript", mara, 9*day,
				&file{name: "tsc.js", owner: mara, size: 6.2e6, updated: 9 * day},
				&file{name: "tsserver.js", owner: mara, size: 9.8e6, updated: 9 * day},
				&file{name: "locales.json", owner: mara, size: 7.4e6, updated: 9 * day},
			),
			dir("esbuild", mara, 2*day,
				&file{name: "esbuild", owner: "root", size: 9.9e6, updated: 2 * day},
			),
			dir("react-dom", mara, 30*day,
				&file{name: "client.js", owner: mara, size: 1.1e6, updated: 30 * day},
				&file{name: "server.js", owner: mara, size: 6.4e5, updated: 30 * day},
			),
		),
		dir(".git", joel, time.Hour,
			dir("objects", joel, time.Hour,
				&file{name: "pack-8f3a.pack", owner: joel, size: 1.38e7, updated: 6 * day},
				&file{name: "pack-c01d.pack", owner: joel, size: 4.1e6, updated: time.Hour},
			),
			&file{name: "index", owner: joel, size: 2.4e5, updated: time.Hour},
		),
		dir("assets", priya, 12*day,
			&file{name: "hero.mp4", owner: priya, size: 8.6e6, updated: 12 * day},
			&file{name: "logo.svg", owner: priya, size: 1.8e4, updated: 90 * day},
			&file{name: "inter.woff2", owner: priya, size: 3.1e5, updated: 90 * day},
		),
		dir("src", mara, 4*time.Minute,
			dir("views", tomas, 4*time.Minute,
				&file{name: "table.tsx", owner: tomas, size: 2.1e4, updated: 4 * time.Minute},
				&file{name: "tree.tsx", owner: tomas, size: 1.4e4, updated: 26 * time.Hour},
			),
			&file{name: "main.tsx", owner: mara, size: 3.2e3, updated: 3 * day},
			&file{name: "store.ts", owner: joel, size: 9.6e3, updated: 5 * time.Hour},
		),
		{name: "package-lock.json", owner: mara, size: 4.2e5, updated: 2 * day},
		{name: "README.md", owner: joel, size: 5.1e3, updated: 40 * day},
	}
	var place func(files []*file, in string)
	place = func(files []*file, in string) {
		for _, f := range files {
			f.path = in + f.name
			place(f.files, f.path)
		}
	}
	place(files, "")
	return files
}

// looks are the table's looks. v cycles through them.
var looks = []struct {
	name  string
	guide collection.Guide
	zebra bool
}{
	{name: "arrows"},
	{name: "guides", guide: collection.GuideRounded},
	{name: "zebra", zebra: true},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	table *table.Model[*file]
	bar   *help.Bar
	look  int
	last  string
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "enter opens · space marks · d deletes"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	size := func(f *file) float64 { return f.size }
	m.table = treetable.New(
		func(f *file) []*file { return f.files },
		table.NewColumn("NAME", func(f *file) string { return f.name }).Sortable().Pin().Min(14).Grow(1),
		treetable.Sum("SIZE", size, feedback.Bytes),
		treetable.Share("SHARE", size, heat).Grow(1).Max(24),
		table.NewColumn("OWNER", func(f *file) string { return f.owner }).Sortable().Collapse(1),
		table.NewColumn("UPDATED", func(f *file) string { return ago(f.updated) }).
			Sort(func(a, b *file) int { return int(a.updated - b.updated) }).Collapse(2),
	).Key(func(f *file) string { return f.path }).SetRows(disk()).SortBy(1, true).
		SetID("files").FocusFrom(&m.focus).Title("~/code/web").Selection(table.SelectMultiple).
		Boxed(true).Joined(true).Footer(true).Sticky(true).NoMatch("No files match").
		OnExpand(func(msg table.ExpandMsg[*file]) tea.Cmd {
			if msg.Expanded {
				m.last = fmt.Sprintf("%s has %d inside", msg.Row.name, len(msg.Row.files))
			} else {
				m.last = "closed " + msg.Row.name
			}
			return nil
		}).
		OnSelect(func(msg table.SelectMsg) tea.Cmd {
			m.last = fmt.Sprintf("%d marked", len(msg.Keys))
			return nil
		}).
		OnActivate(func(e table.Event[*file]) tea.Cmd {
			m.last = "opened " + e.Row.path
			return nil
		})
	m.table.SetExpanded("node_modules/", true)
	m.table.Focus()
	m.bar = help.NewBar(m.ui)
	return m
}

// heat returns the tone of a bar, which runs from green to red as a file takes
// up more of its directory.
func heat(share float64) style.Tone {
	switch {
	case share >= 0.6:
		return style.Danger
	case share >= 0.3:
		return style.Warning
	}
	return style.Success
}

func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < day:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d/day))
}

// deleteMarked deletes the files marked, or the one under the cursor if there
// are none.
func (m *model) deleteMarked() {
	paths := m.table.Selected()
	if len(paths) == 0 {
		_, path, ok := m.table.CursorRow()
		if !ok {
			return
		}
		paths = []string{path}
	}
	gone := make(map[string]bool, len(paths))
	for _, path := range paths {
		gone[path] = true
	}
	var without func(files []*file) []*file
	without = func(files []*file) []*file {
		files = slices.DeleteFunc(files, func(f *file) bool { return gone[f.path] })
		for _, f := range files {
			f.files = without(f.files)
		}
		return files
	}
	m.table.SetSelected().SetRows(without(m.table.Rows()))
	m.last = "deleted " + paths[0]
	if len(paths) > 1 {
		m.last = fmt.Sprintf("deleted %d", len(paths))
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// The table takes text pasted into the open filter.
	if tcmd, used := m.table.Update(msg, m.ui.Frame()); used {
		cmd = tea.Batch(cmd, tcmd)
	}
	return m, cmd
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "treetable"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)
	body := bloom.Box(panel.Fill().Padding(1, 2), m.table).Theme(panel)
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+looks[m.look].name+" · "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(bloom.Fill(body), bloom.Fixed(1, footer))).ID("app").Keys(
		key.Do(m.keys.Delete, func() tea.Cmd { m.deleteMarked(); return nil }),
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % len(looks)
			m.table.Guides(looks[m.look].guide).Zebra(looks[m.look].zebra)
			return nil
		}),
		key.Do(m.keys.Restore, func() tea.Cmd {
			m.table.SetRows(disk())
			m.last = "restored"
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
