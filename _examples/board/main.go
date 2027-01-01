// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command board is a kanban board of a team's tasks, in two lanes. Cards are
// dragged from one column to another, or moved there with shift and the arrows.
// "In progress" has a limit of three cards, and its header warns as there are four.
// "Done" starts collapsed. A card that's moved there is done, which the line at the
// bottom says.
//
// s takes the lanes away, so that each column scrolls on its own. v changes how the
// cards look: outlined, filled, or compact, which has one line for each. n adds a card
// to the column under the cursor.
//
// Keys: the arrows (or h, j, k and l) move the cursor, shift with them (or H, J, K and L)
// moves the card, enter opens it, c collapses the column, f folds the lane, n adds a card,
// s switches the lanes, v changes the look, and q quits. A click on the header of a column
// or on the heading of a lane folds it, and the wheel scrolls.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/board"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Add, Lanes, Look, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Add:   key.New("app.add", "add", "n"),
		Lanes: key.New("app.lanes", "lanes", "s"),
		Look:  key.New("app.look", "look", "v"),
		Quit:  key.New("app.quit", "quit", "q").WithWeight(1),
		Exit:  key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// The keys of the columns and the lanes.
const (
	backlog  = "backlog"
	progress = "progress"
	review   = "review"
	done     = "done"

	platform = "platform"
	docs     = "docs"
)

// Who works on them.
const (
	ana = "Ana Silva"
	jo  = "Jo Park"
	lou = "Lou Meyer"
	mia = "Mia Kern"
)

var (
	columns = []board.Column{
		{Key: backlog, Title: "Backlog"},
		{Key: progress, Title: "In progress", Limit: 3},
		{Key: review, Title: "Review", Limit: 3},
		{Key: done, Title: "Done"},
	}
	lanes = []board.Lane{{Key: platform, Title: "Platform"}, {Key: docs, Title: "Docs"}}
)

var (
	api   = board.Label{Text: "api", Tone: style.Info}
	bug   = board.Label{Text: "bug", Tone: style.Danger}
	infra = board.Label{Text: "infra", Tone: style.Warning}
	guide = board.Label{Text: "guide", Tone: style.Success}
)

var tasks = []board.Item{
	{Key: "T-31", Column: backlog, Lane: platform, Title: "Rate limit the API", Labels: []board.Label{api}, Assignee: mia},
	{Key: "T-34", Column: backlog, Lane: platform, Title: "Rotate the signing keys", Labels: []board.Label{infra}},
	{Key: "T-35", Column: backlog, Lane: platform, Title: "Search is slow on large teams", Labels: []board.Label{bug, api, infra}, Assignee: jo},
	{Key: "T-22", Column: progress, Lane: platform, Title: "Retry failed webhooks", Labels: []board.Label{api}, Assignee: ana},
	{Key: "T-27", Column: progress, Lane: platform, Title: "Sessions expire early", Labels: []board.Label{bug}, Assignee: jo},
	{Key: "T-29", Column: progress, Lane: platform, Title: "Move builds to arm64", Labels: []board.Label{infra}, Assignee: mia},
	{Key: "T-19", Column: review, Lane: platform, Title: "Page the audit log", Labels: []board.Label{api}, Assignee: ana},
	{Key: "T-20", Column: review, Lane: platform, Title: "Upgrade the database", Disabled: true, Reason: "change freeze"},
	{Key: "T-11", Column: done, Lane: platform, Title: "Sign in with a passkey", Labels: []board.Label{api}, Assignee: mia},
	{Key: "T-14", Column: done, Lane: platform, Title: "Cache the avatars", Assignee: ana},
	{Key: "T-32", Column: backlog, Lane: docs, Title: "How to migrate from v1", Labels: []board.Label{guide}},
	{Key: "T-25", Column: progress, Lane: docs, Title: "Explain rate limits", Labels: []board.Label{guide, api}, Assignee: lou},
	{Key: "T-09", Column: done, Lane: docs, Title: "A shorter quick start", Labels: []board.Label{guide}, Assignee: lou},
}

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	board *board.Model
	bar   *help.Bar
	last  string
	look  board.Look
	laned bool
	added int
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), laned: true, last: "drag a card, or shift+arrows"}
	m.ui = bloom.New(
		bloom.WithTheme(t),
		bloom.WithFocus(&m.focus),
		bloom.WithTooltips(bloom.Tooltips{Style: t.On(style.Overlay).Fill().Padding(0, 1)}),
	)
	m.board = board.New(columns...).SetID("board").FocusFrom(&m.focus).
		SetLanes(lanes...).SetItems(tasks...).SetCollapsed(done, true).
		OnMove(func(board.MoveMsg) tea.Cmd { return nil }).
		OnFold(func(board.FoldMsg) tea.Cmd { return nil }).
		OnActivate(func(e board.ActivateMsg) tea.Cmd { return m.say("opened %s", e.Key) }).
		OnDrop(m.dropped)
	m.bar = help.NewBar(m.ui)
	m.board.Focus()
	return m
}

// say shows what happened, at the bottom of the screen.
func (m *model) say(format string, args ...any) tea.Cmd {
	m.last = fmt.Sprintf(format, args...)
	return nil
}

// dropped runs when a card was moved. A program with a server would store the move here.
func (m *model) dropped(msg board.DropMsg) tea.Cmd {
	switch {
	case msg.Column == done && msg.FromColumn != done:
		return m.say("%s is done", msg.Key)
	case msg.Before != "":
		return m.say("moved %s before %s", msg.Key, msg.Before)
	}
	return m.say("moved %s to the end of %s", msg.Key, msg.Column)
}

// add adds a card to the column and the lane under the cursor.
func (m *model) add() tea.Cmd {
	m.added++
	at := m.board.Cursor()
	it := board.Item{Key: fmt.Sprintf("T-%d", 40+m.added), Title: "A new task", Column: at.Column, Lane: at.Lane}
	if it.Lane == "" {
		it.Lane = platform
	}
	m.board.SetItems(append(m.board.Items(), it)...)
	m.board.SetCursor(it.Key)
	return m.say("added %s", it.Key)
}

// toggleLanes shows the board with lanes, or without them.
func (m *model) toggleLanes() tea.Cmd {
	m.laned = !m.laned
	if m.laned {
		m.board.SetLanes(lanes...)
		return m.say("with lanes")
	}
	m.board.SetLanes()
	return m.say("without lanes")
}

// nextLook changes how the cards look.
func (m *model) nextLook() tea.Cmd {
	m.look = (m.look + 1) % 3
	m.board.Look(m.look)
	return m.say("the cards are %s", m.look)
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m, m.ui.Update(msg) }

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "board"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	footer := bloom.Row(
		bloom.Auto(bloom.Text(" "+m.last+" ·").Style(t.Muted().Italic(true))).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill(), bloom.Column(
		bloom.Fill(bloom.Box(t.Fill().Padding(1, 1, 0, 2), m.board)),
		bloom.Fixed(1, footer),
	)).ID("app").Keys(
		key.Do(m.keys.Add, m.add),
		key.Do(m.keys.Lanes, m.toggleLanes),
		key.Do(m.keys.Look, m.nextLook),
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
