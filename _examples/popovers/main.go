// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command popovers is a tour of the overlay petal's popovers and hover cards,
// on a list of issues:
//
//   - Filter opens a popover with a small form, a choice and an input. They
//     filter the list as they change.
//   - Sort opens one without an arrow, which closes once an order is chosen.
//   - The people that issues are assigned to have a hover card. It is one
//     borderless popover for the whole list, which opens above the person that
//     the pointer rests on, or below where there's no room above. The pointer can
//     move into it, to press its button.
//
// Keys: tab and shift+tab move the focus, and enter opens the popover of the
// focused button. A person's card opens once the focus rests on them, and enter
// moves into it. Esc closes what's open, as does a click anywhere else, and
// ctrl+c quits.
package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// quit is a priority binding on a chord, which works while typing.
var quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithPriority())

type person struct {
	handle, name, role, place string
	online                    bool
}

var (
	ana  = &person{"ana", "Ana", "Maintainer · 214 commits", "Lisbon", true}
	tomo = &person{"tomo", "Tomo", "Contributor · 38 commits", "Osaka", false}
	wren = &person{"wren", "Wren", "Designer · 61 commits", "Leeds", true}
)

// status is which issues the filter lets through.
type status int

const (
	anyStatus status = iota
	open
	merged
)

// issue is an issue, with the link to the person it's assigned to.
type issue struct {
	number int
	title  string
	merged bool
	who    *person
	link   *control.Button
}

// key is the issue's key in the hover card that the list shares.
func (it *issue) key() string { return strconv.Itoa(it.number) }

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	issues []*issue

	filterButton, sortButton *control.Button
	filter, sort             *overlay.Popover
	status                   *control.Choice[status]
	assignee                 *input.Text
	byTitle                  *control.Choice[bool]

	card  *overlay.Popover // of the person that an issue is assigned to
	visit *control.Button  // in the card

	bar  *help.Bar
	last string
}

