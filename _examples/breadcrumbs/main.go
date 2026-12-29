// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command breadcrumbs is a tour of the breadcrumbs petal. The path at the top
// says where you are among a company's services, and the list under it holds
// what's there:
//
//   - A click on a crumb goes up to it.
//   - A click on a "▾" lists the crumb's siblings, to switch to another.
//   - In a narrow window, the crumbs in the middle fold into a "…", which
//     lists them.
//
// The line at the bottom shows the keys that work now, listed by the help petal.
//
// Keys: tab moves between the list and the path. In the list, the arrows (or j
// and k) move, and enter opens. On the path, left and right move, enter goes,
// and down lists the siblings. Backspace goes up a level from either, s changes
// the separator, and q quits.
package main

import (
	"fmt"
	"os"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// levels holds the places at each level of the hierarchy. For brevity, every
// place on a level holds the same ones.
var levels = [][]string{
	{"acme"},
	{"payments", "identity", "platform", "growth"},
	{"staging", "production", "canary", "sandbox"},
	{"api-gateway", "ledger", "webhooks", "settlement-worker"},
	{"pod-7c9f4", "pod-b51d0", "pod-e08a2"},
	{"app", "proxy", "metrics"},
}

const locked = "growth" // a team that the user can't open

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Up, Look, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Up:   key.New("app.up", "up a level", "backspace"),
		Look: key.New("app.look", "separator", "s"),
		Quit: key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	path   []string // from the root to where the user is
	crumbs *nav.Breadcrumbs[string]
	places *list.Model
	look   int

	bar *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.crumbs = nav.NewBreadcrumbs[string]().FocusFrom(&m.focus).
		OnGo(func(msg nav.CrumbMsg[string]) tea.Cmd {
			m.places.Focus() // to go on from there
			return m.open(msg.Index, msg.Value)
		})
	m.places = list.New(nil).FocusFrom(&m.focus).Filterable(false).Empty("nothing in here", "backspace goes up").
		OnActivate(func(e list.Event) tea.Cmd { return m.open(len(m.path), e.Item.Title) })
	m.path = []string{"acme", "payments", "production"}
	m.open(3, "api-gateway")
	m.places.Focus()
	m.bar = help.NewBar(m.ui)
	return m
}

// open goes to the place called name on the given level, under the same places
// as now.
func (m *model) open(level int, name string) tea.Cmd {
	was := m.path
	m.path = append(slices.Clone(was[:level]), name)

	crumbs := make([]nav.Crumb[string], len(m.path))
	for i, p := range m.path {
		crumbs[i] = nav.Crumb[string]{Value: p}
		if len(levels[i]) > 1 {
			crumbs[i].Siblings = func() []nav.Crumb[string] { return siblings(i) }
		}
	}
	m.crumbs.SetCrumbs(crumbs...)

	var items list.Items
	if len(m.path) < len(levels) {
		for _, p := range levels[len(m.path)] {
			items = append(items, list.Item{Title: p, Disabled: p == locked, Reason: "needs an invite"})
		}
	}
	m.places.SetSource(items)
	if len(items) > 0 {
		m.places.SetCursor(items[0].Title)
	}
	if len(was) > len(m.path) {
		m.places.SetCursor(was[len(m.path)]) // where the user came up from
	}
	return nil
}

// siblings returns the places on a level, as crumbs to switch to.
func siblings(level int) []nav.Crumb[string] {
	crumbs := make([]nav.Crumb[string], len(levels[level]))
	for i, p := range levels[level] {
		crumbs[i] = nav.Crumb[string]{Value: p, Disabled: p == locked, Why: "needs an invite"}
	}
	return crumbs
}

func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Up, m.crumbs.Up),
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % len(nav.BreadcrumbsLooks())
			m.crumbs.Look(nav.BreadcrumbsLooks()[m.look])
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	menu, _ := m.crumbs.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, menu)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	st := style.Idle
	if m.places.Focused() {
		st = style.Focus
	}
	return bloom.Column(
		bloom.Fixed(1, m.crumbs),
		bloom.Fill(bloom.Box(m.theme.Frame(style.Neutral, st), m.places)),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Keys(m.handlers()...)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
