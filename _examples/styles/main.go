// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command styles is a tour of bloom/style, the shared set of styles that
// widgets are drawn with.
//
// Every part asks for a role, never a color. A role is a tone, a variant,
// and a state, on a layer. Switching the palette therefore restyles every
// part at once, whether to the terminal's own 16 colors or to a dark or
// light tint.
//
// Reducing the number of colors restyles every part too. Shades give way to
// lines, and colors to bold, underline, and reverse, so nothing is shown by
// color alone.
//
// Keys: p changes the palette, d the color depth, l the layer everything is
// drawn on, t the tone of the states table, q quits. Each part shows its
// hover state under the pointer.
package main

import (
	"fmt"
	"os"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// palette is a source of colors for the theme: the terminal's own colors, or
// the roles of a tint.
type palette struct {
	name string
	tint *tint.Tint // nil for the terminal's own colors
}

var palettes = []palette{
	{name: "terminal"},
	{name: "Tokyo Night", tint: tint.TintTokyoNight},
	{name: "Catppuccin Latte", tint: tint.TintCatppuccinLatte},
	{name: "Gruvbox Dark", tint: tint.TintGruvboxDark},
}

// profiles are the color profiles the theme can be fitted to, from the most
// colors to none.
var profiles = []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI, colorprofile.ASCII}

var layers = []style.Layer{style.Background, style.Surface, style.Raised, style.Overlay}

type model struct {
	ui   *bloom.Root
	keys keys
	bar  *help.Bar // lists the keys, from the bindings

	pal, depth, layer int
	tone              style.Tone
}

func newModel() *model {
	m := &model{ui: bloom.New(), keys: defaultKeys(), tone: style.Primary}
	m.retheme()
	m.bar = help.NewBar(m.ui)
	return m
}

// retheme has the root draw with the theme for the current palette and depth.
// A theme is immutable, so each change needs a new one.
func (m *model) retheme() {
	prof := profiles[m.depth]
	if t := palettes[m.pal].tint; t != nil {
		// Fill the palette from the tint's roles.
		m.ui.SetTheme(theme.New(t, prof))
		return
	}
	// Use the terminal's own colors, once it reports them, and the shades
	// between them.
	m.ui.SetThemeFunc(func(t bloom.TerminalColors) *style.Theme {
		return style.Terminal(style.Colors{Bg: t.Bg, Fg: t.Fg}, prof)
	})
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, m.ui.Update(msg)
}

// handlers returns the handlers of the app's bindings, for the
// outermost node.
func (m *model) handlers() []key.Handler {
	return []key.Handler{
		key.Do(m.keys.Palette, func() tea.Cmd { m.pal = (m.pal + 1) % len(palettes); m.retheme(); return nil }),
		key.Do(m.keys.Depth, func() tea.Cmd { m.depth = (m.depth + 1) % len(profiles); m.retheme(); return nil }),
		key.Do(m.keys.Layer, func() tea.Cmd { m.layer = (m.layer + 1) % len(layers); return nil }),
		key.Do(m.keys.Tone, func() tea.Cmd {
			tones := style.Tones()
			m.tone = tones[(int(m.tone)+1)%len(tones)]
			return nil
		}),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
	}
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.MouseMode = tea.MouseModeAllMotion
	v.WindowTitle = "bloom/style"
	return v
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// layout places a header with the current settings, the scene on the chosen
// layer, and the keys.
func (m *model) layout() bloom.Child {
	t := m.ui.Theme()
	on := t.On(layers[m.layer])
	head := bloom.Row(
		bloom.Text(" bloom/style ").Style(t.Tone(style.Primary, style.Solid, style.Idle)),
		bloom.Fixed(2, nil),
		m.setting("palette", palettes[m.pal].name),
		m.setting("depth", style.DepthOf(profiles[m.depth]).String()),
		m.setting("layer", layers[m.layer].String()),
	).Gap(3)

	scene := bloom.Box(on.Box(style.Idle).Padding(0, 1), bloom.Column(
		m.section(on, "Tones × variants"),
		m.tonesGrid(on),
		bloom.Fixed(1, nil),
		m.section(on, "States of "+m.tone.String()),
		m.statesGrid(on),
		bloom.Fixed(1, nil),
		m.section(on, "Text, fields and rows"),
		m.parts(on),
	))
	return bloom.Box(t.Fill().Padding(1, 2), bloom.Column(
		bloom.Fixed(1, head), bloom.Fixed(1, nil), scene, bloom.Space(), bloom.Fixed(1, m.bar),
	)).Keys(m.handlers()...)
}

func (m *model) setting(name, value string) bloom.Child {
	return bloom.Row(bloom.Text(name+" ").Style(m.ui.Theme().Muted()), bloom.Text(value).Style(m.ui.Theme().Heading()))
}

func (m *model) section(on style.Scope, title string) bloom.Child {
	return bloom.Fixed(1, bloom.Text(title).Style(on.Heading()))
}

const (
	labelW = 11
	cellW  = 12
)

// cell returns label in tone tn, variant v, and state st. The cell shows its
// hover state under the pointer. An outline draws its line only on the left
// and right.
func cell(on style.Scope, tn style.Tone, v style.Variant, st style.State, label string) bloom.Child {
	rest, hover := on.Tone(tn, v, st), on.Tone(tn, v, st|style.Hover)
	text := " " + label + " "
	if v == style.Outline {
		sides := lipgloss.Border{Left: "[", Right: "]"}
		rest = rest.Border(sides, false, true, false, true)
		hover = hover.Border(sides, false, true, false, true)
		text = label
	}
	return bloom.Fixed(cellW, bloom.Row(bloom.Text(text).Style(rest).HoverStyle(hover)))
}

// tonesGrid returns a grid with a row for each tone and a column for each
// variant, all idle.
func (m *model) tonesGrid(on style.Scope) bloom.Child {
	head := []bloom.Child{bloom.Fixed(labelW, nil)}
	for _, v := range style.Variants() {
		head = append(head, bloom.Fixed(cellW, bloom.Text(v.String()).Style(on.Subtle())))
	}
	rows := []bloom.Child{bloom.Fixed(1, bloom.Row(head...))}
	for _, tn := range style.Tones() {
		row := []bloom.Child{bloom.Fixed(labelW, bloom.Text(tn.String()).Style(on.Muted()))}
		for _, v := range style.Variants() {
			row = append(row, cell(on, tn, v, style.Idle, "Button"))
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(row...)))
	}
	return bloom.Column(rows...)
}

