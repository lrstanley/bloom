// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command desktop demonstrates windows as layers, in a small desktop
// environment. Windows can be:
//
//   - dragged by their title bars, and stay where they are dropped
//   - resized from their bottom right corners
//   - brought to the front with a click
//   - minimized to a taskbar
//   - maximized with a double click on the title
//   - snapped to half of the screen by dragging them against its left or
//     right edge, or made to fill it by dragging them against the top
//   - closed
//
// A right click opens a menu: on a title bar or a window's button on the
// taskbar, for what can be done with the window; on a file, an icon, the
// taskbar or the wallpaper, for what can be done with those.
//
// Most apps are petals in a window: a file browser, an editor, a reader of
// Markdown, and lists. The files are on a disk in memory, which they share, so
// what's typed in one window shows in another.
//
// Some windows have a program in them: the user's shell, or one of the other
// examples. They keep running while they're moved, covered or minimized. A
// program's title is that of its window, its progress shows on the title bar
// and the taskbar, and its bell on the taskbar. What it notifies the user of is
// a toast, and so is that a file was deleted, to undo it. One of the examples is the desktop itself, in the same process.
//
// The desktop starts up behind a splash. A start menu on the taskbar opens
// apps and logs out, which shuts the desktop down behind the splash again. A
// settings app changes the theme.
//
// Each part of the desktop is a component of its own, in internal:
//
//   - theme: the styles, made from the bloom/style theme of a tint. The model
//     and every component keep a copy. A theme.ChangeMsg, passed down through
//     Update, gives each of them the new styles.
//   - wm: the window manager. It keeps the windows, draws each as a layer of
//     the desktop's overlay, and moves, resizes, and snaps them. It also has
//     the key bindings for the window in front.
//   - apps: the apps the windows show, their disk, and the desktop's icons.
//     Console is the one with a program in it, and examples lists the examples
//     to run.
//   - popup: the message that opens the context menu, for all of these.
//   - calc: the calculator app.
//   - taskbar and startmenu: the bar along the bottom, and its start menu.
//   - splash: the splash, and the desktop turning on and off behind it.
//
// This file has the model. It keeps the components and places them in View.
// It also handles the messages in which they ask for something, for example
// to launch an app or to change the theme.
//
// Keys: tab brings the next window to the front; the arrows move the window
// in front, and shift with the arrows resizes it; f maximizes it, m minimizes
// it, w closes it, and shift+f10 opens its menu. Package wm binds these keys, on
// the window in front. 1 to 6 open the apps, q logs out, and ctrl+c quits at
// once. These are bound in keys.go, on the outermost node. What's in the window
// in front gets its own keys first: a list takes the arrows, an editor takes
// what's typed, and a program takes everything. ctrl+\ takes the keys from it,
// and enter gives them back.
package main

