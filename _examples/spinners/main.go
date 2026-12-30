// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command spinners is a tour of the feedback petal's spinners. It shows:
//
//   - every spin in the package
//   - a few spins along gradients that flow, which fill in gradually as
//     they start
//   - labels that shimmer and count dots
//   - a build whose steps run one after another, each with its time, and
//     each finishing with a mark of how it went
//
// The compile step is slow, so its time turns to the warning tone. Spinners
// in a program share their beats. The page is therefore drawn once when they
// change together, rather than once for each spinner.
//
// m steps the motion down from full to reduced, where the spinners wider than
// a cell stand still and breathe, to off, where all of them are still, and
// then back to full. v reverses every spinner, so its frames, its gradient's
// flow, and its shimmer run backwards. The line at the bottom shows the keys
// that work now, listed by the help petal.
//
// Keys: r runs the build again, canceling what is left of it, m changes the
// motion, v reverses the spinners, and q or ctrl+c quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Rebuild, Motion, Reverse, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Rebuild: key.New("app.rebuild", "build again", "r"),
		Motion:  key.New("app.motion", "motion", "m"),
		Reverse: key.New("app.reverse", "reverse", "v"),
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// step is a step of the build: its label while it runs and once it's done,
// how long it takes, and how it ends.
type step struct {
	doing, done string
	takes       time.Duration
	ends        feedback.Outcome
}

var steps = []step{
	{"Fetching sources", "Fetched sources", 1200 * time.Millisecond, feedback.Succeeded},
	{"Generating code", "Generated code", 1500 * time.Millisecond, feedback.Succeeded},
	{"Compiling bloom", "Compiled bloom", 3200 * time.Millisecond, feedback.Succeeded},
	{"Linting", "Linted, with 2 warnings", 1400 * time.Millisecond, feedback.Warned},
	{"Running tests", "Tests passed", 2000 * time.Millisecond, feedback.Succeeded},
	{"Deploying", "Deploy failed: the registry timed out", 2200 * time.Millisecond, feedback.Failed},
}

// stepDoneMsg says that step i of build run has finished.
type stepDoneMsg struct{ run, i int }

// named is a spinner and the name shown beside it.
type named struct {
	name string
	s    *feedback.Spinner
}

type model struct {
	ui    *bloom.Root
	theme *style.Theme
	keys  keys

	spins   []named             // every spin, in the primary tone
	colors  []named             // spins along gradients
	labels  []*feedback.Spinner // labels that shimmer, and labels that count dots
	build   []*feedback.Spinner // a spinner for each step
	run     int                 // the current build run, so that steps of an older run are dropped
	at      int                 // the running step, or len(steps) once the build is done
	motion  anim.MotionLevel    // the program's motion
	reverse bool                // whether every spinner runs backwards
	bar     *help.Bar           // the keys that work now
	sc      style.Scope         // the scope of the page
	all     []*feedback.Spinner // every spinner, for Update
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), sc: t.Scope}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithTooltips(bloom.Tooltips{}))

	for _, sp := range []struct {
		name string
		spin feedback.Spin
	}{
		{"quad gap", feedback.QuadGap},
		{"quad pair", feedback.QuadPair},
		{"quad dot", feedback.QuadDot},
		{"quad fill", feedback.QuadFill},
		{"dots", feedback.Dots},
		{"snake", feedback.Snake},
		{"full gap", feedback.FullGap},
		{"line", feedback.Line},
		{"arc", feedback.Arc},
		{"bounce", feedback.Bounce},
		{"pulse", feedback.Pulse},
		{"clock", feedback.Clock},
		{"grow", feedback.Grow},
		{"meter", feedback.Meter},
		{"points", feedback.Points},
		{"ring", feedback.Ring},
		{"orbit", feedback.Orbit},
	} {
		m.spins = append(m.spins, named{sp.name, m.spinner("").Spin(sp.spin)})
	}

	// grad returns a spinner along a gradient, which fills in gradually as
	// it starts.
	grad := func(sp feedback.Spin, tones ...style.Tone) *feedback.Spinner {
		return m.spinner("").Spin(sp).Tone(tones...).Entrance(1200 * time.Millisecond)
	}
	m.colors = []named{
		{"scanner", grad(feedback.Scanner(10), style.Primary, style.Secondary)},
		{"wave", grad(feedback.Wave(10), style.Info, style.Primary, style.Secondary)},
		{"scramble", grad(feedback.Scramble(10), style.Secondary, style.Primary)},
		{"noise", grad(feedback.ScrambleOf(10, "▖▗▘▝▚▞▙▛▜▟"), style.Info, style.Success)},
		{"orbit", grad(feedback.Orbit, style.Success, style.Info)},
		{"snake", grad(feedback.Snake, style.Warning, style.Danger)},
	}

	m.labels = []*feedback.Spinner{
		m.spinner("Loading"),
		m.spinner("Thinking about your question").Spin(feedback.Pulse).Tone(style.Secondary).
			Shimmer(true).Entrance(time.Second),
		m.spinner("Waiting on the server").Spin(feedback.Snake).Tone(style.Primary, style.Secondary).
			Ellipsis(true).ShowElapsed(0),
	}

	for _, st := range steps {
		s := m.spinner(st.doing).Entrance(400 * time.Millisecond).ShowElapsed(0).SlowAfter(2500 * time.Millisecond)
		m.build = append(m.build, s)
	}

	m.bar = help.NewBar(m.ui)
	return m
}

