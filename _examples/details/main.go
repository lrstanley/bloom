// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command details is a tour of the kv petal, a list of labels and their values.
// It shows the details of a deployment in two lists:
//
//   - The first has a status, an image whose name is cut to fit, a bar in place
//     of a value, secrets, and tags. A click on a value copies it, and "show"
//     reveals a secret for 10 seconds.
//   - The second has short values, which are in two columns where there's room.
//
// The line under the lists says what was copied, but not its value, since that
// can be a secret. Under that is the help petal's bar of the keys that work now.
//
// Keys: the arrows (or h, j, k and l) move, enter copies, and v shows or hides a
// secret. Tab moves between the lists, w wraps the values that are cut, a lines
// the labels up on the other side, r rolls out a new version, and q quits.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/feedback/gauge"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Wrap, Align, Rollout, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Wrap:    key.New("app.wrap", "wrap", "w"),
		Align:   key.New("app.align", "align labels", "a"),
		Rollout: key.New("app.rollout", "roll out", "r"),
		Quit:    key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	deploy, runtime *kv.Model
	cpu             *gauge.Meters
	minor           int // of the version that's deployed
	rolling         bool
	wrap, right     bool
	last            string

	bar *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), minor: 4, last: "click a value to copy it"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.cpu = gauge.NewMeters(gauge.Meter{Value: 0.62})

	m.deploy = kv.New().FocusFrom(&m.focus).OnCopy(m.copy)
	m.runtime = kv.New(
		kv.Item{Label: "region", Value: "eu-west-1"},
		kv.Item{Label: "owner", Value: "mara"},
		kv.Item{Label: "node", Value: "ip-10-0-4-17"},
		kv.Item{Label: "created", Value: "Oct 02", Copy: "2026-10-02T09:14:00Z"},
		kv.Item{Label: "uptime", Value: "3d 4h"},
		kv.Item{Label: "restarts", Value: "0"},
	).Columns(2).FocusFrom(&m.focus).OnCopy(m.copy)
	m.refresh()
	m.deploy.Focus()
	m.bar = help.NewBar(m.ui)
	return m
}

// refresh gives the first list its items again, as they are now.
func (m *model) refresh() {
	status := kv.Item{Label: "status", Value: "running", Mark: "●", Tone: style.Success, Note: "since 3d ago"}
	ready := "3 / 3"
	if m.rolling {
		status.Value, status.Tone, status.Note = "rolling out", style.Warning, "started just now"
		ready = "1 / 3"
	}
	m.deploy.SetItems(
		kv.Heading("Deployment"),
		status,
		kv.Item{Label: "image", Value: fmt.Sprintf("ghcr.io/acme/api-gateway:2.%d.1@sha256:9f3a2b7c55d1e08a", m.minor)},
		kv.Item{Label: "replicas", Value: ready, Note: "autoscale 2-6"},
		kv.Item{Label: "endpoint", Value: "https://api.acme.dev", Tone: style.Info},
		kv.Item{Label: "cpu", Child: m.cpu},
		kv.Heading("Secrets"),
		kv.Item{Label: "db url", Value: "postgres://gateway@db/prod?key=hunter2", Secret: true},
		kv.Item{Label: "api key", Value: "acme_51Hq8Lx9Zd", Secret: true},
		kv.Heading("Tags"),
		kv.Item{Label: "labels", Badges: []kv.Badge{
			{Text: "team:core", Tone: style.Danger}, {Text: "tier:edge", Tone: style.Info}, {Text: "pci"},
		}},
	)
}

// copy copies the value of the item with key k, to the system's clipboard too.
func (m *model) copy(k, value string) tea.Cmd {
	m.last = "copied the " + k
	return tea.Batch(tea.SetClipboard(value), func() tea.Msg { return clip.Write(value) })
}

func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Wrap, func() tea.Cmd {
			m.wrap = !m.wrap
			m.deploy.Wrap(m.wrap)
			return nil
		}),
		key.Do(m.keys.Align, func() tea.Cmd {
			m.right = !m.right
			look := kv.LabelsLeft
			if m.right {
				look = kv.LabelsRight
			}
			m.deploy.Look(look)
			m.runtime.Look(look)
			return nil
		}),
		key.Do(m.keys.Rollout, func() tea.Cmd {
			if m.rolling = !m.rolling; m.rolling {
				m.minor++
			}
			m.refresh()
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if err, ok := msg.(error); ok {
		m.last = err.Error()
	}
	return m, m.ui.Update(msg)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	pane := func(title string, list *kv.Model) bloom.Child {
		st := style.Idle
		if list.Focused() {
			st = style.Focus
		}
		return bloom.Box(m.theme.Frame(style.Neutral, st).Padding(0, 1), list).
			Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(m.theme.Heading()))
	}
	return bloom.Column(
		pane("api-gateway", m.deploy),
		pane("Runtime", m.runtime),
		bloom.Space(),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Keys(m.handlers()...)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
