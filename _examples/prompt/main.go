// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command prompt is a tour of the two petals that an agent's program is made of: prompt, where
// messages to it are written, and chat, which shows the conversation. The agent is made up. It
// thinks, calls tools, changes a file, looks at a picture and answers in Markdown:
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
//   - Ctrl+s opens the settings at the side: how much shows of the tools, of some of them, and
//     of what they change, how it all looks, and how much moves. They take effect as they're
//     changed, and esc puts them back. Nothing moves if the terminal or the user wants less
//     motion. /theme picks a theme by its name.
//
//   - Alt+o changes how much shows of the calls of tools, from nothing to everything, and
//     ctrl+o shows all of it for a moment. A click unfolds a single one.
//
//   - /resume opens a conversation with a million lines, which scrolls like any other.
//
//   - Ctrl+f looks for text in all of the conversation, also in what's folded. Enter and then n
//     and N go through the matches, and esc comes back.
//
//   - Page up and page down scroll the conversation. Alt+t goes there, for its own keys, and
//     esc or typing comes back.
//
//   - Alt+s goes through a few looks, the last of which is the program's own.
//
//   - Ctrl+a selects the text, and ctrl+c copies what's selected, also in the conversation,
//     where that can go from one message to another. It's the text as it was written. A
//     second ctrl+c quits. If it comes right after the first, nothing is copied, so that the
//     clipboard keeps what it had.
//
// The bar at the bottom has the keys that work at the time, and f1 lists all of them, as does ?
// where that isn't typed.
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
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/content/markdown"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/prompt"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/overlay/sheet"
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

// keys are the app's bindings. The bar at the bottom has those that aren't secondary.
type keys struct {
	Expand, Find, Settings                        key.Binding
	Tools, Look, Browse, Back, PageUp, PageDown   key.Binding
	Attach, Hidden, Ignored, Generated, Interrupt key.Binding
	Up, Down                                      key.Binding
}