// spinner returns a new spinner with the given label, which m updates.
func (m *model) spinner(label string) *feedback.Spinner {
	s := feedback.NewSpinner(label)
	m.all = append(m.all, s)
	return s
}

// Init starts the build and every spinner outside it. The build starts its
// own spinners as it reaches each step.
func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.ui.Init()}
	for _, s := range m.all[:len(m.all)-len(m.build)] {
		cmds = append(cmds, s.Start())
	}
	return tea.Batch(append(cmds, m.rebuild())...)
}

// rebuild runs the build from its first step, and cancels the step that is
// running, if any.
func (m *model) rebuild() tea.Cmd {
	if m.at >= 0 && m.at < len(steps) {
		m.build[m.at].Finish(feedback.Canceled)
	}
	m.run++
	for i, s := range m.build {
		s.Label(steps[i].doing)
	}
	m.at = -1
	return m.next()
}

// next starts the build's next step, if there is one, and schedules its end.
func (m *model) next() tea.Cmd {
	m.at++
	if m.at >= len(steps) {
		return nil
	}
	msg := stepDoneMsg{run: m.run, i: m.at}
	return tea.Batch(m.build[m.at].Start(), tea.Tick(steps[m.at].takes, func(time.Time) tea.Msg { return msg }))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case stepDoneMsg:
		if msg.run != m.run || msg.i != m.at {
			return m, cmd
		}
		st := steps[msg.i]
		m.build[msg.i].Label(st.done).Finish(st.ends)
		return m, tea.Batch(cmd, m.next())
	}
	// Pass everything else to the spinners, for their animations.
	for _, s := range m.all {
		if scmd, used := s.Update(msg); used {
			cmd = tea.Batch(cmd, scmd)
		}
	}
	return m, cmd
}

// turn reverses the direction of every spinner.
func (m *model) turn() tea.Cmd {
	m.reverse = !m.reverse
	for _, s := range m.all {
		s.Reverse(m.reverse)
	}
	return nil
}

// cycleMotion steps the program's motion down from full to reduced to off,
// then back to full.
func (m *model) cycleMotion() tea.Cmd {
	m.motion = (m.motion + 1) % (anim.Off + 1)
	anim.SetMotion(m.motion)
	return nil
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

func (m *model) layout() bloom.Child {
	sc := m.sc
	caption := func(s string) bloom.Child {
		return bloom.Fixed(1, bloom.Text(s).Style(sc.Subtle().Italic(true)))
	}
	list := func(title string, ns []named, w int) bloom.Child {
		rows := []bloom.Child{caption(title)}
		for _, n := range ns {
			rows = append(rows, bloom.Fixed(1, bloom.Row(bloom.Fixed(w, bloom.Text(n.name).Style(sc.Muted())), n.s)))
		}
		return bloom.Column(rows...)
	}

	labels := []bloom.Child{caption("labels")}
	for _, s := range m.labels {
		labels = append(labels, bloom.Fixed(1, s))
	}
	build := []bloom.Child{caption("a build")}
	for i, s := range m.build {
		if i > m.at {
			// The step hasn't started yet, so draw it in a quieter style.
			build = append(build, bloom.Fixed(1, bloom.Text("  "+steps[i].doing).Style(sc.Subtle()).Truncate()))
			continue
		}
		build = append(build, bloom.Fixed(1, s))
	}

	body := bloom.Row(
		bloom.Fixed(18, list("spins", m.spins, 10)),
		bloom.Fixed(22, list("gradients", m.colors, 10)),
		bloom.Fill(bloom.Column(
			bloom.Column(labels...),
			bloom.Fixed(1, nil),
			bloom.Column(build...),
		)),
	).Gap(3)

	direction := "forward"
	if m.reverse {
		direction = "reversed"
	}
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), body)),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(" motion: "+m.motion.String()+" · "+direction+" ·").Style(sc.Muted())),
			bloom.Fill(m.bar),
		).Gap(1)),
	).Keys(
		key.Do(m.keys.Rebuild, m.rebuild),
		key.Do(m.keys.Motion, m.cycleMotion),
		key.Do(m.keys.Reverse, m.turn),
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
