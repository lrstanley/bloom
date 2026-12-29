// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command ratings is a tour of the rating petal, which picks a score or only
// shows one. It reviews a coffee. Each row has the user's score, and the
// average of everyone's, which can't be changed and follows the user's:
//
//   - overall, in stars, with a word for each score
//   - taste, in half stars
//   - love, in hearts
//   - body, in dots
//   - value, in symbols that the program sets
//
// Submitting the review makes the user's scores read-only too, until it's
// edited again. The bar at the bottom is the help petal's, with the keys that
// work now.
//
// Keys: tab and shift+tab move between the scores. Left and right step, a digit
// picks a score, and 0 clears it. Enter submits or edits the review, and
// q or ctrl+c quits. The symbols fill up to the pointer, and a click picks
// that score. A click on the score there is clears it.
package main

import (
	"fmt"
	"os"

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

// The app's own keys, on the outermost node.
var (
	submit = key.Register(key.New("app.submit", "submit or edit", "enter"))
	quit   = key.Register(key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1))
)

// score is a row: the user's score, and the average of it and the others'.
type score struct {
	name          string
	mine, average *control.Rating
	others        float64 // the average without the user's
	count         int     // how many others there are
}

// refresh works the average out again.
func (s *score) refresh() {
	sum, n := s.others*float64(s.count), s.count
	if v := s.mine.Value(); v > 0 {
		sum, n = sum+v, n+1
	}
	s.average.SetValue(sum / float64(n)).Count(n)
}

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	theme  *style.Theme
	scores []*score
	sent   bool
	bar    *help.Bar
}

func newModel() *model {
	m := &model{theme: theme.New(tint.TintTokyoNight, colorprofile.TrueColor)}
	m.ui = bloom.New(bloom.WithTheme(m.theme), bloom.WithFocus(&m.focus))
	m.bar = help.NewBar(m.ui)

	words := []string{"not rated", "undrinkable", "weak", "decent", "good", "outstanding"}
	squares := func(sc style.Scope) control.RatingStyles {
		st := control.RatingStylesFor(sc, control.RatingDots, style.Success)
		st.Glyphs = control.RatingGlyphs{Full: "■", Half: "◧", Empty: "□"}
		return st
	}
	add := func(name string, others float64, count int, set func(r *control.Rating)) {
		s := &score{name: name, others: others, count: count}
		s.mine = control.NewRating().SetID(bloom.ID(name)).FocusFrom(&m.focus).ShowValue(true).
			OnChange(func(control.RatingMsg) tea.Cmd { s.refresh(); return nil })
		s.average = control.NewRating().ReadOnly(true).ShowValue(true)
		set(s.mine)
		set(s.average)
		s.refresh()
		m.scores = append(m.scores, s)
	}
	add("overall", 4.2, 1283, func(*control.Rating) {})
	add("taste", 4.4, 7, func(*control.Rating) {})
	add("love", 3.1, 9, func(r *control.Rating) { r.Look(control.RatingHearts) })
	add("body", 3.6, 4, func(r *control.Rating) { r.Look(control.RatingDots) })
	add("value", 2.4, 5, func(r *control.Rating) { r.StylesFunc(squares) })
	m.scores[0].mine.Format(func(v float64) string { return words[int(v)] })
	m.scores[1].mine.Half(true)

	m.scores[0].mine.Focus()
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) { return m, m.ui.Update(msg) }

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// toggle submits the review, or goes back to editing it.
func (m *model) toggle() tea.Cmd {
	m.sent = !m.sent
	for _, s := range m.scores {
		s.mine.ReadOnly(m.sent)
	}
	return m.scores[0].mine.Focus()
}

func (m *model) layout() bloom.Child {
	row := func(name, mine, average bloom.Child) bloom.Child {
		return bloom.Row(bloom.Fixed(9, name), bloom.Fixed(24, mine), bloom.Fill(average)).Gap(1)
	}
	muted := func(s string) bloom.Child { return bloom.Text(s).Style(m.theme.Muted()).NoWrap() }

	mine := "you"
	if m.sent {
		mine = "you, submitted"
	}
	rows := []bloom.Child{row(nil, muted(mine), muted("everyone"))}
	for _, s := range m.scores {
		rows = append(rows, row(muted(s.name), s.mine, s.average))
	}
	return bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 3), bloom.Column(
			bloom.Text("Ethiopia Guji, washed").Style(m.theme.Heading()),
			bloom.Column(rows...).Gap(1),
		).Gap(1))),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().Padding(0, 1), m.bar)),
	).Keys(
		key.Do(submit, m.toggle),
		key.Do(quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
