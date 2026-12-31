// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command cards is a tour of the cards petal, in two panes:
//
//   - Services are cards in groups, as many side by side as fit. The arrows move
//     over them in two dimensions. The card under the cursor shows what can be
//     done with it: open it, restart it, or read its logs. One of the services is
//     read-only, so nothing can be done with that one. Typing after / filters
//     them.
//   - Nodes are cards on a fill, one to a line, whose content the program draws:
//     the default title and meta, over a chart of the load.
//
// v changes how the services look: outlined, filled, or compact, which has only
// titles and badges. m turns marking on, so that space, a click and a drag mark
// services.
//
// Keys: tab and shift+tab move the focus, the arrows (or h, j, k and l) move,
// enter opens, r restarts, o shows the logs, / filters, v changes the look, m
// turns marking on and off, and q quits. A click opens a card, or runs the
// action it's on. The wheel moves a line at a time.
package main

import (
	"fmt"
	"os"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/collection/cards"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Restart, Logs, Look, Mark, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Restart: key.New("app.restart", "restart", "r"),
		Logs:    key.New("app.logs", "logs", "o"),
		Look:    key.New("app.look", "look", "v"),
		Mark:    key.New("app.mark", "marking", "m"),
		Quit:    key.New("app.quit", "quit", "q").WithWeight(1),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// state is how a service is doing.
type state struct {
	text string
	tone style.Tone
}

var (
	running    = state{"● running", style.Success}
	degraded   = state{"▲ degraded", style.Warning}
	stopped    = state{"○ stopped", style.Neutral}
	restarting = state{"◌ restarting", style.Info}
)

// service is a service shown on a card.
type service struct {
	name, env, meta string
	state           state
	fresh, readOnly bool
}

// The environments that services run in.
const (
	production = "Production"
	staging    = "Staging"
)

var services = []service{
	{name: "api-gateway", env: production, meta: "eu-west · 3 pods", state: running},
	{name: "auth", env: production, meta: "eu-west · 2 pods", state: running},
	{name: "billing-worker", env: production, meta: "us-east · 1 pod", state: degraded},
	{name: "ledger-sync", env: production, meta: "us-east · 2 pods", state: running, fresh: true},
	{name: "notifier", env: production, meta: "eu-west · 1 pod", state: stopped},
	{name: "search-index", env: production, meta: "ap-south · 4 pods", state: running},
	{name: "web", env: production, meta: "eu-west · 6 pods", state: running},
	{name: "api-mock", env: staging, meta: "eu-west · 1 pod", state: running, readOnly: true},
	{name: "payments-sandbox", env: staging, meta: "us-east · 1 pod", state: running, fresh: true},
	{name: "web-next", env: staging, meta: "eu-west · 2 pods", state: degraded},
}

// node is a machine that services run on, with its load over time, in percent.
type node struct {
	name, meta string
	load       []float64
}

var nodes = []node{
	{"eu-west-1", "8 cores · 32 GB", []float64{22, 25, 31, 28, 40, 52, 47, 61, 58, 66, 72, 64, 59, 70, 76, 71}},
	{"eu-west-2", "8 cores · 32 GB", []float64{12, 14, 11, 18, 16, 21, 19, 24, 22, 20, 27, 25, 23, 28, 26, 24}},
	{"us-east-1", "16 cores · 64 GB", []float64{45, 52, 61, 70, 66, 78, 83, 80, 88, 91, 87, 94, 90, 85, 92, 96}},
	{"ap-south-1", "4 cores · 16 GB", []float64{33, 30, 35, 31, 29, 34, 38, 36, 33, 37, 41, 39, 35, 32, 36, 34}},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	all             []service // the services, as they are now
	services, nodes *cards.Model
	bar             *help.Bar
	last            string
	look            cards.Look
	marking         bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), all: slices.Clone(services), last: "arrows move on the grid"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)

	m.services = cards.New(m.items()).SetID("services").FocusFrom(&m.focus).
		Title("Services").NoMatch("No services match").Boxed(true).Sticky(true).
		Actions(
			cards.Action{Key: m.keys.Restart, Run: m.restart},
			cards.Action{
				Key:  m.keys.Logs,
				Run:  func(e cards.Event) tea.Cmd { return m.say("read the logs of %s", e.Key) },
				When: func(e cards.Event) bool { return m.find(e.Key).state != stopped },
			},
		).
		OnActivate(func(e cards.Event) tea.Cmd { return m.say("opened %s", e.Key) }).
		OnSelect(func(msg cards.SelectMsg) tea.Cmd { return m.say("%d marked", len(msg.Keys)) })

	m.nodes = cards.New(cards.Of(nodes, func(n node) cards.Item {
		return cards.Item{Key: n.name, Title: n.name, Meta: n.meta}
	})).SetID("nodes").FocusFrom(&m.focus).
		Title("Nodes").Boxed(true).Filterable(false).Look(cards.Filled).CardWidth(0, 0).
		Render(func(c cards.Card) bloom.Child {
			load := chart.NewSparkline(nodes[c.Index].load...).Y(chart.Linear().Range(0, 100)).
				Thresholds(70, 90).Labels(chart.SparkLast)
			return bloom.Column(bloom.Auto(m.nodes.Content(c)), bloom.Fixed(1, load))
		}).
		OnActivate(func(e cards.Event) tea.Cmd { return m.say("opened %s", e.Key) })

	m.bar = help.NewBar(m.ui)
	m.services.Focus()
	return m
}

