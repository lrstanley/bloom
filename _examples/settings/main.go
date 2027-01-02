// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command settings is a tour of the props petal, which changes the settings of a program
// in place. They're those of an editor, and the pane beside them is the file they're kept
// in, config.toml.
//
// The file has only what was set. A setting in it has a mark: "●" if its value isn't the
// default, and "○" if it's the same. Changing a setting writes its key to the file.
// Resetting it takes the key out again, which isn't the same as writing the default.
//
// Keys: up and down move, left and right change a value, and enter flips, opens or types.
// "r" resets, "u" undoes, "/" searches, and "m" shows what's modified. "a" goes through the
// arrangements (sections, flat, split, tabs) and "v" through the looks (lines, detailed,
// cards, grid). "c" aligns the labels and the controls in the looks with columns, lines and
// grid. "f" hides the file, "w" has saving fail, and "q" quits.
package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/props"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Arrange, Look, Align, File, Fail, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Arrange: key.New("app.arrange", "arrange", "a"),
		Look:    key.New("app.look", "look", "v"),
		Align:   key.New("app.align", "align", "c"),
		File:    key.New("app.file", "file", "f").WithSecondary(),
		Fail:    key.New("app.fail", "fail to save", "w").WithSecondary(),
		Quit:    key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// file is the program's config file: what was set, by key. A real one is read and written
// with a library for its format.
type file struct {
	mu    sync.Mutex // saves run in commands
	set   map[string]any
	fails bool
}

func newFile() *file {
	return &file{set: map[string]any{
		"editor.tab-size":     2,
		"editor.wrap":         "off", // the same as the default
		"files.exclude":       "node_modules, dist",
		"appearance.contrast": 65,
		"terminal.shell":      "/usr/bin/fish",
	}}
}

// save writes changes, and removes the keys of those that were reset.
func (f *file) save(changes []props.Change) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fails {
		return errors.New("config.toml is read-only")
	}
	for _, c := range changes {
		if c.Unset {
			delete(f.set, c.Key)
		} else {
			f.set[c.Key] = c.Value
		}
	}
	return nil
}

func (f *file) has(k string) bool { _, ok := f.set[k]; return ok }

// String returns the file as it's on disk.
func (f *file) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var sb strings.Builder
	table := ""
	for _, k := range slices.Sorted(maps.Keys(f.set)) {
		t, name, _ := strings.Cut(k, ".")
		if t != table {
			if table != "" {
				sb.WriteByte('\n')
			}
			fmt.Fprintf(&sb, "[%s]\n", t)
			table = t
		}
		if s, ok := f.set[k].(string); ok {
			fmt.Fprintf(&sb, "%s = %q\n", name, s)
		} else {
			fmt.Fprintf(&sb, "%s = %v\n", name, f.set[k])
		}
	}
	return sb.String()
}

// config is the program's settings as it uses them.
type config struct {
	TabSize, ScrollOff, Contrast, Scrollback int
	Spaces, Numbers, Trim, Motion, Bell      bool
	Wrap, AutoSave, Theme, Cursor            string
	Exclude, Shell, Language                 string
}

// one returns a control that picks one of values.
func one(values ...string) *control.Choice[string] {
	opts := make([]control.Option[string], len(values))
	for i, v := range values {
		opts[i] = control.Option[string]{Label: v, Value: v}
	}
	return control.NewChoice(opts...)
}

