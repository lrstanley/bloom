// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command sheets looks into deployments with the sheet petal.
//
//   - Enter on a deployment, or a double click, opens its details in a sheet on the right.
//     It's modal, so the page is dimmed, and has no keys or clicks until the sheet closes.
//   - The button with the commit opens that in a second sheet, over the first one. The first
//     one's title is a link back to it.
//   - l opens the logs at the bottom. That sheet isn't modal. The table stays live, and the
//     logs follow its cursor.
//
// Drag the edge of a sheet to resize it, or far enough to close it. A double click on the
// edge goes back to the size that the sheet started with.
//
// Keys: esc closes a sheet, as does its ×. Ctrl with an arrow moves its edge, and alt+0 puts
// that back. s moves the details to the other side, v changes the style of the sheets, and q
// quits. Two of the styles are looks of the petal, and the others change those: one has more
// space and no lines, one floats off the edges of the screen, and one has a thick edge.
package main

import (
	"fmt"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/overlay/sheet"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	tail  = key.Register(key.New("app.logs", "logs", "l"))
	side  = key.Register(key.New("app.side", "side", "s"))
	look  = key.Register(key.New("app.style", "style", "v"))
	retry = key.Register(key.New("app.retry", "retry", "r"))
	show  = key.Register(key.New("app.commit", "commit", "o"))
	quit  = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
)

// looks are the styles of the sheets. v cycles through them.
var looks = []struct {
	name   string
	styles func(sc style.Scope) sheet.Styles
}{
	{"panel", sheet.DefaultStyles},
	{"boxed", boxed},
	{"spacious", func(sc style.Scope) sheet.Styles {
		st := sheet.DefaultStyles(sc)
		st.Box = st.Box.Padding(2, 5)
		// Only the grip shows where to drag it, and a line while it's held.
		st.Edge.Beside.Line, st.Edge.Stacked.Line = " ", " "
		return st
	}},
	{"floating", func(sc style.Scope) sheet.Styles {
		st := boxed(sc)
		st.Margin = 1
		return st
	}},
	{"accent", func(sc style.Scope) sheet.Styles {
		st := sheet.DefaultStyles(sc)
		st.Edge = nav.SplitStylesFor(sc.On(style.Raised), nav.SplitThick, style.Primary)
		st.Edge.Idle = st.Edge.Active
		return st
	}},
}

func boxed(sc style.Scope) sheet.Styles { return sheet.StylesFor(sc, sheet.Boxed, style.Primary) }

// deployment is a row of the table.
type deployment struct {
	service, version, status, region, ago string
	tone                                  style.Tone
	why                                   string // what's wrong, if anything is
}

func deployments() []*deployment {
	return []*deployment{
		{"api", "v1.14", "ok", "eu-central-1", "2m ago", style.Success, ""},
		{"worker", "v1.14", "ok", "eu-central-1", "2m ago", style.Success, ""},
		{"billing", "v1.13", "failed", "us-east-1", "9m ago", style.Danger, "The health check on /readyz timed out after 30s."},
		{"cron", "v1.12", "paused", "us-east-1", "3d ago", style.Neutral, "Paused by alice until the migration is done."},
		{"search", "v1.9", "ok", "eu-west-1", "4h ago", style.Success, ""},
	}
}

// What the commit changed.
const (
	before = "func charge(ctx context.Context) error {\n\treturn post(ctx, upstream)\n}\n"
	after  = "func charge(ctx context.Context) error {\n\treturn retry(5, func() error {\n\t\treturn post(ctx, upstream)\n\t})\n}\n"
)

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	bar   *help.Bar

	table *table.Model[*deployment]
	facts *kv.Model
	diff  *diff.View
	retry *control.Button
	show  *control.Button

	details, commit, logs *sheet.Sheet
	look                  int
	left                  bool
}

func newModel() *model {
	m := &model{}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar = help.NewBar(m.ui)
	m.table = table.New(
		table.NewColumn("SERVICE", func(d *deployment) string { return d.service }).Grow(1),
		table.NewColumn("VERSION", func(d *deployment) string { return d.version }),
		table.NewColumn("STATUS", func(d *deployment) string { return "● " + d.status }).Min(10).
			Tone(func(d *deployment) style.Tone { return d.tone }),
		table.NewColumn("DEPLOYED", func(d *deployment) string { return d.ago }).Collapse(1),
		table.NewColumn("REGION", func(d *deployment) string { return d.region }).Min(12).Collapse(2),
	).Key(func(d *deployment) string { return d.service }).SetRows(deployments()).FocusFrom(&m.focus).
		OnActivate(func(table.Event[*deployment]) tea.Cmd { return m.details.Open() })
	m.facts = kv.New().FocusFrom(&m.focus)
	m.diff = diff.New(diff.Compare("charge.go", "charge.go", before, after)).Mode(diff.Unified).Highlighter(lang.For)
	m.retry = control.NewButton("Retry").Key(retry).Variant(style.Solid).FocusFrom(&m.focus).OnPress(func() tea.Cmd {
		d := m.current()
		d.status, d.tone, d.why = "ok", style.Success, ""
		m.table.Refresh()
		return m.details.Close()
	}).When(func() bool { return m.current().why != "" })
	m.show = control.NewButton("Commit a1f3c09").Key(show).FocusFrom(&m.focus).
		OnPress(func() tea.Cmd { return m.commit.Open() })

	m.details = sheet.New("").Focus(&m.focus).Scroll(true)
	m.commit = sheet.New("a1f3c09").Focus(&m.focus).Over(m.details)
	m.logs = sheet.New("Logs").Side(bloom.Bottom).Modal(false).Focus(&m.focus).Scroll(true).Start(9)
	m.focus.Set(m.table.ID())
	return m
}

