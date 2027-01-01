// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command palette is a tour of the command palette petal, over a small notes
// app with a list of notes and the open note beside it.
//
// Every action of the app is a key binding. The palette lists each action
// with its key, and can run it. It also lists the app's own commands, and
// the ones run recently.
//
//   - "Theme" is a page of tints. Each is previewed as the cursor rests on
//     it, and the old tint comes back unless one is picked.
//   - Typing a prefix first opens a mode. > lists only the actions. : lists
//     the notes to go to, each opened as the cursor rests on it. @ lists the
//     headings of the open note, each scrolled to in the same way. /
//     searches every note, and streams its matches in, a note at a time,
//     with a spinner meanwhile.
//   - Read-only mode blocks writes, and README.md can't be deleted. The
//     palette still lists actions that can't run, dimmed, and says why. So
//     does the menu of a right click on a note.
//
// Keys: : opens the palette, s changes its shape (a dialog, a sheet across
// the top, or a line at the bottom, as in vim), o turns read-only mode on
// and off, ctrl+b folds the notes to a rail, r renames, d deletes, n adds a
// note, and q quits. In the palette, typing filters, up and down move, tab
// completes, and enter runs. Esc clears what is typed, then goes back a
// page, then closes.
package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav/menu"
	"bloomfx.dev/petals/nav/palette"
	"bloomfx.dev/petals/nav/sidebar"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

const paneNotes bloom.ID = "notes"

// appKeys are the app's own bindings. They go on the outermost node, so they
// work wherever the focus is.
type appKeys struct {
	Quit, Exit, ReadOnly, Shape key.Binding
}

func defaultAppKeys() appKeys {
	return appKeys{
		Quit:     key.New("app.quit", "quit", "q").WithOrder(1).WithWeight(2),
		Exit:     key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
		ReadOnly: key.New("app.read-only", "toggle read-only", "o"),
		Shape:    key.New("view.palette-shape", "change palette shape", "s"),
	}
}

// noteKeys are the bindings of the actions on the open note.
type noteKeys struct {
	New, Rename, Delete key.Binding
}

func defaultNoteKeys() noteKeys {
	return noteKeys{
		New:    key.New("note.new", "new note", "n").WithWeight(1),
		Rename: key.New("note.rename", "rename note", "r").WithWeight(1),
		Delete: key.New("note.delete", "delete note", "d").WithWeight(1),
	}
}

var (
	_ = key.Register(defaultAppKeys())
	_ = key.Register(defaultNoteKeys())
)

// tints are the themes that the palette's Theme page offers.
var tints = []*tint.Tint{
	tint.TintTokyoNight,
	tint.TintRosePine,
	tint.TintCatppuccinMocha,
	tint.TintKanagawaWave,
	tint.TintDracula,
	tint.TintNord,
	tint.TintGruvboxDark,
}

// shapes are the places the palette can go. s cycles through them.
var shapes = []palette.Shape{palette.Dialog, palette.Sheet, palette.Inline}

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	themes []*style.Theme // the theme of each of tints
	tint   int            // the tint picked, as an index into tints
	shown  int            // the tint shown, which the palette may be previewing
	app    appKeys
	note   noteKeys

	notes   *sidebar.Sidebar[string] // its value is the note that was gone to
	menu    *menu.Model              // what can be done with a note
	palette *palette.Model
	bar     *help.Bar

	open     string // the name of the open note
	line     int    // the line the note is scrolled to
	readOnly bool
	shape    int
	status   string
}

