// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command reflow shows automatic layout animation: panes, list items, and
// layers that move to their new places when the layout changes.
//
// It has a sidebar that opens with a spring, a list that can be reversed, a
// split at a percentage, a details panel, and an anchored layer that follows the
// selected item. The model holds only application state. Slots and layers
// with an ID use Animate to follow their layout targets. The split is a
// nav.Split, which moves its divider itself, and which the mouse can drag.
//
// Keys, bound in keys.go: b toggles the sidebar, s reverses the list, r
// cycles the split ratio, d toggles details, up/down select an item, and q
// or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

const sidebarText = "Workspace\n\nProjects\nActivity\nSettings"

var names = []string{"Atlas", "Birch", "Cedar", "Delta", "Ember"}

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys
	bar  *help.Bar // lists the keys, from the bindings

	sidebar  bool
	details  bool
	reversed bool
	split    *nav.Split // the list and the preview
	selected int
}

func newModel() *model {
	m := &model{
		st:      newStyles(theme.New(tint.TintNord, colorprofile.TrueColor)),
		keys:    defaultKeys(),
		sidebar: true, details: true,
		split: nav.NewSplit(nil, nil).Start(0.3).Min(12, 12),
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, m.ui.Update(msg)
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// handlers returns the handlers of the app's bindings, for the
// outermost node.
func (m *model) handlers() []key.Handler {
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return nil })
	}
	return []key.Handler{
		do(m.keys.Sidebar, func() { m.sidebar = !m.sidebar }),
		do(m.keys.Sort, func() { m.reversed = !m.reversed }),
		key.Do(m.keys.Ratio, func() tea.Cmd {
			if next := m.split.Ratio() + 0.2; next < 0.75 {
				return m.split.Resize(next)
			}
			return m.split.Reset()
		}),
		do(m.keys.Details, func() { m.details = !m.details }),
		do(m.keys.Up, func() { m.selected = (m.selected + len(names) - 1) % len(names) }),
		do(m.keys.Down, func() { m.selected = (m.selected + 1) % len(names) }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

// layout places the panes, the status and help lines, and the marker on top
// of them.
func (m *model) layout() bloom.Child {
	sidebarWidth, detailsHeight := 0, 0
	if m.sidebar {
		sidebarWidth = 18
	}
	if m.details {
		detailsHeight = 5
	}

	// The panes have IDs and animate, so each glides to its new place and
	// size. Its content reflows as it goes.
	sidebar := bloom.Fixed(sidebarWidth, bloom.Box(m.st.panel, bloom.Text(sidebarText))).
		ID("sidebar").
		Animate(anim.Spring(16, 0.85))
	previewText := fmt.Sprintf("Preview\n\nChildren reflow at the current visual size.\n\nTry %s, %s, %s and %s.",
		m.keys.Sidebar.HelpKey(), m.keys.Sort.HelpKey(), m.keys.Ratio.HelpKey(), m.keys.Details.HelpKey())
	m.split.SetPanes(bloom.Box(m.st.panel, m.list()), bloom.Box(m.st.panel, bloom.Text(previewText)))
	selection := bloom.Text("Details\nSelected: " + names[m.selected])
	details := bloom.Fixed(detailsHeight, bloom.Box(m.st.panel, selection)).
		ID("details").
		Animate()
	content := bloom.Fill(bloom.Column(bloom.Fill(m.split), details)).
		ID("content").
		Animate()

	status := fmt.Sprintf(
		"sidebar: %t | reverse: %t | ratio: %.0f | details: %t | selected: %s",
		m.sidebar, m.reversed, 100*m.split.Ratio(), m.details, names[m.selected],
	)

	base := bloom.Column(
		bloom.Text("Reflow / automatic layout animations").Style(m.st.heading),
		bloom.Fill(bloom.Row(sidebar, content)),
		bloom.Text(status).Truncate(),
		m.bar,
	)

	// The marker follows the selected item wherever it moves.
	marker := bloom.Layer(bloom.Text("< selected").Style(m.st.marker)).
		Size(10, 1).
		AnchorTo(bloom.ID(names[m.selected]), bloom.Right).
		ID("selection").
		Animate(anim.Spring(20, 1))

	return bloom.Overlay(base, marker).Keys(m.handlers()...)
}

// list returns the items in their current order. Each item has an ID and
// animates, so it slides to its new place when the order changes.
func (m *model) list() bloom.Child {
	order := []int{0, 1, 2, 3, 4}
	if m.reversed {
		slices.Reverse(order)
	}

	items := make([]bloom.Child, 0, len(order)+1)
	for _, i := range order {
		style := m.st.item
		if i == m.selected {
			style = m.st.selected
		}
		item := bloom.Text(names[i]).Style(style)
		items = append(items, bloom.Fixed(2, item).ID(bloom.ID(names[i])).Animate())
	}
	items = append(items, bloom.Space())
	return bloom.Column(items...)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
