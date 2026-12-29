// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command theme-overrides lists mock Linux servers, and changes the theme of
// each by its hostname. Every row is the same component, which only ever
// asks [bloom.Context.Theme] for its styles. A [style.Override] around the
// row says what is different:
//
//   - The root's theme is a palette of the program's own. The page has it, and
//     so does any host that no rule matches.
//   - "prod" hosts are red, with a tinted fill, a thick border and heavier
//     progress bars.
//   - "staging" hosts are amber.
//   - "dev" hosts are plain: gray, with a thin border.
//
// Set LIGHT=1 to see the same overrides on a light theme.
//
// Keys: up and down (or k and j) move, and q quits. A click selects, and the
// wheel moves.
package main

import (
	"fmt"
	"image/color"
	"os"
	"regexp"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// newRootTheme returns the theme of the page, and of hosts that no rule
// matches.
func newRootTheme() *style.Theme {
	bg, fg := "#12161f", "#cdd6e4"
	if os.Getenv("LIGHT") != "" {
		bg, fg = "#f6f7f9", "#1f2530"
	}
	return style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color(bg),
		Fg: lipgloss.Color(fg),
		ANSI: [16]color.Color{
			style.Red:     lipgloss.Color("#f0717a"),
			style.Green:   lipgloss.Color("#7fd1a0"),
			style.Yellow:  lipgloss.Color("#e6c07b"),
			style.Blue:    lipgloss.Color("#7aa7f7"),
			style.Magenta: lipgloss.Color("#b99af0"),
			style.Cyan:    lipgloss.Color("#5fd3d0"),
		},
		Primary: style.Cyan,
		Paint:   true,
	}, style.DepthTrue))
}

// rule gives the hosts whose name matches changes to the theme. The first
// rule that matches wins.
type rule struct {
	match    *regexp.Regexp
	override *style.Override
}

// rules match whole parts of a hostname, so "products-01" isn't a prod host.
// Each says only what is different from the root's theme.
var rules = []rule{
	{regexp.MustCompile(`\bprod\d*\b`), style.NewOverride(
		style.WithTone(style.Primary, style.Danger),
		style.WithTint(style.Danger, 0.25),
		style.WithBorder(lipgloss.ThickBorder()),
		// This changes every progress bar in the row.
		style.WithStyles(func(_ style.Scope, st *feedback.ProgressStyles) {
			st.Bar, st.TrackFill = feedback.BlockBar, true
		}),
	)},
	{regexp.MustCompile(`\bstaging\d*\b`), style.NewOverride(
		style.WithTone(style.Primary, style.Warning),
		style.WithTint(style.Warning, 0.08),
	)},
	{regexp.MustCompile(`\bdev\d*\b`), style.NewOverride(
		style.WithTone(style.Primary, style.Neutral),
		style.WithBorder(lipgloss.NormalBorder()),
	)},
}

// overrideFor returns the changes to the theme for a host, or nil if no
// rule matches.
func overrideFor(host string) *style.Override {
	for _, r := range rules {
		if r.match.MatchString(host) {
			return r.override
		}
	}
	return nil
}

// server is one row of the list. It draws with the theme it is given, and
// doesn't know that there are others.
type server struct {
	host, role, os, ip string
	uptime             string
	status             status
	cpu, mem, disk     *feedback.Progress
	selected           bool
}

type status struct {
	text string
	tone style.Tone
}

var (
	healthy  = status{"healthy", style.Success}
	degraded = status{"degraded", style.Warning}
	down     = status{"down", style.Danger}
)

func newServer(host, role, distro, ip, uptime string, st status, cpu, mem, disk float64) *server {
	usage := func(n float64) *feedback.Progress {
		return feedback.NewProgress().Bar(feedback.LineBar).Set(n)
	}
	return &server{
		host: host, role: role, os: distro, ip: ip, uptime: uptime, status: st,
		cpu: usage(cpu), mem: usage(mem), disk: usage(disk),
	}
}

