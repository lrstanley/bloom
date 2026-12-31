// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command code shows source code and other files with the code viewer, edits them with the
// code editor, and shows all of their text on a minimap.
//
//	code [-vim] [-lsp command] [file]
//
// Without a file, there are four to choose from:
//
//   - server.go is in an editor. It has completions of the words in it, problems beside
//     its lines, blocks that fold, and who wrote a line and whether the tests run it.
//   - alerts.rules is in a language that only this program has. The program itself
//     highlights it, checks its names, completes them, and says what they are.
//   - server.log has 100,000 lines, in a viewer. Its errors and warnings are marked on
//     the map. A click on a mark goes to the line.
//   - suspicious.sh has what's put in a file to fool who reads it: escape sequences,
//     carriage returns, and characters that can't be seen or that turn the text around.
//     They're all drawn as codes, and never reach the terminal.
//
// The panel on the right has the options of the petals, and on its other page, the themes of
// bubbletint. The theme under the cursor is the one on screen, so going through them shows
// each.
//
// With -lsp, a language server completes, explains and checks a file, for example
// "code -lsp gopls main.go". It says what a name is while the mouse rests on it, and how a
// function is called while its arguments are typed. Going to a definition opens the file
// that it's in. The server runs in the current directory, so only use it with code that you
// trust.
//
// Keys: f6 goes from the text to the panel and back, and tab from option to option in it.
// f7 goes to the themes. f12 goes to a definition, and alt+, back to the file before.
// ctrl+s saves a file that was named, and ctrl+q quits, as :w and :q do with the keys of
// vim. f10 lists every key.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/input/editor/lsp"
	"bloomfx.dev/petals/input/editor/vim"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Save, Pane, Theme, Back, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Save:  key.New("app.save", "save", "ctrl+s").WithOrder(1),
		Pane:  key.New("app.pane", "options", "f6").WithOrder(1),
		Theme: key.New("app.theme", "themes", "f7").WithOrder(1),
		Back:  key.New("app.back", "previous file", "alt+,").WithSecondary(),
		// ctrl+c copies while something is selected in the editor.
		Quit: key.New("app.quit", "quit", "ctrl+q", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// file is a text that's open. Those that can't be edited have no editor.
type file struct {
	name, path string
	view       *code.View
	edit       *editor.Editor
	// lang is the built-in language of the text, or nil if it has a highlighter of its own.
	lang *lang.Language
	// by is what finds its colors, once colored is set.
	by      colors
	colored bool
	// known is what the language server knows of it, or nil. fixed is set for one that
	// isn't the user's to change.
	known *lsp.File
	fixed bool
}

// hasBlame reports whether it's known who wrote the lines, which it is for the sample.
func (f *file) hasBlame() bool { return f.name == "server.go" && f.path == "" }

func (f *file) focus() tea.Cmd { return f.view.Focus() }

func (f *file) focused() bool { return f.view.Focused() || f.view.Map().Focused() }

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	tint  *tint.Tint
	keys  keys

	files []*file
	at    int   // the one that's shown
	was   *file // and the one before
	tabs  *nav.Tabs[*file]
	panel *panel
	bar   *help.Bar
	help  *help.Overlay

	server *lsp.Server // or nil
}

func newModel(vimKeys bool) *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, tint: tint.TintTokyoNight, keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write), bloom.WithTooltips(bloom.Tooltips{}))
	m.bar = help.NewBar(m.ui)
	// ? is typed into the text.
	km := help.DefaultKeyMap()
	km.Toggle = km.Toggle.WithKeys("f10")
	m.help = help.NewOverlay(m.ui).KeyMap(km)
	// [ and ] are typed too.
	tk := nav.DefaultTabsKeyMap().FocusedOnly()
	tk.Prev = tk.Prev.WithKeys("ctrl+pgup").WithDisabled(false).WithSecondary()
	tk.Next = tk.Next.WithKeys("ctrl+pgdown").WithDisabled(false).WithSecondary()
	// The tabs don't take the focus: it goes to the text of the file.
	m.tabs = nav.NewTabs[*file]().Look(nav.Pill).KeyMap(tk).
		OnChange(func(msg nav.TabMsg[*file]) tea.Cmd { return tea.Batch(m.show(msg.Index), m.cur().focus()) }).
		OnClose(func(msg nav.CloseMsg[*file]) tea.Cmd { return m.closed(msg.Index) })
	m.panel = newPanel(m, vimKeys)
	return m
}

