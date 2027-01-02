// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command effects is a gallery of cell effects.
//
// Every card runs its effect as a transition, in and out on a loop, all
// driven by one animated value. Two of the effects are custom ones written
// with fx.Func, and one card is drawn pixel by pixel with a bloom.Pixmap.
// The backdrops example shows the backdrop effects.
//
// Keys, bound in keys.go: space pauses, q quits.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

const sampleText = "The quick brown fox\njumps over the lazy\ndog. 0123456789 ✓"

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys
	bar  *help.Bar // lists the keys, in the status line

	gallery []galleryCard // the cards, each with its effects
	t       anim.Sequence // the gallery's progress: in and out, holding at each end
	phase   anim.Sequence // the plasma's phase
	paused  bool
}

func newModel() *model {
	m := &model{
		st:   newStyles(theme.New(tint.TintDracula, colorprofile.TrueColor)),
		keys: defaultKeys(),
		t: anim.NewSequence(0,
			anim.To(1), anim.Hold(700*time.Millisecond),
			anim.To(0), anim.Hold(700*time.Millisecond),
		).With(anim.Duration(1400*time.Millisecond), anim.Ease(anim.InOutCubic)),
		phase: anim.NewLoop(26 * time.Second),
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	m.bar = help.NewBar(m.ui)
	// The effects blend raw colors rather than styles. Take the page's text
	// color and the primary tone from the theme's palette.
	p := m.st.theme.Palette()
	m.gallery = newGallery(p.Background.Text.Color, p.Background.Primary.Text.Color)
	return m
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.t.Loop(), m.phase.Loop()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, tea.Batch(m.ui.Update(msg), anim.Update(msg, &m.t, &m.phase))
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

// pause pauses the gallery, or plays it again.
func (m *model) pause() tea.Cmd {
	m.paused = !m.paused
	if m.paused {
		m.t.Stop()
		m.phase.Stop()
		return nil
	}
	return tea.Batch(m.t.Loop(), m.phase.Loop())
}

// layout places the cards in a grid above the status line.
func (m *model) layout() bloom.Child {
	t := m.t.Float()
	cards := make([]bloom.Child, 0, len(m.gallery)+1)
	for _, g := range m.gallery {
		text := bloom.Text(sampleText).Style(m.st.sample)
		cards = append(cards, m.st.card(g.name, bloom.Transition(t, text, g.effects...)))
	}
	cards = append(cards, m.st.card("Pixels + Fade", bloom.Transition(t, plasma(m.phase.Float()), fx.Fade{})))

	// The bar lists the keys from the bindings below. The gallery's progress
	// is shown before it.
	status := bloom.Row(bloom.Text(fmt.Sprintf(" t = %.2f · ", t)).Style(m.st.status), bloom.Fill(m.bar))
	return bloom.Column(
		bloom.Fill(bloom.Grid(3, cards...).Gap(1, 0)),
		bloom.Fixed(1, status),
	).Keys(
		key.Do(m.keys.Pause, m.pause),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel(), tea.WithFPS(60)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