import (
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/apps"
	"bloomfx.dev/bloom/_examples/desktop/internal/calc"
	"bloomfx.dev/bloom/_examples/desktop/internal/popup"
	"bloomfx.dev/bloom/_examples/desktop/internal/splash"
	"bloomfx.dev/bloom/_examples/desktop/internal/startmenu"
	"bloomfx.dev/bloom/_examples/desktop/internal/taskbar"
	"bloomfx.dev/bloom/_examples/desktop/internal/theme"
	"bloomfx.dev/bloom/_examples/desktop/internal/wm"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/feedback/toast"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

type model struct {
	ui    *bloom.Root
	st    theme.Styles
	keys  keys
	focus bloom.Focus // of what takes keys in the window in front

	toasts *toast.Stack // news that the user didn't ask for
	popup  *menu.Model  // the context menu, for whatever was clicked
	disk   *apps.Disk   // the files of all apps

	splash *splash.Splash
	wm     *wm.Manager
	icons  *apps.Icons
	menu   *startmenu.Menu
	bar    *taskbar.Taskbar
	// calc is the only calculator. The model keeps it, so that its sum
	// survives while its window is closed.
	calc *calc.Calc

	shell terminal.Program // what runs in a new terminal
	front *wm.Window       // the window that the focus was given to

	themed int64 // which change of the theme was the last

	terminals int // how many were opened

	// hint is whether to tell how to get at the menus, once the desktop is on.
	hint bool

	paper string  // the wallpaper, made for the desktop's size
	start tea.Cmd // opens the first windows
}

// windowKey identifies a window by its app and file, so that each app, or
// each file in an app, opens in one window only. Each terminal has its own.
type windowKey struct {
	app  apps.App
	file string // the file the window has open, or the example
	n    int    // tells terminals apart
}

func newModel() *model {
	m := &model{st: theme.NewStyles(theme.Tints[0]), keys: defaultKeys(), disk: apps.NewDisk(), hint: true}
	m.ui = bloom.New(bloom.WithTheme(m.st.Theme), bloom.WithFocus(&m.focus))
	m.shell = terminal.Shell()
	// What was asked for shows by itself, so there are few toasts, and they
	// don't stay.
	m.toasts = toast.New(m.ui).Max(2).Durations(toast.Durations{Default: 4 * time.Second, Action: 6 * time.Second})
	m.popup = menu.New().Decorate(func(l bloom.LayerNode) bloom.LayerNode {
		return l.Shadow(2, 1, fx.Dim{Amount: 0.6})
	})
	m.splash = splash.New().SetStyles(m.st)
	m.wm = wm.New(m.ui.Frame).SetStyles(m.st)
	// The windows take no keys while the desktop is shutting down.
	m.wm.Active = func() bool { return !m.splash.Off() }
	m.icons = apps.NewIcons().SetStyles(m.st)
	m.menu = startmenu.New().SetStyles(m.st)
	m.bar = taskbar.New(m.wm, m.menu).SetStyles(m.st)
	m.bar.Menu = m.barMenu
	m.calc = calc.New() // open gives it its styles when its window opens

	m.start = tea.Batch(m.open(apps.Files, ""), m.open(apps.Document, apps.Readme), m.open(apps.Calc, ""))
	m.wm.Raise(m.wm.Windows()[1])
	return m
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.start, m.splash.Start(), m.bar.Tick())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// The desktop is the screen above the taskbar.
		dw, dh := msg.Width, max(msg.Height-1, 0)
		m.wm.Resize(dw, dh)
		m.paper = wallpaper(dw, dh)
	case apps.LaunchMsg:
		cmds = append(cmds, m.launch(msg.App))
		if top := m.wm.Top(); msg.Max && top != nil {
			m.wm.Maximize(top)
		}
	case apps.OpenMsg:
		cmds = append(cmds, m.open(msg.App(), msg.File))
	case apps.EditMsg:
		cmds = append(cmds, m.open(apps.Notes, msg.File))
	case apps.DeletedMsg:
		cmds = append(cmds, m.deleted(msg))
	case popup.OpenMsg:
		if len(msg.Items) > 0 {
			cmds = append(cmds, m.popup.SetItems(msg.Items...).OpenAt(msg.At))
		}
	case theme.ChangeMsg:
		if msg.N < m.themed {
			return m, tea.Batch(cmds...)
		}
		m.themed = msg.N
		m.setTheme(*msg.Styles)
	case startmenu.LogoutMsg:
		cmds = append(cmds, m.logout())
	case apps.RunMsg:
		cmds = append(cmds, m.open(apps.Example, msg.Name))
	case terminal.NotifyMsg:
		cmds = append(cmds, m.notify(msg))
	case terminal.ExitMsg:
		// If something went wrong, the window stays, and says so.
		if w := m.window(msg.ID); w != nil && msg.OK() {
			cmds = append(cmds, m.wm.Close(w))
		}
	}
	toasts, _ := m.toasts.Update(msg)
	popped, _ := m.popup.Update(msg, m.ui.Frame())

	// Each component takes every message too, for its animations and for the
	// styles of a new theme.
	cmds = append(cmds, toasts, popped,
		m.splash.Update(msg), m.wm.Update(msg), m.icons.Update(msg), m.menu.Update(msg), m.bar.Update(msg),
	)
	if m.hint && m.splash.On() {
		m.hint = false
		cmds = append(cmds, m.toasts.Show(toast.Info("Right click anything for its menu").
			Detail(m.keys.Leave.HelpKey()+" takes the keys from a window")))
	}
	m.refocus()
	if m.splash.Done() {
		return m, tea.Quit
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	// From back to front: the wallpaper, the icons, then the windows, all
	// above the taskbar. The splash decides whether this shows.
	screen := m.splash.Screen(func() bloom.Child {
		return bloom.Column(
			// The toasts are over the windows, and not over the taskbar.
			bloom.Fill(m.toasts.Attach(bloom.Overlay(
				bloom.Text(m.paper).Style(m.st.Paper).On(popup.On(m.deskMenu)),
				append([]bloom.LayerNode{m.icons.Layer()}, m.wm.Layers()...)...,
			))),
			bloom.Fixed(1, m.bar),
		)
	})
	screen = m.popup.Attach(screen)
	// The bindings go on a slot around the screen, which is the outermost
	// node, so that they work while the splash shows too.
	v := m.ui.View(bloom.Fill(screen).Keys(m.handlers()...))
	v.WindowTitle = "desktop"
	v.ReportFocus = true // programs can ask for these two
	v.KeyboardEnhancements.ReportEventTypes = true
	if top := m.wm.Top(); top != nil {
		v.ProgressBar = top.Status().Progress.Bar()
	}
	return v
}