func defaultKeys() keys {
	return keys{
		Expand:    key.New("app.expand", "show all", "ctrl+o"),
		Find:      key.New("app.find", "find", "ctrl+f").WithPriority(),
		Settings:  key.New("app.settings", "settings", "ctrl+s").WithPriority().WithWeight(1),
		Tools:     key.New("app.tools", "how much of the tools", "alt+o").WithSecondary(),
		Look:      key.New("app.look", "next look", "alt+s").WithSecondary(),
		Browse:    key.New("app.browse", "go to the conversation", "alt+t").WithSecondary(),
		Back:      key.New("app.back", "back", "esc").WithOrder(1),
		PageUp:    key.New("app.page-up", "page up", "pgup").WithPriority().WithSecondary(),
		PageDown:  key.New("app.page-down", "page down", "pgdown").WithPriority().WithSecondary(),
		Attach:    key.New("app.attach", "attach a file", "ctrl+t").WithSecondary(),
		Hidden:    key.New("app.hidden", "suggest hidden files", "alt+h").WithSecondary(),
		Ignored:   key.New("app.ignored", "suggest ignored files", "alt+i").WithSecondary(),
		Generated: key.New("app.generated", "suggest generated files", "alt+g").WithSecondary(),
		Up:        key.New("settings.up", "previous setting", "up", "k").WithGroup("move"),
		Down:      key.New("settings.down", "next setting", "down", "j").WithGroup("move"),
		Interrupt: key.New("app.interrupt", "copy, or quit", "ctrl+c").WithPriority().WithSecondary(),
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

// toldMsg says that the time is over for the nth thing that the bar said.
type toldMsg struct{ n int }

// stepMsg has the agent do the next thing for message number turn.
type stepMsg struct{ turn int }

// sessionMsg is a conversation that was read.
type sessionMsg []chat.Message

// agent is what the agent is called.
const agent = "claude"

// million is how many lines that of /resume has.
const million = 1_000_000

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	prompt *prompt.Model
	chat   *chat.Model

	set, shown settings // those now, and when they last took effect
	form       *form.Form
	panel      *sheet.Sheet

	status  *nav.StatusBar
	hints   *help.Bar
	help    *help.Overlay
	told    string        // what a key did
	tells   int           // how often it said something
	telling time.Duration // how long it does

	press   int    // how often ctrl+c was pressed, or its effect ended
	armed   bool   // another ctrl+c quits
	last    string // what was copied last
	copying bool   // what's selected is about to be copied

	asked int // how many messages it got
	turn  int
	reply *chat.Entry   // what the agent writes now
	rest  turn          // what's left of that
	pace  time.Duration // how long it takes for a word
	model int
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), pace: 50 * time.Millisecond, set: defaultSettings(), telling: 2 * time.Second}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithClipboard(clip.Write))
	md := markdown.New("")
	m.chat = chat.New().FocusFrom(&m.focus).Working("Working on your request").Format(func(r chat.Role) chat.Prose {
		if r == chat.User {
			return nil // what they write isn't Markdown, even if it looks like it
		}
		return md.Prose()
	})
	m.chat.Keys(key.Do(m.keys.Back, func() tea.Cmd { m.prompt.Focus(); return nil }))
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
	m.chat.Empty(m.newStart())
	m.newSettings()
	m.newBar()
	m.apply()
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
			prompt.Item{Name: "resume", Detail: "open a session with a million lines"},
			prompt.Item{Name: "review", Detail: "review the pending diff"},
			prompt.Item{Name: "settings", Detail: "change how it looks and what it shows"},
			prompt.Item{Name: "theme", Detail: "change the colors", Args: []prompt.Arg{{Name: "name", Items: items(themeNames())}}},
		),
		{Trigger: "$", Title: "skills", Items: []prompt.Item{
			{Name: "benchmark", Detail: "measure before and after"},
			{Name: "changelog", Detail: "write the release notes"},
		}},
		prompt.FilesWith(project.Files(), walk.Options{Skip: m.set.skips()}),
	}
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
		m.chat.CloseFind().Clear()
		return m.prompt.SetBusy(false)
	case "settings":
		return tea.Batch(m.prompt.SetBusy(false), m.settings())
	case "theme":
		if err := m.pickTheme(strings.TrimSpace(strings.Join(cmd.Fields(), " "))); err != nil {
			return m.reject(msg.Message, err)
		}
		return m.prompt.SetBusy(false)
	case "compact":
		m.chat.Add(chat.Message{Role: chat.System, Time: time.Now(), Parts: []chat.Part{chat.Notice{Text: "Conversation compacted"}}})
		return m.prompt.SetBusy(false)
	case "resume":
		return tea.Batch(m.prompt.SetBusy(true), func() tea.Msg { return sessionMsg(session(million)) })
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

	said := chat.Message{Role: chat.User, Time: time.Now(), Parts: []chat.Part{chat.Text(msg.Shown())}}
	for _, a := range msg.Attachments {
		if strings.HasSuffix(a.Name, ".png") {
			said.Parts = append(said.Parts, chat.Image{Picture: plot()})
			continue
		}
		said.Parts = append(said.Parts, chat.Text("▣ "+a.Name))
	}
	m.chat.Add(said)
	m.reply = m.chat.Start(chat.Message{Role: chat.Assistant, Name: agent, Time: time.Now()})
	m.rest = m.answer(msg.Text)
	m.turn++
	return tea.Batch(m.prompt.SetBusy(true), m.next())
}

// answer returns what the agent does about a message: what a suggested one is for, or else the
// next one of a few things.
func (m *model) answer(said string) turn {
	switch said {
	case ideas[0].say:
		m.asked = 0
	case ideas[1].say:
		m.asked = 1
	}
	m.asked++
	return turns[(m.asked-1)%len(turns)]()
}

// next returns the command for the next thing that the agent does.
func (m *model) next() tea.Cmd {
	turn, after := m.turn, 1
	if len(m.rest) > 0 {
		after = m.rest[0].after
	}
	return tea.Tick(time.Duration(after)*m.pace, func(time.Time) tea.Msg { return stepMsg{turn} })
}