// samples opens the files that are shown when none is named.
func (m *model) samples() *model {
	m.edited("server.go", "", source())
	rules := m.edited("alerts.rules", "", rulesText)
	rules.edit.Language(rulesLanguage).Assist(rulesAssist())
	rules.lang = nil
	log := m.viewed("server.log", strings.Join(logLines(100_000), "\n")).view
	log.Highlighter(logHighlighter{}).Diagnostics(problems(log.Buffer(), map[string]code.Diagnostic{
		"ERROR": {Tone: style.Danger}, "WARN": {Tone: style.Warning},
	})...)
	sh := m.viewed("suspicious.sh", suspicious())
	sh.lang = lang.For(sh.name)
	m.show(0)
	m.cur().focus()
	return m
}

// viewed opens a text that can't be changed.
func (m *model) viewed(name, text string) *file {
	f := &file{name: name, view: code.New(text)}
	f.view.FocusFrom(&m.focus).Boxed(true)
	m.files = append(m.files, f)
	return f
}

// edited opens a text in an editor.
func (m *model) edited(name, path, text string) *file {
	f := &file{name: name, path: path, edit: editor.New(text), lang: lang.Detect(name, text)}
	f.view = f.edit.View()
	f.edit.FocusFrom(&m.focus).ScrollMargin(2).Language(f.lang).
		Assist(editor.Assist{Complete: editor.CompleteWords}).
		OnChange(func() tea.Cmd { m.check(f); return nil })
	f.view.Boxed(true)
	if vimKeys, _ := m.panel.keys.Value(); vimKeys {
		f.edit.Keys(vim.New())
	}
	m.files = append(m.files, f)
	m.check(f)
	return f
}

// check finds what's wrong in the sample, as a linter would.
func (m *model) check(f *file) {
	if f.path != "" || f.name != "server.go" {
		return
	}
	f.view.Diagnostics(problems(f.view.Buffer(), map[string]code.Diagnostic{
		"panic(": {Tone: style.Danger, Message: "a closed queue shouldn't end the program", Source: "lint"},
		"TODO":   {Tone: style.Warning, Message: "still to be done", Source: "lint"},
	})...)
}

// problems returns a diagnostic for each line with one of the words in it.
func problems(buf *bloom.Buffer, of map[string]code.Diagnostic) (out []code.Diagnostic) {
	for i := range buf.Len() {
		for word, d := range of {
			if at := strings.Index(buf.Text(i), word); at >= 0 {
				d.From, d.To = bloom.Pos{Line: i, Col: at}, bloom.Pos{Line: i, Col: at + len(strings.TrimSuffix(word, "("))}
				out = append(out, d)
			}
		}
	}
	return out
}

func (m *model) cur() *file { return m.files[m.at] }

// show shows a file.
func (m *model) show(i int) tea.Cmd {
	if i != m.at && m.at < len(m.files) {
		m.was = m.cur()
	}
	m.at = i
	return m.panel.apply(m)
}

// back shows the file that was shown before.
func (m *model) back() tea.Cmd {
	i := slices.Index(m.files, m.was)
	if i < 0 {
		return nil
	}
	return tea.Batch(m.show(i), m.cur().focus())
}

// titles returns a tab for each file.
func (m *model) titles() []nav.Tab[*file] {
	out := make([]nav.Tab[*file], len(m.files))
	for i, f := range m.files {
		out[i] = nav.Tab[*file]{Value: f, Label: f.name, Tip: f.path, Closable: i > 0 && f.path != "", Modified: f.edit != nil && f.edit.Modified()}
	}
	return out
}