func newModel() *model {
	m := &model{
		app:    defaultAppKeys(),
		note:   defaultNoteKeys(),
		open:   "README.md",
		status: ": opens the palette · s changes its shape",
	}
	for _, t := range tints {
		m.themes = append(m.themes, theme.New(t, colorprofile.TrueColor))
	}
	over := m.th().On(style.Overlay)
	m.ui = bloom.New(
		bloom.WithTheme(m.th()),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: over.Fill().Padding(0, 1)}),
	)
	m.menu = menu.New().FocusFrom(&m.focus)
	m.notes = sidebar.New(m.section()).
		SetID(paneNotes).
		FocusFrom(&m.focus).
		KeyMap(sidebarKeys()).
		Start(22).
		OnGo(func(msg sidebar.GoMsg[string]) tea.Cmd { m.show(msg.Value, 0); return nil }).
		OnContext(m.context)
	m.notes.SetValue(m.open)
	m.focus.Set(paneNotes)

	m.palette = palette.New(m.ui).
		Shape(shapes[m.shape]).
		Annotate(m.annotate).
		Recent(4).
		Commands(m.commands()...).
		Mode(">", "actions", func() palette.Page {
			return palette.Page{Title: "Actions", Commands: m.palette.Actions()}
		}).
		Mode(":", "go to", m.goTo).
		Mode("@", "headings", m.headings).
		Mode("/", "search", m.search).
		OnRun(func(c palette.Command) tea.Cmd { m.status = "ran " + c.Title; return nil })
	m.bar = help.NewBar(m.ui).StylesFunc(func(sc style.Scope) help.BarStyles {
		st := help.DefaultBarStyles(sc)
		st.Bar = sc.Fill().Padding(0, 1)
		return st
	}).Annotate(m.annotateBar)
	return m
}

// showTint draws everything in tint i. The petals follow the root's theme.
func (m *model) showTint(i int) {
	m.shown = i
	m.ui.SetTheme(m.th())
}

// setShape changes the palette's shape to shape i.
func (m *model) setShape(i int) {
	m.shape = i
	m.palette.Shape(shapes[i])
}

// th returns the theme shown.
func (m *model) th() *style.Theme { return m.themes[m.shown] }

// annotate marks the actions that can't run now. It hides the keys that move
// through the notes and move the focus, which aren't useful as commands.
func (m *model) annotate(h *help.Hint) {
	moves := strings.HasPrefix(h.ID, "sidebar.") && h.ID != sidebarKeys().Rail.ID
	if moves || strings.HasPrefix(h.ID, "focus.") {
		h.Hidden = true
		return
	}
	h.Status, h.Why = m.check(h.ID)
}

// annotateBar marks the footer's hints the way the palette's are marked.
func (m *model) annotateBar(h *help.Hint) { h.Status, h.Why = m.check(h.ID) }

// check returns whether the action with binding ID id can run, and why not.
func (m *model) check(id string) (st feedback.Status, why string) {
	write := id == m.note.New.ID || id == m.note.Rename.ID || id == m.note.Delete.ID
	switch {
	case m.readOnly && write:
		return feedback.ReadOnly, "read-only mode is on: o turns it off"
	case id == m.note.Delete.ID && m.notes.Value() == "README.md":
		return feedback.Denied, "README.md is protected"
	}
	return feedback.Allowed, ""
}

// use returns a function that runs the note action with binding ID id, or
// says why it can't run. When it runs, the status line shows done and the
// note's name.
func (m *model) use(id, done string) func() tea.Cmd {
	return func() tea.Cmd {
		if st, why := m.check(id); !st.Runs() {
			m.status = "can't: " + why
			return nil
		}
		m.status = done + " " + m.notes.Value()
		return nil
	}
}

// sidebarKeys returns the keys of the notes. A note opens as the arrows go to it.
func sidebarKeys() sidebar.KeyMap {
	km := sidebar.DefaultKeyMap()
	km.Rail.Label = "toggle sidebar"
	km.Prev = km.Prev.WithKeys("up", "k").WithHelp("↑/k").WithGroup("move")
	km.Next = km.Next.WithKeys("down", "j").WithHelp("↓/j").WithGroup("move")
	km.Prev.Secondary, km.Next.Secondary = false, false // help shows them
	km.Up, km.Down, km.Go = km.Up.WithDisabled(true), km.Down.WithDisabled(true), km.Go.WithDisabled(true)
	return km
}

// section returns the notes, with the action that adds one on their header.
func (m *model) section() sidebar.Section[string] {
	items := make([]sidebar.Item[string], len(notes))
	for i, n := range notes {
		items[i] = sidebar.Item[string]{Value: n.name}
	}
	return sidebar.Section[string]{Title: "NOTES", Items: items, Actions: []sidebar.Action{{
		Icon: "+", Label: "New note", Always: true, Run: m.use(m.note.New.ID, "added a note after"),
	}}}
}