// current returns the deployment at the table's cursor.
func (m *model) current() *deployment {
	d, _, _ := m.table.CursorRow()
	return d
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.diff.Init()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	use := func(cmd tea.Cmd, _ bool) { cmds = append(cmds, cmd) }
	use(m.table.Update(msg, m.ui.Frame()))
	use(m.diff.Update(msg))
	use(m.retry.Update(msg))
	use(m.show.Update(msg))
	for _, s := range []*sheet.Sheet{m.logs, m.details, m.commit} {
		use(s.Update(msg, m.ui.Frame()))
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	sc := m.ui.Theme()
	d := m.current()
	m.logs.Actions(feedback.NewBadge(d.service).Tone(d.tone))
	m.details.Title(d.service + " " + d.version)

	list := bloom.Box(sc.Fill().Padding(1, 2), bloom.Column(
		bloom.Fixed(2, bloom.Row(
			bloom.Fill(bloom.Text("Deployments").Style(sc.Heading())),
			bloom.Auto(bloom.Text("sheets: "+looks[m.look].name).Style(sc.Muted())),
		)),
		bloom.Fill(m.table),
	))
	// The logs are over the list only, so that the keys under it stay in sight.
	page := bloom.Column(
		bloom.Fill(m.logs.Attach(list, logs(d))),
		bloom.Fixed(1, bloom.Box(sc.Fill().Padding(0, 2), m.bar)),
	).Keys(
		key.Do(tail, m.logs.Toggle),
		key.Do(side, func() tea.Cmd {
			m.left = !m.left
			to := bloom.Right
			if m.left {
				to = bloom.Left
			}
			m.details.Side(to)
			m.commit.Side(to)
			return nil
		}),
		key.Do(look, func() tea.Cmd {
			m.look = (m.look + 1) % len(looks)
			for _, s := range []*sheet.Sheet{m.logs, m.details, m.commit} {
				s.StylesFunc(looks[m.look].styles)
			}
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)

	return m.commit.Attach(
		m.details.Attach(page, bloom.LayoutFunc(m.detail)),
		bloom.Column(
			bloom.Auto(bloom.Text("Retry a charge that times out").Style(sc.On(style.Raised).Heading())),
			bloom.Auto(bloom.Text("bob, 11 minutes ago").Style(sc.On(style.Raised).Muted())),
			bloom.Fixed(1, nil),
			bloom.Fill(m.diff),
		),
	)
}

// detail returns what's in the sheet with the details of the current deployment.
func (m *model) detail(ctx bloom.Context) bloom.Child {
	sc, d := ctx.Theme(), m.current()
	m.facts.SetItems(
		kv.Item{Label: "status", Value: d.status, Mark: "●", Tone: d.tone},
		kv.Item{Label: "deployed", Value: d.ago, Note: "by alice"},
		kv.Item{Label: "region", Value: d.region},
		kv.Item{Label: "image", Value: "ghcr.io/acme/" + d.service + ":" + d.version},
		kv.Item{Label: "replicas", Value: "3"},
	)
	rows := []bloom.Child{bloom.Auto(m.facts)}
	buttons := bloom.Wrap(m.show)
	if d.why != "" {
		rows = append(rows, bloom.Auto(bloom.Text(d.why).Style(sc.ToneText(d.tone))))
		buttons = bloom.Wrap(m.retry, m.show)
	}
	return bloom.Column(append(rows, bloom.Auto(buttons.Gap(2, 1)))...).Gap(1)
}

// logs returns the last lines that d logged.
func logs(d *deployment) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		sc := ctx.Theme()
		lines := []string{
			"12:04:08 INFO  starting " + d.service + " " + d.version,
			"12:04:09 INFO  connected to postgres in 41ms",
			"12:04:09 INFO  listening on :8080",
		}
		switch d.status {
		case "failed":
			lines = append(lines,
				"12:04:12 WARN  charge: upstream timeout, retry 1 of 5",
				"12:04:14 WARN  charge: upstream timeout, retry 2 of 5",
				"12:04:16 WARN  charge: upstream timeout, retry 3 of 5",
				"12:04:38 ERROR GET /readyz: timed out after 30s",
				"12:04:39 ERROR stopped with exit code 1",
			)
		case "paused":
			lines = append(lines, "12:05:00 WARN  paused, 3 jobs are waiting")
		default:
			lines = append(lines, "12:04:12 INFO  GET /readyz 200 in 2ms", "12:04:22 INFO  GET /readyz 200 in 1ms")
		}
		for i, l := range lines {
			st := sc.Text()
			switch {
			case strings.Contains(l, " WARN "):
				st = sc.ToneText(style.Warning)
			case strings.Contains(l, " ERROR "):
				st = sc.ToneText(style.Danger)
			}
			lines[i] = st.Render(l)
		}
		return bloom.Text(strings.Join(lines, "\n"))
	})
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
