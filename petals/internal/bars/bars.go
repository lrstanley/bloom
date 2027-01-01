// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package bars holds the colors of a bar that's in two parts, such as what's done of a task and
// what isn't.
package bars

import (
	"image/color"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Bar is what a bar is drawn with. The petals that have one in their styles have a type of their
// own with the same fields, which converts to it.
type Bar struct {
	// Color is the color of the strong part, and Rest that of the other. If Rest has none, as
	// with 16 colors, that part is in shades. Nil is the terminal's text color.
	Color, Rest color.Color
	// Over draws a name on the strong part, and OverRest on the other.
	Over, OverRest lipgloss.Style
	// Mark tells a tone without colors.
	Mark string
}

// For returns the bar of tone.
func For(sc style.Scope, tone style.Tone) Bar {
	pen := chart.PenFor(sc, tone)
	if pen.Color == nil {
		return Bar{Over: lipgloss.NewStyle().Reverse(true), Mark: tones.Glyph(tone)}
	}
	page, text := blend.PageOf(sc), sc.Text().GetForeground()
	if !blend.Mixable(page, pen.Color, text) {
		return Bar{Color: pen.Color, Over: sc.Tone(tone, style.Solid, style.Idle).UnsetBold(), OverRest: sc.ToneText(tone)}
	}
	over := func(fill color.Color) lipgloss.Style {
		return lipgloss.NewStyle().Background(fill).Foreground(blend.Readable(fill, text, page))
	}
	return Bar{Color: pen.Color, Rest: pen.Fill, Over: over(pen.Color), OverRest: over(pen.Fill)}
}

// Mixes reports whether the parts of b are told apart by their colors.
func (b Bar) Mixes() bool { return blend.Mixable(b.Color, b.Rest) }

// Lit returns b with its colors k of the way to glow.
func (b Bar) Lit(glow color.Color, k float64) Bar {
	if !blend.Mixable(b.Color, b.Rest, glow) {
		return b
	}
	b.Color, b.Rest = blend.Mix(b.Color, glow, k), blend.Mix(b.Rest, glow, k)
	over := func(st lipgloss.Style, fill color.Color) lipgloss.Style {
		return st.Background(fill).Foreground(blend.Readable(fill, color.Black, color.White))
	}
	b.Over, b.OverRest = over(b.Over, b.Color), over(b.OverRest, b.Rest)
	return b
}

// GlowOf returns the color that a bar lights up toward on sc: that of its text, or if the
// terminal draws it in a color of its own, black or white.
func GlowOf(sc style.Scope) color.Color {
	glow := sc.Text().GetForeground()
	if page := blend.PageOf(sc); !style.HasColor(glow) && blend.Mixable(page) {
		glow = blend.Readable(page, color.Black, color.White)
	}
	return glow
}