// step does it.
func (m *model) step() tea.Cmd {
	if len(m.rest) == 0 {
		m.reply.Done()
		return m.prompt.SetBusy(false)
	}
	m.rest[0].do(m.reply)
	m.rest = m.rest[1:]
	return m.next()
}

// stop ends what the agent does. What it has done stays.
func (m *model) stop() tea.Cmd {
	m.turn++ // for a step that's still on its way
	m.rest = nil
	if m.reply != nil && m.reply.Open() {
		m.reply.Done()
		m.reply.Add(chat.Notice{Text: "Stopped", Tone: style.Warning})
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

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tea.RequestImageSupport) }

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
	case toldMsg:
		if msg.n == m.tells {
			m.told = ""
		}
	}
	finds := m.chat.FindOpen()
	cmds = append(cmds, m.ui.Update(msg))
	if _, ok := msg.(tea.MouseClickMsg); m.chat.Focused() && !m.chat.FindOpen() && (ok || finds) {
		m.prompt.Focus() // so that typing goes on after something was unfolded, selected or found
	}
	cmd, _ := m.prompt.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	cmd, _ = m.form.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	cmd, _ = m.panel.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	cmd, _ = m.help.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	if m.set != m.shown { // the user changed it in the panel
		m.apply()
	}
	switch msg := msg.(type) {
	case stepMsg:
		if msg.turn == m.turn {
			cmds = append(cmds, m.step())
		}
	case sessionMsg:
		m.chat.SetMessages(msg...)
		cmds = append(cmds, m.prompt.SetBusy(false))
	}
	cmd, _ = m.chat.Update(msg, m.ui.Frame()) // last, for what was said above
	return m, tea.Batch(append(cmds, cmd)...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "prompt"
	return v
}

func (m *model) layout() bloom.Child {
	talk := bloom.Column(bloom.Fill(m.chat), bloom.Auto(m.prompt)).Gap(1)
	page := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w := ctx.Width()
		if open := w - m.panelWidth(); open >= narrowest {
			w = open // beside the settings, to see what they change
		}
		side := 0
		if !m.set.Wide {
			side = max((w-readable)/2, 0)
		}
		return bloom.Row(bloom.Fixed(side, nil), bloom.Fixed(w-2*side, talk))
	})
	return m.help.Attach(bloom.Column(
		bloom.Fill(m.beside(bloom.Box(lipgloss.NewStyle().Padding(1, 2), page))),
		bloom.Fixed(1, m.bar()),
	).ID(app).Keys(
		key.Do(m.keys.Expand, m.chat.ToggleAll),
		key.Do(m.keys.Find, func() tea.Cmd { m.chat.OpenFind(); return nil }),
		key.Do(m.keys.Settings, m.settings),
		key.Do(m.keys.Tools, m.change(func(s *settings) string {
			s.Tools = next(chat.Details(), s.Tools)
			return "tools " + s.Tools.String()
		})),
		key.Do(m.keys.Look, m.change(func(s *settings) string {
			s.Look = (s.Look + 1) % len(looks)
			return "look " + looks[s.Look].name
		})),
		key.Do(m.keys.Browse, m.chat.Focus),
		key.Do(m.keys.PageUp, func() tea.Cmd { m.chat.Page(-1); return nil }),
		key.Do(m.keys.PageDown, func() tea.Cmd { m.chat.Page(1); return nil }),
		key.Do(m.keys.Attach, func() tea.Cmd {
			name := []string{"stack.go", "trace.png"}[len(m.prompt.Attachments())%2]
			m.prompt.Attach(prompt.Attachment{Name: name})
			return nil
		}),
		key.Do(m.keys.Hidden, m.suggest("hidden", func(s *settings) *bool { return &s.Hidden })),
		key.Do(m.keys.Ignored, m.suggest("ignored", func(s *settings) *bool { return &s.Ignored })),
		key.Do(m.keys.Generated, m.suggest("generated", func(s *settings) *bool { return &s.Generated })),
		key.Do(m.keys.Interrupt, m.interrupt),
	))
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
