// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command checklist is a tour of the feedback petal's checklists, whose
// steps show their state, how long they took, and what they printed as
// they run.
//
// Two pipelines run side by side, each one step at a time. CI has tests as
// sub-steps, each printing as it runs. One of them passes with a warning,
// which doesn't stop the run. The release fails to compile, which stops it.
// Its remaining steps are skipped, its finished steps stay done, and the
// reason is shown under the step that failed.
//
// The install step writes a progress meter to its output, which is an
// [io.Writer]. The meter starts its line over as it goes, and is shown as a
// terminal would show it.
//
// Some steps show more on their own row, before the time. The install step has a
// bar, the tests count how many are done, and other steps show how they went.
// Make the window narrower, and these are the first to go.
//
// Tab moves between the two checklists, and the arrows between a checklist's
// steps. Enter, or a click on a step, shows what the step printed, scrolled
// to its end, or hides it. The wheel, a drag of the scrollbar, and page up
// and down scroll that output. On a step with sub-steps, enter shows or
// hides the sub-steps, which fold away on their own once the step is done.
//
// v changes the look: boxed, a tree, or plain. m steps the motion down from
// full to reduced, where the spinners still turn, to off, where they are
// still, and then back to full.
//
// Keys: tab, the arrows, enter, page up and down, r runs the pipelines
// again, v changes the look, m changes the motion, and q or ctrl+c quits.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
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
	Restart, Look, Motion, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Restart: key.New("app.restart", "run again", "r"),
		Look:    key.New("app.look", "look", "v"),
		Motion:  key.New("app.motion", "motion", "m"),
		Quit:    key.New("app.quit", "quit", "q"),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// every is how often the running step advances. On each tick it prints any
// lines that are due, and may finish.
const every = 150 * time.Millisecond

// task describes how the tour plays a step. A step takes some time, and
// along the way prints lines, or writes a progress meter to its output. It
// may then fail or warn, for the reason given. Once it's done, its row shows
// its result.
type task struct {
	takes time.Duration
	lines []string
	meter string
	fails string
	warns string

	result string
}

// pipeline is a checklist and the tasks its steps play, by step key.
type pipeline struct {
	list  *feedback.Checklist
	bar   *feedback.Progress // how far a step with a meter is
	tasks map[string]task
	ran   time.Duration // how long the running step has run
	shown int           // how many of the running step's lines are printed
}

// tickMsg advances the pipelines. run is the run that the tick belongs to.
type tickMsg struct{ run int }

func ci() *pipeline {
	return &pipeline{
		list: feedback.NewChecklist(
			feedback.Step{Key: "checkout", Label: "Checkout"},
			feedback.Step{Key: "install", Label: "Install dependencies"},
			feedback.Step{Key: "test", Label: "Run tests", Steps: []feedback.Step{
				{Key: "test/layer", Label: "bloom/layer"},
				{Key: "test/focus", Label: "bloom/focus"},
				{Key: "test/fx", Label: "bloom/fx"},
			}},
			feedback.Step{Key: "publish", Label: "Publish"},
		).Title("CI").SetID("ci"),
		tasks: map[string]task{
			"checkout": {
				takes: 600 * time.Millisecond, lines: []string{"Fetching origin", "HEAD is now at 0e62bb8"},
				result: "0e62bb8",
			},
			"install": {takes: 2400 * time.Millisecond, meter: "go: downloading modules"},
			"test/layer": {takes: 1500 * time.Millisecond, lines: []string{
				"=== RUN   TestLayerOrder", "--- PASS: TestLayerOrder (0.01s)",
				"=== RUN   TestLayerClip", "--- PASS: TestLayerClip (0.00s)",
			}},
			"test/focus": {takes: 3600 * time.Millisecond, lines: focusTests()},
			"test/fx": {takes: 1800 * time.Millisecond, lines: []string{
				"=== RUN   TestChase", "--- PASS: TestChase (0.03s)", "=== RUN   TestSixel", "--- SKIP: TestSixel (0.00s)",
			}, warns: "1 skipped: TestSixel needs a sixel terminal"},
			"publish": {takes: 1200 * time.Millisecond, lines: []string{"pushing bloom v0.1.0", "published"}, result: "v0.1.0"},
		},
	}
}