// settings returns the settings of c, with their defaults.
func settings(c *config) []props.Item {
	return []props.Item{
		props.Category("Editor",
			props.Setting("editor.tab-size", "Tab size", input.NewNumber().Stepper(input.Arrows).Min(1).Max(8)).
				Bind(&c.TabSize).Default(4).Help("How many columns a tab takes."),
			props.Setting("editor.insert-spaces", "Insert spaces", control.NewSwitch("")).
				Bind(&c.Spaces).Default(true).Help("Insert spaces when tab is pressed."),
			props.Setting("editor.wrap", "Word wrap", one("off", "window", "column").Look(control.Cycle)).
				Bind(&c.Wrap).Default("off").Help("Where a line that's too long goes on to the next one."),
			props.Setting("editor.language", "Language server", input.NewText().Placeholder("found by itself")).
				Bind(&c.Language).Default("").Help("The command that starts the language server."),
			props.Category("Cursor",
				props.Setting("editor.cursor", "Cursor shape", one("bar", "block", "line").Look(control.Segments)).
					Bind(&c.Cursor).Default("bar").Help("How the cursor looks while typing."),
				props.Setting("editor.scroll-off", "Lines around the cursor", input.NewNumber().Stepper(input.Arrows).Min(0).Max(20)).
					Bind(&c.ScrollOff).Default(3).Help("How many lines stay in sight above and below the cursor."),
			),
		).Help("How text is shown and typed."),
		props.Category("Files",
			props.Setting("files.auto-save", "Auto save", dropdown.New(
				dropdown.Option[string]{Label: "off", Value: "off"},
				dropdown.Option[string]{Label: "after a delay", Value: "delay", Detail: "1s"},
				dropdown.Option[string]{Label: "as the focus leaves", Value: "focus"},
			)).
				Bind(&c.AutoSave).Default("off").Help("When a file with changes is saved by itself."),
			props.Setting("files.exclude", "Exclude", input.NewText()).
				Bind(&c.Exclude).Default("node_modules").Terms("ignore hide").
				Help("Directories that are left out of the file tree and the search."),
			props.Setting("files.trim", "Trim trailing spaces", control.NewSwitch("")).
				Bind(&c.Trim).Default(true).Help("Remove the spaces at the end of each line as a file is saved."),
		).Help("How files are found and saved."),
		props.Category("Appearance",
			props.Setting("appearance.theme", "Theme", dropdown.New(
				dropdown.Option[string]{Label: "Tokyo Night", Value: "tokyo-night"},
				dropdown.Option[string]{Label: "Catppuccin", Value: "catppuccin"},
				dropdown.Option[string]{Label: "Gruvbox", Value: "gruvbox"},
				dropdown.Option[string]{Label: "Nord", Value: "nord"},
			)).
				Bind(&c.Theme).Default("tokyo-night").Terms("color scheme").Overridden("--theme").
				Help("The colors of everything."),
			props.Setting("appearance.contrast", "Contrast", control.NewSlider()).
				Bind(&c.Contrast).Default(50).Help("How much the text stands out from the background."),
			props.Setting("appearance.line-numbers", "Line numbers", control.NewSwitch("")).
				Bind(&c.Numbers).Default(true).Help("Show the number of each line beside it."),
			props.Setting("appearance.motion", "Animations", control.NewSwitch("")).
				Bind(&c.Motion).Default(true).Help("Slide and fade what opens, closes and moves."),
		).Help("How the editor looks."),
		props.Category("Terminal",
			props.Setting("terminal.shell", "Shell", input.NewText()).
				Bind(&c.Shell).Default("/bin/sh").Tag("restart").Help("The program that a new terminal runs."),
			props.Setting("terminal.scrollback", "Scrollback", input.NewNumber().Stepper(input.Arrows).Min(0).Max(100000).Step(500).Thousands(",").Suffix("lines")).
				Bind(&c.Scrollback).Default(10000).Help("How many lines of output are kept."),
			props.Setting("terminal.bell", "Bell", control.NewSwitch("")).
				Bind(&c.Bell).Default(false).Locked("managed by your organization").
				Help("Ring as a program asks for it."),
		).Help("The terminal in the editor."),
	}
}

// fileWidth is how wide the pane of the file is.
const fileWidth = 34

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	file   *file
	config config
	props  *props.Model

	arrange  props.Arrangement
	look     props.Look
	align    int // in aligns
	hideFile bool
	bar      *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), file: newFile()}
	// What the program gets from its file and its defaults.
	m.config = config{
		TabSize: 2, ScrollOff: 3, Contrast: 65, Scrollback: 10000,
		Spaces: true, Numbers: true, Trim: true, Motion: true,
		Wrap: "off", AutoSave: "off", Theme: "tokyo-night", Cursor: "bar",
		Exclude: "node_modules, dist", Shell: "/usr/bin/fish",
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.props = props.New(settings(&m.config)...).
		Title("Settings").Boxed(true).FocusFrom(&m.focus).
		IsSet(m.file.has).SaveWith(m.file.save)
	m.props.Focus()
	m.bar = help.NewBar(m.ui)
	return m
}

// aligns are where the labels and the controls can be in their columns.
var aligns = [][2]lipgloss.Position{
	{lipgloss.Left, lipgloss.Left},
	{lipgloss.Left, lipgloss.Center},
	{lipgloss.Left, lipgloss.Right},
	{lipgloss.Right, lipgloss.Left},
}

func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Arrange, func() tea.Cmd {
			all := props.Arrangements()
			m.arrange = all[(int(m.arrange)+1)%len(all)]
			m.props.Arrange(m.arrange)
			return nil
		}),
		key.Do(m.keys.Look, func() tea.Cmd {
			all := props.Looks()
			m.look = all[(int(m.look)+1)%len(all)]
			m.props.Fields(input.Inset).Look(m.look)
			return nil
		}),
		key.Do(m.keys.Align, func() tea.Cmd {
			m.align = (m.align + 1) % len(aligns)
			m.props.Align(aligns[m.align][0], aligns[m.align][1])
			return nil
		}),
		key.Do(m.keys.File, func() tea.Cmd { m.hideFile = !m.hideFile; return nil }),
		key.Do(m.keys.Fail, func() tea.Cmd {
			m.file.mu.Lock()
			defer m.file.mu.Unlock()
			m.file.fails = !m.file.fails
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	changed, _ := m.props.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, changed)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	return bloom.Column(
		bloom.Fill(bloom.LayoutFunc(m.panes)),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Keys(m.handlers()...)
}

// panes puts the file beside the settings, unless that leaves too little for them.
func (m *model) panes(ctx bloom.Context) bloom.Child {
	panes := []bloom.Child{bloom.Fill(m.props)}
	if !m.hideFile && ctx.Width() >= 50+fileWidth {
		file := bloom.Box(m.theme.Frame(style.Neutral, style.Idle).Padding(0, 1), bloom.Text(m.file.String()).Style(m.theme.Muted()).NoWrap()).
			Edge(bloom.Top, bloom.Start, bloom.Text(" config.toml ").Style(m.theme.Heading()))
		panes = append(panes, bloom.Fixed(fileWidth, file))
	}
	return bloom.Row(panes...)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
