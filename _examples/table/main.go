// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command table is a tour of the table petal, with a table of services whose
// columns each declare their header, cells, and footer in one place.
//
//   - The name is pinned while the other columns scroll sideways. The status
//     is drawn in its tone. The CPU is a bar, with the average in the
//     footer, and the footer adds up the memory.
//   - A click on a title sorts by it, and another click reverses the order.
//     Dragging a title's edge resizes its column.
//   - Space, a click, or a drag marks rows. Typing after / filters them.
//     With a cell cursor, the owner is edited in place.
//   - Each service opens to show details under its row.
//   - Services can be grouped by region, and the groups fold. The heading of
//     the group at the top stays there while its services scroll.
//   - While the services reload, a skeleton takes their place, with a shine
//     sweeping across it.
//   - A right click, or shift+f10, shows what a menu would be for.
//
// Keys: the arrows (or j and k) move, and left and right (h and l) move
// along the cells or scroll the columns. s sorts and S reverses, space
// marks, / filters, o opens a service, and e edits the owner. c switches
// between a row and a cell cursor, v changes the look, g groups by region, z
// folds a group and Z folds them all, r reloads, and q quits.
package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Cursor, Look, Group, Reload, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Cursor: key.New("app.cursor", "row/cell", "c"),
		Look:   key.New("app.look", "look", "v"),
		Group:  key.New("app.group", "group", "g"),
		Reload: key.New("app.reload", "reload", "r"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// service is a row of the table.
type service struct {
	name, status, owner, region string
	cpu                         int // percent
	mem                         int // MiB
	updated                     time.Duration
}

// The statuses a service can have, and the regions it can run in.
const (
	running   = "running"
	degraded  = "degraded"
	deploying = "deploying"
	stopped   = "stopped"

	euWest  = "eu-west"
	usEast  = "us-east"
	usWest  = "us-west"
	apSouth = "ap-south"
)

func services() []*service {
	return []*service{
		{"api-gateway", running, "mara", euWest, 62, 1229, 2 * time.Minute},
		{"auth-service", running, "joel", usEast, 34, 640, 14 * time.Minute},
		{"billing-worker", degraded, "priya", euWest, 91, 3174, time.Hour},
		{"search-index", deploying, "tomas", apSouth, 48, 2458, 0},
		{"notifier", stopped, "", usEast, 0, 0, 72 * time.Hour},
		{"ledger-sync", running, "priya", euWest, 12, 820, 5 * time.Minute},
		{"payments", running, "amara", usWest, 27, 1536, 3 * time.Minute},
		{"web", deploying, "joel", usWest, 55, 912, 40 * time.Second},
		{"mailer", running, "tomas", apSouth, 8, 256, 26 * time.Hour},
		{"scheduler", degraded, "mara", euWest, 77, 1843, 9 * time.Minute},
	}
}

// looks are the table's looks. v cycles through them.
var looks = []struct {
	name                     string
	zebra, ruled, borderless bool
}{
	{name: "zebra", zebra: true},
	{name: "ruled", ruled: true},
	{name: "borderless", borderless: true},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	table *table.Model[*service]
	bar   *help.Bar
	look  int
	last  string

	cells, grouped bool
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "click a title to sort · drag its edge to resize"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	cols := []table.Column[*service]{
		table.NewColumn("NAME", func(s *service) string { return s.name }).Sortable().Pin().Min(8).Grow(1),
		table.NewColumn("STATUS", func(s *service) string { return statusGlyph(s.status) + " " + s.status }).
			Sort(func(a, b *service) int { return strings.Compare(a.status, b.status) }).Tone(statusTone),
		table.NewColumn("OWNER", func(s *service) string { return cmp.Or(s.owner, "-") }).
			Sortable().Editable(validOwner),
		table.NewColumn("REGION", func(s *service) string { return s.region }).Sortable().Collapse(2),
		table.NewColumn("CPU", func(s *service) string { return strconv.Itoa(s.cpu) + "%" }).
			Width(12).Grow(2).Max(30).Align(lipgloss.Right).
			Sort(func(a, b *service) int { return a.cpu - b.cpu }).
			Render(cpuBar).
			Footer(func(rows []*service) string { return "avg " + strconv.Itoa(avg(rows)) + "%" }),
		table.NewColumn("MEM", func(s *service) string { return mib(s.mem) }).Align(lipgloss.Right).
			Sort(func(a, b *service) int { return a.mem - b.mem }).
			Footer(func(rows []*service) string { return "Σ " + mib(sum(rows)) }),
		table.NewColumn("UPDATED", func(s *service) string { return ago(s.updated) }).
			Sort(func(a, b *service) int { return int(a.updated - b.updated) }).Collapse(1),
	}
	m.table = table.New(cols...).Key(func(s *service) string { return s.name }).SortBy(4, true).SetRows(services()).
		SetID("services").FocusFrom(&m.focus).Title("Services").Selection(table.SelectMultiple).
		Footer(true).NoMatch("No services match").Detail(m.details).Sticky(true).
		Boxed(true).Joined(true).Shimmer(true).
		OnContext(func(msg table.ContextMsg[*service]) tea.Cmd {
			m.last = "menu for " + menuFor(cols, msg)
			return nil
		}).
		OnEdit(func(msg table.EditMsg[*service]) tea.Cmd {
			msg.Row.owner = strings.TrimSpace(msg.Value)
			m.table.Refresh()
			m.last = msg.Row.name + ": owner is " + cmp.Or(msg.Row.owner, "nobody")
			return nil
		}).
		OnSort(func(table.SortMsg) tea.Cmd {
			m.last = "sorted"
			return nil
		}).
		OnSelect(func(msg table.SelectMsg) tea.Cmd {
			m.last = fmt.Sprintf("%d marked", len(msg.Keys))
			return nil
		}).
		OnActivate(func(e table.Event[*service]) tea.Cmd {
			m.last = "opened " + e.Row.name
			return nil
		})
	m.table.Focus()
	m.setLook(0)
	m.bar = help.NewBar(m.ui)
	return m
}

// details returns what service s shows under its row when it is open.
func (m *model) details(s *service) bloom.Child {
	sc := m.theme.On(style.Surface)
	by := "deployed " + ago(s.updated) + " by " + cmp.Or(s.owner, "nobody")
	return bloom.Text(sc.Text().Render(by) + "\n" + sc.Muted().Render("registry.internal/"+s.name+" · "+s.region))
}

// menuFor returns a description of what a menu opened for msg would act on.
func menuFor(cols []table.Column[*service], msg table.ContextMsg[*service]) string {
	column := func() string {
		if msg.Column < 0 {
			return "the count"
		}
		return cols[msg.Column].Title()
	}
	switch msg.Target {
	case table.TargetRow:
		return msg.Row.name
	case table.TargetCell:
		return msg.Row.name + "'s " + strings.ToLower(column())
	case table.TargetHeader:
		return "the " + column() + " column"
	case table.TargetGroup:
		return "the " + msg.Group + " group"
	case table.TargetFooter:
		return column() + " in the footer"
	case table.TargetEmpty:
	}
	return "the table"
}

// cpuBar draws the CPU use as a bar followed by its percent. The tone goes
// from success to warning to danger as the use rises.
func cpuBar(c table.Cell[*service]) bloom.Child {
	tone := style.Success
	switch {
	case c.Row.cpu >= 85:
		tone = style.Danger
	case c.Row.cpu >= 60:
		tone = style.Warning
	}
	ts := c.ToneStyle(tone)
	return bloom.Row(
		bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			w := ctx.Width()
			full := w * c.Row.cpu / 100
			return bloom.Text(strings.Repeat("█", full) + strings.Repeat("░", max(w-full, 0))).Style(ts).NoWrap()
		})),
		bloom.Fixed(5, bloom.Text(c.Value).Style(ts.Align(lipgloss.Right))),
	)
}

