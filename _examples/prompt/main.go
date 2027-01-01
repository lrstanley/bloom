// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command prompt is a tour of the prompt petal, where messages to an agent are written.
// The agent is made up, and answers each one with a few lines:
//
//   - / suggests commands, $ skills, and @ the files of a project, which become chips. A
//     command that starts a message is run, and elsewhere it's for the agent. /model suggests
//     the models, and then how hard the one that was picked can think.
//
//   - The files are those that .gitignore doesn't ignore. Alt+i suggests the others too,
//     alt+h leaves out hidden files, and alt+g those that a program generated.
//
//   - While the agent is busy, messages are queued. A click on one takes it back.
//
//   - The transcript shows what was sent, with a long paste as its chip.
//
//   - Alt+s goes through a few looks, the last of which is the program's own.
//
//   - Ctrl+a selects the text, and ctrl+c copies what's selected, also in the transcript. A
//     second ctrl+c quits. If it comes right after the first, nothing is copied, so that the
//     clipboard keeps what it had.
//
// Keys: enter sends, and alt+enter or ctrl+j starts a line. Esc stops the agent, up brings
// back earlier messages, and shift+tab changes the mode. Ctrl+t attaches a file, alt+p
// picks the next model, and ctrl+c twice quits.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/project"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/prompt"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// models are those that the agent can use, and efforts how hard each of them can think.
var (
	models  = []string{"sonnet-5.5", "opus-5.6", "haiku-5.5"}
	efforts = map[string][]string{"sonnet-5.5": {"low", "medium", "high"}, "opus-5.6": {"low", "medium", "high", "max"}}
)

// items returns an item for each name.
func items(names []string) []prompt.Item {
	out := make([]prompt.Item, len(names))
	for i, name := range names {
		out[i].Name = name
	}
	return out
}

// keys are the app's bindings.
type keys struct {
	Attach, Look, Hidden, Ignored, Generated, Interrupt key.Binding
}

func defaultKeys() keys {
	return keys{
		Attach:    key.New("app.attach", "attach", "ctrl+t"),
		Look:      key.New("app.look", "look", "alt+s"),
		Hidden:    key.New("app.hidden", "hidden files", "alt+h"),
		Ignored:   key.New("app.ignored", "ignored files", "alt+i"),
		Generated: key.New("app.generated", "generated files", "alt+g"),
		Interrupt: key.New("app.interrupt", "copy, or quit", "ctrl+c").WithPriority(),
	}
}

var _ = key.Register(defaultKeys())

const (
	// copyAfter is how long ctrl+c waits for another one before it copies, and exitWithin
	// how long there is for the other one to quit.
	copyAfter  = 250 * time.Millisecond
	exitWithin = 2 * time.Second
)

// copyMsg and calmMsg say that those times are over, for press number n of ctrl+c.
type (
	copyMsg struct{ n int }
	calmMsg struct{ n int }
)

// wordMsg is the next word of the agent's answer number turn.
type wordMsg struct{ turn int }

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	prompt *prompt.Model
	skip   walk.Skip // the files that aren't suggested
	spin   *feedback.Spinner

	log  *bloom.Buffer
	mine map[int]bool // the lines of the log that the user wrote, true for the first of each message
	pos  bloom.ViewportPos

	look    int
	press   int    // how often ctrl+c was pressed, or its effect ended
	armed   bool   // another ctrl+c quits
	last    string // what was copied last
	copying bool   // what's selected is about to be copied

	turn   int
	answer []string      // the words that are left of it
	first  int           // its line in the log
	pace   time.Duration // how long the agent takes for a word
	model  int
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), log: bloom.NewBuffer(""), pos: bloom.ViewportEnd, mine: map[int]bool{}, pace: 80 * time.Millisecond, skip: walk.Default}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write))
	m.spin = feedback.NewSpinner("Working on your request").Shimmer(true).Ellipsis(true).ShowElapsed(time.Second)
	km := prompt.DefaultKeyMap()
	km.Edit.SelectAll = km.Edit.SelectAll.WithKeys("ctrl+a", "alt+a")
	km.Edit.LineStart = km.Edit.LineStart.WithKeys("home")
	m.prompt = prompt.New().KeyMap(km).
		Sources(m.sources()...).
		Modes(
			prompt.Mode{Name: "plan", Tone: style.Info},
			prompt.Mode{Name: "edit", Tone: style.Primary},
			prompt.Mode{Name: "auto", Tone: style.Warning},
		).
		Badge(models[0]).OnBadge(func() tea.Cmd { m.pick((m.model+1)%len(models), ""); return nil }).
		Counter(prompt.Tokens).
		Placeholder("Ask for a change, or type / for commands, $ for skills and @ for files").
		History(input.NewHistory("why is the layer test flaky?")).
		FocusFrom(&m.focus).
		OnChange(func(prompt.ChangeMsg) tea.Cmd { return nil }).
		OnMode(func(prompt.ModeMsg) tea.Cmd { return nil }).
		OnSubmit(m.submit).
		OnStop(func(prompt.StopMsg) tea.Cmd { return m.stop() })
	m.prompt.Focus()
	m.say("Hi! What should we work on?")
	return m
}

