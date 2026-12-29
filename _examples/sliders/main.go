// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command sliders is a tour of the slider petal, which picks a value or
// a range along a track:
//
//   - a volume, with ticks that can be clicked
//   - a range of ports, whose two thumbs are each a stop for tab
//   - a quality, on a bar whose thumb moves in eighths of a cell
//   - a temperature, on a gradient from cold to hot
//   - a mixer of sliders that go up the screen. Up and down move a channel's
//     fader, and left and right move between the channels.
//
// The line at the bottom shows the last change, beside the help petal's bar
// of the keys that work now.
//
// Keys: tab and shift+tab move the focus. The arrows step, pgup and pgdown
// take a big step, and home and end go to the ends. Ctrl+c quits. A press on
// a track moves the nearest thumb there, and a drag takes it along, with its
// value in a bubble. The wheel steps the focused slider.
package main

import (
	"fmt"
	"os"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings. Left and Right go on the mixer, and Quit
// on the outermost node.
type keys struct {
	Left, Right, Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Left:  key.New("mixer.left", "previous channel", "left", "h"),
		Right: key.New("mixer.right", "next channel", "right", "l"),
		Quit:  key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	volume, ports, quality, heat *control.Slider
	mixer                        []*control.Slider // one for each channel
	bar                          *help.Bar         // the keys that work now
	last                         string
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	percent := func(v float64) string { return fmt.Sprintf("%.0f%%", v) }
	m.volume = m.slider("volume", control.NewSlider()).Label("Volume").Format(percent).
		TickEvery(25).SetValue(40)
	m.ports = m.slider("ports", control.NewRange()).Label("Ports").
		Min(8000).Max(9000).Step(10).SetRange(8200, 8700)
	m.quality = m.slider("quality", control.NewSlider()).Label("Quality").Format(percent).
		Look(control.BlockTrack).SetValue(63)
	m.heat = m.slider("heat", control.NewSlider()).Label("Heat").
		Format(func(v float64) string { return fmt.Sprintf("%.1f°", v) }).
		Look(control.BlockTrack).Tone(style.Info, style.Warning, style.Danger).
		Min(15).Max(30).Step(0.5).SetValue(24)
	for _, s := range []*control.Slider{m.volume, m.ports, m.quality, m.heat} {
		s.LabelWidth(len("Quality"))
	}
	for i, name := range []string{"L", "R", "S", "M"} {
		m.mixer = append(m.mixer, m.slider(name, control.NewSlider()).Label(name).
			Look(control.BlockTrack).Vertical(true).SetValue([]float64{80, 55, 30, 95}[i]))
	}

	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.volume.ID())
	return m
}

// slider has s share the model's focus, and show its changes on the status
// line under name.
func (m *model) slider(name string, s *control.Slider) *control.Slider {
	return s.SetID(bloom.ID(name)).FocusFrom(&m.focus).ShowValue(true).
		OnChange(func(msg control.SliderMsg) tea.Cmd {
			m.last = fmt.Sprintf("%s: %v", name, msg.Value)
			if msg.ID == m.ports.ID() {
				m.last = fmt.Sprintf("%s: %v–%v", name, msg.From, msg.Value)
			}
			return nil
		})
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// Pass every message to the sliders too, which need the frames of a thumb
	// that glides.
	for _, s := range append([]*control.Slider{m.volume, m.ports, m.quality, m.heat}, m.mixer...) {
		cmd, _ := s.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true)).NoWrap()
	}
	across := bloom.Column(
		caption("ticks, which can be clicked"),
		m.volume,
		bloom.Fixed(1, nil),
		caption("a range, with a thumb at each end"),
		m.ports,
		bloom.Fixed(1, nil),
		caption("a bar, in eighths of a cell"),
		m.quality,
		bloom.Fixed(1, nil),
		caption("a gradient, from cold to hot"),
		m.heat,
	)
	mixer := bloom.Column(caption("a mixer"), bloom.Fill(m.channels()))
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(2, 2, 1), bloom.Row(bloom.Fill(across), mixer).Gap(4))),
		bloom.Fixed(1, bloom.Row(bloom.Text(" "+m.last+" ·").Style(m.theme.Muted()), bloom.Fill(m.bar)).Gap(1)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
}

// channels returns the mixer's faders, whose keys move the focus between
// them.
func (m *model) channels() bloom.Child {
	faders := make([]bloom.Child, len(m.mixer))
	for i, s := range m.mixer {
		faders[i] = s
	}
	current := func() int {
		return slices.IndexFunc(m.mixer, func(s *control.Slider) bool { return s.Focused() })
	}
	move := func(by int) func() tea.Cmd {
		return func() tea.Cmd {
			return m.mixer[(current()+by+len(m.mixer))%len(m.mixer)].Focus()
		}
	}
	// The mixer itself can't take the focus, so without this its keys would
	// work from everywhere.
	inside := func() bool { return current() >= 0 }
	return bloom.Row(faders...).Gap(1).Keys(
		key.Do(m.keys.Left, move(-1)).When(inside),
		key.Do(m.keys.Right, move(1)).When(inside),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
