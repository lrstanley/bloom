// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command tour is a tour of the tour petal, over a mail app that does little
// else:
//
//   - ? leads through the app. Each step dims the page, except for what it's
//     about. One of them is on another tab, which the tour switches to.
//   - w shows what's new in the release, in a few cards.
//   - b marks what's new with dots instead, to open in any order. The app keeps
//     working around them.
//
// Keys in a tour: enter and right go on, left goes back, and esc skips the rest.
// The buttons and the dots of the steps can be clicked. Elsewhere tab moves the
// focus, 1 and 2 switch tabs, and q quits.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/overlay/tour"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Tour, News, Dots, Compose, Mail, Rules, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Tour:    key.New("app.tour", "tour", "?").WithWeight(1),
		News:    key.New("app.news", "what's new", "w").WithWeight(1),
		Dots:    key.New("app.dots", "dots", "b").WithWeight(1),
		Compose: key.New("app.compose", "compose", "c"),
		Mail:    key.New("app.mail", "mail", "1").WithHidden(),
		Rules:   key.New("app.rules", "rules", "2").WithHidden(),
		Quit:    key.New("app.quit", "quit", "q").WithWeight(1),
		Exit:    key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The parts of the app that the tours point at, other than its petals.
const messageID bloom.ID = "message"

const message = `Hi all,

The notes for 0.9 are ready. Please read them before Thursday, and mark anything that isn't clear.

The part about rules is new, so start there.

Ana`

// The app's tabs.
const (
	tabMail = iota
	tabRules
)

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	tabs                  *nav.Tabs[string]
	folders, mails, rules *list.Model
	compose               *control.Button
	bar                   *help.Bar
	last                  string

	guide, news, dots *tour.Tour
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), last: "press ? for a tour"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)

	m.tabs = nav.NewTabs(nav.Tab[string]{Value: "Mail"}, nav.Tab[string]{Value: "Rules"}).SetID("tabs").FocusFrom(&m.focus)
	m.compose = control.NewButton("Compose").SetID("compose").FocusFrom(&m.focus).Key(m.keys.Compose).
		OnPress(func() tea.Cmd { return m.say("a message to nobody yet") })
	m.folders = list.New(list.Items{
		{Title: "Inbox", Hint: "12"}, {Title: "Drafts", Hint: "2"}, {Title: "Sent"}, {Title: "Archive"}, {Title: "Spam", Hint: "31"},
	}).SetID("folders").Title("Folders").Boxed(true).Filterable(false).FocusFrom(&m.focus)
	m.mails = list.New(list.Items{
		{Title: "Release notes for 0.9", Hint: "Ana"},
		{Title: "Lunch on Friday?", Hint: "Ben"},
		{Title: "Invoice 2041", Hint: "Cleo"},
		{Title: "Trip photos", Hint: "Dev"},
	}).SetID("mails").Title("Inbox").Boxed(true).FocusFrom(&m.focus)
	m.rules = list.New(list.Items{
		{Title: "Invoices", Detail: "move to Archive"}, {Title: "Newsletters", Detail: "mark as read"},
	}).SetID("rules").Title("Rules").Boxed(true).Filterable(false).FocusFrom(&m.focus)
	m.bar = help.NewBar(m.ui)

	kbd := t.ToneText(style.Primary).Bold(true).Render
	m.guide = tour.New(
		tour.Step{
			Title: "Welcome to Mail",
			Text:  "This takes less than a minute. Esc skips it, and ? starts it again.",
		},
		tour.Step{
			Target: m.folders.ID(), Before: m.show(tabMail),
			Title: "Folders live here",
			Text:  "The number is how many messages are unread.",
		},
		tour.Step{
			Target: messageID, Side: bloom.Left, Before: m.show(tabMail),
			Title: "Read without opening",
			Text:  "The message under the cursor shows here.",
		},
		tour.Step{
			Target: m.rules.ID(), Before: m.show(tabRules),
			Title: "Rules tidy up",
			Text:  "They run on each message as it arrives, in this order.",
		},
		tour.Step{
			Target: m.compose.ID(), Before: m.show(tabMail),
			Title: "Write to someone",
			Text:  "Press " + kbd("c") + " from anywhere.",
		},
	).Focus(&m.focus).OnEnd(m.ended("tour"))
	m.news = tour.NewWhatsNew("What's new in 0.9",
		tour.Step{
			Title: "Faster, everywhere",
			Items: []string{
				"Folders open at once, even with a hundred thousand messages.",
				"Search shows what it found so far.",
			},
		},
		tour.Step{
			Target: m.tabs.ID(),
			Title:  "Rules have a tab",
			Items:  []string{"Drag them into order.", "Turn one off without deleting it."},
		},
	).Focus(&m.focus).OnEnd(m.ended("news"))
	m.dots = tour.NewBeacons(
		tour.Step{Target: m.folders.ID(), Title: "Unread at a glance", Text: "Each folder shows how many messages are unread."},
		tour.Step{Target: messageID, Title: "Messages wrap", Text: "Long lines fit the width of the pane."},
		tour.Step{Target: m.tabs.ID(), Title: "Rules have a tab", Text: "Press 2 to open it."},
	).Focus(&m.focus).OnEnd(m.ended("dots"))

	m.mails.Focus()
	return m
}

// say shows what happened, at the bottom of the screen.
func (m *model) say(s string) tea.Cmd {
	m.last = s
	return nil
}

// show returns a function that switches to tab i.
func (m *model) show(i int) func() tea.Cmd {
	return func() tea.Cmd { return m.tabs.Switch(i) }
}

// ended returns a function that says how the named tour ended.
func (m *model) ended(name string) func(tour.EndMsg) tea.Cmd {
	return func(msg tour.EndMsg) tea.Cmd {
		if msg.Finished {
			return m.say(name + ": finished")
		}
		return m.say(fmt.Sprintf("%s: skipped at step %d", name, msg.Step+1))
	}
}

// mark shows the dots again, on all of what's new.
func (m *model) mark() tea.Cmd {
	m.dots.SetSeen()
	return m.dots.Start()
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, t := range []*tour.Tour{m.guide, m.news, m.dots} {
		cmd, _ := t.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "tour"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	page := bloom.Child(m.rules)
	if m.tabs.Index() == tabMail {
		reader := bloom.Box(t.Frame(style.Neutral, style.Idle).Padding(0, 1), bloom.Text(message).Style(t.Text())).
			Edge(bloom.Top, bloom.Start, bloom.Text(" Ana ").Style(t.Heading())).ID(messageID)
		page = bloom.Row(
			bloom.Fixed(22, m.folders),
			bloom.Fill(m.mails).Min(30),
			bloom.Fill(reader).Min(26).Collapsible(1),
		)
	}
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	app := bloom.Child(bloom.Box(t.Fill(), bloom.Column(
		bloom.Row(bloom.Auto(m.tabs), bloom.Space(), bloom.Auto(m.compose), bloom.Fixed(1, nil)),
		bloom.Fill(page),
		bloom.Fixed(1, footer),
	)))
	// The keys go around the tours, so that ctrl+c quits during one too.
	return bloom.Overlay(m.guide.Attach(m.news.Attach(m.dots.Attach(app)))).Keys(
		key.Do(m.keys.Tour, m.guide.Start),
		key.Do(m.keys.News, m.news.Start),
		key.Do(m.keys.Dots, m.mark),
		key.Do(m.keys.Mail, m.show(tabMail)),
		key.Do(m.keys.Rules, m.show(tabRules)),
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
