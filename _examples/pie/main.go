// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command pie is a tour of the chart petal's pie, as the bill of a made-up cloud. It
// shows:
//
//   - what each service costs, as a donut with a legend. The middle has the total, or
//     the service under the pointer
//   - what each region costs, as a bar of one row
//   - the items on the bill, in a table
//
// Click a service or a region, or press enter on it, to filter by it: the other pie and
// the table then show only what's in it, and glide there. Do it again, or press esc, to
// see everything.
//
// Keys: tab moves between the pies and the table, the arrows go around the slices, and
// enter filters. n goes to the next month, v changes the look of the donut, m what it's
// drawn with, and g where its legend is. q or ctrl+c quits.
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
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Month, Look, Marker, Legend, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Month:  key.New("app.month", "next month", "n"),
		Look:   key.New("app.look", "look", "v"),
		Marker: key.New("app.marker", "marker", "m"),
		Legend: key.New("app.legend", "legend", "g"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

var months = []string{"May", "June", "July"}

// item is a line on the bill.
type item struct {
	name, service, region string
	cost                  [3]float64 // of each month
}

var bill = []item{
	{"web servers", "compute", "us-east", [3]float64{3120, 3240, 3610}},
	{"workers", "compute", "eu-west", [3]float64{2210, 1480, 1390}},
	{"build machines", "compute", "us-east", [3]float64{1390, 1510, 2280}},
	{"backups", "storage", "eu-west", [3]float64{2050, 2190, 2340}},
	{"uploads", "storage", "us-east", [3]float64{1430, 1720, 2060}},
	{"logs", "storage", "ap-south", [3]float64{840, 860, 310}},
	{"cdn", "network", "ap-south", [3]float64{1260, 1890, 2410}},
	{"egress", "network", "us-east", [3]float64{1090, 1130, 1240}},
	{"load balancers", "network", "eu-west", [3]float64{530, 530, 530}},
	{"orders", "databases", "us-east", [3]float64{1180, 1180, 1620}},
	{"replica", "databases", "ap-south", [3]float64{460, 460, 810}},
	{"secrets", "other", "us-east", [3]float64{310, 330, 330}},
	{"dns", "other", "eu-west", [3]float64{130, 130, 140}},
}

// The names of what's on the bill, in order.
var (
	services = names(func(i item) string { return i.service })
	regions  = names(func(i item) string { return i.region })
)

func names(of func(item) string) (out []string) {
	for _, i := range bill {
		if name := of(i); !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func dollars(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("$%d,%03d", int(v)/1000, int(v)%1000)
	}
	return fmt.Sprintf("$%.0f", v)
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	services, regions *chart.Pie
	items             *table.Model[item]
	bar               *help.Bar

	month  int
	look   chart.PieLook
	marker chart.Marker
	legend chart.Legend
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), legend: chart.LegendRight}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}))

	filter := func(chart.Share) tea.Cmd { return m.refresh() }
	m.services = chart.NewPie().Format(dollars).OnSelect(filter).FocusFrom(&m.focus)
	m.regions = chart.NewPie().Format(dollars).OnSelect(filter).FocusFrom(&m.focus).Look(chart.Strip)
	m.items = table.New(
		table.NewColumn("ITEM", func(i item) string { return i.name }),
		table.NewColumn("SERVICE", func(i item) string { return i.service }).Collapse(1),
		table.NewColumn("REGION", func(i item) string { return i.region }).Collapse(2),
		table.NewColumn("COST", func(i item) string { return dollars(i.cost[m.month]) }).Align(lipgloss.Right),
	).Key(func(i item) string { return i.name }).FocusFrom(&m.focus)
	m.focus.Set(m.services.ID())
	m.bar = help.NewBar(m.ui)
	return m
}

// refresh filters the bill by what's selected. A pie isn't filtered by its own slices, so
// that the others can still be picked.
func (m *model) refresh() tea.Cmd {
	picked := func(p *chart.Pie, name string) bool {
		s := p.Selected()
		return s.Index < 0 || s.Label == name
	}
	byService, byRegion := map[string]float64{}, map[string]float64{}
	var rows []item
	for _, i := range bill {
		inService, inRegion := picked(m.services, i.service), picked(m.regions, i.region)
		if inRegion {
			byService[i.service] += i.cost[m.month]
		}
		if inService {
			byRegion[i.region] += i.cost[m.month]
		}
		if inService && inRegion {
			rows = append(rows, i)
		}
	}
	parts := func(of []string, cost map[string]float64) []chart.Slice {
		out := make([]chart.Slice, len(of))
		for i, name := range of {
			out[i] = chart.Slice{Label: name, Value: cost[name]}
		}
		return out
	}
	m.items.SetRows(rows)
	return tea.Batch(m.services.To(parts(services, byService)...), m.regions.To(parts(regions, byRegion)...))
}

func (m *model) nextMonth() tea.Cmd {
	m.month = (m.month + 1) % len(months)
	return m.refresh()
}

func (m *model) nextLook() tea.Cmd {
	m.look = (m.look + 1) % (chart.Strip + 1)
	m.services.Look(m.look)
	return nil
}

func (m *model) nextMarker() tea.Cmd {
	m.marker = (m.marker + 1) % (chart.Block + 1)
	m.services.Marker(m.marker)
	return nil
}

func (m *model) nextLegend() tea.Cmd {
	m.legend = (m.legend + 1) % (chart.NoLegend + 1)
	m.services.Legend(m.legend)
	return nil
}

// Init fills the pies, so that they grow from nothing.
func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.refresh()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	tcmd, _ := m.items.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, tcmd)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "pie"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	pane := func(title string, id bloom.ID, c bloom.Child) bloom.Child {
		tone := style.Neutral
		if m.focus.Is(id) {
			tone = style.Primary
		}
		return bloom.Box(t.Frame(tone, style.Idle).Padding(0, 1), c).
			Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(t.Heading()))
	}
	return bloom.Column(
		bloom.Fill(bloom.Row(
			bloom.Grow(3, pane(months[m.month]+" by service", m.services.ID(), bloom.Centered(m.services))).Min(26),
			bloom.Grow(2, pane("Items", m.items.ID(), m.items)).Min(34).Collapsible(1),
		)),
		bloom.Auto(pane("By region", m.regions.ID(), m.regions)),
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(fmt.Sprintf(" %s · %s · legend: %s", m.look, m.marker, m.legend)).Style(t.Muted())),
			bloom.Fill(m.bar),
		).Gap(2)),
	).Keys(
		key.Do(m.keys.Month, m.nextMonth),
		key.Do(m.keys.Look, m.nextLook),
		key.Do(m.keys.Marker, m.nextMarker),
		key.Do(m.keys.Legend, m.nextLegend),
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
