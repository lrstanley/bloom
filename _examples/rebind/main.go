// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command rebind is a tour of the keybinding editor. It has the keys of a small music player,
// which is beside it, and of the editor itself. Under the player is the file that they're kept
// in, keys.toml, which has only what was changed.
//
// A key works as soon as it's bound. Press tab to go to the player and try it.
//
// Keys: left and right pick one of the keys of a binding, and enter records another one in
// its place: press it, or a sequence such as "g l". "a" adds a key, "e" types one, "x" removes
// it, "r" resets, and "u" undoes. "/" searches, "f" finds what a key does, and "m" shows what's
// modified. "w" has saving fail, and "q" quits, unless they're bound to something else.
package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/help/rebind"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the program's bindings. They all work in the player, so they're registered
// together, and the editor warns about two with the same key.
type keys struct {
	Quit, Fail                                         key.Binding
	Play, Next, Prev, First, Louder, Quieter, Favorite key.Binding
}

func defaultKeys() keys {
	return keys{
		Quit:     key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1),
		Fail:     key.New("app.fail", "fail to save", "w").WithSecondary(),
		Play:     key.New("player.play", "play or pause", "space"),
		Next:     key.New("player.next", "next song", "n"),
		Prev:     key.New("player.prev", "previous song", "p"),
		First:    key.New("player.first", "first song", "g g", "home"),
		Louder:   key.New("player.louder", "louder", "+", "="),
		Quieter:  key.New("player.quieter", "quieter", "-"),
		Favorite: key.New("player.favorite", "favorite", "l"),
	}
}

var _ = key.Register(defaultKeys())

// file is the program's config file. A real one is read and written with a library for its
// format.
type file struct {
	mu    sync.Mutex // saves run in commands
	keys  map[string][]string
	fails bool
}

func (f *file) save(keys map[string][]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fails {
		return errors.New("keys.toml is read-only")
	}
	f.keys = keys
	return nil
}

// String returns the file as it's on disk.
func (f *file) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var sb strings.Builder
	for _, id := range slices.Sorted(maps.Keys(f.keys)) {
		quoted := make([]string, len(f.keys[id]))
		for i, k := range f.keys[id] {
			quoted[i] = fmt.Sprintf("%q", k)
		}
		fmt.Fprintf(&sb, "%q = [%s]\n", id, strings.Join(quoted, ", "))
	}
	return sb.String()
}

var songs = []string{"Blue in Green", "Naima", "Peace Piece", "So What"}

// player is what the keys are for.
type player struct {
	song, volume int
	playing      bool
	liked        map[int]bool
}

const (
	playerPane bloom.ID = "player"
	// sideWidth is how wide the player and the file are.
	sideWidth = 38
)

type model struct {
	ui     *bloom.Root
	focus  bloom.Focus
	theme  *style.Theme
	keys   keys
	file   file
	player player
	editor *rebind.Model
	bar    *help.Bar
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys(), player: player{volume: 6, liked: map[int]bool{}}}
	m.file.keys = map[string][]string{
		"player.next": {"right", "n"},
		"player.prev": {"left", "p"},
	}
	km, err := key.NewMap(m.file.keys)
	if err != nil {
		panic(err) // a real program reports what's wrong with its file, and goes on
	}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithKeymap(km), bloom.WithTooltips(bloom.Tooltips{}))
	m.editor = rebind.New(km).
		Only(func(b key.Binding) bool {
			widget, _, _ := strings.Cut(b.ID, ".")
			return widget == "app" || widget == "player" || widget == "rebind"
		}).
		Group("player", "Player").Group("app", "Everywhere").Group("rebind", "This editor").
		Title("Keys").Boxed(true).SaveWith(m.file.save).FocusFrom(&m.focus)
	m.editor.Focus()
	m.bar = help.NewBar(m.ui)
	return m
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.ui.Update(msg)
	changed, _ := m.editor.Update(msg, m.ui.Frame())
	return m, tea.Batch(cmd, changed)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

// do runs fn for the keys of b.
func do(b key.Binding, fn func()) key.Handler {
	return key.Do(b, func() tea.Cmd { fn(); return nil })
}

func (m *model) layout() bloom.Child {
	return bloom.Column(
		bloom.Fill(bloom.LayoutFunc(m.panes)),
		bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), m.bar)),
	).Keys(
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		do(m.keys.Fail, func() {
			m.file.mu.Lock()
			defer m.file.mu.Unlock()
			m.file.fails = !m.file.fails
		}),
	)
}

// panes puts the player and the file beside the editor, or only the player under it where
// there's no room for that.
func (m *model) panes(ctx bloom.Context) bloom.Child {
	if ctx.Width() < 50+sideWidth {
		return bloom.Column(bloom.Fill(m.editor), bloom.Fixed(5, m.playing()))
	}
	t := m.theme
	file := bloom.Box(t.Frame(style.Neutral, style.Idle).Padding(0, 1), bloom.Text(m.file.String()).Style(t.Muted()).NoWrap()).
		Edge(bloom.Top, bloom.Start, bloom.Text(" keys.toml ").Style(t.Heading()))
	return bloom.Row(
		bloom.Fill(m.editor),
		bloom.Fixed(sideWidth, bloom.Column(bloom.Fixed(5, m.playing()), bloom.Fill(file))),
	)
}

// playing draws the player, which has the keys while it has the focus.
func (m *model) playing() bloom.Child {
	t, p := m.theme, &m.player
	frame := t.Frame(style.Neutral, style.Idle)
	if m.focus.Is(playerPane) {
		frame = t.Frame(style.Neutral, style.Focus)
	}
	state, like := "⏸", ""
	if p.playing {
		state = "▶"
	}
	if p.liked[p.song] {
		like = "♥"
	}
	skip := func(n int) func() { return func() { p.song = (p.song + n + len(songs)) % len(songs) } }
	turn := func(n int) func() { return func() { p.volume = min(max(p.volume+n, 0), 10) } }
	return bloom.Box(frame.Padding(0, 1), bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Fixed(1, bloom.Text(state).Style(t.ToneText(style.Primary))),
			bloom.Fill(bloom.Text(songs[p.song]).Style(t.Text().Bold(true)).Truncate()),
			bloom.Fixed(1, bloom.Text(like).Style(t.ToneText(style.Danger))),
		).Gap(1)),
		bloom.Fixed(1, bloom.Text(fmt.Sprintf("song %d of %d", p.song+1, len(songs))).Style(t.Muted())),
		bloom.Fixed(1, bloom.Row(
			bloom.Text("volume ").Style(t.Muted()),
			bloom.Text(strings.Repeat("━", p.volume)).Style(t.ToneText(style.Primary)),
			bloom.Text(strings.Repeat("─", 10-p.volume)).Style(t.Subtle()),
		)),
	)).
		Edge(bloom.Top, bloom.Start, bloom.Text(" Player ").Style(t.Heading())).
		ID(playerPane).Focusable().Keys(
		do(m.keys.Play, func() { p.playing = !p.playing }),
		do(m.keys.Next, skip(1)),
		do(m.keys.Prev, skip(-1)),
		do(m.keys.First, func() { p.song = 0 }),
		do(m.keys.Louder, turn(1)),
		do(m.keys.Quieter, turn(-1)),
		do(m.keys.Favorite, func() { p.liked[p.song] = !p.liked[p.song] }),
	)
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