// sources returns what the menu suggests.
func (m *model) sources() []prompt.Source {
	return []prompt.Source{
		prompt.Commands(
			prompt.Item{Name: "compact", Detail: "summarize and free context", Args: []prompt.Arg{{Name: "focus", Optional: true}}},
			prompt.Item{Name: "clear", Detail: "start a new conversation"},
			prompt.Item{Name: "model", Detail: "switch model", Args: []prompt.Arg{
				{Name: "name", Items: items(models)},
				{Name: "effort", Optional: true, From: func(before []string) prompt.Source {
					return prompt.Source{Items: items(efforts[before[0]])} // none for some models
				}},
			}},
			prompt.Item{Name: "review", Detail: "review the pending diff"},
		),
		{Trigger: "$", Title: "skills", Items: []prompt.Item{
			{Name: "benchmark", Detail: "measure before and after"},
			{Name: "changelog", Detail: "write the release notes"},
		}},
		prompt.FilesWith(project.Files(), walk.Options{Skip: m.skip}),
	}
}

// toggle suggests the files that s is for, or no longer does.
func (m *model) toggle(s walk.Skip) tea.Cmd {
	if m.skip.Has(s) {
		m.skip &^= s
	} else {
		m.skip |= s
	}
	m.prompt.Sources(m.sources()...)
	return m.prompt.Suggest(m.ui.Frame())
}

// generated are the files that a program wrote, as .gitattributes or their first lines say.
const generated = walk.Attributes | walk.Generated

// header says where the agent works, and which files the menu has.
func (m *model) header() string {
	state := func(k key.Binding, name string, s walk.Skip) string {
		if m.skip.Has(s) {
			return " · " + k.HelpKey() + " " + name + " off"
		}
		return " · " + k.HelpKey() + " " + name + " on"
	}
	return "~/code/bloom" + state(m.keys.Hidden, "hidden", walk.Hidden) + state(m.keys.Ignored, "ignored", walk.Ignored) + state(m.keys.Generated, "generated", generated)
}

// say adds the agent's text to the transcript.
func (m *model) say(s string) {
	if m.log.Len() > 1 || m.log.Text(0) != "" {
		m.log.Append("", s)
		return
	}
	m.log.SetContent(s)
}

// pick has the agent use another model. An effort of "" is the model's own.
func (m *model) pick(i int, effort string) {
	m.model = i
	if effort != "" {
		effort = " · " + effort
	}
	m.prompt.Badge(models[i] + effort)
}

// reject says what's wrong with a message. The user gets it back to try again, unless it was in
// the queue and they're writing another by now.
func (m *model) reject(msg prompt.Message, err error) tea.Cmd {
	if m.prompt.Text() == "" && len(m.prompt.Attachments()) == 0 {
		m.prompt.SetMessage(msg)
	}
	m.prompt.SetErr(err)
	return m.prompt.SetBusy(false)
}

// submit gives the agent a message, or runs a command.
func (m *model) submit(msg prompt.SubmitMsg) tea.Cmd {
	switch cmd := msg.Command(); cmd.Name {
	case "clear":
		clear(m.mine)
		m.log.SetContent("")
		m.say("That's forgotten. What's next?")
		return m.prompt.SetBusy(false)
	case "model":
		args := append(cmd.Fields(), "", "")
		i, effort := slices.Index(models, args[0]), args[1]
		switch {
		case i < 0:
			return m.reject(msg.Message, fmt.Errorf("no such model: there's %s", strings.Join(models, ", ")))
		case effort != "" && !slices.Contains(efforts[args[0]], effort):
			return m.reject(msg.Message, fmt.Errorf("%s has no effort %q", args[0], effort))
		}
		m.pick(i, effort)
		return m.prompt.SetBusy(false)
	}

	lines := strings.Split(msg.Shown(), "\n")
	for _, a := range msg.Attachments {
		lines = append(lines, "▣ "+a.Name)
	}
	m.log.Append("")
	for i, line := range lines {
		m.mine[m.log.Len()] = i == 0
		m.log.Append(line)
	}
	m.log.Append("")
	m.first, m.pos = m.log.Len(), bloom.ViewportEnd
	m.turn++
	m.answer = strings.Fields(answers[m.turn%len(answers)])
	return tea.Batch(m.prompt.SetBusy(true), m.spin.Start(), m.next())
}

// next returns the command for the next word of the answer.
func (m *model) next() tea.Cmd {
	turn := m.turn
	return tea.Tick(m.pace, func(time.Time) tea.Msg { return wordMsg{turn} })
}

// stop ends the answer, and drops what there is of it.
func (m *model) stop() tea.Cmd {
	m.turn++ // for a word that's still on its way
	if m.log.Len() > m.first {
		m.log.Replace(bloom.Pos{Line: m.first}, m.log.End(), "")
		_, _ = m.log.WriteString("Stopped.")
	} else {
		m.log.Append("Stopped.")
	}
	return m.prompt.SetBusy(false)
}

