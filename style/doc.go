// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package style defines how widgets are styled. A widget asks for a role,
// never for a color. A role has a [Tone] (what the part is about), a
// [Variant] (how much it stands out), a [State] (what is happening to it),
// and a [Layer] (what it is drawn on).
//
// Every widget can therefore be restyled at once with another palette. It
// can be the terminal's own, a bubbletint tint, or a brand's colors, and
// light or dark.
//
//	t := style.Default() // the terminal's own 16 colors, no setup
//
//	save := t.Tone(style.Primary, style.Solid, style.Idle)
//	hint := t.Subtle()
//
//	dialog := t.On(style.Raised)
//	box := dialog.Box(style.Idle).Padding(1, 2)
//	cancel := dialog.Tone(style.Neutral, style.Outline, style.Focus)
//	remove := dialog.Tone(style.Danger, style.Soft, style.Hover)
//
// # Layers
//
// Surfaces stack by shade, from the [Background] up. A [Surface] is for bars
// and side panels, [Raised] is for dialogs and toasts, and an [Overlay] is
// for menus that float over those. An [Inset] is a sunken area, for inputs.
//
// Every color is derived for the layer it is drawn on, so muted text on a
// dialog is readable on the dialog.
//
// Where the shades can't show, as with 16 colors, lines replace them.
// [Scope.Box] draws a border only where the shade alone wouldn't set a box
// apart. The box takes the same room either way.
//
// # Palettes and depth
//
// A [Theme] is made from a [Palette], which is a plain struct of [Swatch]es
// for every layer. A Swatch is a color, with attributes that can stand in
// for it.
//
// [Derive] builds a palette from a background color, a text color, and the
// 16 ANSI colors. It fits the palette to the terminal's [Depth]:
//
//   - In true color or 256 colors, surfaces are shaded and text is
//     kept readable.
//   - With 16 colors, the terminal's own palette is used.
//   - With no colors, attributes such as bold, faint, underline and reverse
//     show state.
//
// Color is never the only signal.
//
// Any other source of colors can fill in a palette too, and neither package
// has to import the other. Each swatch has a role tag with its name in
// bubbletint's roles, for a source that maps them by reflection. [From] makes
// a theme from such a source. See [Palette].
//
// # Widgets
//
// Each widget has a Styles struct of named slots, such as Item, ItemSelected
// and Border. The widget's DefaultStyles function builds it from a theme. By
// default, a widget draws with the styles for the theme of its bloom.Root.
// The widget's Styles method replaces them. Its StylesFunc method sets a
// function that builds them from the theme each time the widget is drawn.
// [Memo] makes such a function build its styles only once per theme.
//
// # Overrides
//
// An [Override] changes part of a theme for part of the screen, such as the
// row of a production server. It says only what differs, so it works on any
// theme:
//
//	var prod = style.NewOverride(
//		style.WithTone(style.Primary, style.Danger), // what was primary looks dangerous
//		style.WithTint(style.Danger, 0.2),           // on a reddish background
//	)
//
//	bloom.Box(lipgloss.NewStyle(), server).Override(prod)
//
// [WithToneColor] draws a tone in a color that the theme doesn't have, such as
// a team's or a brand's.
//
// [WithStyles] changes the Styles of one kind of widget, for every such
// widget in the box. The closest change wins: an outer override, then an
// inner one, then the styles a widget is given itself.
//
// # Motion
//
// A widget's motion comes from its styles too, as a [Transition] from
// [Theme.Motion]. One setting can therefore reduce or turn off all motion.
//
// [Lerp] returns a theme between two others. The FadeTheme method of a
// bloom.Root uses it to fade from one to the other.
package style
