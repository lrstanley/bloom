// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command files is a tour of the files petal, as a browser of a project's
// files, and a dialog that picks one of them.
//
//   - The columns are the parent directory, the current one, and a preview of
//     what's under the cursor. Right goes into a directory, and left back out.
//   - Go files are highlighted, and images drawn, by the terminal if it can. A
//     file that may hold a secret shows only after v.
//   - Space marks files, in as many directories as you like. z finds a path
//     anywhere below, / filters, and b lists the bookmarks.
//   - Hidden files, and those that .gitignore ignores, don't show. The keys . and i
//     change that, and I hides what a program generated.
//   - t switches between columns and a tree, and a opens a picker in a dialog,
//     which takes only images.
//
// Without arguments, it browses a project in memory. With a directory, it
// browses the disk from there, and with -confine it can't leave the directory:
//
//	go run ./files
//	go run ./files ~/code
//	go run ./files -confine ~/Downloads
//
// The icons are those of a Nerd Font if one is installed, and otherwise plain
// ones. Set NERD_FONTS to true or false to choose.
//
// Keys: the arrows (or h, j, k and l) move, and q quits.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/highlight"
	"bloomfx.dev/bloom/_examples/internal/project"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/files"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Attach, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:   key.New("app.look", "tree", "t"),
		Attach: key.New("app.attach", "attach an image", "a"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	keys  keys

	files  *files.Model
	picker *files.Model
	attach *overlay.Dialog
	bar    *help.Bar
	look   files.Look
	last   string
}

// newModel returns a browser of fsys that starts in the directory at. root
// names the top of fsys. nerd has it use the icons of a Nerd Font.
func newModel(fsys fs.FS, root, at string, nerd bool) *model {
	m := &model{keys: defaultKeys(), last: "nothing picked yet"}
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)

	m.files = files.New(fsys).Root(root).At(at).SetID("files").FocusFrom(&m.focus).
		Multiple(true).Boxed(true).
		Highlight(highlight.New(t)).
		Bookmarks(files.Bookmark{Path: at, Label: "Start"}).
		OnPick(func(msg files.PickMsg) tea.Cmd {
			names := make([]string, len(msg.Entries))
			for i, e := range msg.Entries {
				names[i] = e.Label()
			}
			m.last = "picked " + strings.Join(names, ", ")
			return nil
		})
	m.files.Focus()

	// A dialog is as large as what's in it asks for, which for the picker would
	// change with each directory. A fixed size keeps it still.
	m.picker = files.New(fsys).Root(root).At(at).SetID("picker").FocusFrom(&m.focus).
		Look(files.Single).
		Reject(func(e files.Entry) string {
			switch name := strings.ToLower(e.Name); {
			case e.IsDir(), strings.HasSuffix(name, ".png"), strings.HasSuffix(name, ".jpg"):
				return ""
			}
			return "not an image"
		}).
		OnPick(func(msg files.PickMsg) tea.Cmd {
			m.last = "attached " + msg.Entries[0].Label()
			return m.attach.Close()
		})
	if nerd {
		m.files.Icons(nerdIcons)
		m.picker.Icons(nerdIcons)
	}
	m.attach = overlay.NewDialog(m.ui, "Attach an image").Focus(&m.focus).Max(64, 0).
		Body(bloom.Row(bloom.Fixed(58, bloom.Column(bloom.Fixed(12, m.picker))))).
		Action("Attach", key.Binding{}, func(overlay.AnswerMsg) tea.Cmd { return m.picker.Pick() }).
		KeepOpen(true)
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.files.Init(), tea.RequestImageSupport)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	add := func(cmd tea.Cmd, _ bool) { cmds = append(cmds, cmd) }
	add(m.files.Update(msg, m.ui.Frame()))
	add(m.picker.Update(msg, m.ui.Frame()))
	add(m.attach.Update(msg, m.ui.Frame()))
	return m, tea.Batch(cmds...)
}

// openPicker opens the dialog, with the focus on the files in it.
func (m *model) openPicker() tea.Cmd {
	return tea.Batch(m.attach.Open(), m.picker.Focus(), m.picker.Init())
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "files"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true)).Truncate()).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	page := bloom.Column(bloom.Fill(m.files), bloom.Fixed(1, footer))
	return bloom.Box(t.Fill(), m.attach.Attach(page)).ID("app").Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = files.Tree - m.look // back and forth from Miller, which is 0
			m.files.Look(m.look)
			return nil
		}),
		key.Do(m.keys.Attach, m.openPicker),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	)
}

func run() error {
	confine := flag.Bool("confine", false, "stay in the directory, and don't follow links out of it")
	flag.Parse()
	nerd := hasNerdFont()
	var m *model
	switch dir := flag.Arg(0); {
	case dir == "":
		m = newModel(project.Home(), "~", "code/bloom", nerd)
	case *confine:
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		m = newModel(root.FS(), dir, ".", nerd)
	default:
		disk, at, err := files.DiskOf(dir)
		if err != nil {
			return err
		}
		m = newModel(disk.FS(), string(disk), at, nerd)
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