// focusTests returns what the focus tests print. It is more lines than an
// expanded step shows at once, so the output scrolls.
func focusTests() []string {
	lines := []string{"=== RUN   TestFocusRing"}
	for _, name := range []string{"wraps", "skips", "nested", "blur", "click", "keys", "tab", "trap", "restore"} {
		lines = append(lines, "=== RUN   TestFocusRing/"+name, "    --- PASS: TestFocusRing/"+name+" (0.00s)")
	}
	return append(lines, "--- PASS: TestFocusRing (0.02s)")
}

func release() *pipeline {
	return &pipeline{
		list: feedback.NewChecklist(
			feedback.Step{Key: "lint", Label: "Lint"},
			feedback.Step{Key: "compile", Label: "Compile"},
			feedback.Step{Key: "test", Label: "Test", Steps: []feedback.Step{
				{Key: "test/unit", Label: "Unit"},
				{Key: "test/race", Label: "Race"},
			}},
			feedback.Step{Key: "push", Label: "Publish"},
		).Title("Release").SetID("release"),
		tasks: map[string]task{
			"lint": {takes: 1800 * time.Millisecond, lines: []string{"golangci-lint run ./...", "0 issues."}, result: "0 issues"},
			"compile": {
				takes: 2100 * time.Millisecond,
				lines: []string{"go build ./...", "# bloomfx.dev/bloom"},
				fails: "layer.go:88: undefined: Anchor",
			},
		},
	}
}

// summary returns what shows between the label and the time of step s, or nil
// for nothing.
func (p *pipeline) summary(s feedback.StepInfo) bloom.Child {
	t := p.tasks[s.Key]
	switch {
	case t.meter != "" && s.State == feedback.StepRunning:
		return p.bar
	case t.result != "" && s.State == feedback.StepDone:
		return note(t.result)
	case s.State != feedback.StepRunning:
		return nil
	}
	// A step with sub-steps counts those that are done.
	done, all := 0, 0
	for sub := range p.tasks {
		if strings.HasPrefix(sub, s.Key+"/") {
			all++
			if p.list.State(sub).Finished() {
				done++
			}
		}
	}
	if all == 0 {
		return nil
	}
	return note(strconv.Itoa(done) + " of " + strconv.Itoa(all) + " done")
}

// note returns text for a step's row, in the muted color of what it's drawn on.
func note(text string) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Text(text).Style(ctx.Theme().Muted()).Truncate()
	})
}

// start starts p's next step, if there is one.
func (p *pipeline) start() tea.Cmd {
	k, ok := p.list.Next()
	if !ok {
		return nil
	}
	p.ran, p.shown = 0, 0
	p.bar.Set(0)
	return p.list.Start(k)
}

// step advances the running step by one tick. The step's lines are spread
// over the time it takes, and step prints those that are due. Once the time
// is up, the step fails, or it finishes and the next step starts.
func (p *pipeline) step() tea.Cmd {
	k, ok := p.running()
	if !ok {
		return nil
	}
	var cmd tea.Cmd
	t := p.tasks[k]
	p.ran += every
	if t.meter != "" {
		// The step's output is an io.Writer. The carriage return starts the
		// line over on each tick, as a progress meter does in a terminal.
		fmt.Fprintf(p.list.Output(k), "\r%s %3d%%", t.meter, min(p.ran*100/t.takes, 100))
		if p.ran >= t.takes {
			fmt.Fprintln(p.list.Output(k))
		}
		cmd = p.bar.To(float64(p.ran) / float64(t.takes))
	}
	for p.shown < len(t.lines) && time.Duration(p.shown+1)*t.takes/time.Duration(len(t.lines)+1) <= p.ran {
		p.list.Print(k, t.lines[p.shown])
		p.shown++
	}
	if p.ran < t.takes {
		return cmd
	}
	switch {
	case t.fails != "":
		p.list.Fail(k, errors.New(t.fails))
		return nil
	case t.warns != "":
		p.list.Warn(k, t.warns)
	default:
		p.list.Done(k)
	}
	return p.start()
}

