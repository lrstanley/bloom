// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command wizard fills in the settings of a new service, in steps, with the form
// petal.
//
// Each section of the form is a page, which has to be valid before the next one
// shows. The header shows how far along the user is, and a click on a step goes
// back to it. The network page has fields that only show for a public service.
//
// F2 shows the same form on one page instead, where it scrolls if it doesn't fit.
// F3 goes through the looks of its inputs, and F4 moves the labels above them.
//
// Creating the service takes a moment. The button shows a spinner while it does,
// and the fields are disabled. The name "api" is already taken, which the form
// finds out only then. It goes back to the page of that field to show it.
//
// Keys: tab and shift+tab move through the fields, and enter goes to the next one.
// Pgdown and pgup turn the pages. Esc cancels, and asks first if something was
// filled in. Ctrl+c quits.
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/feedback/toast"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The app's own keys, on the outermost node.
var (
	quit   = key.Register(key.New("app.quit", "quit", "ctrl+c").WithOrder(1).WithWeight(1))
	wizard = key.Register(key.New("app.wizard", "steps", "f2"))
	look   = key.Register(key.New("app.look", "look", "f3"))
	labels = key.Register(key.New("app.labels", "labels", "f4"))
)

// service is what the form fills in. Its fields are bound to these.
type service struct {
	Name, About string
	Region      string
	Port        uint16
	Public      bool
	Domain      string
	Token       string
	Strategy    string
	Replicas    int
	Terms       bool
}

var name = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// newService returns the service that the form starts from.
func newService() service { return service{Port: 8080, Strategy: "rolling", Replicas: 2} }

// newForm returns a form that fills in svc, which takes wait to create.
func newForm(svc *service, wait time.Duration) *form.Form {
	regions := []dropdown.Option[string]{
		{Value: "fra", Label: "Frankfurt"}, {Value: "iad", Label: "Virginia"}, {Value: "sin", Label: "Singapore"},
	}
	strategies := []control.Option[string]{
		{Value: "rolling", Label: "Rolling"}, {Value: "canary", Label: "Canary"}, {Value: "recreate", Label: "Recreate"},
	}
	public := func() bool { return svc.Public }

	return form.New(
		form.Section("Basics",
			form.Field("Name", input.NewText().Placeholder("my-service").Validate(func(s string) error {
				if s != "" && !name.MatchString(s) {
					return errors.New("use lowercase letters, digits and dashes")
				}
				return nil
			})).Bind(&svc.Name).Required().Help("Lowercase letters, digits and dashes."),
			form.Field("Description", input.NewArea()).Bind(&svc.About),
			form.Field("Region", dropdown.New(regions...).Placeholder("pick one")).Bind(&svc.Region).Required(),
		),
		form.Section("Network",
			form.Field("Port", input.NewNumber().Min(1).Max(65535)).Bind(&svc.Port).Required(),
			form.Field("Public", control.NewSwitch("reachable from the internet")).Bind(&svc.Public),
			form.Field("Domain", input.NewText().Placeholder("api.example.com")).Bind(&svc.Domain).
				Required().When(public).Help("Its DNS record has to point here."),
			form.Field("Token", input.NewSecret()).Bind(&svc.Token).When(public),
		),
		form.Section("Rollout",
			form.Field("Strategy", control.NewChoice(strategies...).Look(control.Segments)).Bind(&svc.Strategy),
			form.Field("Replicas", control.NewSlider().Min(1).Max(9).ShowValue(true)).Bind(&svc.Replicas),
			form.Field("", control.NewCheckbox("I know what this costs").Look(control.Glyphs)).Bind(&svc.Terms).Required(),
		),
	).
		Title("New service").SubmitLabel("Create").Framed(true).
		SubmitWith(func() error {
			time.Sleep(wait)
			if svc.Name == "api" {
				return form.At(&svc.Name, errors.New("already taken"))
			}
			return nil
		})
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	form  *form.Form
	svc   service

	wizard bool
	look   int // in looks
	above  bool
	toasts *toast.Stack
	bar    *help.Bar
}

// looks are what f3 goes through.
var looks = []input.Look{input.Inset, input.Boxed, input.Underline, input.Inline}

func newModel(wait time.Duration) *model {
	m := &model{svc: newService(), wizard: true}
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.toasts = toast.New(m.ui)
	m.bar = help.NewBar(m.ui)
	m.form = newForm(&m.svc, wait).Wizard(m.wizard).FocusFrom(&m.focus)
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.form.Focus()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	fcmd, _ := m.form.Update(msg, m.ui.Frame())
	tcmd, _ := m.toasts.Update(msg)
	cmds := []tea.Cmd{cmd, fcmd, tcmd}
	switch msg.(type) {
	case form.SubmitMsg:
		cmds = append(cmds, m.toasts.Show(toast.Success("Created "+m.svc.Name)))
		// Start over, for the next one.
		m.svc = newService()
		cmds = append(cmds, m.form.Load().Reset().Focus())
	case form.CancelMsg:
		cmds = append(cmds, m.toasts.Show(toast.Info("Nothing was created")))
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	page := bloom.Auto(m.form)
	if m.wizard {
		h := 18 // the same for each page, so that the box stays put as they're turned
		if l := looks[m.look]; m.above || l == input.Boxed || l == input.Underline {
			h = 26
		}
		page = bloom.Fixed(h, m.form)
	}
	return m.toasts.Attach(bloom.Column(
		bloom.Fill(bloom.Centered(bloom.Column(page))),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().Padding(0, 1), m.bar)),
	).Keys(
		key.Do(wizard, func() tea.Cmd {
			m.wizard = !m.wizard
			m.form.Wizard(m.wizard)
			return m.form.Focus()
		}),
		key.Do(look, func() tea.Cmd {
			m.look = (m.look + 1) % len(looks)
			m.form.Look(looks[m.look])
			return nil
		}),
		key.Do(labels, func() tea.Cmd {
			m.above = !m.above
			m.form.Labels(form.Auto)
			if m.above {
				m.form.Labels(form.Above)
			}
			return nil
		}),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	))
}

func main() {
	if _, err := tea.NewProgram(newModel(1500 * time.Millisecond)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
