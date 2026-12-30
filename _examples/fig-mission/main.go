// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command fig-mission shows a dashboard with a FIGlet header that adapts to
// the window, and a FIGlet toast.
//
// The header is a [fig.Display]. It steps down to smaller fonts as the window
// narrows, and to plain text when none fits. Now and then a shine sweeps
// across its strokes.
//
// Deploying shows the toast over the panels, sliding in from the top. Its
// layer is transparent, so that the panels show through between its strokes.
// It can be made opaque, to compare.
//
// The styles are made from a bloom/style theme in styles.go. The app's key
// bindings are in keys.go, and the toast's are in toast.go.
//
// Keys: d deploys, t toggles the toast's transparency, q quits.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/media/fig"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	version int
	deploys []string

	header *fig.Display
	toast  toast
	bar    *help.Bar // lists the keys, at the bottom
}

func newModel() *model {
	m := &model{
		st:      newStyles(theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)),
		keys:    defaultKeys(),
		version: 41,
		deploys: []string{
			"v1.4.35 rolled out", "v1.4.36 rolled out", "v1.4.37 rolled out", "v1.4.38 rolled out",
			"v1.4.39 rolled back", "v1.4.40 rolled out", "v1.4.41 rolled out",
		},
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	// In a narrow window, the footer leaves out the transparency key first,
	// because of its low weight.
	m.bar = help.NewBar(m.ui).Look(help.Chips)
	m.header = newHeader()
	m.toast = newToast()
	m.toast.setStyles(m.st)
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.header.Start()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	hcmd, _ := m.header.Update(msg)
	return m, tea.Batch(cmd, hcmd, m.toast.presence.Update(msg))
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// deploy rolls out the next version and shows the toast.
func (m *model) deploy() tea.Cmd {
	m.version++
	m.deploys = append(m.deploys, fmt.Sprintf("v1.4.%d rolled out", m.version))
	return m.toast.show()
}

// handlers returns the handlers for the outermost node, in the order the
// footer lists them. They include the toast's, because the toast's own layer
// isn't there while it is hidden.
func (m *model) handlers() []key.Handler {
	hs := append([]key.Handler{key.Do(m.keys.Deploy, m.deploy)}, m.toast.handlers()...)
	return append(hs, key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
}

// layout places the header and a summary over the panels, the keys at the
// bottom, and the toast over everything.
func (m *model) layout() bloom.Child {
	up := servicesUp()
	summary := bloom.Text(fmt.Sprintf("%s %d of %d services up  ·  us-east-1  ·  v1.4.%d live",
		m.st.warn.Render("●"), up, len(services), m.version)).Style(m.st.dim)

	body := bloom.Row(
		bloom.Fill(m.st.card("services", fmt.Sprintf("%d/%d up", up, len(services)), serviceList{st: &m.st})).Min(30),
		bloom.Fill(m.st.card("requests/s", fmt.Sprintf("%.0f now", load[len(load)-1]), m.st.loadChart())).Min(26).Collapsible(2),
		bloom.Fill(m.st.card("deploys", fmt.Sprintf("%d today", len(m.deploys)), deployLog{st: &m.st, deploys: m.deploys})).Min(28).Collapsible(1),
	)

	footer := bloom.Row(
		bloom.Fill(m.bar),
		bloom.Text(fmt.Sprintf("header: %s · toast: %s", headerFont(m.ui.Size().W), m.toast.kind())).Style(m.st.dim),
	)

	base := bloom.Column(
		bloom.Centered(m.header),
		bloom.Centered(summary),
		bloom.Fill(body),
		footer,
	)
	return bloom.Overlay(base, m.toast.Layer()).Keys(m.handlers()...)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