// running returns the key of the running step.
func (p *pipeline) running() (string, bool) {
	for k := range p.tasks {
		if p.list.State(k) == feedback.StepRunning {
			return k, true
		}
	}
	return "", false
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	pipes  []*pipeline
	run    int // the current run, so that ticks of an older run are dropped
	look   feedback.ChecklistLook
	motion anim.MotionLevel
	bar    *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), look: feedback.ChecklistBoxed}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.pipes = []*pipeline{ci(), release()}
	for _, p := range m.pipes {
		// An expanded step's output scrolls once it is over 8 rows.
		p.list.FocusFrom(&m.focus).Look(m.look).OutputRows(8).Summary(p.summary)
		p.bar = feedback.NewProgress().Readouts(0)
	}
	m.focus.Set(m.pipes[0].list.ID())
	m.bar = help.NewBar(m.ui)
	return m
}

// Init starts both pipelines.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.restart()) }

// restart runs the pipelines again from the start.
func (m *model) restart() tea.Cmd {
	m.run++
	cmds := make([]tea.Cmd, 0, len(m.pipes)+1)
	for _, p := range m.pipes {
		p.list.Reset()
		cmds = append(cmds, p.start())
	}
	return tea.Batch(append(cmds, m.tick())...)
}

func (m *model) tick() tea.Cmd {
	msg := tickMsg{run: m.run}
	return tea.Tick(every, func(time.Time) tea.Msg { return msg })
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg := msg.(type) {
	case tickMsg:
		if msg.run != m.run {
			return m, cmd
		}
		cmds := []tea.Cmd{cmd, m.tick()}
		for _, p := range m.pipes {
			cmds = append(cmds, p.step())
		}
		return m, tea.Batch(cmds...)
	}
	// Pass everything else to the checklists, for their animations.
	for _, p := range m.pipes {
		if pcmd, used := p.list.Update(msg); used {
			cmd = tea.Batch(cmd, pcmd)
		}
		if pcmd, used := p.bar.Update(msg); used {
			cmd = tea.Batch(cmd, pcmd)
		}
	}
	return m, cmd
}

// cycleLook changes the checklists' look: boxed, a tree, then plain.
func (m *model) cycleLook() tea.Cmd {
	m.look = [...]feedback.ChecklistLook{
		feedback.ChecklistBoxed: feedback.ChecklistTree,
		feedback.ChecklistTree:  feedback.ChecklistPlain,
		feedback.ChecklistPlain: feedback.ChecklistBoxed,
	}[m.look]
	for _, p := range m.pipes {
		p.list.Look(m.look)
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
	sc := m.theme.Scope
	panes := make([]bloom.Child, 0, len(m.pipes))
	for _, p := range m.pipes {
		panes = append(panes, bloom.Grow(1, bloom.Column(bloom.Auto(p.list))).Max(46))
	}
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Column(
			bloom.Auto(bloom.Row(panes...).Gap(4)),
			bloom.Fixed(1, nil),
			bloom.Auto(bloom.Text("a failure stops the run, and a warning doesn't; what's done stays done").
				Style(sc.Subtle().Italic(true))),
		))),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(" look: "+m.look.String()+" · motion: "+m.motion.String()+" ·").Style(sc.Muted())),
			bloom.Fill(m.bar),
		).Gap(1)),
	).Keys(
		key.Do(m.keys.Restart, m.restart),
		key.Do(m.keys.Look, m.cycleLook),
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
