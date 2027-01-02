// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command world shows where the users of a service are, on a map or on a globe.
//
// "Users" is how many there are in each country, and "Growth" how much that changed. The data
// centers have marks, and a light goes to the nearest of them for each request. The list beside
// the map goes along with it: point at a country in either of them.
//
// Drag the map to move it, or turn the globe, and zoom with the wheel. The arrow keys go from
// country to country.
//
// Keys: v changes the look, r flies to the next region, n shows where it's night, m changes the
// marker, and p pauses the requests. q or ctrl+c quits.
package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/barlist"
	"bloomfx.dev/petals/chart/world"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Region, Night, Marker, Pause, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look:   key.New("app.look", "look", "v"),
		Region: key.New("app.region", "region", "r"),
		Night:  key.New("app.night", "night", "n"),
		Marker: key.New("app.marker", "marker", "m"),
		Pause:  key.New("app.pause", "pause", "p"),
		Quit:   key.New("app.quit", "quit", "q"),
		Exit:   key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The things to look at.
const (
	sceneUsers  = "users"
	sceneGrowth = "growth"
)

const (
	every  = 400 * time.Millisecond // how often there's a request
	beside = 90                     // the width from which on the list is beside the map
)

type tickMsg struct{}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	scene *control.Choice[string]
	earth *world.Model
	list  *barlist.Model
	bar   *help.Bar

	look   world.Look
	marker chart.Marker
	region int // the one that it flew to, or -1
	night  bool
	paused bool
	rand   *rand.Rand
	now    func() time.Time
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{
		theme: t, keys: defaultKeys(), marker: chart.Quadrant, region: -1, now: time.Now,
		rand: rand.New(rand.NewPCG(7, 1)), //nolint:gosec // it's to be the same each time
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	places := make([]world.Place, len(regions))
	for i, r := range regions {
		places[i] = r.Place
	}
	m.earth = world.New().SetID("earth").FocusFrom(&m.focus).SetPlaces(places...).SetArcs(backbone...).
		OnMove(func(e world.MoveMsg) tea.Cmd { m.list.SetCursor(e.Country.Code); return nil })
	m.list = barlist.New().SetID("list").FocusFrom(&m.focus).Look(barlist.Thin).Ranks(false).
		OnMove(func(e barlist.MoveMsg) tea.Cmd { m.earth.SetCursor(e.Key); return nil })

	m.scene = control.NewChoice(
		control.Option[string]{Value: sceneUsers, Label: "Users"},
		control.Option[string]{Value: sceneGrowth, Label: "Growth"},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(control.ChoiceMsg[string]) tea.Cmd { m.show(); return nil })
	m.bar = help.NewBar(m.ui)
	m.show()
	m.focus.Set("earth")
	return m
}

// show puts what the scene is about on the map and in the list.
func (m *model) show() {
	scene, _ := m.scene.Value()
	write := func(v float64) string { return fmt.Sprintf("%.1fM", v/1000) }
	caption := "users"
	if scene == sceneGrowth {
		write = func(v float64) string { return fmt.Sprintf("%+.0f%%", v) }
		caption = "change in a month"
	}
	countries, items := make([]world.Country, len(users)), make([]barlist.Item, len(users))
	for i, u := range users {
		v := u.n
		if scene == sceneGrowth {
			v = u.change
		}
		c, _ := world.Find(u.code)
		countries[i] = world.Country{Code: u.code, Value: v}
		items[i] = barlist.Item{Key: u.code, Text: c.Name, Value: v}
	}
	m.earth.SetCountries(countries...).Format(write).Caption(caption)
	m.list.Set(items...).Format(write).Below(style.Warning)
}

// fly goes to the next region, and after the last to all of the earth.
func (m *model) fly() tea.Cmd {
	m.region++
	if m.region == len(regions) {
		m.region = -1
		return m.earth.Show()
	}
	return m.earth.Show(strings.Fields(regions[m.region].countries)...)
}

// about says what's on screen, and how it's drawn.
func (m *model) about() string {
	where := "All of the earth"
	if m.region >= 0 {
		where = regions[m.region].name
	}
	return fmt.Sprintf("%s · %s in %s", where, m.look, m.marker)
}

func tick() tea.Cmd { return tea.Tick(every, func(time.Time) tea.Msg { return tickMsg{} }) }

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.scene.Update(msg)
	cmds = append(cmds, cmd)
	if _, ok := msg.(tickMsg); ok {
		cmds = append(cmds, tick())
		if m.night {
			m.earth.Night(m.now())
		}
		if !m.paused {
			cmds = append(cmds, m.earth.Send(request(m.rand)))
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "world"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	return bloom.Box(t.Fill().Padding(0, 1), bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(m.scene), bloom.Fill(nil), bloom.Auto(bloom.Text(m.about()).Style(t.Muted())),
		).Gap(2)),
		bloom.Fixed(1, nil),
		bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			if ctx.Width() < beside {
				return bloom.Column(bloom.Grow(2, m.earth), bloom.Fill(m.list)).Gap(1)
			}
			return bloom.Row(bloom.Fill(m.earth), bloom.Fixed(28, m.list)).Gap(2)
		})),
		bloom.Fixed(1, nil),
		bloom.Fixed(1, m.bar),
	)).ID("app").Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % world.Look(len(world.Looks())) //nolint:gosec // there are few
			m.earth.Look(m.look)
			return nil
		}),
		key.Do(m.keys.Region, m.fly),
		key.Do(m.keys.Night, func() tea.Cmd {
			m.night = !m.night
			m.earth.Night(time.Time{})
			if m.night {
				m.earth.Night(m.now())
			}
			return nil
		}),
		key.Do(m.keys.Marker, func() tea.Cmd {
			m.marker = (m.marker + 1) % (chart.ASCII + 1)
			m.earth.Marker(m.marker)
			return nil
		}),
		key.Do(m.keys.Pause, func() tea.Cmd { m.paused = !m.paused; return nil }),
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
