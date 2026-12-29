// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command golens demonstrates a tree that grows sideways, by exploring the
// call graph of a Go project. The first column holds the project's entry
// points, which are the functions that nothing else in the project calls.
// Each step to the right shows what the selected function calls. The columns
// before it stay for context, and siblings glide out of the way as a branch
// opens. The path to the selected function is at the top, in the breadcrumbs
// petal, which go back to any function on it, or to another called beside it.
// The sidebar shows the selected function's signature and doc comment.
//
// Enter opens the function's code between the functions that call it and
// those it calls, with each call site of the selected callee marked. Pressing
// enter again, or clicking a marked name, walks into the callee. / searches
// every function, and jumps to the one picked by the shortest path from an
// entry point.
//
//	go run ./golens [dir] [packages]
//
// dir defaults to the current directory, and packages defaults to ./... from
// dir.
//
// The styles come from a bloom/style theme, in styles.go. The key bindings
// are in keys.go, grouped by scope, and each scope is on its own node. The
// app's bindings are on the outermost node, and the tree's are on the tree.
// The code view's and search's are on their layers, which are modal. While
// one of those layers is open, only its own bindings and the app's priority
// quit binding work.
//
// Keys: arrows or hjkl walk the tree, enter opens the code, tab switches
// between callers and callees in the code view, esc goes back, / searches,
// and q or ctrl+c quits. ? lists every key. Clicks select, double clicks
// open, and the wheel scrolls. The help petal draws the keys in the footers,
// from the bindings in effect.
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
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback/alert"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

type loadedMsg struct {
	prog *program
	err  error
}

// model is the state of the program: the project once it has loaded, the
// function selected in the tree (tree.go), the code view (code.go), and
// search (search.go). The code view and search open over the tree.
type model struct {
	ui   *bloom.Root
	st   styles
	keys keys

	dir      string
	patterns []string
	prog     *program
	failed   *alert.Alert  // why the project didn't load, or nil
	shimmer  anim.Sequence // the loading skeleton's shimmer
	intro    anim.Value    // the tree's entrance once loaded

	// path leads to the selected function. It holds the index of a root, then
	// the index of a callee of each function in turn. Every function on the
	// path is expanded.
	path   []int
	camX   int        // the graph's scroll across, in cells
	camY   int        // the graph's scroll down, in cells
	reveal anim.Value // the preview column's entrance, played on each move

	code      anim.Presence // the code view
	focus     pane
	calleeSel int // the selected callee in the code view
	callerSel int // the selected caller in the code view
	codeOff   int // the first line of code shown
	swap      anim.Value
	swapFrom  bloom.Direction // the side new code slides in from

	search  anim.Presence
	query   *input.Text              // the search input, made with the results
	bars    [2]*help.Bar             // the footers, under the tree and under the code
	crumbs  [2]*nav.Breadcrumbs[*fn] // the path at the top, over the tree and over the code
	help    *help.Overlay            // lists every key, opened with ?
	results *collection.Model        // the search results, made when search first opens
}

func newModel(dir string, patterns ...string) *model {
	effect := func(d time.Duration) anim.Value {
		return anim.NewValue(1, anim.Duration(d), anim.Ease(anim.OutCubic))
	}
	tn := tint.TintKanagawaDragon
	m := &model{
		st:       newStyles(theme.New(tn, colorprofile.TrueColor), tn),
		keys:     defaultKeys(),
		dir:      dir,
		patterns: patterns,
		shimmer:  anim.NewLoop(1400 * time.Millisecond),
		intro:    effect(600 * time.Millisecond),
		reveal:   effect(220 * time.Millisecond),
		swap:     effect(260 * time.Millisecond),
		code:     anim.NewPresence(anim.Duration(320*time.Millisecond), anim.Ease(anim.InOutCubic)),
		search:   anim.NewPresence(anim.Duration(180 * time.Millisecond)),
	}
	m.ui = bloom.New(bloom.WithTheme(m.st.theme))
	for i := range m.bars {
		m.bars[i] = help.NewBar(m.ui).Annotate(m.annotate).StylesFunc(m.barStyles)
		m.crumbs[i] = m.newCrumbs()
	}
	m.help = help.NewOverlay(m.ui)
	return m
}