// interrupt is for ctrl+c. The first one copies what's selected, after a moment, and the
// second one quits.
func (m *model) interrupt() tea.Cmd {
	if m.armed {
		return tea.Quit
	}
	m.press++
	n := m.press
	m.armed = true
	m.prompt.SetNote(m.again())
	calm := tea.Tick(exitWithin, func(time.Time) tea.Msg { return calmMsg{n} })
	if _, ok := m.ui.Selection(); !ok {
		return calm
	}
	m.copying = true
	return tea.Batch(calm, tea.Tick(copyAfter, func(time.Time) tea.Msg { return copyMsg{n} }))
}

// again says what another ctrl+c does.
func (m *model) again() string { return m.keys.Interrupt.HelpKey() + " again to quit" }

// calm ends the effect of the last ctrl+c. It copies what's selected if that was still to come.
func (m *model) calm() tea.Cmd {
	m.press++
	m.armed = false
	m.prompt.SetNote("")
	return m.copy()
}

func (m *model) copy() tea.Cmd {
	if !m.copying {
		return nil
	}
	m.copying = false
	return m.ui.CopySelection()
}

// copied says what was copied, while the last ctrl+c has an effect.
func (m *model) copied(msg bloom.CopyMsg) {
	switch {
	case !m.armed:
	case msg.Err != nil:
		m.prompt.SetNote("copied only in the terminal: " + msg.Err.Error())
	default:
		m.prompt.SetNote(fmt.Sprintf("copied %d characters · %s", utf8.RuneCountInString(msg.Text), m.again()))
	}
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) { // first, before a key changes what's selected
	case tea.KeyPressMsg:
		if m.armed && !m.keys.Interrupt.Matches(msg) {
			cmds = append(cmds, m.calm())
		}
	case tea.MouseClickMsg, tea.PasteMsg:
		if m.armed {
			cmds = append(cmds, m.calm())
		}
	case copyMsg:
		if msg.n == m.press {
			cmds = append(cmds, m.copy())
		}
	case calmMsg:
		if msg.n == m.press {
			cmds = append(cmds, m.calm())
		}
	case bloom.CopyMsg:
		m.last = msg.Text
		m.copied(msg)
	}
	cmds = append(cmds, m.ui.Update(msg))
	cmd, _ := m.prompt.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	cmd, _ = m.spin.Update(msg)
	cmds = append(cmds, cmd)
	if msg, ok := msg.(wordMsg); ok && msg.turn == m.turn {
		if len(m.answer) == 0 {
			return m, tea.Batch(append(cmds, m.prompt.SetBusy(false))...)
		}
		_, _ = m.log.WriteString(m.answer[0] + " ")
		m.answer = m.answer[1:]
		cmds = append(cmds, m.next())
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "prompt"
	return v
}

func (m *model) layout() bloom.Child {
	bar := m.theme.ToneText(style.Primary)
	log := bloom.Viewport(m.log).ID("log").Selectable().At(m.pos).Wrap(bloom.WrapWords).Style(m.theme.Text()).
		OnScroll(func(p bloom.ViewportPos) tea.Cmd { m.pos = p; return nil }).
		Gutter(2, func(row bloom.GutterRow) string {
			first, ok := m.mine[row.Line]
			switch {
			case !ok:
				return ""
			case first && !row.Continued:
				return bar.Render(looks[m.look].mine)
			}
			return bar.Render(looks[m.look].rest)
		})
	header := bloom.Row(
		bloom.Fill(bloom.Text(m.header()).Style(m.theme.Muted()).Truncate()),
		bloom.Auto(bloom.Text(m.keys.Look.HelpKey()+" "+looks[m.look].name).Style(m.theme.Muted())),
	).Gap(1)
	rows := []bloom.Child{bloom.Fixed(1, header), bloom.Fill(log)}
	if m.prompt.IsBusy() {
		rows = append(rows, bloom.Fixed(1, m.spin))
	}
	return bloom.Box(lipgloss.NewStyle().Padding(1, 2, 0), bloom.Column(append(rows, bloom.Auto(m.prompt))...).Gap(1)).Keys(
		key.Do(m.keys.Attach, func() tea.Cmd {
			name := []string{"stack.go", "trace.png"}[len(m.prompt.Attachments())%2]
			m.prompt.Attach(prompt.Attachment{Name: name})
			return nil
		}),
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % len(looks)
			looks[m.look].set(m.prompt)
			return nil
		}),
		key.Do(m.keys.Hidden, func() tea.Cmd { return m.toggle(walk.Hidden) }),
		key.Do(m.keys.Ignored, func() tea.Cmd { return m.toggle(walk.Ignored) }),
		key.Do(m.keys.Generated, func() tea.Cmd { return m.toggle(generated) }),
		key.Do(m.keys.Interrupt, m.interrupt),
	)
}

// answers are what the agent says.
var answers = []string{
	"All 42 tests pass now. The flaky one shared a port with another, so each has its own.",
	"Top sorts the layers by kind before it looks at their order, so a dialog stays above the page. I've added a " +
		"benchmark for 1,000 layers, which takes 1.8µs for each call, down from 6.3µs.",
	"go vet has nothing to say about it.",
	"The pull request is open as a draft, with the benchmark in its description.",
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
