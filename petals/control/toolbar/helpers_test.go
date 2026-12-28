// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ranges returns the segments that the tests use, of which one is on.
func ranges() []Item {
	return []Item{
		{ID: "day", Label: "Day", Kind: menu.Radio},
		{ID: "week", Label: "Week", Kind: menu.Radio, On: true},
		{ID: "month", Label: "Month", Kind: menu.Radio},
	}
}

// merge returns a split button, and a plain one that opens a menu.
func merge() []Item {
	return []Item{
		{ID: "merge", Label: "Merge", Split: true, Menu: []menu.Item{
			{ID: "squash", Label: "Squash and merge"},
			{ID: "rebase", Label: "Rebase and merge"},
		}},
		{ID: "more", Label: "More", Menu: []menu.Item{
			{ID: "close", Label: "Close"},
			{ID: "draft", Label: "Draft", Kind: menu.Check},
		}},
	}
}

// textKeys are the keys of the items of [format].
var textKeys = struct{ Bold, Italic, Underline, Insert key.Binding }{
	Bold:      key.New("text.bold", "bold", "ctrl+b"),
	Italic:    key.New("text.italic", "italic", "ctrl+t"),
	Underline: key.New("text.underline", "underline", "ctrl+u"),
	Insert:    key.New("text.insert", "insert", "ctrl+k"),
}

var _ = key.Register(textKeys)

// format returns the toolbar of a text editor: toggles that are on
// separately, a group of which one is on, and an item with a menu.
func format() []Item {
	return []Item{
		{ID: "bold", Icon: "B", Label: "Bold", Attr: style.Bold, Kind: menu.Check, On: true, Binding: textKeys.Bold},
		{ID: "italic", Icon: "I", Label: "Italic", Attr: style.Italic, Kind: menu.Check, Binding: textKeys.Italic},
		{ID: "underline", Icon: "U", Label: "Underline", Attr: style.Underline, Kind: menu.Check, Binding: textKeys.Underline},
		Separator(),
		{ID: "left", Icon: "◧", Label: "Align left", Kind: menu.Radio, On: true},
		{ID: "center", Icon: "◫", Label: "Center", Kind: menu.Radio},
		Separator(),
		{ID: "link", Icon: "⌘", Label: "Insert", Binding: textKeys.Insert, Menu: []menu.Item{
			{ID: "image", Label: "Image"},
			{ID: "url", Label: "Link"},
		}},
	}
}

// screen returns s without its styles, and without the spaces at the ends of
// its lines.
func screen(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// typed returns the press of key k, for example "enter", "ctrl+b" or a
// letter.
func typed(k string) tea.KeyPressMsg {
	codes := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "down": tea.KeyDown,
		"left": tea.KeyLeft, "right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd,
	}
	if k == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if c, ok := codes[k]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
		r, _ := utf8.DecodeRuneInString(rest)
		return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
	}
	r, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: r, Text: k}
}

// rig is a toolbar w cells wide, at the top of a Root whose screen is 60 cells
// wide or more.
type rig struct {
	t    *testing.T
	ui   *bloom.Root
	m    *Model
	w, h int
	got  []string // what was pressed or picked, by ID, with "+" if it's on
}

// newRig returns a rig with m focused, whose menus open and close at once,
// because no program runs here to draw the frames of a fade.
func newRig(t *testing.T, m *Model, w, h int) *rig {
	t.Helper()
	r := &rig{t: t, ui: bloom.New(bloom.WithTooltips(bloom.Tooltips{})), m: m, w: w, h: h}
	st := menu.DefaultStyles(style.Default().Scope)
	st.Float.Open, st.Float.Close = style.Transition{}, style.Transition{}
	m.Menu().Styles(st)
	m.Focus()
	r.draw()
	return r
}

func (r *rig) render() string {
	return r.ui.Render(max(r.w, 60), r.h, bloom.Column(
		bloom.Auto(bloom.Row(bloom.Fixed(r.w, r.m), bloom.Fill(nil))),
		bloom.Fill(nil),
	))
}

// draw draws the screen and returns it without its styles.
func (r *rig) draw() string { return screen(r.render()) }

// keys presses each of ks, routed by Root.Key, and draws the screen after
// each.
func (r *rig) keys(ks ...string) {
	for _, k := range ks {
		cmd, _ := r.ui.Key(typed(k))
		r.run(cmd)
		r.draw()
	}
}

// resize gives the toolbar w cells. As in a program, the toolbar gets the
// message with the frame before it, and is drawn after.
func (r *rig) resize(w int) *rig {
	r.w = w
	cmd, _ := r.m.Update(tea.WindowSizeMsg{Width: w, Height: r.h}, r.ui.Frame())
	r.run(cmd)
	r.draw()
	return r
}

// run runs cmd and records what was pressed or picked.
func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	add := func(id string, on bool) {
		if on {
			id += "+"
		}
		r.got = append(r.got, id)
	}
	switch msg := cmd().(type) {
	case nil:
	case redraw.Msg:
		r.draw()
		next, _ := r.m.Update(msg, r.ui.Frame())
		r.run(next)
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case PressMsg:
		if msg.ID != r.m.ID() {
			r.t.Errorf("pressed in %v, want %v", msg.ID, r.m.ID())
		}
		add(msg.Item.ID, msg.Item.On)
	case menu.PickMsg:
		if msg.ID != r.m.ID() {
			r.t.Errorf("picked in %v, want %v", msg.ID, r.m.ID())
		}
		add(msg.Item.ID, msg.Item.On)
	}
}

// want fails the test unless ids is what was pressed and picked since the
// last call.
func (r *rig) want(ids ...string) {
	r.t.Helper()
	if !slices.Equal(r.got, ids) {
		r.t.Errorf("got %q, want %q", r.got, ids)
	}
	r.got = nil
}

// at returns the ID of the item that has the focus, with "▾" for the arrow of
// a split one, or "»".
func (r *rig) at() string {
	s := r.m.current()
	switch {
	case s == more:
		return "»"
	case s.menu:
		return r.m.tools[s.i].item.ID + "▾"
	}
	return r.m.tools[s.i].item.ID
}

// lit returns the IDs of the items that are on.
func lit(m *Model) []string {
	var ids []string
	for _, it := range m.Items() {
		if it.On {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// depths returns a scope for each color depth the frames are drawn in: true
// color with a theme of its own, the terminal's 16 colors, and no color.
func depths() map[string]style.Scope {
	return map[string]style.Scope{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)).Scope,
		"16":      style.Default().Scope,
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope,
	}
}