func statusGlyph(s string) string {
	switch s {
	case running:
		return "●"
	case degraded:
		return "▲"
	case deploying:
		return "◐"
	}
	return "○"
}

func statusTone(s *service) style.Tone {
	switch s.status {
	case running:
		return style.Success
	case degraded:
		return style.Warning
	case deploying:
		return style.Info
	}
	return style.Neutral
}

func validOwner(v string) error {
	if strings.ContainsAny(v, " \t") {
		return errors.New("one word")
	}
	return nil
}

func avg(rows []*service) int {
	if len(rows) == 0 {
		return 0
	}
	n := 0
	for _, r := range rows {
		n += r.cpu
	}
	return n / len(rows)
}

func sum(rows []*service) int {
	n := 0
	for _, r := range rows {
		n += r.mem
	}
	return n
}

func mib(n int) string {
	if n >= 1024 {
		return strconv.FormatFloat(float64(n)/1024, 'f', 1, 64) + "G"
	}
	return strconv.Itoa(n) + "M"
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m ago"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h ago"
	}
	return strconv.Itoa(int(d.Hours()/24)) + "d ago"
}

// loadedMsg says that the services have been read again.
type loadedMsg struct{}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	switch msg.(type) {
	case loadedMsg:
		m.table.Loading(false)
		m.table.SetRows(services())
		m.last = "reloaded"
	}
	// Pass every message to the table too, for text pasted into the open
	// filter or the edited cell, and for the skeleton's shine.
	if tcmd, used := m.table.Update(msg, m.ui.Frame()); used {
		cmd = tea.Batch(cmd, tcmd)
	}
	return m, cmd
}

// setLook draws the table in look i.
func (m *model) setLook(i int) {
	m.look = i
	l := looks[i]
	m.table.Zebra(l.zebra).Ruled(l.ruled).Borderless(l.borderless)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "table"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	panel := t.On(style.Surface)
	body := bloom.Box(panel.Fill().Padding(1, 2), m.table).Theme(panel)
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+looks[m.look].name+" · "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(bloom.Fill(body), bloom.Fixed(1, footer))).ID("app").Keys(
		key.Do(m.keys.Cursor, func() tea.Cmd {
			m.cells = !m.cells
			if m.cells {
				m.table.Cursor(table.CursorCell)
			} else {
				m.table.Cursor(table.CursorRow)
			}
			return nil
		}),
		key.Do(m.keys.Look, func() tea.Cmd { m.setLook((m.look + 1) % len(looks)); return nil }),
		key.Do(m.keys.Group, func() tea.Cmd {
			m.grouped = !m.grouped
			if m.grouped {
				m.table.GroupBy(func(s *service) string { return s.region })
			} else {
				m.table.GroupBy(nil)
			}
			return nil
		}),
		key.Do(m.keys.Reload, func() tea.Cmd {
			shine := m.table.Loading(true)
			m.table.SetRows(nil)
			m.last = "reloading…"
			return tea.Batch(shine, tea.Tick(1500*time.Millisecond, func(time.Time) tea.Msg { return loadedMsg{} }))
		}),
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
