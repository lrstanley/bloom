// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image/color"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// TerminalColors is what the terminal has reported about its colors. Until it
// has reported one, that one is nil, and Profile is [colorprofile.Unknown].
type TerminalColors struct {
	// Bg and Fg are the terminal's own background and text color.
	Bg, Fg color.Color
	// Profile is how many colors the terminal can draw.
	Profile colorprofile.Profile
}

// Dark reports whether the terminal's background is dark. It is true until the
// terminal reports its background, because most are.
func (t TerminalColors) Dark() bool {
	return t.Bg == nil || tea.BackgroundColorMsg{Color: t.Bg}.IsDark()
}

// WithTheme sets the theme components draw with. See [Root.SetTheme], which
// changes it later.
func WithTheme(t *style.Theme) Option {
	return func(c *config) { c.theme, c.themeFunc = t, nil }
}

// WithThemeFunc makes the theme components draw with from the colors that the
// terminal reports. See [Root.SetThemeFunc], which changes it later. Return the
// command of [Root.Init] from the model's Init, so that the terminal is asked
// for them.
func WithThemeFunc(fn func(TerminalColors) *style.Theme) Option {
	return func(c *config) { c.themeFunc = fn }
}

// Theme returns the theme components draw with. It is [style.Default] until
// one is set. While [Root.FadeTheme] fades to another theme, it is the one that
// is on screen, between the two.
func (r *Root) Theme() *style.Theme { return r.r.theme.Theme() }

// SetTheme sets the theme components draw with, from the next frame on.
// [Context.Theme] returns its styles to them. Every petal takes its styles
// from the theme, unless it is given others with its Styles or StylesFunc. A
// nil t sets [style.Default], which uses the terminal's own 16 colors.
//
// A theme that paints its background also sets the colors that effects blend
// with, where [Root.SetColors] sets none, and the colors of the view from
// [Root.View].
func (r *Root) SetTheme(t *style.Theme) {
	r.themeFunc, r.fade = nil, themeFade{}
	r.showTheme(t)
}

// SetThemeFunc sets the theme to what fn makes of the terminal's colors. It
// calls fn right away, and again when the terminal reports a color or how many
// it can draw, which it does as the program starts. If what fn makes depends on
// a setting too, call SetThemeFunc again when that changes.
//
// This draws in shades of the terminal's own colors, whatever they are:
//
//	ui.SetThemeFunc(func(t bloom.TerminalColors) *style.Theme {
//		return style.Terminal(style.Colors{Bg: t.Bg, Fg: t.Fg}, t.Profile)
//	})
//
// A program with a dark theme and a light one can pick between them with
// [TerminalColors.Dark]. fn runs several times as the program starts, so make
// such themes once and have it return one of them.
//
// While the theme paints the screen, a terminal reports the painted colors as
// its own. Those are ignored. [Root.SetTheme] and [Root.FadeTheme] stop the
// theme from following the terminal, as does a nil fn, which sets
// [style.Default].
func (r *Root) SetThemeFunc(fn func(TerminalColors) *style.Theme) {
	r.SetTheme(nil)
	r.themeFunc = fn
	r.retheme()
}

// FadeTheme is [Root.SetTheme], but fades from the theme on screen to t. Return
// its command from the model's Update, or from the handler that calls it.
//
// How long that takes is up to t, by its [style.MotionTheme]. The theme changes
// at once if motion is off, or if [style.Lerp] has nothing in between the two,
// for example with 16 colors. A fade that starts during another one goes on from the
// colors on screen, so a program can call it for each theme that the user looks
// at in a menu.
//
// Components get a new theme for each frame of the fade. Keep the styles that
// you make from a theme with [style.Memo], or make them from [Root.Theme] in
// View, so that they fade too.
func (r *Root) FadeTheme(t *style.Theme) tea.Cmd {
	if t == nil {
		t = style.Default()
	}
	from, tr := r.Theme(), t.Motion(style.MotionTheme)
	if from == t || !tr.Enabled() || style.Lerp(from, t, 0.5) == t {
		r.SetTheme(t)
		return nil
	}
	r.themeFunc = nil
	r.fade = themeFade{from: from, to: t, at: anim.NewValue(0, tr.Options()...)}
	r.fade.at.SetTarget(1, r.now())
	return r.tick(nil)
}

// showTheme draws with t, or with [style.Default] if it is nil.
func (r *Root) showTheme(t *style.Theme) {
	if t == nil {
		t = style.Default()
	}
	r.r.theme = t.Scope
}

// retheme makes the theme again, if it follows the terminal.
func (r *Root) retheme() {
	if r.themeFunc != nil {
		r.showTheme(r.themeFunc(r.term))
	}
}

// echoes reports whether c, a color that the terminal reported as its own, is
// only the one that the theme painted it with. known is the one it reported
// before. The first report is never an echo, because [Root.Init] asks before
// anything is painted.
func echoes(c, known, painted color.Color) bool {
	if c == nil || known == nil || painted == nil {
		return false
	}
	return color.RGBAModel.Convert(c) == color.RGBAModel.Convert(painted)
}

// painted returns the colors the theme paints the screen with. A nil color
// is left to the terminal.
func (r *Root) painted() (fg, bg color.Color) {
	g := r.Theme().Palette().Background
	if !style.HasColor(g.Fill.Color) {
		return nil, nil
	}
	return g.Text.Color, g.Fill.Color
}

// themeFade is a change from one theme to another. The zero value is none.
type themeFade struct {
	from, to *style.Theme
	at       anim.Value // from 0 to 1
}

// stepFade moves the theme on screen along, if it is fading.
func (r *Root) stepFade() {
	switch f := &r.fade; {
	case !f.at.Animating():
	case f.at.Advance(r.now()):
		r.showTheme(style.Lerp(f.from, f.to, f.at.Float()))
	default:
		r.SetTheme(f.to)
	}
}
