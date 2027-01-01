// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"image/color"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles is how a [View] looks. Get one from [StylesFor] or [DefaultStyles]. What the program
// draws has its own colors, but for those in ANSI.
type Styles struct {
	// Frame is the box around the program, FrameFocused the box while it gets the keys, and
	// FrameReleased while the view has focus but the program doesn't get them. The title goes
	// on its top border, the hint and the progress on its bottom one, and the scrollbar on its
	// right one. If it has no border, these are in the corners, and there's no title.
	Frame, FrameFocused, FrameReleased lipgloss.Style
	// Title is the style of the title, and Bell the same for a moment after the bell rang.
	Title, Bell, Info lipgloss.Style

	// Hint is the text that says which key gives the keyboard to the program, or takes it
	// back, and how far the view is scrolled.
	Hint lipgloss.Style
	// Selection is the text that's selected. Without a color, the text's own two change
	// places.
	Selection lipgloss.Style
	// Cursor is the cell with the program's cursor while it doesn't get the keys. While it
	// does, that's the terminal's own cursor.
	Cursor lipgloss.Style

	// Done is the row at the end that says how the program ended, and Failed the same if
	// something went wrong. Restart is its button to start the program again, and
	// RestartHover the same under the pointer.
	Done, Failed, Restart, RestartHover lipgloss.Style

	// Progress is the part of the bottom border up to where the program is, and
	// ProgressError and ProgressWarning the same for work that failed, and for work that
	// waits. ProgressRune is what it's drawn with, and is one column wide.
	Progress, ProgressError, ProgressWarning lipgloss.Style
	ProgressRune                             string

	// ANSI are the 16 colors that programs know by their number, such as 1 for red. Those
	// that are nil are the terminal's own, as all of them are by default if the background is
	// too. On a background of the theme's own, those of the terminal might not be readable,
	// and the default is the theme's tones.
	ANSI [16]color.Color

	// Scrollbar is the scrollbar, and ScrollbarHover replaces it under the pointer. If its
	// thumb has no color, it takes that of the border it's on.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// DefaultStyles returns the styles of a view that looks like [Plain], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Plain) }

// StylesFor returns the styles of a look, for drawing on sc.
func StylesFor(sc style.Scope, l Look) Styles {
	plain := lipgloss.NewStyle()
	st := Styles{
		Frame: plain, FrameFocused: plain, FrameReleased: plain,
		Title: sc.Heading(), Bell: sc.Tone(style.Warning, style.Solid, style.Idle), Info: sc.Subtle(),
		Hint:   sc.Tone(style.Neutral, style.Soft, style.Idle),
		Cursor: sc.Row(style.Active).Underline(true),
		Done:   sc.Tone(style.Neutral, style.Soft, style.Idle), Failed: sc.Tone(style.Danger, style.Soft, style.Idle),
		Restart: sc.Tone(style.Primary, style.Soft, style.Idle).Bold(true), RestartHover: sc.Tone(style.Primary, style.Solid, style.Idle),
		Progress: sc.ToneText(style.Primary), ProgressError: sc.ToneText(style.Danger), ProgressWarning: sc.ToneText(style.Warning),
		ProgressRune: "━",
		Scrollbar:    bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
	}
	st.ScrollbarHover = bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.ToneText(style.Primary)}
	if l == Bordered {
		st.Frame, st.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
		st.FrameReleased = st.Frame.BorderForeground(sc.ToneText(style.Warning).GetForeground())
		st.Hint = sc.Subtle()
		st.Scrollbar.ThumbStyle = st.Scrollbar.ThumbStyle.UnsetForeground()
	}
	if p := sc.Theme().Palette(); style.HasColor(p.On(sc.Layer()).Fill.Color) && (p.Depth == style.DepthTrue || p.Depth == style.Depth256) {
		st.ANSI = tones(sc)
	}
	switch sc.Theme().Depth() {
	case style.DepthNone:
		st.Hint, st.Done, st.Cursor = plain.Reverse(true), plain.Reverse(true), plain.Underline(true)
		st.Failed, st.Bell = plain.Reverse(true).Bold(true), plain.Reverse(true).Bold(true)
		st.Restart, st.RestartHover = plain.Reverse(true).Underline(true), plain.Bold(true).Underline(true)
		if l == Bordered {
			st.Hint = plain.Faint(true)
		}
	case style.Depth16:
		if l == Plain { // the soft fills have none
			st.Hint = st.Hint.Reverse(true)
		}
		st.Done, st.Failed = st.Done.Reverse(true), st.Failed.Reverse(true)
		st.Restart = st.Restart.Reverse(true)
	case style.DepthTrue, style.Depth256:
	}
	return st
}

// tones returns the theme's colors that are closest to what the 16 are for.
func tones(sc style.Scope) (c [16]color.Color) {
	tone := func(t style.Tone) color.Color { return sc.ToneText(t).GetForeground() }
	c[1], c[2], c[3] = tone(style.Danger), tone(style.Success), tone(style.Warning)
	c[4], c[5], c[6] = tone(style.Primary), tone(style.Secondary), tone(style.Info)
	copy(c[9:15], c[1:7]) // the bright ones
	p := sc.Theme().Palette()
	dark, light := or(p.Page, p.Background.Fill.Color), sc.Text().GetForeground()
	if !p.Dark {
		dark, light = light, dark
	}
	c[0], c[8], c[7], c[15] = dark, sc.Subtle().GetForeground(), light, light
	for i := range c {
		if !style.HasColor(c[i]) {
			c[i] = nil
		}
	}
	return c
}
