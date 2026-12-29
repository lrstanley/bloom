// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style_test

import (
	"fmt"
	"image/color"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// A widget asks for a role, never for a color, so any palette can
// restyle it.
func Example() {
	t := style.Default() // the terminal's own 16 colors, no setup

	save := t.Tone(style.Primary, style.Solid, style.Idle)
	hint := t.Subtle()

	fmt.Printf("%q\n", save.Render(" Save ")+" "+hint.Render("ctrl+s"))
	// With 16 colors, a solid fill is the tone in reverse video, so it is
	// readable on any terminal's background, dark or light.
	fmt.Println("reversed:", save.GetReverse())
	// Output:
	// "\x1b[1;7;34m Save \x1b[m \x1b[90mctrl+s\x1b[m"
	// reversed: true
}

// Given the colors that the terminal reports, surfaces are shaded from its
// background. Lines are only used where shades can't show.
func ExampleTerminal() {
	bg, fg := color.RGBA{0x1a, 0x1b, 0x26, 0xff}, color.RGBA{0xc0, 0xca, 0xf5, 0xff}
	t := style.Terminal(style.Colors{Bg: bg, Fg: fg}, colorprofile.TrueColor)

	dialog := t.On(style.Raised)
	fmt.Println("dialog shaded:", dialog.Shaded())

	flat := style.Terminal(style.Colors{}, colorprofile.ANSI)
	fmt.Println("16 colors shaded:", flat.On(style.Raised).Shaded())
	// Output:
	// dialog shaded: true
	// 16 colors shaded: false
}

// Everything drawn on a layer is derived for that layer. Muted text on a
// dialog is readable there, and a button stands out from the dialog.
func ExampleScope_On() {
	t := style.Default()
	dialog := t.On(style.Raised)

	box := dialog.Box(style.Idle).Padding(1, 2)
	note := dialog.Muted()
	cancel := dialog.Tone(style.Neutral, style.Outline, style.Focus)
	remove := dialog.Tone(style.Danger, style.Soft, style.Hover)

	_ = box.Render(lipgloss.JoinVertical(lipgloss.Left,
		note.Render("Remove the server?"),
		cancel.Render(" Cancel ")+" "+remove.Render(" Remove "),
	))
	// With 16 colors, a dialog can't be shaded, so its box has a border.
	fmt.Println("lined:", box.GetBorderTop())
	// Output: lined: true
}

// A widget's styles are a struct of named slots, built from a theme. Memo
// builds them once per theme, so following a theme costs nothing until the
// theme changes.
func ExampleMemo() {
	type Styles struct {
		Item, ItemSelected, Border lipgloss.Style
	}
	built := 0
	defaultStyles := func(t *style.Theme) Styles {
		built++
		return Styles{
			Item:         t.Text(),
			ItemSelected: t.On(style.SelectedRow).Text().Inherit(t.Row(style.Selected | style.Focus)),
			Border:       t.Line(),
		}
	}
	styles := style.Memo(defaultStyles)

	current := style.Default()
	for range 3 { // three frames
		_ = styles(current).Item.Render("item")
	}
	fmt.Println("built:", built)
	// Output: built: 1
}

// Motion is part of the style. A widget asks the theme how something moves,
// by the kind of thing it is, so one setting reduces all motion.
func ExampleTheme_Motion() {
	tr := style.Default().Motion(style.MotionPopup)
	fmt.Println(tr.Duration, tr.Move)
	// Output: 84ms false
}
