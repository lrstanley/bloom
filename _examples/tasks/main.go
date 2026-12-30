// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command tasks is a tour of the feedback petal's tasks, which show many
// things that run at once, each with its own spinner and bar, and how all of
// them together are going underneath.
//
// The layers of an image are pulled, three at a time. The size of one isn't
// known until it starts, so the total isn't either, and light sweeps across its
// bar. One layer fails its check. It stays in its row with the reason, while the
// others go on. A click on "retry" pulls it again, and so does r.
//
// Modules are downloaded beside them. None says how large it is, so the last
// row counts how many are done. There are more modules than rows. Those that run
// show first, and a line counts the rest.
//
// v changes the look: blocks, thin lines, or compact, with only the percent. b
// puts the tasks in boxes, or takes them out. m steps the motion down from full
// to reduced, where bars jump but spinners still turn, to off.
//
// Keys: r retries the layer that failed, p pulls everything again, v changes the
// look, b the boxes, m the motion, and q or ctrl+c quits.
package main

import (
	"errors"
	"fmt"
	"math"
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
	Pull, Look, Boxed, Motion, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Pull:   key.New("app.pull", "pull again", "p"),
		Look:   key.New("app.look", "look", "v"),
		Boxed:  key.New("app.boxed", "boxes", "b"),
		Motion: key.New("app.motion", "motion", "m"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// every is how often the work advances.
const every = 150 * time.Millisecond

// tickMsg advances the work. run is the run that the tick belongs to.
type tickMsg struct{ run int }

// layer is a layer of the image, with its size and how fast it's pulled, in
// bytes and bytes a second.
type layer struct {
	name, note  string
	size, speed float64
	unknown     bool // its size isn't known until it starts
}

// broken is the layer that fails its check the first time it's pulled.
const broken = "sha256:9c1f…e07"

var layers = []layer{
	{name: "base", note: "alpine:3.20", size: 3.4e6, speed: 4e6},
	{name: "deps", note: "go mod download", size: 41.2e6, speed: 13e6},
	{name: broken, size: 23.4e6, speed: 9e6},
	{name: "build", note: "linux/amd64", size: 44.6e6, speed: 11.2e6},
	{name: "build/arm64", note: "linux/arm64", size: 44.6e6, speed: 9.8e6},
	{name: "assets", note: "web/dist", size: 18.3e6, speed: 6e6, unknown: true},
	{name: "config", size: 0.8e6, speed: 2e6},
}

var modules = []string{
	"bubbletea/v2", "lipgloss/v2", "ultraviolet", "x/ansi", "colorprofile", "displaywidth",
	"uniseg", "go-colorful", "cancelreader", "x/term", "x/windows", "x/sync", "x/sys", "x/text",
}

// atOnce is how many tasks of each kind run at once.
const atOnce = 3

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	pull, mods *feedback.Tasks
	retried    bool
	run        int // the current run, so that ticks of an older run are dropped
	ticks      int // ticks of the run so far

	look   feedback.TasksLook
	boxed  bool
	motion anim.MotionLevel
	bar    *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), boxed: true}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.pull = feedback.NewTasks().Title(fmt.Sprintf("Pulling %d layers", len(layers))).Header("LAYER").
		Unit(feedback.Bytes).Boxed(true).FocusFrom(&m.focus).OnRetry(m.retry)
	m.mods = feedback.NewTasks().Title("Modules").MaxRows(6).Boxed(true).
		Look(feedback.TasksLine).Columns(feedback.ColumnBar, feedback.ColumnElapsed).Tone(style.Info)
	m.focus.Set(m.pull.ID())
	m.bar = help.NewBar(m.ui)
	return m
}

// Init starts the work.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.restart()) }

