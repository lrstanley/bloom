// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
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

// sample returns an accordion with a section in each state: one that's focused, one
// with an accordion and a button in it, one under the pointer, a disabled one, and one
// that's closed.
func sample(look Look) *Accordion {
	hovered := NewSection("Networking").Badge("healthy", style.Success)
	hovered.hovered = true
	focused := NewSection("Environment").Badge("4 vars", style.Info).Opened(true).Body(bloom.Text("PORT=8080\nLOG_LEVEL=info"))
	a := New(
		focused,
		NewSection("Resources").End(control.NewButton("edit").Variant(style.Ghost)).Opened(true).Body(
			New(
				NewSection("limits"),
				NewSection("probes").Opened(true).Body(bloom.Text("GET /healthz every 10s")),
			).Look(Nested),
		),
		hovered,
		NewSection("Audit log").Disabled(true, "needs admin"),
		NewSection("Danger zone").Badge("2 actions", style.Danger),
	).Look(look)
	a.Focus()
	return a
}

func TestLooks(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		for _, look := range Looks() {
			for _, boxes := range []Boxes{Joined, Stacked, Split} {
				if boxes != Joined && look != Boxed && look != Titled {
					continue
				}
				for _, w := range []int{48, 24} {
					name := fmt.Sprintf("%s-%s-%d", depth, look, w)
					if boxes != Joined {
						name = fmt.Sprintf("%s-%s-%s-%d", depth, look, boxes, w)
					}
					t.Run(name, func(t *testing.T) {
						t.Parallel()
						ui := bloom.New(bloom.WithTheme(theme))
						snapshot.RequireEqual(t, ui.Render(w, 26, sample(look).Boxes(boxes)))
					})
				}
			}
		}
	}
}
