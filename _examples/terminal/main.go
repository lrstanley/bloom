// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command terminal runs shells, or any other program, with the terminal petal, each in a tab.
//
//	terminal [command [argument ...]]
//
// A tab has the title that its program sets, how far the program is, and a mark when it rang
// the bell out of sight. A tab closes when its program ends well. If it didn't, the tab stays,
// and the program can be started again.
//
// Keys: the program gets all of them, but for alt+t, which opens a tab, alt+w, which closes it,
// ctrl+pgup and ctrl+pgdown, which go through the tabs, and shift+pgup and shift+pgdown, which
// scroll. ctrl+\ takes the keyboard from the program. The arrows then scroll, [ and ] go to
// where commands were typed in a shell that tells, y copies, ? lists every key, and q quits.
// The mouse selects text, unless the program asks for it, and then does with shift held.
package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// fps is how often the terminals are drawn at most, which is as often as Bubble Tea can.
const fps = 120

// The app's keys. Those but the last also work while a program has the keyboard.
var (
	open  = key.Register(key.New("app.open", "new tab", "alt+t"))
	shut  = key.Register(key.New("app.close", "close tab", "alt+w"))
	prev  = key.Register(key.New("app.prev", "previous tab", "ctrl+pgup").WithGroup("tabs"))
	next  = key.Register(key.New("app.next", "next tab", "ctrl+pgdown").WithGroup("tabs"))
	leave = key.Register(key.New("app.quit", "quit", "q", "ctrl+c").WithPriority().WithOrder(1))
)

type model struct {
	ui      *bloom.Root
	focus   bloom.Focus
	bar     *help.Bar
	help    *help.Overlay
	program terminal.Program
	name    string // of a tab whose program has set no title
	tabs    *nav.Tabs[bloom.ID]
	views   []*terminal.View // in the order of the tabs
}

func newModel(name string, program terminal.Program) *model {
	m := &model{program: program, name: name}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write), bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar, m.help = help.NewBar(m.ui), help.NewOverlay(m.ui)
	m.tabs = nav.NewTabs[bloom.ID]().KeyMap(nav.DefaultTabsKeyMap().FocusedOnly()).
		OnChange(func(nav.TabMsg[bloom.ID]) tea.Cmd { m.show(); return nil }).
		OnClose(func(msg nav.CloseMsg[bloom.ID]) tea.Cmd { return m.close(msg.Value) })
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.open()) }

// open opens a tab.
func (m *model) open() tea.Cmd {
	v := terminal.New(ghostty.New, m.program).Title(m.name).Look(terminal.Bordered).HideHints(true).FPS(fps).FocusFrom(&m.focus)
	v.Keys(m.handlers()...)
	m.views = append(m.views, v)
	m.label()
	m.tabs.SetValue(v.ID())
	m.show()
	return v.Start()
}

// close closes the tab of a view, and the program with the last one.
func (m *model) close(id bloom.ID) tea.Cmd {
	i := m.index(id)
	if i < 0 {
		return nil
	}
	m.views[i].Close()
	m.views = slices.Delete(m.views, i, i+1)
	if len(m.views) == 0 {
		return tea.Quit
	}
	m.tabs.Remove(i)
	m.show()
	return nil
}

func (m *model) index(id bloom.ID) int {
	return slices.IndexFunc(m.views, func(v *terminal.View) bool { return v.ID() == id })
}

// current returns the view that shows.
func (m *model) current() *terminal.View {
	id, _ := m.tabs.Value()
	return m.views[max(m.index(id), 0)]
}

// show gives the focus to the view whose tab is open.
func (m *model) show() { m.focus.Set(m.current().ID()) }

// label has the tabs say what the programs in them do.
func (m *model) label() {
	tabs := make([]nav.Tab[bloom.ID], len(m.views))
	for i, v := range m.views {
		st := v.State()
		t := nav.Tab[bloom.ID]{Value: v.ID(), Label: st.Title, Closable: true, Tip: st.Title}
		if t.Label == "" {
			t.Label = m.name
		}
		switch p := st.Progress; {
		case v.Rang():
			t.Badge, t.Tone = "bell", style.Warning
		case p.State == terminal.ProgressError:
			t.Badge, t.Tone = "failed", style.Danger
		case p.State == terminal.ProgressBusy:
			t.Badge, t.Tone = "…", style.Info
		case p.State != terminal.ProgressNone:
			t.Badge, t.Tone = strconv.Itoa(p.Percent)+"%", style.Info
		}
		tabs[i] = t
	}
	m.tabs.SetTabs(tabs...)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, v := range slices.Clone(m.views) {
		cmd, _ := v.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	if msg, ok := msg.(terminal.ExitMsg); ok && msg.OK() {
		cmds = append(cmds, m.close(msg.ID))
	}
	if len(m.views) > 0 {
		m.label()
	}
	return m, tea.Batch(cmds...)
}

// handlers returns the bindings for while a program has the keyboard, and for while it doesn't.
func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(open, m.open),
		key.Do(shut, func() tea.Cmd { return m.close(m.current().ID()) }),
		key.Do(prev, m.tabs.Prev), key.Do(next, m.tabs.Next),
	}
}

func (m *model) View() tea.View {
	if len(m.views) == 0 {
		return tea.NewView("")
	}
	quit := key.Do(leave, func() tea.Cmd { return tea.Quit })
	v := m.ui.View(m.help.Attach(bloom.Box(m.ui.Theme().Fill(), bloom.Column(
		bloom.Auto(m.tabs),
		bloom.Fill(m.current()),
		bloom.Fixed(1, m.bar),
	)).Keys(quit)))
	st := m.current().State()
	v.WindowTitle, v.ProgressBar = "terminal", st.Progress.Bar()
	v.ReportFocus = true // for programs that ask for it, and so for key releases
	v.KeyboardEnhancements.ReportEventTypes = true
	return v
}

// Close ends all programs.
func (m *model) Close() {
	for _, v := range m.views {
		v.Close()
	}
}

func main() {
	name, program := "shell", terminal.Shell()
	if args := os.Args[1:]; len(args) > 0 {
		name, program = strings.Join(args, " "), terminal.Exec(args[0], args[1:]...)
	}
	m := newModel(name, program)
	_, err := tea.NewProgram(m, tea.WithFPS(fps)).Run()
	m.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