// restart runs everything again from the start.
func (m *model) restart() tea.Cmd {
	m.run++
	m.ticks, m.retried = 0, false
	pull := make([]feedback.Task, 0, len(layers))
	for _, l := range layers {
		t := feedback.Task{Name: l.name, Note: l.note, Total: l.size}
		if l.unknown {
			t.Total = 0
		}
		pull = append(pull, t)
	}
	mods := make([]feedback.Task, 0, len(modules))
	for _, name := range modules {
		mods = append(mods, feedback.Task{Name: name})
	}
	return tea.Batch(m.pull.SetTasks(pull...).Reset().Start(layers[0].name),
		m.mods.SetTasks(mods...).Reset().Start(modules[0]), m.tick())
}

// retry pulls the layer k again, after it failed.
func (m *model) retry(k string) tea.Cmd {
	m.retried = true
	return m.pull.Start(k)
}

func (m *model) tick() tea.Cmd {
	msg := tickMsg{run: m.run}
	return tea.Tick(every, func(time.Time) tea.Msg { return msg })
}

// step advances the work by one tick.
func (m *model) step() tea.Cmd {
	m.ticks++
	cmds := []tea.Cmd{m.tick()}
	for i, l := range layers {
		in, _ := m.pull.Task(l.name)
		switch {
		case in.State == feedback.TaskWaiting && m.pull.Count(feedback.TaskRunning) < atOnce:
			cmds = append(cmds, m.pull.Start(l.name))
		case in.State != feedback.TaskRunning:
		case l.name == broken && !m.retried && in.Value >= l.size*0.6:
			cmds = append(cmds, m.pull.Fail(l.name, errors.New("digest mismatch, expected 4be2…a1d")))
		case in.Value >= l.size:
			cmds = append(cmds, m.pull.Done(l.name))
		default:
			if l.unknown && in.Elapsed > 2*time.Second {
				cmds = append(cmds, m.pull.SetTotal(l.name, l.size))
			}
			// The speed rises and falls, as a real one's does.
			speed := l.speed * (1 + 0.4*math.Sin(float64(m.ticks+7*i)/5))
			cmds = append(cmds, m.pull.To(l.name, min(in.Value+speed*every.Seconds(), l.size)))
		}
	}
	for i, name := range modules {
		in, _ := m.mods.Task(name)
		switch {
		case in.State == feedback.TaskWaiting && m.mods.Count(feedback.TaskRunning) < atOnce:
			cmds = append(cmds, m.mods.Start(name))
		case in.State == feedback.TaskRunning && in.Elapsed > time.Duration(900+i*337%1600)*time.Millisecond:
			cmds = append(cmds, m.mods.Done(name))
		}
	}
	return tea.Batch(cmds...)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	if msg, ok := msg.(tickMsg); ok {
		if msg.run != m.run {
			return m, cmd
		}
		return m, tea.Batch(cmd, m.step())
	}
	// Pass everything else to the tasks, for their animations.
	pcmd, _ := m.pull.Update(msg)
	mcmd, _ := m.mods.Update(msg)
	return m, tea.Batch(cmd, pcmd, mcmd)
}

// cycleLook changes the look of the layers: blocks, thin lines, then compact.
func (m *model) cycleLook() tea.Cmd {
	m.look = (m.look + 1) % (feedback.TasksCompact + 1)
	m.pull.Look(m.look)
	return nil
}

func (m *model) toggleBoxed() tea.Cmd {
	m.boxed = !m.boxed
	m.pull.Boxed(m.boxed)
	m.mods.Boxed(m.boxed)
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
	sc := m.theme.Scope
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Column(
			bloom.Auto(m.pull),
			bloom.Fixed(1, nil),
			bloom.Auto(bloom.Row(bloom.Fixed(46, m.mods))),
		))),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(" look: "+m.look.String()+" · motion: "+m.motion.String()+" ·").Style(sc.Muted())),
			bloom.Fill(m.bar),
		).Gap(1)),
	).Keys(
		key.Do(m.keys.Pull, m.restart),
		key.Do(m.keys.Look, m.cycleLook),
		key.Do(m.keys.Boxed, m.toggleBoxed),
		key.Do(m.keys.Motion, m.cycleMotion),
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
