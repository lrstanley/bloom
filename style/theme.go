// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"fmt"
	"sync"

	"bloomfx.dev/bloom/anim"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// Theme is everything that widgets draw with. It is a [Palette] fitted to
// the terminal, along with a few related choices. Those are the line to draw
// where shades can't show, and how much things move.
//
// A theme is an immutable value. An app holds the current theme and makes a
// new one when the palette, a setting, or the terminal changes. Widgets that
// follow the theme then rebuild their styles from the new one. No style from
// an old theme is kept after the frame it was drawn in. Use [Memo] to build
// a widget's styles once per theme.
//
// A theme is also the [Scope] of its background, so its text styles are
// those for the page. For example, t.Muted() is muted text on the page, and
// t.On(style.Raised).Muted() is muted text on a dialog.
type Theme struct {
	Scope

	p   Palette
	set settings
}

// settings holds the choices of a theme other than its palette.
type settings struct {
	border lipgloss.Border
	motion anim.MotionLevel
	styles []any // the functions given to WithStyles, each a func(Scope, *S), outermost first
}

// Option changes a [Theme], either as [New] makes it or in an [Override].
type Option func(*Theme)

// WithBorder sets the line that is drawn where shades can't show, such as
// around a dialog with 16 colors. The default is [lipgloss.RoundedBorder].
func WithBorder(b lipgloss.Border) Option { return func(t *Theme) { t.set.border = b } }

// WithMotion sets how much the theme's transitions move. [anim.Reduced] only
// fades, and [anim.Off] turns transitions off. The default is [anim.Full].
// If the program's level from [anim.SetMotion] allows less motion, that
// level is used instead.
func WithMotion(l anim.MotionLevel) Option { return func(t *Theme) { t.set.motion = l } }

// New returns a theme that draws with p.
//
// New changes one swatch if p needs it. Something selected on the selected
// row, such as a chosen tab in it, needs a shade that differs from the row.
// If p gives it the same swatch as the row, New uses the row's pressed shade
// instead. A palette scanned from bubbletint's roles is one that does this.
func New(p Palette, opts ...Option) *Theme {
	if sr := &p.SelectedRow; same(sr.Selected.Color, sr.Fill.Color) && sr.Selected.Attr == sr.Fill.Attr {
		sr.Selected = sr.Active
	}
	return newTheme(p, settings{border: lipgloss.RoundedBorder()}, opts)
}

func newTheme(p Palette, set settings, opts []Option) *Theme {
	t := &Theme{p: p, set: set}
	for _, o := range opts {
		o(t)
	}
	t.Scope = Scope{t: t, l: Background}
	return t
}

// Source is a source of colors that can fill a [Palette] by its role tags. It is
// what *roles.Fitted is in bubbletint, so neither package has to import the
// other. P is the source's own palette, which only has to say whether it is
// dark.
type Source[P interface{ Dark() bool }] interface {
	// Scan fills the struct that dst points to. See [Palette] for the tags.
	Scan(dst any) error
	// Profile returns the color profile that the colors are fitted to.
	Profile() colorprofile.Profile
	Palette() P
}

// From returns a theme with the colors of src, such as a bubbletint tint fitted
// to the terminal:
//
//	f := roles.Derive(tint.TintTokyoNight).Fit(roles.Target{Profile: profile})
//	t, err := style.From(f)
//
// It returns an error if src can't fill the palette, for example because it is
// a version that doesn't know one of its roles.
//
// Filling a palette can take longer than a frame. Make a theme when the colors
// change, and keep it, rather than making it each time you draw.
func From[P interface{ Dark() bool }](src Source[P], opts ...Option) (*Theme, error) {
	p := Palette{Depth: DepthOf(src.Profile()), Dark: src.Palette().Dark()}
	if err := src.Scan(&p); err != nil {
		return nil, fmt.Errorf("style: fill the palette: %w", err)
	}
	return New(p, opts...), nil
}