// refocus gives the focus to what takes keys in the window in front, when
// that's another window than before.
func (m *model) refocus() {
	top := m.wm.Top()
	if top == m.front {
		return
	}
	m.front = top
	m.focus.Clear()
	m.enter()
}

// enter gives the focus to what takes keys in the window in front, if anything
// there does.
func (m *model) enter() tea.Cmd {
	if top := m.wm.Top(); top != nil {
		if c, ok := top.Content.(interface{ ID() bloom.ID }); ok {
			m.focus.Set(c.ID())
		}
	}
	return nil
}

// leave takes the focus from the window in front, so that the keys work the
// desktop.
func (m *model) leave() tea.Cmd {
	m.focus.Clear()
	return nil
}

// window returns the window whose program has id, or nil.
func (m *model) window(id bloom.ID) *wm.Window {
	for _, w := range m.wm.Windows() {
		if c, ok := w.Content.(*apps.Console); ok && c.ID() == id {
			return w
		}
	}
	return nil
}

// notify shows what a program notifies the user of. Its button brings the
// program's window to the front, if it isn't there.
func (m *model) notify(msg terminal.NotifyMsg) tea.Cmd {
	w := m.window(msg.ID)
	if w == nil {
		return nil
	}
	title := msg.Title
	if title == "" {
		title = w.Status().Title
	}
	t := toast.Info(title).Detail(msg.Body)
	if w != m.wm.Top() {
		t = t.Action("Show", key.Binding{}, func() tea.Cmd { return m.wm.Restore(w) })
	}
	return m.toasts.Show(t)
}

// deleted closes the windows of a file that was deleted, and offers to bring
// the file back.
func (m *model) deleted(msg apps.DeletedMsg) tea.Cmd {
	var cmds []tea.Cmd
	for _, a := range []apps.App{apps.Notes, apps.Document} {
		if w := m.wm.Find(windowKey{app: a, file: msg.File}); w != nil {
			cmds = append(cmds, m.wm.Close(w))
		}
	}
	return tea.Batch(append(cmds, m.toasts.Show(toast.Info("Deleted "+path.Base(msg.File)).
		Action("Undo", key.Binding{}, func() tea.Cmd { return m.disk.Write(msg.File, msg.Text) })))...)
}

// barMenu returns the items of the menu of the taskbar's empty part.
func (m *model) barMenu() []menu.Item {
	items := m.wm.DeskMenu()
	if len(items) > 0 {
		items = append(items, menu.Separator())
	}
	return append(items, menu.Item{Label: "Log out", Binding: m.keys.Logout, Run: m.logout})
}

// deskMenu returns the items of the wallpaper's menu: those of the taskbar,
// with the apps and the themes before them.
func (m *model) deskMenu() []menu.Item {
	open := make([]menu.Item, len(apps.All))
	for i, a := range apps.All {
		open[i] = menu.Item{Label: a.Name(), Icon: a.Glyph(), Binding: m.keys.Launch[i], Run: func() tea.Cmd { return m.launch(a) }}
	}
	tints := make([]menu.Item, len(theme.Tints))
	for i, t := range theme.Tints {
		tints[i] = menu.Item{Label: t.DisplayName, Kind: menu.Radio, On: t == m.st.Tint, Run: func() tea.Cmd { return theme.Change(t) }}
	}
	return append([]menu.Item{
		{Label: "Open", Items: open},
		{Label: "Theme", Items: tints},
		menu.Separator(),
	}, m.barMenu()...)
}

// Close ends the programs in the windows. A desktop in a window of another one
// is closed with that window.
func (m *model) Close() { m.wm.Release() }

