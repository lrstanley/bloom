// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command trace is what a slow request did, and where its time went. Most of it went to one
// query, which ran once for each item in the cart.
//
// The wheel zooms around the pointer, and a drag goes through time. Zoom in, and what was one
// block becomes calls with names. Under the chart is all of the trace, with what's in sight of
// it, which can be dragged too. A click on a span says what it is and what made it, and a double
// click fills the chart with it. A click on the name of a service folds it.
//
// Keys: n goes to what took the longest, and . to the next time that the same call was made. The
// arrows (or h, j, k, and l) go from span to span, c to what made one, enter zooms to it, and
// backspace goes back. + and - zoom, and 0 shows all of it. v changes the look, t shows another
// trace, which is a build, and q quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/trace"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Trace, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:  key.New("app.look", "look", "v"),
		Trace: key.New("app.trace", "other trace", "t"),
		Quit:  key.New("app.quit", "quit", "q"),
		Exit:  key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// run is a trace, and the look that suits it.
type run struct {
	spans []trace.Span
	look  trace.Look
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	chart *trace.Model
	bar   *help.Bar

	runs []run
	on   int
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), runs: []run{{checkout(), trace.Lanes}, {build(), trace.Waterfall}}}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.chart = trace.New().FocusFrom(&m.focus)
	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.chart.ID())
	m.show(0)
	return m
}

// show shows trace i.
func (m *model) show(i int) {
	m.on = i
	m.chart.Look(m.runs[i].look).SetSpans(m.runs[i].spans...).Reset()
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m, m.ui.Update(msg) }

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "trace"
	return v
}

func (m *model) layout() bloom.Child {
	on := &m.runs[m.on]
	first, failed := on.spans[0], 0
	for i := range on.spans {
		if on.spans[i].Tone == style.Danger {
			failed++
		}
	}
	title := m.theme.Heading().Bold(true).Render(first.Name) +
		m.theme.Muted().Render(fmt.Sprintf("  %s · %d spans · ", first.Duration.Round(time.Millisecond), len(on.spans))) +
		m.theme.ToneText(style.Danger).Render(fmt.Sprintf("%d failed", failed))
	page := m.theme.Fill().Padding(0, 1)
	return bloom.Column(
		bloom.Fixed(2, bloom.Box(page, bloom.Text(title).Truncate())),
		bloom.Fill(bloom.Box(page, m.chart)),
		bloom.Fixed(1, bloom.Box(page, m.bar)),
	).Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			on.look = (on.look + 1) % trace.Look(len(trace.Looks())) //nolint:gosec // there are few
			m.chart.Look(on.look)
			return nil
		}),
		key.Do(m.keys.Trace, func() tea.Cmd { m.show((m.on + 1) % len(m.runs)); return nil }),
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