// Layout implements [bloom.Child].
func (s *server) Layout(ctx bloom.Context) bloom.Child {
	t := ctx.Theme()
	title := t.Tone(style.Primary, style.Soft, style.Idle)
	if s.selected {
		t = t.On(style.SelectedRow)
		title = t.Tone(style.Primary, style.Solid, style.Idle)
	}
	meter := func(label string, p *feedback.Progress) bloom.Child {
		return bloom.Fill(bloom.Row(bloom.Text(label).Style(t.Muted()), bloom.Fill(p)).Gap(1))
	}
	return bloom.Box(t.Frame(style.Primary, style.Idle).Padding(0, 1), bloom.Column(
		bloom.Row(
			bloom.Auto(bloom.Text(s.host).Style(title.Bold(true).Padding(0, 1)).Truncate()),
			bloom.Fill(bloom.Text(s.role).Style(t.Text()).Truncate()),
			bloom.Text("● "+s.status.text).Style(t.ToneText(s.status.tone)),
		).Gap(1),
		bloom.Text(fmt.Sprintf("%s · %s · up %s", s.os, s.ip, s.uptime)).Style(t.Muted()).Truncate(),
		bloom.Row(meter("cpu", s.cpu), meter("mem", s.mem), meter("disk", s.disk)).Gap(2),
	)).Theme(t)
}

// keys are the program's bindings.
type keys struct {
	Up, Down, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Up:   key.New("hosts.up", "previous host", "up", "k"),
		Down: key.New("hosts.down", "next host", "down", "j"),
		Quit: key.New("app.quit", "quit", "q", "ctrl+c"),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui      *bloom.Root
	keys    keys
	servers []*server
	cursor  int
	bar     *help.Bar
}

func newModel() *model {
	m := &model{
		ui:   bloom.New(bloom.WithTheme(newRootTheme())),
		keys: defaultKeys(),
		servers: []*server{
			newServer("prod-db-01", "postgres primary", "Debian 13", "10.0.1.10", "212d", healthy, 0.71, 0.84, 0.63),
			newServer("web-02.prod.example.com", "nginx", "Ubuntu 26.04", "10.0.1.21", "48d", degraded, 0.93, 0.58, 0.31),
			newServer("staging-api-01", "api", "Ubuntu 26.04", "10.0.2.10", "9d", healthy, 0.22, 0.41, 0.37),
			newServer("dev-api-01", "api", "Fedora 44", "10.0.3.10", "3h", healthy, 0.08, 0.27, 0.19),
			newServer("desktop-dev", "workstation", "Arch Linux", "10.0.3.42", "1d", down, 0, 0, 0.77),
			newServer("bastion-01", "ssh gateway", "Alpine 3.24", "10.0.0.5", "301d", healthy, 0.03, 0.12, 0.09),
			newServer("products-01", "catalog, not a prod host", "Debian 13", "10.0.0.31", "17d", healthy, 0.34, 0.46, 0.52),
		},
	}
	m.bar = help.NewBar(m.ui)
	return m
}

// move moves the cursor by n rows.
func (m *model) move(n int) tea.Cmd {
	m.cursor = min(max(m.cursor+n, 0), len(m.servers)-1)
	return nil
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m, m.ui.Update(msg) }

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "theme overrides"
	return v
}

// row returns the row for server i. The box around it changes the theme for
// everything in it.
func (m *model) row(i int) bloom.Child {
	s := m.servers[i]
	s.selected = i == m.cursor
	return bloom.Box(lipgloss.NewStyle(), s).
		Override(overrideFor(s.host)).
		On(on.Click(func() tea.Cmd { m.cursor = i; return nil }))
}

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(
		bloom.Row(
			bloom.Fill(bloom.Text("Hosts").Style(t.Heading())),
			bloom.Text(fmt.Sprintf("%d/%d", m.cursor+1, len(m.servers))).Style(t.Muted()),
		),
		bloom.Fill(bloom.List(len(m.servers), m.row).ID("hosts").Keep(m.cursor).
			On(on.Scroll(func(_, dy int) tea.Cmd { return m.move(dy) }))),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(m.keys.Up, func() tea.Cmd { return m.move(-1) }),
		key.Do(m.keys.Down, func() tea.Cmd { return m.move(1) }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
