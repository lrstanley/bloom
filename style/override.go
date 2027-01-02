// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"image/color"
	"slices"
	"sync"
)

// Override is a set of changes to a theme, for one part of the screen. It
// says only what differs, and everything else stays as it is in the theme it
// is applied to. The same override therefore works on a dark theme, a light
// one, and inside another override:
//
//	var prod = style.NewOverride(
//		style.WithTone(style.Primary, style.Danger),
//		style.WithTint(style.Danger, 0.2),
//	)
//
// In bloom, bloom.BoxNode.Override applies one to everything in a box.
// [Scope.With] applies one to a scope.
//
// Make an override once and keep it, for example in a package variable. It
// remembers what it made of the last 128 themes, so applying it for each
// frame costs almost nothing, and widgets don't rebuild their styles. An
// override is safe to use from more than one goroutine.
type Override struct {
	opts []Option
	made recent[*Theme, *Theme] // the changed theme, by the theme it was made from
}

// NewOverride returns an override that applies opts to a theme, in order.
// They are the same options that [New] takes. An option that isn't given
// keeps what the theme has.
func NewOverride(opts ...Option) *Override { return &Override{opts: slices.Clone(opts)} }

// With returns s with the changes of o, on the same layer. A nil o changes
// nothing.
func (s Scope) With(o *Override) Scope {
	if o == nil {
		return s
	}
	s.t = o.made.get(s.t, func() *Theme { return newTheme(s.t.p, s.t.set, o.opts) })
	return s
}

// WithTone draws tone t as the tone as. With WithTone(Primary, Danger), for
// example, whatever is in the primary tone looks dangerous, including the
// line around what has focus and the tint of selected rows. It works with
// any palette, at any depth. With 16 colors nothing is tinted, so a palette
// that fills selected rows with one of the 16 keeps that color.
func WithTone(t, as Tone) Option {
	return func(th *Theme) { th.p = retone(th.p, t, as) }
}

// WithToneColor draws tone t in color c, such as a brand's color as the primary
// tone, or a color that the user picked for a server. What is made from the tone
// follows, such as its fills and, for [Primary], the tint of selected rows. c is
// made lighter or darker where it would be hard to read:
//
//	brand := style.New(palette, style.WithToneColor(style.Primary, lipgloss.Color("#ff5f00")))
//
// With 16 colors, t is drawn as the tone with the closest hue, as [WithTone]
// does, because the terminal decides what its colors look like. A gray is drawn
// as [Neutral]. With no colors, or if c is nil, nothing changes.
func WithToneColor(t Tone, c color.Color) Option {
	return func(th *Theme) { th.p = recolor(th.p, t, c) }
}

// WithTint mixes the color of tone t into the background, and shades every
// layer from the result. Text stays readable on it. amount is from 0 to 1.
// About 0.1 is a hint of the color, and 0.25 is hard to miss. Above 0.5, the
// background can become a color that muted text isn't readable on. A tint
// inside another adds to it.
//
// With 256 colors, a tint of a dark background can come out gray, because
// the terminal has few dark colors. With 16 colors, a tint does nothing.
// Combine it with [WithTone] or [WithBorder] to mark something there too.
func WithTint(t Tone, amount float64) Option {
	return func(th *Theme) { th.p = tint(th.p, t, amount) }
}

// WithStyles changes the styles of type S that widgets make from the theme.
// S is a widget's Styles struct, and fn changes the fields it wants to. This
// puts every button between brackets, for example:
//
//	bracketed := style.NewOverride(style.WithStyles(func(_ style.Scope, st *control.ButtonStyles) {
//		st.Open, st.Close = "‹", "›"
//	}))
//
// sc is the scope that the widget is drawn with. Take colors from it, so
// that they suit the theme.
//
// The closest change wins. An outer override runs before an inner one, and
// styles given to a widget itself, with its Styles or StylesFunc method,
// replace both. fn runs only when a widget makes its styles again, so it
// must not depend on anything that changes in between.
func WithStyles[S any](fn func(sc Scope, st *S)) Option {
	return func(th *Theme) {
		// Clip, because the theme this one was made from shares the array.
		th.set.styles = append(slices.Clip(th.set.styles), fn)
	}
}

// Restyle returns st with the changes that [WithStyles] made to styles of
// its type in sc's theme. Every petal calls it on the styles it makes from
// the theme. Call it in a widget of your own to let overrides change its
// styles too:
//
//	st := style.Restyle(sc, DefaultStyles(sc))
func Restyle[S any](sc Scope, st S) S {
	for _, f := range sc.t.set.styles {
		if fn, ok := f.(func(Scope, *S)); ok {
			changed := st // so that st goes on the heap only if it changes
			fn(sc, &changed)
			st = changed
		}
	}
	return st
}

// recentSize is how many values a recent keeps. It is more than the themes a
// screen has at once, even with one for each row of a list. If it were less,
// each frame would build all of them again.
const recentSize = 128

// recent keeps the last values that were built, by what they were
// built from.
type recent[K comparable, V any] struct {
	mu   sync.Mutex
	keys []K
	vals []V
	next int // the oldest entry, which is replaced next once it's full
}

// get returns the value for k. It calls build if the value isn't kept.
func (r *recent[K, V]) get(k K, build func() V) V {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := slices.Index(r.keys, k); i >= 0 {
		return r.vals[i]
	}
	v := build()
	if len(r.keys) < recentSize {
		r.keys, r.vals = append(r.keys, k), append(r.vals, v)
		return v
	}
	r.keys[r.next], r.vals[r.next] = k, v
	r.next = (r.next + 1) % recentSize
	return v
}
