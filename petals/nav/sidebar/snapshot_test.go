// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true.

// depths returns the themes that frames are drawn in: a true color one with its
// own colors, the terminal's 16 colors, and no color.
func depths() map[string]*style.Theme {
	return map[string]*style.Theme{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)),
		"16":      style.New(style.Derive(style.Colors{}, style.Depth16)),
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)),
	}
}

// settingsKey is the key of the settings, which the user can rebind.
var settingsKey = key.Register(key.New("app.settings", "settings", "s"))

// sections are those of a program for operations, with an item in each state.
func sections() []Section[string] {
	return []Section[string]{
		{Title: "WORKSPACE", Items: []Item[string]{
			{Value: "overview", Label: "Overview", Icon: "⌂"},
			{Value: "deploys", Label: "Deployments", Icon: "▲", Badge: "3", Tone: style.Info},
			{Value: "services", Label: "Services", Icon: "◇", Open: true, Items: []Item[string]{
				{Value: "api", Label: "api"},
				{Value: "worker", Label: "worker", Badge: "down", Tone: style.Danger},
			}},
			{Value: "logs", Label: "Logs", Icon: "≡", Badge: "12"},
		}},
		{Title: "ACCOUNT", Items: []Item[string]{
			{Value: "billing", Label: "Billing and invoices", Icon: "$", Disabled: true, Why: "needs admin"},
			{Value: "settings", Label: "Settings", Icon: "⚙", Key: settingsKey},
		}},
		{Bottom: true, Items: []Item[string]{{Value: "help", Label: "Help", Icon: "?"}}},
	}
}

// sample returns a sidebar at value, with the keys on another item and the pointer on a
// third.
func sample(look Look, value, cursor string) *Sidebar[string] {
	s := New(sections()...).Title("✿", "bloom ops").Look(look)
	s.SetValue(value)
	s.moveTo(onItem(cursor))
	s.hover = s.ItemID("logs")
	s.Focus()
	return s
}

func TestLooks(t *testing.T) {
	t.Parallel()

	page := bloom.Box(lipgloss.NewStyle().Padding(0, 1), bloom.Text("the page"))
	for depth, theme := range depths() {
		for _, look := range Looks() {
			for name, draw := range map[string]func(ui *bloom.Root) string{
				"wide":   func(ui *bloom.Root) string { return ui.Render(80, 18, sample(look, "deploys", "api").Beside(page)) },
				"active": func(ui *bloom.Root) string { return ui.Render(26, 18, sample(look, "worker", "worker")) },
				"narrow": func(ui *bloom.Root) string { return ui.Render(16, 7, sample(look, "deploys", "deploys")) },
				"rail":   func(ui *bloom.Root) string { return ui.Render(40, 14, sample(look, "api", "logs").Beside(page)) },
			} {
				if look > Filled && (name == "narrow" || name == "rail") {
					continue // only the current page differs, which the others show
				}
				t.Run(fmt.Sprintf("%s-%s-%s", depth, look, name), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, draw(bloom.New(bloom.WithTheme(theme))))
				})
			}
		}
	}
}

func TestFrames(t *testing.T) {
	t.Parallel()

	page := bloom.Box(lipgloss.NewStyle().Padding(0, 1), bloom.Text("the page"))
	for depth, theme := range depths() {
		for _, frame := range Frames()[1:] { // the looks are drawn with the first
			for name, draw := range map[string]func(ui *bloom.Root, s *Sidebar[string]) string{
				"wide":  func(ui *bloom.Root, s *Sidebar[string]) string { return ui.Render(80, 18, s.Beside(page)) },
				"rail":  func(ui *bloom.Root, s *Sidebar[string]) string { return ui.Render(40, 14, s.Beside(page)) },
				"alone": func(ui *bloom.Root, s *Sidebar[string]) string { return ui.Render(26, 18, s) },
			} {
				t.Run(fmt.Sprintf("%s-%s-%s", depth, frame, name), func(t *testing.T) {
					t.Parallel()
					ui := bloom.New(bloom.WithTheme(theme))
					snapshot.RequireEqual(t, draw(ui, sample(Bar, "deploys", "api").Frame(frame)))
				})
			}
		}
	}
}
