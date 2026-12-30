// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command colors is a tour of the color picker petal. The picker picks the color
// of a badge, which shows beside the look of the picker. Every part of the picker
// follows the others: the square and the strip of hues, the swatches, the inputs,
// how well the color can be read on the page, and what it becomes in a terminal
// with fewer colors.
//
// Under it are two fields that open a picker of their own when the sample in them
// is clicked. The second one has a palette to pick from, and checks that the color
// can be read. The fields and the picker share the colors picked last.
//
// Keys: tab and shift+tab move between the parts, the arrows change the color, and
// with shift ten times as much. "[" and "]" turn the hue from the square. Enter
// picks the color, and space takes a swatch, or opens the picker of a field, which
// esc cancels. Ctrl+c quits. The mouse drags and clicks everything.
package main

import (
	"errors"
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/colors"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	look   *control.Choice[colors.Look]
	picker *colors.Picker
	fields []*colors.Field
	last   string
	bar    *help.Bar // the keys that work now
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))

	recent := colors.NewRecent(colors.RGB{R: 0xff, G: 0x6f, B: 0x91}, colors.RGB{R: 0xff, G: 0xc2, B: 0x9b})
	m.picker = colors.NewPicker().FocusFrom(&m.focus).Recent(recent).
		SetValue(colors.RGB{R: 0xff, G: 0x6f, B: 0x91}).
		OnChange(func(colors.ChangeMsg) tea.Cmd { return nil }). // the badge reads the picker's value
		OnPick(func(msg colors.PickMsg) tea.Cmd {
			m.last = "Picked " + msg.Color.String()
			return nil
		})
	m.look = control.NewChoice(
		control.Option[colors.Look]{Value: colors.Square, Label: "Square"},
		control.Option[colors.Look]{Value: colors.Sliders, Label: "Sliders"},
		control.Option[colors.Look]{Value: colors.Grid, Label: "Grid"},
	).Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(msg control.ChoiceMsg[colors.Look]) tea.Cmd {
			m.picker.Look(msg.Value)
			return nil
		})

	field := func(label string, p *colors.Picker) *colors.Field {
		f := colors.NewField(p).SetID(bloom.ID(label)).Look(input.Boxed).Label(label).FocusFrom(&m.focus).
			OnChange(func(msg colors.ChangeMsg) tea.Cmd {
				m.last = label + " is empty"
				if msg.OK {
					m.last = label + " is " + msg.Color.String()
				}
				return nil
			})
		m.fields = append(m.fields, f)
		return f
	}
	field("Border", colors.NewPicker().Parts(colors.Swatches, colors.Inputs).Recent(recent)).
		SetValue(colors.RGB{R: 0x7a, G: 0xa2, B: 0xf7})
	page := colors.Of(t.Palette().Background.Fill.Color)
	field("Text", colors.NewPicker().Look(colors.Grid).Parts().Recent(recent)).Clearable(true).
		Validate(func(c colors.RGB) error {
			if colors.Contrast(c, page) < 4.5 {
				return errors.New("hard to read on the page")
			}
			return nil
		})

	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.look.ID())
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.look.Update(msg)
	cmds = append(cmds, cmd)
	cmd, _ = m.picker.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	for _, f := range m.fields {
		cmd, _ = f.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// badge returns the badge, with its text in black or white, whichever is easier to
// read.
func (m *model) badge() bloom.Child {
	fill := m.picker.Value()
	ink := colors.RGB{R: 0xff, G: 0xff, B: 0xff}
	if black := (colors.RGB{}); colors.Contrast(black, fill) > colors.Contrast(ink, fill) {
		ink = black
	}
	st := lipgloss.NewStyle().Padding(0, 2).Background(fill).Foreground(ink)
	return bloom.Text("in bloom").Style(st)
}

func (m *model) layout() bloom.Child {
	fields := make([]bloom.Child, len(m.fields))
	for i, f := range m.fields {
		fields[i] = bloom.Fixed(28, f)
	}
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Column(
			bloom.Fixed(1, bloom.Row(m.look, m.badge()).Gap(3)),
			bloom.Fixed(14, m.picker),
			bloom.Row(fields...).Gap(3),
		).Gap(1))),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
