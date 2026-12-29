// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command stepper is a tour of the stepper petal, as the steps of a deploy. V
// goes through its looks: numbers on a line, dots, marks before the labels, and a
// column beside the page with a detail under each step.
//
//   - The line fills as the steps are finished. A click on a finished step goes
//     back to it, and what comes after it stays finished.
//   - The build fails the first time, which marks its step. It has to work before
//     the next step can be reached.
//   - The secrets are optional, so that step can be skipped.
//
// Keys: enter goes on, backspace goes back, and s skips an optional step. Tab
// moves the focus to the stepper, where the arrows go to the steps before and
// after. V changes the look, and q or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Next, Back, Skip, Look, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Next: key.New("app.next", "continue", "enter"),
		Back: key.New("app.back", "back", "backspace"),
		Skip: key.New("app.skip", "skip", "s"),
		Look: key.New("app.look", "look", "v"),
		Quit: key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// The steps of a deploy, by index. Past the last one, it's done.
const (
	stepSource = iota
	stepBuild
	stepSecrets
	stepReview
	stepDone
)

func steps() []nav.Step {
	return []nav.Step{
		{Label: "Source", Detail: "acme/api · main"},
		{Label: "Build", Detail: "go build ./cmd/api"},
		{Label: "Secrets", Detail: "3 to copy from staging", Optional: true},
		{Label: "Review", Detail: "2 replicas in fra"},
	}
}

// pages is what each step shows.
var pages = [...]struct{ title, text, next string }{
	stepSource:  {"Pick what to deploy", "The main branch of acme/api, at 4be1c09.", "Continue"},
	stepBuild:   {"Build it", "Compiles ./cmd/api, and runs its tests.", "Build"},
	stepSecrets: {"Copy the secrets", "Staging has 3 that production doesn't. You can add them later too.", "Copy"},
	stepReview:  {"Is this right?", "It replaces the 2 replicas in fra, one at a time.", "Deploy"},
	stepDone:    {"Deployed", "acme/api is live in fra.", "Start over"},
}

// builtMsg is the end of a build.
type builtMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	steps            *nav.Stepper
	look             int
	back, skip, next *control.Button
	takes            time.Duration // how long a build does
	builds           int

	bar *help.Bar
}

func newModel(takes time.Duration) *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), takes: takes}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.steps = nav.NewStepper(steps()...).FocusFrom(&m.focus)
	m.next = control.NewButton(pages[0].next).Tone(style.Primary).Key(m.keys.Next).OnPress(m.forward)
	m.back = control.NewButton("Back").Variant(style.Soft).Key(m.keys.Back).OnPress(m.steps.Prev)
	m.skip = control.NewButton("Skip").Variant(style.Ghost).Key(m.keys.Skip).OnPress(m.steps.Skip)
	m.bar = help.NewBar(m.ui)
	return m
}

// forward finishes the current step.
func (m *model) forward() tea.Cmd {
	switch m.steps.Index() {
	case stepBuild:
		m.busy(true)
		m.steps.Steps()[stepBuild].State = nav.StepAuto
		return tea.Batch(m.next.SetLoading(true), tea.Tick(m.takes, func(time.Time) tea.Msg { return builtMsg{} }))
	case stepDone:
		m.builds = 0
		m.steps.SetSteps(steps()...).Select(stepSource)
		return nil
	}
	return m.steps.Next()
}

// busy keeps the user on the step while it builds.
func (m *model) busy(on bool) {
	m.steps.Disabled(on)
	m.back.Disabled(on)
}

// built ends a build, which fails the first time.
func (m *model) built() tea.Cmd {
	m.busy(false)
	m.builds++
	cmd := m.next.SetLoading(false)
	step := &m.steps.Steps()[stepBuild]
	if m.builds == 1 {
		step.State, step.Detail = nav.StepError, "main.go:14: undefined: serve"
		return cmd
	}
	step.Detail = "built in 4.1s"
	return tea.Batch(cmd, m.steps.Next())
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	if _, ok := msg.(builtMsg); ok {
		cmds = append(cmds, m.built())
	}
	cmd, _ := m.next.Update(msg) // its spinner
	return m, tea.Batch(append(cmds, cmd)...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	at := m.steps.Index()
	next, text := pages[at].next, bloom.Text(pages[at].text).Style(m.theme.Muted())
	if at < stepDone && m.steps.StateOf(at) == nav.StepError {
		next, text = "Try again", bloom.Text("✗ "+m.steps.Steps()[at].Detail).Style(m.theme.ToneText(style.Danger))
	}
	buttons := []bloom.Child{bloom.Space()}
	if at > stepSource && at < stepDone {
		buttons = append(buttons, m.back)
	}
	if at == stepSecrets {
		buttons = append(buttons, m.skip)
	}
	page := bloom.Child(bloom.Box(m.theme.Frame(style.Neutral, style.Idle).Padding(1, 2), bloom.Column(
		bloom.Text(pages[at].title).Style(m.theme.Heading()),
		text,
		bloom.Space(),
		bloom.Auto(bloom.Row(append(buttons, m.next.Label(next))...).Gap(1)),
	)))

	body := bloom.Column(m.steps, bloom.Fill(page)).Gap(1)
	if nav.StepperLooks()[m.look] == nav.StepperVertical {
		body = bloom.Row(bloom.Fixed(24, m.steps), bloom.Fill(page)).Gap(2)
	}
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), body)),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % len(nav.StepperLooks())
			m.steps.Look(nav.StepperLooks()[m.look])
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel(1200 * time.Millisecond)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