// context opens the menu of a note, and goes to the note, as the menu's actions are on the
// open one.
func (m *model) context(msg sidebar.ContextMsg[string]) tea.Cmd {
	if msg.Header {
		return nil
	}
	cmd := m.notes.Go(msg.Value)
	item := func(label string, b key.Binding, done string) menu.Item {
		st, why := m.check(b.ID)
		return menu.Item{Label: label, Binding: b, Status: st, Why: why, Run: m.use(b.ID, done)}
	}
	del := item("Delete", m.note.Delete, "deleted")
	del.Danger = true
	m.menu.SetItems(item("Rename", m.note.Rename, "renaming"), del)
	return tea.Batch(cmd, m.menu.OpenAt(image.Pt(msg.X, msg.Y)))
}

func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.note.New, m.use(m.note.New.ID, "added a note after")),
		key.Do(m.note.Rename, m.use(m.note.Rename.ID, "renaming")),
		key.Do(m.note.Delete, m.use(m.note.Delete.ID, "deleted")),
		key.Do(m.app.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.app.Exit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.app.ReadOnly, func() tea.Cmd {
			m.readOnly = !m.readOnly
			m.status = "read-only mode " + onOff(m.readOnly)
			return nil
		}),
		key.Do(m.app.Shape, func() tea.Cmd {
			m.setShape((m.shape + 1) % len(shapes))
			m.status = "palette shape: " + shapes[m.shape].String()
			return nil
		}),
	}
}

// commands returns the app's own commands. The palette lists them beside the
// actions of the key bindings.
func (m *model) commands() []palette.Command {
	return []palette.Command{
		{
			ID: "app.theme", Title: "Theme", Detail: "change the colors", Group: "Preferences",
			Keywords: []string{"colors", "tint"},
			Page:     m.themePage,
		},
		{
			ID: "app.shape", Title: "Palette shape", Detail: "where the palette goes", Group: "Preferences",
			Page: m.shapePage,
		},
	}
}

// themePage returns a page of tints, each previewed as the cursor rests
// on it.
func (m *model) themePage() palette.Page {
	cmds := make([]palette.Command, len(tints))
	for i, t := range tints {
		cmds[i] = palette.Command{
			ID: t.ID, Title: t.DisplayName, Current: i == m.tint,
			Detail:  map[bool]string{true: "dark", false: "light"}[t.Dark],
			Preview: func() tea.Cmd { m.showTint(i); return nil },
			Run:     func() tea.Cmd { m.tint = i; m.showTint(i); return nil },
		}
	}
	return palette.Page{
		Title: "Theme", Placeholder: "Pick a theme", Commands: cmds,
		Revert: func() tea.Cmd { m.showTint(m.tint); return nil },
	}
}

// shapePage returns a page of the palette's shapes.
func (m *model) shapePage() palette.Page {
	cmds := make([]palette.Command, len(shapes))
	for i, s := range shapes {
		cmds[i] = palette.Command{
			ID: s.String(), Title: s.String(), Current: i == m.shape,
			Run: func() tea.Cmd { m.setShape(i); return nil },
		}
	}
	return palette.Page{Title: "Shape", Commands: cmds}
}

// goTo returns a page of the notes, each opened as the cursor rests on it.
func (m *model) goTo() palette.Page {
	was, line := m.open, m.line
	cmds := make([]palette.Command, 0, len(notes))
	for _, n := range notes {
		cmds = append(cmds, palette.Command{
			ID: n.name, Title: n.name, Detail: strconv.Itoa(len(n.lines())) + " lines",
			Current: n.name == m.open,
			Preview: func() tea.Cmd { m.show(n.name, 0); return nil },
			Run:     func() tea.Cmd { m.show(n.name, 0); m.notes.SetValue(n.name); return nil },
		})
	}
	return palette.Page{
		Title: "Go to", Placeholder: "Go to a note", Commands: cmds,
		Revert: func() tea.Cmd { m.show(was, line); return nil },
	}
}

// headings returns a page of the open note's headings, each scrolled to as
// the cursor rests on it.
func (m *model) headings() palette.Page {
	line := m.line
	var cmds []palette.Command
	for i, l := range noteOf(m.open).lines() {
		if !strings.HasPrefix(l, "#") {
			continue
		}
		level := len(l) - len(strings.TrimLeft(l, "#"))
		cmds = append(cmds, palette.Command{
			ID: strconv.Itoa(i), Title: strings.TrimSpace(strings.TrimLeft(l, "#")),
			Detail:  "line " + strconv.Itoa(i+1) + strings.Repeat(" ·", level-1),
			Preview: func() tea.Cmd { m.line = i; return nil },
			Run:     func() tea.Cmd { m.line = i; return nil },
		})
	}
	return palette.Page{
		Title: "Headings", Placeholder: "Go to a heading in " + m.open, Commands: cmds,
		Empty:  "No headings in " + m.open,
		Revert: func() tea.Cmd { m.line = line; return nil },
	}
}