func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.ui.Init()}
	for _, f := range m.files {
		if f.edit != nil {
			cmds = append(cmds, f.edit.Init())
		} else {
			cmds = append(cmds, f.view.Init())
		}
		if f.known != nil {
			cmds = append(cmds, f.known.Init())
		}
	}
	return tea.Batch(cmds...)
}

// savedMsg is sent once a file was written, or couldn't be.
type savedMsg struct{ err error }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, f := range m.files {
		var cmd tea.Cmd
		if f.edit != nil {
			cmd, _ = f.edit.Update(msg, m.ui.Frame())
		} else {
			cmd, _ = f.view.Update(msg, m.ui.Frame())
		}
		cmds = append(cmds, cmd)
		if f.known != nil {
			cmds = append(cmds, f.known.Update(msg, f.edit))
		}
	}
	cmds = append(cmds, m.panel.update(msg, m.ui.Frame()))
	m.follow()
	switch msg := msg.(type) {
	case savedMsg:
		if msg.err != nil {
			m.cur().edit.Note(msg.err.Error(), style.Danger)
			break
		}
		m.cur().edit.Saved().Note("saved", style.Success)
		m.check(m.cur())
		if f := m.cur(); f.known != nil {
			cmds = append(cmds, f.known.Saved())
		}
	case editor.OpenMsg:
		cmds = append(cmds, m.goTo(msg.Location))
	case openedMsg:
		cmds = append(cmds, m.opened(msg))
	case vim.CommandMsg:
		switch msg.Name {
		case "w":
			cmds = append(cmds, m.save())
		case "q":
			return m, tea.Quit
		default:
			m.cur().edit.Note("not a command: "+msg.Name, style.Danger)
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) canSave() bool { return m.cur().path != "" && !m.cur().fixed }

func (m *model) save() tea.Cmd {
	f := m.cur()
	if !m.canSave() {
		f.edit.Note(map[bool]string{true: "it isn't in this directory", false: "the sample isn't in a file"}[f.fixed], style.Warning)
		return nil
	}
	text := f.edit.Text()
	return func() tea.Msg {
		info, err := os.Stat(f.path)
		if err != nil {
			return savedMsg{err}
		}
		return savedMsg{os.WriteFile(f.path, []byte(text), info.Mode().Perm())}
	}
}

func (m *model) View() tea.View {
	f := m.cur()
	var page bloom.Child = f.view
	if f.edit != nil {
		page = f.edit
	}
	m.tabs.SetTabs(m.titles()...).Select(m.at)
	return m.ui.View(m.help.Attach(bloom.Column(
		bloom.Fixed(1, m.tabs),
		bloom.Fill(bloom.Row(
			bloom.Fill(page).Min(50),
			bloom.Fixed(panelWidth, m.panel).Collapsible(1),
		).Gap(1)),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(
		key.Do(m.keys.Save, m.save).When(m.canSave),
		key.Do(m.keys.Pane, func() tea.Cmd {
			if f.focused() {
				return m.panel.focus()
			}
			return f.focus()
		}),
		key.Do(m.keys.Theme, func() tea.Cmd { m.panel.open(themesPage); return m.panel.focus() }),
		key.Do(m.keys.Back, m.back).When(func() bool { return m.was != nil }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)))
}

func run() error {
	vimKeys := flag.Bool("vim", false, "use the keys of vim")
	server := flag.String("lsp", "", "the `command` that runs a language server for the file, such as gopls")
	flag.Parse()
	m := newModel(*vimKeys)
	path := flag.Arg(0)
	if path == "" {
		_, err := tea.NewProgram(m.samples()).Run()
		return err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	m.edited(filepath.Base(path), path, string(data))
	if command := strings.Fields(*server); len(command) > 0 {
		if m.server, err = start(command); err != nil {
			return err
		}
		defer m.server.Close()
		m.serve(m.cur())
	}
	m.show(0)
	m.cur().focus()
	_, err = tea.NewProgram(m).Run()
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
