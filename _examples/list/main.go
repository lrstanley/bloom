// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command list is a tour of the list petal, in four lists:
//
//   - Services are in groups under headings, with versions and badges. One
//     of them is read-only. The heading of the group at the top stays there
//     while the group scrolls. Space, a click, or a drag marks them. Typing
//     after / filters them, and highlights the letters that matched.
//   - The same services are shown inverted, each with its status on a line
//     under it.
//   - Actions are listed with their keys, with an arrow as the cursor. One
//     of them is dangerous.
//   - Incidents is a list with nothing in it. It shows a slate in place of its
//     rows, with a button that opens the first one.
//
// Every list shares the model's focus, so tab and a click move between them,
// and Root.Update routes keys to the focused one. The line at the bottom
// shows what the lists did last and the keys that work now, listed by the
// help petal.
//
// Keys: tab and shift+tab move the focus, the arrows (or j and k) move,
// space marks, and / filters. Enter applies the filter, or picks, and esc
// clears the filter. n opens an incident while there are none. z changes the
// density, and q quits. A click picks, a drag marks, and the wheel moves.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback/blank"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Open, Density, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Open:    key.New("app.open", "open one", "n"),
		Density: key.New("app.density", "density", "z"),
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// service is a service shown in the lists.
type service struct {
	name, env, version, status string
	fresh, readOnly            bool
}

// The environments that services run in.
const (
	deployed = "deployed"
	staging  = "staging"
)

var services = []service{
	{"api-gateway", deployed, "v2.4.1", "ok · 12 replicas", false, false},
	{"apps-router", deployed, "v1.9.0", "ok · 4 replicas", true, false},
	{"auth", deployed, "v3.0.2", "ok · 6 replicas", false, false},
	{"billing", deployed, "v1.2.7", "ok · 2 replicas", false, false},
	{"ledger-sync", deployed, "v0.8.3", "ok · rebuilt 4m ago", false, false},
	{"notifier", deployed, "v2.1.0", "degraded · 3/5 ready", false, false},
	{"search-index", deployed, "v5.4.0", "ok · rebuilt 4m ago", false, false},
	{"api-mock", staging, "v0.1.0", "ok · 1 replica", false, true},
	{"payments-sandbox", staging, "v1.3.0-rc1", "ok · 1 replica", true, false},
	{"web", staging, "v4.0.0-beta", "rolling out · 2/3", false, false},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	services, statuses, actions, incidents *list.Model
	lists                                  []*list.Model
	bar                                    *help.Bar
	last                                   string
	comfortable                            bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "space marks · / filters · keys, wheel and drag share one cursor"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)

	// Put the services in groups, each under the name of its environment.
	var grouped list.Items
	for i, s := range services {
		if i == 0 || services[i-1].env != s.env {
			grouped = append(grouped, list.Heading(strings.ToUpper(s.env)))
		}
		it := list.Item{Key: s.name, Title: s.name, Hint: s.version}
		if s.fresh {
			it.Badge, it.Tone = "new", style.Info
		}
		if s.readOnly {
			it.Disabled, it.Reason = true, "read-only"
		}
		grouped = append(grouped, it)
	}
	m.services = m.newList("services", list.Bar, grouped).Title("Services").Sticky(true).
		Selection(list.SelectMultiple).NoMatch("No services match").StylesFunc(m.checkboxes)

	// List the same services inverted, each with its status under it.
	m.statuses = m.newList("statuses", list.Inverted, list.Of(services, func(s service) list.Item {
		return list.Item{Key: s.name, Title: s.name, Detail: s.status, Danger: strings.HasPrefix(s.status, "degraded")}
	})).Title("Inverted · 2-line").DetailLines(1).NoMatch("No services match")

	// List actions with their keys. One of them is dangerous.
	m.actions = m.newList("actions", list.Arrow, list.Items{
		{Key: "rotate", Title: "Rotate keys", Hint: "R"},
		{Key: "rollback", Title: "Roll back", Hint: "r"},
		{Key: "scale", Title: "Scale to zero", Badge: "new", Tone: style.Info},
		list.Separator(),
		{Key: "delete", Title: "Delete service", Danger: true, Hint: "d"},
	}).Title("Arrow · compact").Filterable(false)

	// There are no incidents, so this list shows a slate. Its key works while
	// the list has the focus.
	none := blank.New(blank.Empty, "No open incidents").
		Text("One opens when an alert fires, or by hand.").
		Action("Open one", m.keys.Open, m.openIncident)
	m.incidents = m.newList("incidents", list.Bar, nil).Title("Incidents").
		EmptyView(func(string) bloom.Child { return none })

	m.bar = help.NewBar(m.ui)
	m.services.Focus()
	return m
}

// checkboxes returns the default styles of a list, with other checkboxes.
func (m *model) checkboxes(sc style.Scope) list.Styles {
	density := list.Compact
	if m.comfortable {
		density = list.Comfortable
	}
	st := list.StylesFor(sc, list.Bar, density)
	st.Rows.Check, st.Rows.Partial, st.Rows.Uncheck = "☑", "⊟", "☐"
	return st
}

// newList returns a list of src with ID name, drawn in look. It shares the
// model's focus, and the status line shows what it did.
func (m *model) newList(name string, look list.Look, src list.Source) *list.Model {
	l := list.New(src).SetID(bloom.ID(name)).FocusFrom(&m.focus).
		Look(look).Boxed(true).
		OnActivate(func(e list.Event) tea.Cmd {
			m.last = name + ": picked " + e.Item.Title
			return nil
		}).
		OnSelect(func(msg list.SelectMsg) tea.Cmd {
			m.last = fmt.Sprintf("%s: %d marked", name, len(msg.Keys))
			return nil
		})
	m.lists = append(m.lists, l)
	return l
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// Pass every message to the lists too, so that an open filter gets
	// pasted text.
	for _, l := range m.lists {
		if lcmd, used := l.Update(msg, m.ui.Frame()); used {
			cmd = tea.Batch(cmd, lcmd)
		}
	}
	return m, cmd
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "list"
	return v
}

// openIncident opens the first incident, about the service that is degraded.
func (m *model) openIncident() tea.Cmd {
	m.incidents.SetSource(list.Items{{Key: "notifier", Title: "notifier is degraded", Hint: "now", Badge: "open", Tone: style.Warning}})
	m.last = "incidents: opened one for notifier"
	return nil
}

// toggleDensity switches between packed rows and rows with space
// between them.
func (m *model) toggleDensity() tea.Cmd {
	m.comfortable = !m.comfortable
	density := list.Compact
	if m.comfortable {
		density = list.Comfortable
	}
	for _, l := range m.lists {
		l.Density(density)
	}
	// Density replaces the styles of a list that has its own.
	m.services.StylesFunc(m.checkboxes)
	return nil
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)
	body := bloom.Box(panel.Fill().Padding(1, 2), bloom.Column(
		bloom.Fill(bloom.Row(bloom.Fill(m.services), bloom.Fill(m.statuses)).Gap(2)),
		bloom.Fill(bloom.Row(bloom.Fill(m.actions), bloom.Fill(m.incidents)).Gap(2)),
	).Gap(1)).Theme(panel)
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(bloom.Fill(body), bloom.Fixed(1, footer))).ID("app").Keys(
		key.Do(m.keys.Density, m.toggleDensity),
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