// Init loads the project in the background while the skeleton shimmers.
func (m *model) Init() tea.Cmd {
	return tea.Batch(m.ui.Init(), m.shimmer.Loop(), func() tea.Msg {
		prog, err := analyze(m.dir, m.patterns...)
		return loadedMsg{prog: prog, err: err}
	})
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, c := range m.crumbs {
		cmd, _ := c.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.follow()
	case loadedMsg:
		m.shimmer.Stop()
		m.prog = msg.prog
		if msg.err != nil {
			m.failed = alert.New("couldn't load " + m.dir).Text(msg.err.Error()).
				Tone(style.Danger).Look(alert.Bordered)
		}
		if m.prog != nil && len(m.prog.roots) > 0 {
			m.path = []int{0}
			m.follow()
			cmds = append(cmds, m.intro.Play(0, 1))
		}
	case tea.PasteMsg, tea.ClipboardMsg:
		// Text pasted from the terminal arrives in its own message. While
		// search shows, it goes to the query.
		if m.search.Visible() {
			qcmd, _ := m.query.Update(msg, m.ui.Frame())
			cmds = append(cmds, qcmd)
		}
	}
	cmds = append(cmds, anim.Update(msg, &m.shimmer, &m.intro, &m.reveal, &m.code, &m.swap, &m.search))
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View {
	return m.ui.View(m.layout())
}

func quit() tea.Cmd { return tea.Quit }

// appHandlers returns the app's bindings, for the outermost node. Esc also
// quits until the project has loaded, or if the project has no functions.
func (m *model) appHandlers() []key.Handler {
	k := m.keys.app
	hs := []key.Handler{key.Do(k.Quit, quit)}
	if m.prog == nil || len(m.prog.roots) == 0 {
		hs = append(hs, key.Do(k.Close, quit))
	}
	return hs
}

// layout places the bars, the sidebar, and the tree, with the code view and
// search in layers over them. Until the project has loaded, it shows the
// loading skeleton. If there is nothing to show, it says why.
//
// The app's bindings go on the outermost node. The tree's bindings go on the
// column that holds the bars and tree, beneath the layers. The code view and
// search are modal, so while one is open it keeps keys from the tree.
func (m *model) layout() bloom.Child {
	switch {
	case m.failed != nil:
		return bloom.Centered(bloom.Box(lipgloss.NewStyle().Width(min(80, m.ui.Size().W-4)), m.failed)).Keys(m.appHandlers()...)
	case m.prog == nil:
		return m.loading().Keys(m.appHandlers()...)
	case len(m.prog.roots) == 0:
		return bloom.Centered(bloom.Text("no functions in " + m.dir).Style(m.st.muted)).Keys(m.appHandlers()...)
	}

	base := bloom.Column(
		bloom.Fixed(1, m.topbar(m.crumbs[0])),
		bloom.Fill(bloom.Row(
			bloom.Fixed(sidebarW, sidebar{st: &m.st, f: m.cur()}).Collapsible(1),
			bloom.Fill(m.graph()).Min(minGraph),
		).Gap(1)),
		bloom.Fixed(1, m.bars[0]),
	).Keys(m.treeHandlers()...)
	// The code view and search are built only while they show.
	code, search := bloom.Child(bloom.Text("")), bloom.Child(bloom.Text(""))
	if m.code.Visible() {
		code = m.codeView()
	}
	if m.search.Visible() {
		search = m.searchView()
	}
	// The help overlay goes over everything, and ? opens it from the tree.
	return m.help.Attach(bloom.Overlay(base,
		bloom.Layer(code).
			ID(codeID).
			Size(m.ui.Size().W, m.ui.Size().H).
			Modal().
			Presence(m.code, fx.Iris{From: fx.At(m.selectedAt())}, fx.Fade{}).
			Keys(m.codeHandlers()...),
		bloom.Layer(search).
			Size(min(72, m.ui.Size().W-4), 0).
			Anchor(bloom.Center, bloom.Start).
			Offset(0, max(m.ui.Size().H/6, 1)).
			Modal().
			Backdrop(fx.Dim{Amount: 0.5}).
			Presence(m.search, fx.Fade{}, fx.Slide{From: bloom.Top}).
			On(on.ClickOutside(m.search.Hide)).
			Keys(m.searchHandlers()...),
	).Keys(m.appHandlers()...))
}

func main() {
	dir, patterns := ".", []string(nil)
	if len(os.Args) > 1 {
		dir, patterns = os.Args[1], os.Args[2:]
	}
	p := tea.NewProgram(newModel(dir, patterns...), tea.WithFPS(60), tea.WithFilter(bloom.ThrottleMouse(15*time.Millisecond)))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
