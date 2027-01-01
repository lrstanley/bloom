// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command sidebar moves around a program for operations with the sidebar petal.
//
// It has sections of pages, and a branch that opens to show the services. Of the projects,
// it shows the first few, and "more" shows the others. A star on each, or f, adds it to the
// favorites, which are a section of their own. The + on the header makes a new one. The
// account can be closed with a click on its header, and has content of the program's own
// under its items, which is how much storage is used. At the bottom is who's logged in,
// which the program draws on two rows.
//
// Drag the edge to resize it. Dragged to less than 16 cells, it folds to a rail of icons,
// where a branch opens a menu. In a narrow terminal it folds by itself, and ctrl+b shows all
// of it over the page. A right click on a project opens a menu.
//
// Keys: ctrl+b folds and unfolds the sidebar, a number or the letter s goes to the page
// that shows it, and alt+up and alt+down go to the page before or after. Tab moves the
// focus between the sidebar and the page. In the sidebar, the arrows move, enter goes, and
// shift with left or right resizes. / filters the items. v changes how the current page is
// marked, b changes what sets the sidebar apart from the page, and q quits.
package main

import (
	"fmt"
	"image"
	"os"
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav/menu"
	"bloomfx.dev/petals/nav/sidebar"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's keys.
var (
	setup = key.Register(key.New("app.settings", "settings", "s"))
	look  = key.Register(key.New("app.look", "look", "v"))
	frame = key.Register(key.New("app.frame", "frame", "b"))
	star  = key.Register(key.New("app.star", "favorite", "f"))
	add   = key.Register(key.New("app.new", "new project", "n"))
	quit  = key.Register(key.New("app.quit", "quit", "q", "ctrl+c"))
)

// route is a page of the program.
type route string

const (
	overview route = "overview"
	deploys  route = "deploys"
	services route = "services"
	api      route = "api"
	worker   route = "worker"
	logs     route = "logs"
	billing  route = "billing"
	members  route = "members"
	settings route = "settings"
	me       route = "me"
)

// texts says what's on each page.
var texts = map[route]string{ //nolint:exhaustive // the others can't be gone to
	overview: "Everything is running but the worker.",
	deploys:  "3 deployments wait for a review.",
	api:      "4 of 4 replicas are ready. The last deployment was 2 hours ago.",
	worker:   "0 of 2 replicas are ready. The queue has 1,204 jobs in it.",
	logs:     "12 errors since yesterday, all of them from the worker.",
	members:  "6 people can deploy.",
	settings: "Deployments need a review.",
	me:       "Logged in as alice, for another 4 hours and 12 minutes.",
}

// project is a project that the user can open. Each is a page too.
type project struct {
	name    string
	failing bool
	starred bool
}

type model struct {
	ui       *bloom.Root
	focus    bloom.Focus
	bar      *help.Bar
	sidebar  *sidebar.Sidebar[route]
	projects []project
	waiting  int // deployments to review
	storage  *feedback.Progress
	menu     *menu.Model
	look     int
	frame    int
	review   *control.Button
	status   string
}

func newModel() *model {
	m := &model{status: "drag the edge of the sidebar to resize it", waiting: 3}
	for _, name := range []string{
		"atlas", "beacon", "cinder", "dynamo", "ember", "flux", "garnet", "harbor", "indigo", "juniper", "krypton", "lumen",
	} {
		m.projects = append(m.projects, project{name: name, failing: name == "harbor"})
	}
	m.ui = bloom.New(
		bloom.WithTheme(theme.New(tint.TintTokyoNight, colorprofile.TrueColor)),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{}),
	)
	m.bar = help.NewBar(m.ui)
	m.storage = feedback.NewProgress().Bar(feedback.LineBar).Set(0.61)
	m.menu = menu.New().FocusFrom(&m.focus)
	m.sidebar = sidebar.New[route]().
		Filterable(true).
		FocusFrom(&m.focus).
		OnGo(func(msg sidebar.GoMsg[route]) tea.Cmd {
			m.status = "went to " + m.label(msg.Value)
			return nil
		}).
		OnContext(m.context).
		OnResize(func(msg sidebar.ResizeMsg) tea.Cmd {
			// A program would write this to its config once msg.Done is set.
			m.status = fmt.Sprintf("the sidebar is %d cells wide", msg.Width)
			if msg.Rail {
				m.status = "the sidebar is a rail"
			}
			return nil
		})
	m.fill()
	m.sidebar.SetValue(overview)
	m.review = control.NewButton("Review all").Tone(style.Primary).FocusFrom(&m.focus).
		OnPress(func() tea.Cmd {
			m.waiting, m.status = 0, "reviewed all of them"
			m.fill()
			return nil
		})
	return m
}

// fill gives the sidebar its sections, from what the program has now. What the user opened
// and closed stays so.
func (m *model) fill() {
	waiting := ""
	if m.waiting > 0 {
		waiting = strconv.Itoa(m.waiting)
	}
	var starred, others []sidebar.Item[route]
	for i := range m.projects {
		if m.projects[i].starred {
			starred = append(starred, m.project(i))
		} else {
			others = append(others, m.project(i))
		}
	}
	m.sidebar.SetSections(
		sidebar.Section[route]{Title: "WORKSPACE", Items: []sidebar.Item[route]{
			{Value: overview, Label: "Overview", Icon: "⌂"},
			{Value: deploys, Label: "Deployments", Icon: "▲", Badge: waiting, Tone: style.Info},
			{Value: services, Label: "Services", Icon: "◇", Open: true, Items: []sidebar.Item[route]{
				{Value: api, Label: "api"},
				{Value: worker, Label: "worker", Badge: "down", Tone: style.Danger},
			}},
			{Value: logs, Label: "Logs", Icon: "≡", Badge: "12", Tone: style.Warning},
		}},
		sidebar.Section[route]{Title: "FAVORITES", Items: starred},
		sidebar.Section[route]{
			Title: "PROJECTS", Items: others, Peek: 3,
			Actions: []sidebar.Action{{Icon: "+", Label: "New project", Always: true, Key: add, Run: m.create}},
		},
		sidebar.Section[route]{
			Title: "ACCOUNT", Foldable: true,
			Items: []sidebar.Item[route]{
				{Value: billing, Label: "Billing", Icon: "$", Disabled: true, Why: "needs the owner"},
				{Value: members, Label: "Members", Icon: "◉"},
				{Value: settings, Label: "Settings", Icon: "◈", Key: setup},
			},
			Below: m.usage,
		},
		sidebar.Section[route]{Bottom: true, Items: []sidebar.Item[route]{
			{Value: me, Label: "alice", Icon: "☺", Draw: m.user},
		}},
	)
}