// search returns a page that lists the lines, in every note, that contain
// what is typed. It searches a note at a time, with a delay before each, to
// act like a slow search.
func (m *model) search() palette.Page {
	return palette.Page{
		Title: "Search", Placeholder: "Search every note", Empty: "Nothing found",
		Load: func(ctx context.Context, q string, send func(...palette.Command)) error {
			if strings.TrimSpace(q) == "" {
				return nil
			}
			for _, n := range notes {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(180 * time.Millisecond):
				}
				var found []palette.Command
				for i, l := range n.lines() {
					if strings.Contains(strings.ToLower(l), strings.ToLower(q)) {
						found = append(found, palette.Command{
							ID: n.name + ":" + strconv.Itoa(i), Title: strings.TrimSpace(strings.TrimLeft(l, "#")),
							Detail: "line " + strconv.Itoa(i+1), Group: n.name,
							Run: func() tea.Cmd { m.show(n.name, i); m.notes.SetValue(n.name); return nil },
						})
					}
				}
				send(found...)
			}
			return nil
		},
	}
}

// show opens note name, scrolled to line.
func (m *model) show(name string, line int) { m.open, m.line = name, line }

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// Pass every message to the palette too, for the matches it loads and
	// text pasted into its query.
	pcmd, _ := m.palette.Update(msg, m.ui.Frame())
	ncmd, _ := m.notes.Update(msg, m.ui.Frame())
	mcmd, _ := m.menu.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, pcmd, ncmd, mcmd)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "palette"
	return v
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (m *model) layout() bloom.Child {
	t := m.th()
	panel := t.On(style.Surface)
	setting := func(name, value string) bloom.Child {
		return bloom.Row(bloom.Text(name+" ").Style(t.Muted()), bloom.Text(value).Style(t.Heading()))
	}
	head := bloom.Row(
		feedback.NewBadge("notes").Tone(style.Primary).Variant(style.Solid),
		setting("palette", shapes[m.shape].String()),
		setting("read-only", onOff(m.readOnly)),
	).Gap(3)

	note := bloom.Box(panel.Box(style.Idle).Padding(0, 1), m.editor()).
		Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.open+" ").Style(panel.Heading()))

	raised := t.On(style.Raised)
	footer := bloom.Box(raised.Fill(), bloom.Row(
		bloom.Fill(m.bar),
		bloom.Auto(bloom.Text(m.status+" ").Style(raised.Muted()).Truncate()),
	)).Theme(raised)
	page := bloom.Box(t.Fill(), bloom.Column(
		bloom.Fixed(1, bloom.Box(t.Fill().Padding(0, 1), head)),
		bloom.Fill(m.menu.Attach(m.notes.Beside(note))),
		bloom.Fixed(1, footer),
	))
	return m.palette.Attach(bloom.Overlay(page).ID("app").Keys(m.handlers()...))
}

// editor returns the open note, scrolled to the current line, which
// is highlighted.
func (m *model) editor() bloom.Child {
	t := m.th().On(style.Surface)
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		lines := noteOf(m.open).lines()
		h := max(ctx.Height(), 1)
		top := max(min(m.line-h/3, len(lines)-h), 0)
		rows := make([]bloom.Child, 0, h)
		for i := top; i < min(top+h, len(lines)); i++ {
			num := t.Subtle()
			text := t.Text()
			if strings.HasPrefix(lines[i], "#") {
				text = t.ToneText(style.Primary).Bold(true)
			}
			row := bloom.Row(
				bloom.Fixed(4, bloom.Text(fmt.Sprintf("%3d ", i+1)).Style(num)),
				bloom.Fill(bloom.Text(lines[i]).Style(text).Truncate()),
			)
			if i == m.line {
				rows = append(rows, bloom.Fixed(1, bloom.Box(t.Row(style.Selected), row)))
				continue
			}
			rows = append(rows, bloom.Fixed(1, row))
		}
		return bloom.Column(append(rows, bloom.Space())...)
	})
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
