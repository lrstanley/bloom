// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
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

// page is what the sheets go over.
func page(ctx bloom.Context) bloom.Child {
	sc := ctx.Theme()
	row := func(s string) bloom.Child { return bloom.Fixed(1, bloom.Text(s).Style(sc.Text()).NoWrap()) }
	return bloom.Box(sc.Fill(), bloom.Column(
		bloom.Fixed(1, bloom.Text("Deployments").Style(sc.Heading())),
		row("● api       v1.14   ok       2m ago    eu-central-1"),
		row("● worker    v1.14   ok       2m ago    eu-central-1"),
		row("▸ billing   v1.13   failed   2m ago    us-east-1"),
		row("○ cron      -       paused   3d ago    us-east-1"),
	))
}

func details(ctx bloom.Context) bloom.Child {
	sc := ctx.Theme()
	return bloom.Column(
		bloom.Auto(bloom.Text("● failed").Style(sc.ToneText(style.Danger))),
		bloom.Auto(bloom.Text("Health check timed out after 30s on /readyz.").Style(sc.Text())),
	)
}

func TestLooks(t *testing.T) {
	t.Parallel()

	for depth, theme := range depths() {
		for _, look := range Looks() {
			for name, s := range map[string]*Sheet{
				"right":  New("billing v1.13").Start(32),
				"left":   New("billing v1.13").Side(bloom.Left).Start(32).Resizable(false),
				"bottom": New("Logs").Side(bloom.Bottom).Modal(false),
				"top":    New("Logs").Side(bloom.Top).Tone(style.Info),
				"held":   New("billing v1.13").Start(32).Tone(style.Warning),
				"stack":  New("commit a1f3c09"),
				"short":  New("billing v1.13").Start(32).Scroll(true),
			} {
				t.Run(fmt.Sprintf("%s-%s-%s", depth, look, name), func(t *testing.T) {
					t.Parallel()
					ui := bloom.New(bloom.WithTheme(theme))
					h := 12
					layout := func() bloom.Child { return s.Look(look).Attach(bloom.LayoutFunc(page), bloom.LayoutFunc(details)) }
					switch name {
					case "held":
						s.Open()
						ui.Render(60, h, layout())
						ui.Update(down(28, 2))
						ui.Update(move(27, 2))
					case "stack":
						below := New("billing v1.13").Look(look)
						below.Open()
						s.Over(below).Look(look)
						layout = func() bloom.Child {
							return s.Attach(below.Attach(bloom.LayoutFunc(page), bloom.LayoutFunc(details)), bloom.Text("fix: retry"))
						}
					case "short":
						h = 5
					}
					s.Open()
					snapshot.RequireEqual(t, ui.Render(60, h, layout()))
				})
			}
		}
	}
}

// Styles that a program could make, without a line and with more space, or with some of the
// page around the sheet.
func TestCustom(t *testing.T) {
	t.Parallel()

	spacious := func(sc style.Scope) Styles {
		st := DefaultStyles(sc)
		st.Box = st.Box.Padding(2, 5)
		st.Edge.Beside.Line, st.Edge.Stacked.Line = " ", " "
		return st
	}
	floating := func(sc style.Scope) Styles {
		st := StylesFor(sc, Boxed, style.Primary)
		st.Margin = 1
		return st
	}
	for depth, theme := range depths() {
		for name, s := range map[string]*Sheet{
			"spacious-right":  New("billing v1.13").Start(36).StylesFunc(spacious),
			"spacious-bottom": New("Logs").Side(bloom.Bottom).Modal(false).StylesFunc(spacious),
			"floating-right":  New("billing v1.13").Start(32).StylesFunc(floating),
			"floating-bottom": New("Logs").Side(bloom.Bottom).Modal(false).StylesFunc(floating),
		} {
			t.Run(depth+"-"+name, func(t *testing.T) {
				t.Parallel()
				s.Open()
				ui := bloom.New(bloom.WithTheme(theme))
				snapshot.RequireEqual(t, ui.Render(60, 14, s.Attach(bloom.LayoutFunc(page), bloom.LayoutFunc(details))))
			})
		}
	}
}