func newModel() *model {
	t := theme.New(tint.TintCatppuccinMocha, colorprofile.TrueColor)
	m := &model{theme: t, last: "rest the pointer on a name"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	m.filter = overlay.NewPopover().Focus(&m.focus)
	m.filterButton = m.button("Filter ▾").OnPress(m.filter.Toggle)
	m.status = control.NewChoice(
		control.Option[status]{Value: anyStatus, Label: "any"},
		control.Option[status]{Value: open, Label: "open"},
		control.Option[status]{Value: merged, Label: "merged"},
	).FocusFrom(&m.focus)
	m.assignee = input.NewText().Placeholder("anyone").FocusFrom(&m.focus)

	m.sort = overlay.NewPopover().Arrow(false).Focus(&m.focus)
	m.sortButton = m.button("Sort ▾").OnPress(m.sort.Toggle)
	m.byTitle = control.NewChoice(
		control.Option[bool]{Label: "newest", Key: "n"},
		control.Option[bool]{Value: true, Label: "title", Key: "t"},
	).FocusFrom(&m.focus).OnChange(func(control.ChoiceMsg[bool]) tea.Cmd { return m.sort.Close() })

	m.issues = []*issue{
		{number: 231, title: "Flip popovers at the screen's edge", who: ana},
		{number: 228, title: "Arrow keys skip the last row", who: tomo, merged: true},
		{number: 224, title: "Dim the page behind a dialog", who: wren},
		{number: 219, title: "Spinner stops after a resize", who: ana, merged: true},
		{number: 213, title: "Colors for light terminals", who: wren, merged: true},
		{number: 207, title: "Wrap long labels in the tree", who: tomo},
	}
	m.card = overlay.NewHoverCard().Look(overlay.Borderless).Focus(&m.focus)
	for _, it := range m.issues {
		it.link = m.button("@" + it.who.handle).Tone(style.Info).Variant(style.Link).OnPress(m.card.For(it.key()).Toggle)
	}
	m.visit = m.button("View profile").Tone(style.Info).Variant(style.Link).OnPress(func() tea.Cmd {
		for _, it := range m.issues {
			if it.key() == m.card.Key() {
				m.last = "opened the profile of " + it.who.name
			}
		}
		return m.card.Close()
	})
	return m
}

func (m *model) button(label string) *control.Button {
	return control.NewButton(label).FocusFrom(&m.focus)
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	if msg, ok := msg.(overlay.ClosedMsg); ok && msg.Reason != overlay.Closed && msg.Reason != overlay.Moved {
		m.last = "closed: " + msg.Reason.String()
	}
	typed, _ := m.assignee.Update(msg, m.ui.Frame()) // for text pasted in the terminal
	cmds = append(cmds, typed)
	// The popovers come last, once everything else has moved the focus.
	for _, p := range []*overlay.Popover{m.filter, m.sort, m.card} {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

// shown returns the issues that pass the filter, in the order chosen.
func (m *model) shown() []*issue {
	want, _ := m.status.Value()
	var out []*issue
	for _, it := range m.issues {
		if (want == anyStatus || it.merged == (want == merged)) &&
			strings.HasPrefix(it.who.handle, strings.ToLower(m.assignee.Value())) {
			out = append(out, it)
		}
	}
	if byTitle, _ := m.byTitle.Value(); byTitle {
		slices.SortFunc(out, func(a, b *issue) int { return cmp.Compare(a.title, b.title) })
	}
	return out
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "popovers"
	return v
}

func (m *model) layout() bloom.Child {
	t := m.theme
	over := t.On(style.Overlay)
	issues := m.shown()
	rows := make([]bloom.Child, 0, len(issues))
	for _, it := range issues {
		state := feedback.NewDot("open").Tone(style.Success)
		if it.merged {
			state = feedback.NewDot("merged").Tone(style.Secondary)
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Fixed(4, bloom.Text(fmt.Sprintf("#%d", it.number)).Style(t.Subtle())),
			bloom.Fill(bloom.Text(it.title).Style(t.Text()).Truncate()),
			bloom.Fixed(8, state),
			bloom.Fixed(8, m.card.For(it.key()).Attach(it.link, m.profile(it.who))),
		).Gap(2)))
	}

	fields := bloom.Column(
		bloom.Text("Status").Style(over.Muted()),
		bloom.Auto(m.status),
		bloom.Text("Assignee").Style(over.Muted()),
		bloom.Row(bloom.Fixed(24, m.assignee)),
		bloom.Text("esc to close").Style(over.Subtle()),
	)
	toolbar := bloom.Row(
		bloom.Auto(m.filter.Attach(m.filterButton, fields)),
		bloom.Auto(m.sort.Attach(m.sortButton, m.byTitle)),
		bloom.Space(),
		bloom.Auto(bloom.Text(fmt.Sprintf("%d of %d issues", len(issues), len(m.issues))).Style(t.Muted())),
	).Gap(1)
	footer := bloom.Row(
		bloom.Auto(bloom.Text(m.last+" ·").Style(t.Muted().Italic(true)).Truncate()).Min(12),
		bloom.Fill(m.bar),
	).Gap(1)
	return bloom.Box(t.Fill().Padding(1, 2), bloom.Column(
		bloom.Fixed(1, toolbar),
		bloom.Fixed(1, nil),
		bloom.Fill(bloom.Column(rows...).Gap(1)),
		bloom.Fixed(1, footer),
	)).Keys(key.Do(quit, func() tea.Cmd { return tea.Quit }))
}

// profile returns what the hover card shows of p. It is only built for the row
// that the card is open for.
func (m *model) profile(p *person) bloom.Child {
	return bloom.LayoutFunc(func(bloom.Context) bloom.Child {
		over := m.theme.On(style.Overlay)
		presence := feedback.NewDot("online").Tone(style.Success)
		if !p.online {
			presence = feedback.NewDot("away")
		}
		return bloom.Column(
			bloom.Row(
				bloom.Auto(bloom.Text(p.name).Style(over.Heading())),
				bloom.Auto(bloom.Text("@"+p.handle).Style(over.Muted())),
			).Gap(2),
			bloom.Text(p.role).Style(over.Muted()),
			bloom.Auto(presence.Note(p.place)),
			bloom.Auto(m.visit),
		)
	})
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
