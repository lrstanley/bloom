// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command dashboard demonstrates a busy screen redrawn at up to 120 frames a
// second, as a dashboard of services. It has a sidebar that springs open and
// shut, live sparklines, a log stream, and a scrolling table. A confirmation
// dialog slides up over a dimmed backdrop, and a toast shows each cell
// effect. The status bar shows how long the layout engine took to draw the
// last frame.
//
// Keys: up/down select, enter restarts the selected service, tab moves focus,
// ctrl+b toggles the sidebar, 1-6 show a toast with each effect, ? lists
// every key, q quits. Everything can be clicked, including the key hints in
// the status bar, which the help petal makes from the bindings.
//
// Each key is a bloom/key binding with an ID. The app's are in keys.go, and
// each component's are in its own file. The styles are made from a
// bloom/style theme in styles.go.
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
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

var services = []string{
	"api", "auth", "billing", "cache", "gateway",
	"ingest", "mailer", "search", "storage", "worker",
}

// IDs of the panes, for focus and layout animation.
const (
	paneSidebar bloom.ID = "sidebar"
	paneMain    bloom.ID = "main"
	paneTable   bloom.ID = "table"
	paneLogs    bloom.ID = "logs"
)

type tickMsg time.Time

type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	focus bloom.Focus
	bar   *nav.StatusBar
	hints *help.Bar     // the status bar's key hints, made from the bindings
	help  *help.Overlay // lists every key, opened with ?
	frame int
	drawn time.Duration // time the last frame took to lay out and draw

	metrics  metrics
	sidebar  sidebar
	logs     logs
	confirm  *overlay.Dialog // the restart dialog
	toast    toast
	requests *requests
}

func newModel() *model {
	m := &model{st: newStyles(theme.New(tint.TintAtomOneDark, colorprofile.TrueColor)), keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme), bloom.WithFocus(&m.focus))
	m.sidebar = sidebar{st: m.st, keys: defaultSidebarKeys(), open: true}
	m.metrics = newMetrics()
	m.logs = logs{st: m.st}
	m.requests = newRequests(&m.sidebar.selected)
	m.confirm = overlay.NewDialog(m.ui, "").
		Tone(style.Warning).
		Detail("In-flight requests will be drained first.").
		Action("Restart", key.New("confirm.restart", "restart", "r"), m.restart).
		Focus(&m.focus).
		Decorate(func(l bloom.LayerNode) bloom.LayerNode {
			slide := []anim.Option{anim.Duration(220 * time.Millisecond), anim.FPS(120)}
			return l.Backdrop(fx.Dim{Amount: 0.55}, fx.Desaturate{Amount: 0.7}).
				Shadow(2, 1, fx.Dim{Amount: 0.6}).
				Enter(slide, fx.Slide{From: fx.Bottom}, fx.Fade{})
		})
	m.toast = toast{
		st:   m.st,
		keys: defaultToastKeys(),
		shown: anim.NewPresence(
			anim.Duration(500*time.Millisecond),
			anim.Ease(anim.Linear),
			anim.FPS(120),
		),
	}
	m.bar = nav.NewStatusBar()
	m.hints = help.NewBar(m.ui).Annotate(m.annotate)
	m.help = help.NewOverlay(m.ui)
	m.focus.Set(paneTable)
	return m
}

func tick() tea.Cmd {
	return tea.Tick(time.Second/30, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), tick()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	switch msg := msg.(type) {
	case tickMsg:
		m.frame++
		m.metrics.tick(m.frame)
		m.requests.tick(m.frame)
		if m.frame%6 == 0 {
			at := time.Time(msg).Format("15:04:05")
			svc := services[m.frame%len(services)]
			m.logs.add(fmt.Sprintf("%s  %-8s %3dms  200 OK", at, svc, 8+m.frame%91))
		}
		cmds = append(cmds, tick())
	}
	cmd, _ := m.confirm.Update(msg, m.ui.Frame())
	return m, tea.Batch(append(cmds, cmd, anim.Update(msg, &m.toast.shown))...)
}