var shownStates = []struct {
	name string
	st   style.State
}{
	{"idle", style.Idle},
	{"hover", style.Hover},
	{"focus", style.Focus},
	{"active", style.Active},
	{"selected", style.Selected},
	{"disabled", style.Disabled},
	{"invalid", style.Invalid},
}

// statesGrid returns a grid of the chosen tone, with a row for each variant
// and a column for each state.
func (m *model) statesGrid(on style.Scope) bloom.Child {
	head := []bloom.Child{bloom.Fixed(labelW, nil)}
	for _, s := range shownStates {
		head = append(head, bloom.Fixed(cellW, bloom.Text(s.name).Style(on.Subtle())))
	}
	rows := []bloom.Child{bloom.Fixed(1, bloom.Row(head...))}
	for _, v := range style.Variants() {
		row := []bloom.Child{bloom.Fixed(labelW, bloom.Text(v.String()).Style(on.Muted()))}
		for _, s := range shownStates {
			row = append(row, cell(on, m.tone, v, s.st, "Save"))
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(row...)))
	}
	return bloom.Column(rows...)
}

// parts returns text in each role, a field in a few states, and the rows of
// a list.
func (m *model) parts(on style.Scope) bloom.Child {
	text := bloom.Column(
		bloom.Text("Body text").Style(on.Text()),
		bloom.Text("Muted text").Style(on.Muted()),
		bloom.Text("Subtle hint").Style(on.Subtle()),
		bloom.Text("────────────").Style(on.Line()),
		bloom.Text("✓ deployed").Style(on.ToneText(style.Success)),
		bloom.Text("✗ failed").Style(on.ToneText(style.Danger)),
	)
	field := func(label string, st style.State, value string) bloom.Child {
		return bloom.Row(
			bloom.Fixed(10, bloom.Text(label).Style(on.Muted())),
			// The text takes the field's style too. Without color, a field
			// is shown by underlining its text.
			bloom.Fixed(18, bloom.Box(on.Field(st).Padding(0, 1), bloom.Text(value).Style(on.Field(st)))),
		)
	}
	fields := bloom.Column(
		field("idle", style.Idle, "vault.local"),
		field("focus", style.Focus, "admin"),
		field("invalid", style.Invalid, "8200x"),
		field("disabled", style.Disabled, "read-only"),
	).Gap(0)
	sel := m.ui.Theme().On(style.SelectedRow)
	row := func(label, note string, st style.State) bloom.Child {
		text, muted := on.Text(), on.Muted()
		if st.Has(style.Selected) && st.Has(style.Focus) {
			text, muted = sel.Text().Bold(true), sel.Muted()
		}
		// The text takes the row's attributes too. Below 256 colors, they
		// take the place of the row's fill.
		fill := on.Row(st)
		text, muted = text.Inherit(fill), muted.Inherit(fill)
		return bloom.Fixed(1, bloom.Box(fill, bloom.Row(
			bloom.Text(" "+label).Style(text), bloom.Space(), bloom.Text(note+" ").Style(muted),
		)).HoverStyle(on.Row(st|style.Hover)))
	}
	list := bloom.Fixed(26, bloom.Column(
		row("secrets/", "kv", style.Idle),
		row("database/", "selected", style.Selected|style.Focus),
		row("pki/", "hover", style.Hover),
		row("transit/", "unfocused", style.Selected),
		row("ssh/", "pressed", style.Active),
	))
	return bloom.Row(bloom.Fixed(16, text), bloom.Fixed(30, fields), list).Gap(2)
}
