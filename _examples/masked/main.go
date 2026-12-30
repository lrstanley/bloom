// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command masked is a tour of the masked input petal, as a form for a DHCP
// reservation. Each field is typed through a template, so its value always
// has the right shape:
//
//   - the date it starts, whose month is picked by name, and whose days follow
//     the month
//   - the time it starts, with AM or PM and an offset from UTC
//   - an address, a subnet and a relay's address and port, whose numbers are
//     checked as they're typed
//   - a MAC address, in hexadecimal
//   - how long the lease lasts, with the seconds it amounts to beside it
//   - a rack, in a template of the example's own
//   - the color of its tag, whose sample opens a color picker when it's clicked
//
// Every input shares the model's focus, so tab and a click move between
// them, and Root.Update routes keys to the focused one. The model also
// passes every message to each input, for pasted text, and so that an input
// notices the focus leaving it.
//
// The line under the fields shows the last change. Under that is the help
// petal's bar of the keys that work now. F1 opens a list of every key.
//
// Keys: type the digits, with or without what separates them, and the first
// letters of a month, AM or PM. Left and right move between segments. Up and
// down step a number or go through a list, and with shift they step by 10.
// Space opens the color picker of the tag.
// The wheel steps too. Backspace deletes, ctrl+z undoes, tab and shift+tab
// move the focus, f1 lists every key, and ctrl+c quits. A click goes to the
// segment under it. Text pasted in another form is rewritten to fit, for
// example 20261128 or 90m.
package main

import (
	"fmt"
	"os"
	"time"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/colors"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's own bindings, which go on the outermost node.
type keys struct {
	Quit key.Binding
}

func defaultKeys() keys {
	return keys{
		// This is a priority binding, so it quits from inside an input too.
		// The help bar lists it last, and leaves it out last when there is
		// little room.
		Quit: key.New("app.quit", "quit", "ctrl+c").WithPriority().WithOrder(1).WithWeight(1),
	}
}

var _ = key.Register(defaultKeys())

// field is an input of the form.
type field interface {
	bloom.Child
	Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	labels []string
	fields []field // one for each label
	last   string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on f1
}

// rackMask is the template of a rack's name, such as FRA-07-U12.
func rackMask() input.Mask {
	m := input.Template(`AAA-99-\U99`)
	site, row, unit := &m.Segments[0], &m.Segments[1], &m.Segments[2]
	site.Map = unicode.ToUpper
	row.Name, row.Low, row.High, row.Pad = "row", 1, 99, true
	unit.Name, unit.Low, unit.High, unit.Pad = "unit", 1, 48, true
	return m
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	// add adds a field. OnChange records each change while the input handles
	// it. The value is empty until every segment is filled in.
	add := func(label string, mask input.Mask) *input.Masked {
		in := input.NewMasked(mask).SetID(bloom.ID(label)).FocusFrom(&m.focus).
			OnChange(func(msg input.ChangeMsg) tea.Cmd {
				m.last = fmt.Sprintf("%s is %q", label, msg.Value)
				return nil
			})
		m.labels = append(m.labels, label)
		m.fields = append(m.fields, in)
		return in
	}
	first := add("Starts", input.TimeMask("02 Jan 2006")).Required(true)
	add("At", input.TimeMask("03:04 PM -07:00"))
	add("Address", input.IPv4Mask())
	add("Subnet", input.CIDRMask()).SetValue("10.0.4.0/24")
	add("Relay", input.IPv4PortMask())
	add("MAC", input.MACMask())
	lease := add("Lease", input.DurationMask()).Clearable(true)
	lease.OnChange(func(msg input.ChangeMsg) tea.Cmd {
		m.last = fmt.Sprintf("Lease is %q", msg.Value)
		lease.Suffix("")
		if d, err := time.ParseDuration(msg.Value); err == nil {
			lease.Suffix(fmt.Sprintf("= %.0fs", d.Seconds()))
		}
		return nil
	})
	add("Rack", rackMask())

	// The color field is a masked input too, with a color picker in a popover.
	m.labels = append(m.labels, "Tag")
	m.fields = append(m.fields, colors.NewField(nil).SetID("Tag").FocusFrom(&m.focus).
		OnChange(func(msg colors.ChangeMsg) tea.Cmd {
			m.last = "Tag is empty"
			if msg.OK {
				m.last = fmt.Sprintf("Tag is %q", msg.Color)
			}
			return nil
		}))
	m.focus.Set(first.ID())
	m.bar = help.NewBar(m.ui)
	hk := help.DefaultKeyMap()
	hk.Toggle = hk.Toggle.WithKeys("?", "f1") // an input types "?"
	m.help = help.NewOverlay(m.ui).KeyMap(hk)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	// Text pasted while the list of keys is open goes to its filter, and
	// otherwise to the focused input.
	if hcmd, used := m.help.Update(msg, m.ui.Frame()); used {
		return m, tea.Batch(cmd, hcmd)
	}
	for _, in := range m.fields {
		icmd, _ := in.Update(msg, m.ui.Frame())
		cmd = tea.Batch(cmd, icmd)
	}
	return m, cmd
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

func (m *model) layout() bloom.Child {
	rows := make([]bloom.Child, len(m.fields))
	for i, in := range m.fields {
		rows[i] = bloom.Row(
			bloom.Fixed(10, bloom.Text(m.labels[i]).Style(m.theme.Muted())),
			bloom.Fixed(36, in),
		)
	}
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Column(rows...).Gap(1))),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit })))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