// project returns the item of project i, with a button to star it.
func (m *model) project(i int) sidebar.Item[route] {
	p := &m.projects[i]
	it := sidebar.Item[route]{Value: route(p.name), Icon: "▪"}
	if p.failing {
		it.Badge, it.Tone = "failing", style.Danger
	}
	act := sidebar.Action{Icon: "☆", Label: "Add to favorites", Key: star, Run: func() tea.Cmd { return m.star(i) }}
	if p.starred {
		act.Icon, act.Label, act.Tone, act.Always = "★", "Remove from favorites", style.Warning, true
	}
	it.Actions = []sidebar.Action{act}
	return it
}

func (m *model) star(i int) tea.Cmd {
	p := &m.projects[i]
	p.starred = !p.starred
	m.status = p.name + " is a favorite"
	if !p.starred {
		m.status = p.name + " isn't a favorite anymore"
	}
	m.fill()
	return nil
}

func (m *model) create() tea.Cmd {
	m.projects = append(m.projects, project{name: fmt.Sprintf("new-%d", len(m.projects)+1)})
	m.status = "made a project"
	m.fill()
	return nil
}

// context opens the menu of a project.
func (m *model) context(msg sidebar.ContextMsg[route]) tea.Cmd {
	i := slices.IndexFunc(m.projects, func(p project) bool { return route(p.name) == msg.Value })
	if i < 0 || msg.Header {
		return nil
	}
	label := "Add to favorites"
	if m.projects[i].starred {
		label = "Remove from favorites"
	}
	return m.menu.SetItems(
		menu.Item{Label: "Open", Run: func() tea.Cmd { return m.sidebar.Go(msg.Value) }},
		menu.Item{Label: label, Run: func() tea.Cmd { return m.star(i) }},
	).OpenAt(image.Pt(msg.X, msg.Y))
}

// usage shows how much storage is used, under the items of the account.
func (m *model) usage(in sidebar.State) bloom.Child {
	if in.Rail {
		return nil
	}
	return bloom.Row(
		bloom.Fixed(2, nil),
		bloom.Fill(bloom.Column(
			bloom.Text("12.2 of 20 GB").Style(in.Styles.Note).Truncate(),
			m.storage,
		)),
		bloom.Fixed(1, nil),
	)
}

// user draws who's logged in on two rows, or on one in a short terminal.
func (m *model) user(in sidebar.State) bloom.Child {
	if in.Rail {
		return nil // as its icon
	}
	rows := []bloom.Child{bloom.Row(
		bloom.Text("☺ ").Style(in.Row.Icon), bloom.Fill(bloom.Text("alice").Style(in.Row.Label)),
	)}
	if in.Height >= 20 {
		rows = append(rows, bloom.Row(bloom.Fixed(2, nil), bloom.Fill(bloom.Text("owner · 4h12m left").Style(in.Row.Hint).Truncate())))
	}
	return bloom.Column(rows...)
}

// label returns what the page is called.
func (m *model) label(at route) string {
	if it := m.sidebar.Item(at); it != nil && it.Label != "" {
		return it.Label
	}
	return string(at)
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	side, _ := m.sidebar.Update(msg, m.ui.Frame())
	press, _ := m.review.Update(msg)
	open, _ := m.menu.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, side, press, open)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// page returns the page that the sidebar is at.
func (m *model) page() bloom.Child {
	t, at := m.ui.Theme(), m.sidebar.Value()
	var actions bloom.Child
	if at == deploys && m.waiting > 0 {
		actions = bloom.Row(m.review)
	}
	text, ok := texts[at]
	if !ok {
		text = "This is the project " + string(at) + "."
	}
	return bloom.Box(t.Fill().Padding(0, 2), bloom.Column(
		bloom.Text(m.label(at)).Style(t.Heading()),
		bloom.Text(text).Style(t.Muted()),
		actions,
		bloom.Space(),
		bloom.Fixed(1, bloom.Text(m.status).Style(t.Subtle()).Truncate()),
	).Gap(1))
}

func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	return bloom.Box(t.Fill(), bloom.Column(
		bloom.Fill(m.menu.Attach(m.sidebar.Beside(m.page()))),
		bloom.Fixed(1, m.bar),
	)).Keys(
		key.Do(look, func() tea.Cmd {
			looks := sidebar.Looks()
			m.look = (m.look + 1) % len(looks)
			m.sidebar.Look(looks[m.look])
			m.status = "look: " + looks[m.look].String()
			return nil
		}),
		key.Do(frame, func() tea.Cmd {
			frames := sidebar.Frames()
			m.frame = (m.frame + 1) % len(frames)
			m.sidebar.Frame(frames[m.frame])
			m.status = "frame: " + frames[m.frame].String()
			return nil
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