// handlers returns the desktop's bindings. While the desktop is shutting
// down, only quitting works.
func (m *model) handlers() []key.Handler {
	on := func() bool { return !m.splash.Off() }
	hs := []key.Handler{
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Logout, m.logout).When(on),
		key.Do(m.keys.Leave, m.leave).When(func() bool { return m.focus.Current() != "" }),
		key.Do(m.keys.Enter, m.enter).When(func() bool { return m.focus.Current() == "" }),
	}
	for i, a := range apps.All {
		hs = append(hs, key.Do(m.keys.Launch[i], func() tea.Cmd { return m.launch(a) }).When(on))
	}
	return hs
}

// launch opens app a. Notes opens with a file of its own.
func (m *model) launch(a apps.App) tea.Cmd {
	if a == apps.Notes {
		return m.open(a, apps.NotesFile)
	}
	return m.open(a, "")
}

// open opens a window of app a. f is the file or the example that it shows, if
// the app shows any. If such a window is already open, open brings it to the
// front instead.
func (m *model) open(a apps.App, f string) tea.Cmd {
	wk := windowKey{app: a, file: f}
	if a == apps.Terminal {
		m.terminals++ // each is a new one
		wk.n = m.terminals
	}
	if w := m.wm.Find(wk); w != nil {
		return m.wm.Restore(w)
	}
	w := &wm.Window{Key: wk, Title: a.Name(), Glyph: a.Glyph(), Rect: a.Place(), Min: a.Min()}
	switch a {
	case apps.Files:
		w.Content = apps.NewBrowser(m.disk, &m.focus)
	case apps.Notes:
		w.Title, w.Content, w.Cascade = path.Base(f), apps.NewNotepad(m.disk, f, &m.focus), true
	case apps.Document:
		w.Title, w.Content, w.Cascade = path.Base(f), apps.NewReader(m.disk, f, &m.focus), true
	case apps.Calc:
		// Set the calculator's styles each time its window opens. While the
		// window is closed, the calculator gets no messages, so it misses
		// theme changes.
		w.Content = m.calc.SetStyles(m.st)
	case apps.Settings:
		w.Content = apps.NewSettings(m.st.Tint, &m.focus)
	case apps.Terminal:
		w.Cascade = true
		return m.run(w, m.shell, "starting the shell")
	case apps.Examples:
		w.Content = apps.NewGallery(&m.focus)
	case apps.Example:
		w.Title, w.Cascade = f, true
		if f == apps.Self {
			return m.run(w, terminal.Tea(func() tea.Model { return m.another() }), "starting another desktop")
		}
		return m.run(w, terminal.Exec("go", "run", "./"+f).Dir(apps.ExamplesDir()), "building "+f)
	}
	return m.wm.Open(w)
}

// another returns a desktop to run in a window of this one. It has the same
// shell and the same clock, and doesn't tell again how it works.
func (m *model) another() *model {
	n := newModel()
	n.shell, n.bar.Now, n.hint = m.shell, m.bar.Now, false
	return n
}

// run opens window w with program p in it.
func (m *model) run(w *wm.Window, p terminal.Program, wait string) tea.Cmd {
	w.Content = apps.NewConsole(p, wait, &m.focus)
	return m.wm.Open(w)
}

// setTheme switches the model and the root to a new theme. Update then passes
// the same message to each component, for its own copy of the styles.
func (m *model) setTheme(st theme.Styles) {
	m.st = st
	m.ui.SetTheme(st.Theme)
}

// logout shuts the desktop down. The desktop closes to the splash, whose
// progress bar runs back down, and then the program quits.
func (m *model) logout() tea.Cmd {
	if m.splash.Off() {
		return nil
	}
	return tea.Batch(m.menu.Hide(), m.popup.Close(), m.splash.Shutdown())
}

// wallpaper returns a w×h field of dots, for the desktop's background.
func wallpaper(w, h int) string {
	var b strings.Builder
	for y := range h {
		for x := range w {
			if (x+y*3)%8 == 0 && y%2 == 0 {
				b.WriteString("·")
			} else {
				b.WriteByte(' ')
			}
		}
		if y < h-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func main() {
	m := newModel()
	// Windows follow the pointer, and programs in them draw, as often as Bubble
	// Tea can show it.
	p := tea.NewProgram(m, tea.WithFPS(apps.FPS), tea.WithFilter(bloom.ThrottleMouse(time.Second/apps.FPS)))
	_, err := p.Run()
	m.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
