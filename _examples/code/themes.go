// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// shade is which of the themes are listed.
type shade uint8

const (
	anyShade shade = iota
	darkOnes
	lightOnes
)

// themes is a list of the themes. The one under the cursor is on screen.
type themes struct {
	all   []*tint.Tint
	shade *control.Choice[shade]
	list  *list.Model
}

func newThemes(m *model) *themes {
	t := &themes{all: tint.DefaultTints()}
	slices.SortFunc(t.all, func(a, b *tint.Tint) int {
		return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
	})
	t.shade = control.NewChoice(option("all", anyShade), option("dark", darkOnes), option("light", lightOnes)).
		Look(control.Segments).FocusFrom(&m.focus).Select(0).
		OnChange(func(control.ChoiceMsg[shade]) tea.Cmd { t.fill(); return nil })
	t.list = list.New(nil).FocusFrom(&m.focus).HideCount(true).Render(t.row).
		OnMove(func(list.Event) tea.Cmd { return nil }).
		OnActivate(func(list.Event) tea.Cmd { return m.cur().focus() })
	t.fill()
	return t
}

// fill lists the themes of the shade, and keeps the cursor on the one it's on.
func (t *themes) fill() {
	_, at, _ := t.list.Cursor()
	of, _ := t.shade.Value()
	some := slices.DeleteFunc(slices.Clone(t.all), func(t *tint.Tint) bool {
		return of != anyShade && t.Dark != (of == darkOnes)
	})
	t.list.SetSource(list.Of(some, func(t *tint.Tint) list.Item { return list.Item{Key: t.ID, Title: t.DisplayName} }))
	t.list.SetCursor(at)
}

// row draws the name of a theme, and its colors on its background.
func (t *themes) row(r list.Row) bloom.Child {
	it := tint.DefaultTintsByID(r.Key)
	if it == nil {
		return bloom.Text(r.Item.Title)
	}
	var chip strings.Builder
	on := lipgloss.NewStyle().Background(it.Bg)
	chip.WriteString(on.Render(" "))
	for _, c := range []*tint.Color{it.Red, it.Yellow, it.Green, it.Cyan, it.Blue, it.Purple} {
		chip.WriteString(on.Foreground(c).Render("●"))
	}
	chip.WriteString(on.Render(" "))
	return bloom.Row(
		bloom.Fill(bloom.Text(collection.Highlight(r.Item.Title, r.Matches, r.Ink.Text, r.Ink.Match)).Truncate()),
		bloom.Auto(bloom.Text(chip.String()).NoWrap()),
	).Gap(1)
}

func (t *themes) layout() bloom.Child {
	return bloom.Column(
		bloom.Fixed(1, bloom.Row(bloom.Fill(bloom.Text("Shade")), bloom.Auto(t.shade))),
		bloom.Fixed(1, nil),
		bloom.Fill(t.list),
	)
}

// follow draws everything in the theme under the cursor, which a key, the mouse or the filter
// can have moved.
func (m *model) follow() {
	_, id, _ := m.panel.themes.list.Cursor()
	t := tint.DefaultTintsByID(id)
	if m.panel.page() != themesPage || t == nil || t == m.tint {
		return
	}
	m.tint = t
	m.theme = theme.New(t, colorprofile.TrueColor)
	m.ui.SetTheme(m.theme)
}