// items returns the services as cards, in groups under the names of their
// environments.
func (m *model) items() cards.Items {
	var out cards.Items
	for i, s := range m.all {
		if i == 0 || m.all[i-1].env != s.env {
			out = append(out, cards.Heading(s.env))
		}
		it := cards.Item{Title: s.name, Meta: s.meta, Badges: []cards.Badge{{Text: s.state.text, Tone: s.state.tone}}}
		if s.fresh {
			it.Badges = append(it.Badges, cards.Badge{Text: "new", Tone: style.Info})
		}
		if s.readOnly {
			it.Disabled, it.Reason = true, "read-only"
		}
		out = append(out, it)
	}
	return out
}

// find returns the service with the given name, which there is.
func (m *model) find(name string) *service {
	return &m.all[slices.IndexFunc(m.all, func(s service) bool { return s.name == name })]
}

// say shows what happened, at the bottom of the screen.
func (m *model) say(format string, args ...any) tea.Cmd {
	m.last = fmt.Sprintf(format, args...)
	return nil
}

// restart restarts the service of e. Its card says so, and the cursor stays on
// it.
func (m *model) restart(e cards.Event) tea.Cmd {
	m.find(e.Key).state = restarting
	m.services.SetSource(m.items())
	return m.say("restarted %s", e.Key)
}

// nextLook changes how the services look.
func (m *model) nextLook() tea.Cmd {
	m.look = (m.look + 1) % 3
	m.services.Look(m.look)
	return m.say("the cards are %s", m.look)
}

// toggleMarking turns marking services on or off.
func (m *model) toggleMarking() tea.Cmd {
	m.marking = !m.marking
	if m.marking {
		m.services.Selection(cards.SelectMultiple)
		return m.say("marking is on")
	}
	m.services.Selection(cards.SelectNone)
	return m.say("marking is off")
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// Pass every message to the cards too, so that an open filter gets pasted
	// text.
	if pasted, used := m.services.Update(msg, m.ui.Frame()); used {
		cmd = tea.Batch(cmd, pasted)
	}
	return m, cmd
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "cards"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(
		bloom.Fill(bloom.Row(bloom.Fill(m.services), bloom.Fixed(30, m.nodes))),
		bloom.Fixed(1, footer),
	)).ID("app").Keys(
		key.Do(m.keys.Look, m.nextLook),
		key.Do(m.keys.Mark, m.toggleMarking),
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
