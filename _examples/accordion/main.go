// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command accordion shows the details of a deployment with the accordion petal.
//
// Each section folds open and shut under its header, which says how things are
// without opening it. A body can be anything: a list of values to copy, buttons, or
// another accordion. The page scrolls to keep what has the focus in sight.
//
// Keys: up and down move through the headers, also those of the accordion in the
// second section, and tab goes to the next thing that takes the focus, such as the
// list of values. Enter and space open and close, as do right and left. v changes the
// look, b stacks or splits the boxes in the looks that have them, s lets only one be
// open, a opens or closes all of them, and q quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav/accordion"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	look   = key.Register(key.New("app.look", "look", "v"))
	boxes  = key.Register(key.New("app.boxes", "boxes", "b"))
	single = key.Register(key.New("app.single", "single", "s"))
	all    = key.Register(key.New("app.all", "all", "a"))
	quit   = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
)

// page is the scroll that the accordion is in.
const page bloom.ID = "page"

// looks are those for an accordion that isn't in another one.
var looks = []accordion.Look{accordion.Ruled, accordion.Titled, accordion.Boxed, accordion.Divided, accordion.Flush}

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	seen   bloom.FocusSession // the focus that the page was scrolled to
	scroll int
	bar    *help.Bar
	danger []*control.Button

	details  *accordion.Accordion
	zone     *accordion.Section
	look     int
	boxes    accordion.Boxes
	single   bool
	replicas int
	status   string
}

func newModel() *model {
	m := &model{replicas: 3, status: "click a header, or press enter on it"}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar = help.NewBar(m.ui)
	vars := kv.New(
		kv.Item{Label: "PORT", Value: "8080"},
		kv.Item{Label: "LOG_LEVEL", Value: "info"},
		kv.Item{Label: "DB_URL", Value: "postgres://web@db-1/shop"},
		kv.Item{Label: "API_TOKEN", Value: "tok-3f9a1c", Secret: true},
	).FocusFrom(&m.focus)

	button := func(label string, t style.Tone, press func()) *control.Button {
		return control.NewButton(label).Tone(t).Variant(style.Soft).FocusFrom(&m.focus).
			OnPress(func() tea.Cmd { press(); return nil })
	}
	scale := button("scale up", style.Neutral, func() {
		m.replicas++
		m.status = fmt.Sprintf("scaled to %d replicas", m.replicas)
	}).Variant(style.Ghost)
	restart := button("Restart", style.Warning, func() { m.status = "restarted web-api" })
	remove := button("Delete", style.Danger, func() { m.status = "deleted nothing, this is an example" }).Hold(time.Second)
	m.danger = []*control.Button{restart, remove}

	line := func(s string) bloom.Child {
		return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return bloom.Text(s).Style(ctx.Theme().Muted()) })
	}
	resources := accordion.New(
		accordion.NewSection("limits").Body(line("cpu 500m · memory 256Mi")),
		accordion.NewSection("probes").Body(line("GET /healthz every 10s\nGET /ready every 5s")).Opened(true),
	).Look(accordion.Nested).FocusFrom(&m.focus)

	env := accordion.NewSection("Environment").Badge("4 vars", style.Info).Body(vars).Opened(true)
	network := accordion.NewSection("Networking").Badge("healthy", style.Success).
		Body(line("ClusterIP 10.0.12.7, port 80 to 8080.\nThe ingress sends shop.example.com/api here, and its certificate renews in 41 days."))
	m.zone = accordion.NewSection("Danger zone").Badge("2 actions", style.Danger).Body(bloom.Row(restart, remove).Gap(2))
	m.details = accordion.New(
		env,
		accordion.NewSection("Resources").End(scale).Body(resources).Opened(true),
		network,
		accordion.NewSection("Audit log").Disabled(true, "needs admin"),
		m.zone,
	).FocusFrom(&m.focus).OnToggle(func(msg accordion.ToggleMsg) tea.Cmd {
		m.status = "opened a section"
		if !msg.Open {
			m.status = "closed a section"
		}
		return nil
	})
	m.focus.Set(env.ID())
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, b := range m.danger {
		cmd, _ := b.Update(msg)
		cmds = append(cmds, cmd)
	}
	if !m.focus.Holds(m.seen) {
		if at, ok := m.ui.Frame().Reveal(page, m.focus.Current()); ok {
			m.scroll = at.Y
		}
		m.seen = m.focus.Session()
	}
	return m, tea.Batch(cmds...)
}

// scrollTo scrolls the page to row at, or as near as it goes.
func (m *model) scrollTo(at int) tea.Cmd {
	f := m.ui.Frame()
	in, _ := f.Rect(page)
	all, _ := f.Rect(m.details.ID())
	m.scroll = max(min(at, all.Dy()-in.Dy()), 0)
	return nil
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	return bloom.Box(t.Fill().Padding(1, 2, 0), bloom.Column(
		bloom.Row(
			bloom.Fixed(7, bloom.Text("web-api").Style(t.Heading())),
			bloom.Text(fmt.Sprintf("  %d replicas in production", m.replicas)).Style(t.Muted()).Truncate(),
		),
		bloom.Fixed(1, nil),
		bloom.Fill(bloom.Row(
			bloom.Fill(bloom.Scroll(m.details, m.scroll).ID(page).On(on.Scroll(func(_, dy int) tea.Cmd { return m.scrollTo(m.scroll + dy) }))),
			bloom.Fixed(1, bloom.ScrollbarOf(page).Style(bloom.ScrollbarStyle{TrackStyle: t.Line(), ThumbStyle: t.LineStrong()}).OnScroll(m.scrollTo)),
		).Gap(1)),
		bloom.Fixed(1, bloom.Text(m.status).Style(t.Subtle()).Truncate()),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, func() tea.Cmd {
			m.look = (m.look + 1) % len(looks)
			m.details.Look(looks[m.look])
			m.status = "look: " + looks[m.look].String()
			return nil
		}),
		key.Do(boxes, func() tea.Cmd {
			m.boxes = (m.boxes + 1) % (accordion.Split + 1)
			m.details.Boxes(m.boxes)
			m.status = "boxes: " + m.boxes.String()
			return nil
		}),
		key.Do(single, func() tea.Cmd {
			m.single = !m.single
			m.details.Single(m.single)
			m.status = map[bool]string{true: "one section at a time", false: "any number of sections"}[m.single]
			return nil
		}),
		key.Do(all, func() tea.Cmd {
			if m.zone.IsOpen() {
				return m.details.CloseAll()
			}
			return m.details.OpenAll()
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
