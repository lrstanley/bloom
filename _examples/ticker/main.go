// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command ticker shows looping animation sequences in a mock market ticker.
//
// A headline bar scrolls across the window. The watchlist cuts long names
// off with "…", except for the selected one, which scrolls. A banner slides
// in, holds, and slides out again. Each of these is a looping [anim.Sequence]
// or an [anim.Presence], so the program needs no timers of its own. While the
// feed is live, a dot pulses, which is a feedback petal.
//
// Keys: up/down select, b shows a banner, space pauses the motion, q quits.
// Items can be clicked.
//
// The keys are bloom/key bindings. The watchlist's are on the watchlist,
// in watchlist.go. The app's and the banner's are on the outermost node,
// in keys.go and banner.go. The styles are made from a bloom/style theme
// in styles.go.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// headlines scroll along the headline bar, one after another.
var headlines = []string{
	"Central bank holds rates steady, citing stubborn services inflation",
	"Chipmaker beats estimates as demand for datacenter accelerators doubles",
	"Oil slips for a third session on weaker than expected import figures",
	"Regulators approve the long-awaited merger of two regional lenders",
}

type model struct {
	ui       *bloom.Root
	st       styles
	keys     keys
	listKeys listKeys
	bar      *help.Bar // lists the keys, from the bindings

	selected int
	paused   bool

	headline anim.Sequence // 0 to 1, once around the headline bar, looping
	name     anim.Sequence // 0 to 1, once around the selected name
	live     *feedback.Dot // pulses while the feed isn't paused
	banner   banner
}

func newModel() *model {
	linear := []anim.Option{anim.Ease(anim.Linear), anim.FPS(60)}
	m := &model{
		st:       newStyles(theme.New(tint.TintNightOwl, colorprofile.TrueColor)),
		keys:     defaultKeys(),
		listKeys: defaultListKeys(),
		headline: anim.NewLoop(24*time.Second, anim.FPS(60)),
		// The name waits a moment, cut off, before it starts to scroll.
		name: anim.NewSequence(0,
			anim.Jump(0),
			anim.Hold(900*time.Millisecond),
			anim.To(1, anim.Duration(7*time.Second)),
		).With(linear...),
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	m.live = feedback.NewDot("live").Styles(m.st.live)
	m.banner = newBanner()
	m.banner.setStyles(m.st)
	m.bar = help.NewBar(m.ui).Styles(m.st.keys)
	return m
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.play())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	live, _ := m.live.Update(msg)
	return m, tea.Batch(m.ui.Update(msg), live, anim.Update(msg, &m.headline, &m.name, &m.banner.presence))
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	// Focus reports let the loops slow down while the terminal is
	// not focused.
	v.ReportFocus = true
	return v
}

// handlers returns the handlers for the outermost node. They include the
// banner's, because the banner's own layer isn't there while it is hidden.
func (m *model) handlers() []key.Handler {
	return append([]key.Handler{
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Pause, m.togglePause),
	}, m.banner.handlers()...)
}

// togglePause pauses the motion, or starts it again.
func (m *model) togglePause() tea.Cmd {
	m.paused = !m.paused
	if m.paused {
		m.headline.Stop()
		m.name.Stop()
		return m.live.SetLive(false)
	}
	return m.play()
}

// play starts the loops that run while the feed is live.
func (m *model) play() tea.Cmd {
	return tea.Batch(m.headline.Loop(), m.name.Loop(), m.live.SetLive(true))
}

// stepItem moves the selection by the given number of rows, wrapping around.
func (m *model) stepItem(by int) tea.Cmd {
	return m.selectItem((m.selected + len(stocks) + by) % len(stocks))
}

// selectItem selects item i. Its name scrolls from the start, unless the
// motion is paused.
func (m *model) selectItem(i int) tea.Cmd {
	m.selected = i
	if m.paused {
		return nil
	}
	return m.name.Loop()
}

// phase returns how far along a looping sequence is. While the motion is
// paused it returns 0, so that names are shown cut off and the headlines
// stay still.
func (m *model) phase(s *anim.Sequence) float64 {
	if m.paused {
		return 0
	}
	return s.Float()
}

// layout places the title bar and the headlines above the watchlist, the
// keys at the bottom, and the banner over everything.
func (m *model) layout() bloom.Child {
	title := bloom.Box(m.st.header, bloom.Row(bloom.Text("◆ markets").Style(m.st.title), bloom.Space(), m.live))

	const sep = "  ◆  "
	feed := bloom.Marquee(strings.Join(headlines, sep), m.phase(&m.headline)).Gap(sep).Style(m.st.bar)
	news := bloom.Row(
		feedback.NewBadge("NEWS").Tone(style.Warning).Variant(style.Solid),
		bloom.Fill(feed),
	)

	list := watchlist{
		st: &m.st, keys: &m.listKeys, selected: m.selected, phase: m.phase(&m.name),
		pick: m.selectItem, step: m.stepItem,
	}
	base := bloom.Column(
		title,
		news,
		bloom.Fill(bloom.Box(m.st.panel, list)),
		m.bar,
	)

	return bloom.Overlay(base, m.banner.Layer(stocks[m.selected].name)).Keys(m.handlers()...)
}

func main() {
	if _, err := tea.NewProgram(newModel(), tea.WithFPS(120)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