func (m *model) View() tea.View {
	start := time.Now()
	v := m.ui.View(m.layout())
	m.drawn = time.Since(start)
	return v
}

// handlers returns the bindings for the outermost node: the app's, the
// sidebar's and the toast's. The sidebar's are here because they must work
// whichever pane has focus, and on the sidebar's own pane they would work
// only while it has focus. The toast's are here because the toast has no node
// while it is hidden.
func (m *model) handlers() []key.Handler {
	// Keep this order, because the status bar lists the keys in it.
	hs := m.sidebar.handlers()
	hs = append(hs,
		key.Do(m.keys.Restart, func() tea.Cmd {
			return m.confirm.Title("Restart " + services[m.sidebar.selected] + "?").Open()
		}),
		key.Do(m.keys.Sidebar, func() tea.Cmd { m.sidebar.open = !m.sidebar.open; return nil }),
	)
	hs = append(hs, m.toast.handlers()...)
	return append(hs, key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }))
}

// annotate keeps the status bar short. It shows the effects' keys as one
// hint, "1-6 effects", and labels tab "focus".
func (m *model) annotate(h *help.Hint) {
	effects := m.toast.keys.Effects
	switch h.ID {
	case effects[0].ID:
		h.Help, h.Label = effects[0].HelpKey()+"-"+effects[len(effects)-1].HelpKey(), "effects"
	case m.ui.FocusKeys().Next.ID:
		h.Label = "focus"
	default:
		for _, b := range effects[1:] {
			h.Secondary = h.Secondary || h.ID == b.ID
		}
	}
}

// restart restarts the selected service.
func (m *model) restart(overlay.AnswerMsg) tea.Cmd {
	m.logs.add(fmt.Sprintf("restarting %s…", services[m.sidebar.selected]))
	return nil
}

// layout places the components on the screen.
func (m *model) layout() bloom.Child {
	title := fmt.Sprintf("◆ fleet  ·  %d services  ·  %s", len(services), services[m.sidebar.selected])

	// The sidebar and the content beside it use the same spring, so they move
	// together as the sidebar opens and shuts.
	spring := []anim.Option{anim.Spring(14, 0.8), anim.FPS(120)}
	sidebarWidth := 0
	if m.sidebar.open {
		sidebarWidth = 22
	}
	sidebar := bloom.Fixed(sidebarWidth, bloom.Box(m.panel(paneSidebar), &m.sidebar)).
		ID(paneSidebar).
		Focusable().
		Collapsible(1).
		Animate(spring...)

	m.requests.follow(m.sidebar.selected)
	requests := bloom.Fill(bloom.Box(m.panel(paneTable), m.requests.table)).
		ID(paneTable).
		Focusable().
		Min(30)
	logs := bloom.Fixed(46, bloom.Box(m.panel(paneLogs), &m.logs)).
		ID(paneLogs).
		Focusable().
		Collapsible(2)
	content := bloom.Fill(bloom.Column(
		m.metrics,
		bloom.Fill(bloom.Row(requests, logs).Gap(1)),
	)).ID(paneMain).Min(40).Animate(spring...)

	base := bloom.Column(
		bloom.Text(title).Style(m.st.header),
		bloom.Fill(bloom.Row(sidebar, content).Gap(1)),
		m.bar.Left(nav.Segment{Child: m.hints, MinWidth: 12}).Right(
			nav.Segment{Text: fmt.Sprintf("frame %.2fms", ms(m.drawn))},
			nav.Segment{Text: fmt.Sprintf("%.1f%% of 120fps", 100*ms(m.drawn)/8.33)},
		),
	)
	// The help overlay goes over everything, and ? opens it from anywhere.
	page := m.confirm.Attach(bloom.Overlay(base, m.toast.Layer()))
	return m.help.Attach(bloom.Overlay(page).Keys(m.handlers()...))
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// panel returns the frame style of pane id, which shows whether the pane has
// focus.
func (m *model) panel(id bloom.ID) lipgloss.Style {
	if m.focus.Is(id) {
		return m.st.focused
	}
	return m.st.panel
}

func main() {
	if _, err := tea.NewProgram(newModel(), tea.WithFPS(120)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
