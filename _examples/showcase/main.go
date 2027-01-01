// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command showcase demonstrates much of bloom on one screen, colored with
// bubbletint themes. Choosing a tint in the sidebar recolors everything. The
// panes wave back in with the new colors, and a toast decodes the tint's
// name. A pane dragged by its title floats under the pointer while the others
// fly out of its way. A double click on a title zooms its pane to the full
// width. As the terminal narrows, panes collapse by priority. A tour
// spotlights each part of the screen in turn.
//
// Keys: t and T cycle the tints, ? starts the tour, enter and the arrows step
// it, esc ends it, and q or ctrl+c quits. Everything else is done with the
// mouse. Each key is a bloom/key binding with an ID. The app's are in keys.go,
// and the tour has its own. The styles are made in styles.go, from a
// bloom/style theme of each tint.
package main

import (
	"fmt"
	"image"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/overlay/tour"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// tints are the themes the sidebar offers.
var tints = []*tint.Tint{
	tint.TintTokyoNight,
	tint.TintRosePine,
	tint.TintCatppuccinMocha,
	tint.TintKanagawaWave,
	tint.TintDracula,
	tint.TintNord,
}

// IDs of the panes, for layout animation, for the tour, and for telling which
// pane a dragged title is over.
const (
	paneTints    bloom.ID = "Tints"
	paneActivity bloom.ID = "Activity"
	panePalette  bloom.ID = "Palette"
	paneServices bloom.ID = "Services"
)

type model struct {
	ui     *bloom.Root
	st     styles
	keys   keys
	themes []*style.Theme // the theme of each of tints
	bar    *help.Bar      // the key hints under the panes
	tint   int            // the tint in use, an index into tints

	order   []bloom.ID // the panes right of the sidebar, left to right
	zoomed  bloom.ID   // the pane taking the full width, if any
	zooming bool       // whether the panes glide, as in a zoom, instead of flying

	// The pane being dragged by its title, if any. grab is where in the pane
	// it was grabbed, size is its size when picked up, and at is where the
	// pointer is.
	dragging bloom.ID
	grab     image.Point
	size     image.Point
	at       image.Point
	before   []bloom.ID // the order when it was picked up

	wave anim.Value // the panes' entrance, played again for each tint

	activity activity
	services serviceList
	toast    toast
	tour     *tour.Tour
}

func newModel() *model {
	// Effects that play once run from 0 to 1 at a steady pace. They start at
	// 1, where they have finished, so nothing plays yet.
	effect := func(d time.Duration) anim.Value {
		return anim.NewValue(1, anim.Duration(d), anim.Ease(anim.Linear))
	}
	m := &model{
		keys:  defaultKeys(),
		order: []bloom.ID{paneActivity, panePalette, paneServices},
		wave:  effect(500 * time.Millisecond),
	}
	// Make every tint's theme once. A theme never changes, and the sidebar
	// draws the tones of every tint.
	for _, t := range tints {
		m.themes = append(m.themes, theme.New(t, colorprofile.TrueColor))
	}
	m.st = newStyles(tints[0], m.themes[0], m.themes)
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	m.activity = activity{st: m.st, bars: anim.NewLoop(6 * time.Second)}
	m.services = serviceList{st: m.st}
	m.toast = toast{st: m.st, shown: anim.NewPresence(anim.Spring(9, 0.6)), text: effect(700 * time.Millisecond)}
	m.tour = newTour()
	// The bar makes its hints from the bindings, in the colors of the tint in
	// use.
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.activity.bars.Loop(), m.wave.Play(0, 1))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := tea.Batch(m.ui.Update(msg), m.updateComponents(msg), anim.Update(msg, &m.wave))
	toured, _ := m.tour.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, toured)
}

// updateComponents gives msg to each component. The message may advance a
// component's animations, or be a themeMsg with new styles for it.
func (m *model) updateComponents(msg tea.Msg) tea.Cmd {
	m.services.Update(msg)
	return tea.Batch(m.activity.Update(msg), m.toast.Update(msg))
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	// The bars slow down while the terminal is not focused.
	v.ReportFocus = true
	return v
}

// handlers returns the app's bindings, for the outermost node.
func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.NextTint, func() tea.Cmd { return m.switchTint(m.tint + 1) }),
		key.Do(m.keys.PrevTint, func() tea.Cmd { return m.switchTint(m.tint - 1) }),
		key.Do(m.keys.Tour, m.tour.Start),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

// switchTint changes to tint i, wrapping around at either end, and waves the
// panes back in with its colors. It changes the theme at once and not with a
// command. Several presses of t that arrive together therefore each move on
// by one tint.
func (m *model) switchTint(i int) tea.Cmd {
	m.tint = (i + len(tints)) % len(tints)
	m.st = newStyles(tints[m.tint], m.themes[m.tint], m.themes)

	// Each component keeps its own copy of the styles, and takes the new ones
	// from a themeMsg.
	themed := m.updateComponents(themeMsg{st: &m.st})

	// The view paints the screen with the theme's background. The root needs
	// the theme too, for effects that blend toward its colors, for example
	// the tour's spotlight.
	m.ui.SetTheme(m.st.theme)
	return tea.Batch(
		themed,
		m.wave.Play(0, 1),
		m.toast.notify("✦ "+m.st.tint.DisplayName),
	)
}

// themeMsg gives a component the styles of a new theme, which the component
// copies. Every component checks every message for it, so it holds a pointer
// to stay small.
type themeMsg struct{ st *styles }

// layout places the panes in a row under the header. The dragged pane, if
// any, goes over them, and the toast and the tour go over that.
func (m *model) layout() bloom.Child {
	row := []bloom.Child{m.slot(paneTints)}
	for _, id := range m.order {
		row = append(row, m.slot(id))
	}

	// Each theme's colors wave in, over its own background.
	body := bloom.Child(bloom.Box(m.st.base, bloom.Row(row...).Gap(1)))
	if m.wave.Animating() {
		body = bloom.Transition(m.wave.Float(), body, fx.Wave{From: fx.Left})
	}

	header := bloom.Row(
		bloom.Text("❀ bloom").Style(m.st.logo),
		bloom.Text("showcase").Style(m.st.muted),
		bloom.Space(),
		feedback.NewBadge(m.st.tint.DisplayName).Tone(style.Primary).Variant(style.Solid),
	).Gap(1)

	screen := bloom.Box(m.st.screen, bloom.Column(
		header,
		bloom.Fill(body),
		// Show the keys, then what the mouse does, which is cut first when
		// there is no room.
		bloom.Fixed(1, bloom.Row(
			m.bar,
			bloom.Fill(bloom.Text(" · drag a title to move a pane · double click it to zoom").Style(m.st.muted).Truncate()),
		)),
	))
	layers := []bloom.LayerNode{m.toast.Layer()}
	if !m.dragging.IsZero() {
		layers = append([]bloom.LayerNode{m.dragLayer()}, layers...)
	}
	return bloom.Overlay(m.tour.Attach(bloom.Overlay(screen, layers...))).Keys(m.handlers()...)
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithFPS(60), tea.WithFilter(bloom.ThrottleMouse(15*time.Millisecond)))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
