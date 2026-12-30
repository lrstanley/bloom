// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command textinput is a tour of the text input petal, with one field in
// each of its looks:
//
//   - a command, with a prefix, ghost text that completes it, and a history
//     of the commands submitted before
//   - a port, which takes only digits and checks its range
//   - a branch name, with a label and a counter on its border, and a button
//     to clear it
//   - a name, inline in a line of text, with a placeholder
//
// Every input shares the model's focus, so tab and a click move between
// them, and Root.Update routes keys to the focused one. Text pasted in the
// terminal goes to the focused input through its Update. The line under the
// fields shows the last change or submission. Under that is the help petal's
// bar of the keys that work now. F1 opens a list of every key.
//
// Keys: tab and shift+tab move the focus. When there is ghost text, tab
// accepts it instead, as right does at the end of the text. Enter submits, up
// and down go through the commands submitted before, esc clears the branch,
// ctrl+z and ctrl+y undo and redo, shift with a move selects, f1 lists every
// key, and ctrl+c quits. A click places the caret, and a drag selects. A click
// on the ghost text accepts it, and a click on the × clears the field.
package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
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

// The IDs of the inputs, which the model's focus moves between.
const (
	fieldCommand bloom.ID = "command"
	fieldPort    bloom.ID = "port"
	fieldBranch  bloom.ID = "branch"
	fieldName    bloom.ID = "name"
)

var commands = []string{
	"kubectl get pods",
	"kubectl get deployments",
	"kubectl rollout status deploy/api",
	"kubectl rollout restart deploy/api",
	"kubectl logs -f deploy/api",
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	command, port, branch, name *input.Text
	inputs                      []*input.Text
	last                        string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on f1
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "-"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))

	// OnChange and OnSubmit record each event while the input handles it.
	// Without them, the input would send messages through commands. Commands
	// run concurrently, so during fast typing those messages could arrive
	// out of order.
	in := func(id bloom.ID, look input.Look) *input.Text {
		return input.NewText().SetID(id).FocusFrom(&m.focus).Look(look).
			OnChange(func(msg input.ChangeMsg) tea.Cmd {
				m.last = fmt.Sprintf("%s changed to %q", msg.ID, msg.Value)
				return nil
			}).
			OnSubmit(func(msg input.SubmitMsg) tea.Cmd {
				m.last = fmt.Sprintf("%s submitted %q", msg.ID, msg.Value)
				return nil
			})
	}
	m.command = in(fieldCommand, input.Inset).Prefix("⌕").Placeholder("a kubectl command").
		Suggest(input.Complete(commands...)).
		History(input.NewHistory(commands[:2]...)) // as if saved from the last run
	m.port = in(fieldPort, input.Underline).Label("Port").Required(true).
		Restrict(unicode.IsDigit).Limit(5).Counter(true).
		Validate(func(v string) error {
			if n, _ := strconv.Atoi(v); n < 1 || n > 65535 {
				return errors.New("must be between 1 and 65535")
			}
			return nil
		})
	m.branch = in(fieldBranch, input.Boxed).Label("Branch").Prefix("⎇").
		Limit(40).Counter(true).Clearable(true).SetValue("feat/petals")
	m.name = in(fieldName, input.Inline).Label("name:").Placeholder("enter a service name").
		Pattern(regexp.MustCompile(`^[a-z0-9-]*$`))
	m.inputs = []*input.Text{m.command, m.port, m.branch, m.name}
	m.focus.Set(fieldCommand)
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
	for _, in := range m.inputs {
		if icmd, used := in.Update(msg, m.ui.Frame()); used {
			cmd = tea.Batch(cmd, icmd)
		}
	}
	return m, cmd
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true))
	}
	fields := bloom.Column(
		caption("inset · prefix · ghost text (tab or →) · history (↑)"),
		m.command,
		bloom.Fixed(1, nil),
		caption("underline · label · digits only · counter · validation"),
		m.port,
		bloom.Fixed(1, nil),
		caption("boxed · label and counter in the border · clear button"),
		m.branch,
		bloom.Fixed(1, nil),
		caption("inline · placeholder · lowercase, digits and dashes"),
		m.name,
	)
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2), bloom.Row(bloom.Fixed(56, fields)))),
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