// Lerp returns a theme t of the way from a to b, to fade from one to the other.
// t is from 0, which returns a, to 1, which returns b. Everything but the colors
// is b's. Text stays readable on its layer all the way, also from a dark theme to
// a light one.
//
// At a depth below 256 colors there is nothing in between, so Lerp returns b. It
// also does if a and b are fitted to different depths, or if only one of them
// paints the page in a color of its own, because the other leaves that to the
// terminal.
//
// In bloom, bloom.Root.FadeTheme fades the whole screen with it.
func Lerp(a, b *Theme, t float64) *Theme {
	switch {
	case t <= 0:
		return a
	case t >= 1 || a.p.Depth != b.p.Depth || b.p.Depth >= Depth16,
		mixable(a.p.Background.Fill.Color) != mixable(b.p.Background.Fill.Color):
		return b
	}
	return newTheme(lerp(a.p, b.p, t), b.set, nil)
}

var defaultTheme = sync.OnceValue(func() *Theme { return New(Derive(Colors{}, Depth16)) })

// Default returns the theme that widgets use until they are given one. It
// draws with the terminal's own 16 colors, which suit both dark and light
// terminals, so widgets look native without any setup.
func Default() *Theme { return defaultTheme() }

// Terminal returns a theme for a terminal that reported its colors. c holds
// the background and text colors, from [tea.BackgroundColorMsg] and
// [tea.ForegroundColorMsg]. profile is the color profile, from
// [tea.ColorProfileMsg]. If either color is nil, the theme uses the
// terminal's 16 colors.
//
// Unless [Colors.Paint] is set, the background is left as the terminal's
// own. Only the surfaces shaded from it are painted.
//
// [tea.BackgroundColorMsg]: https://pkg.go.dev/charm.land/bubbletea/v2#BackgroundColorMsg
// [tea.ForegroundColorMsg]: https://pkg.go.dev/charm.land/bubbletea/v2#ForegroundColorMsg
// [tea.ColorProfileMsg]: https://pkg.go.dev/charm.land/bubbletea/v2#ColorProfileMsg
func Terminal(c Colors, profile colorprofile.Profile, opts ...Option) *Theme {
	return New(Derive(c, DepthOf(profile)), opts...)
}

// DepthOf returns the depth that a color profile draws at. An unknown
// profile gives [DepthTrue], because terminals that don't report a profile
// usually support true color.
func DepthOf(p colorprofile.Profile) Depth {
	switch p {
	case colorprofile.ANSI256:
		return Depth256
	case colorprofile.ANSI:
		return Depth16
	case colorprofile.ASCII, colorprofile.NoTTY:
		return DepthNone
	case colorprofile.Unknown, colorprofile.TrueColor:
	}
	return DepthTrue
}

// Profile returns the color profile that draws at depth d. Use it to limit a
// renderer to that depth, so that colors mixed outside the theme, for
// example by effects, are limited too.
func (d Depth) Profile() colorprofile.Profile {
	switch d {
	case Depth256:
		return colorprofile.ANSI256
	case Depth16:
		return colorprofile.ANSI
	case DepthNone:
		return colorprofile.ASCII
	case DepthTrue:
	}
	return colorprofile.TrueColor
}

// Palette returns a copy of the theme's palette. Use it to draw with a
// swatch directly.
func (t *Theme) Palette() Palette { return t.p }

// Depth returns the depth the palette is fitted to.
func (t *Theme) Depth() Depth { return t.p.Depth }

// Dark reports whether the background is dark.
func (t *Theme) Dark() bool { return t.p.Dark }

// Border returns the line that is drawn where shades can't show.
// See [Scope.Box].
func (t *Theme) Border() lipgloss.Border { return t.set.border }

// Memo returns a function that runs build once per theme. When it is called
// with one of the last 128 themes, it returns the same result without running
// build.
//
// Use it for styles that are requested each time something is drawn, for
// example in a petal's StylesFunc. Following a theme then costs nothing
// until the theme changes:
//
//	var listStyles = style.Memo(func(t *style.Theme) list.Styles {
//		st := list.DefaultStyles(t.Scope)
//		st.Rows.Gap = 1
//		return st
//	})
//
//	l := list.New(files).StylesFunc(func(sc style.Scope) list.Styles { return listStyles(sc.Theme()) })
//
// The returned function is safe to call from more than one goroutine.
func Memo[T any](build func(*Theme) T) func(*Theme) T {
	var built recent[*Theme, T]
	return func(t *Theme) T { return built.get(t, func() T { return build(t) }) }
}
