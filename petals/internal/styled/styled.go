// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package styled holds the styles a petal is drawn in. They are either the
// petal's own, made from the theme it's drawn with, or styles the program
// gives it.
package styled

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
)

// Styles holds the styles of a petal, of type S. Make one with [New].
type Styles[S any] struct {
	own    func(style.Scope) S    // makes the petal's own styles from its options
	custom func(style.Scope) S    // makes the program's styles, from Func, instead of own, or nil
	finish func(S, style.Scope) S // applies options that change either's styles, or nil

	sc     style.Scope      // the theme and layer the petal was last drawn on
	s      S                // the program's styles if fixed is set, the petal's own if ok is, or custom's last
	fixed  bool             // s is what Set was given, before finish
	ok     bool             // s is the petal's own styles, made for sc and motion
	motion anim.MotionLevel // the motion level s was made for, which transitions follow
	shared *Shared[S]       // what Share returned, until something changes
}

// New returns a Styles that uses the petal's own styles, made by own and
// changed by the theme's overrides (see [style.WithStyles]). They
// are cached until [Styles.Reset] or [Styles.Refresh] is called, or until
// the theme, the layer the petal is drawn on, or [anim.Motion] changes.
func New[S any](own func(style.Scope) S) Styles[S] { return Styles[S]{own: own} }

// Finish sets fn to change the styles before they are used, whether they are
// the petal's own or the program's. Use it for options that apply to both,
// such as a box around the petal.
func (s Styles[S]) Finish(fn func(S, style.Scope) S) Styles[S] { s.finish = fn; return s }

// Set draws the petal in s, whatever the theme.
func (s *Styles[S]) Set(st S) { s.s, s.fixed, s.ok, s.custom, s.shared = st, true, false, nil, nil }

// Func draws the petal in the styles fn returns. fn is called each time the
// petal is drawn, because its result can depend on more than the theme.
func (s *Styles[S]) Func(fn func(style.Scope) S) {
	s.custom, s.fixed, s.ok, s.shared = fn, false, false, nil
}

// Reset drops any styles the program set, and makes the petal's own styles
// again. Call it when an option they are made from changes.
func (s *Styles[S]) Reset() { s.custom, s.fixed, s.ok, s.shared = nil, false, false, nil }

// Refresh makes the petal's own styles again, but keeps any styles the
// program set. Call it when an option that [Styles.Finish] reads changes.
func (s *Styles[S]) Refresh() { s.ok, s.shared = false, nil }

// In returns the styles for drawing in ctx.
func (s *Styles[S]) In(ctx bloom.Context) S { return s.On(ctx.Theme()) }

// Ref returns the styles for drawing in ctx, as In does, but without copying
// them, unless they are the program's and Finish changes them. Use it for
// styles so large that a copy for each frame costs. The styles are only for
// reading, and they change with the next call of a method of s.
func (s *Styles[S]) Ref(ctx bloom.Context) *S {
	s.move(ctx.Theme())
	return s.ref()
}

// Beside returns the styles for a part of the petal that the layout of ctx
// places apart from the rest of it, such as a scrollbar on the border of a
// box around the petal. They use the theme of ctx, for the layer the petal
// was last drawn on.
func (s *Styles[S]) Beside(ctx bloom.Context) S {
	sc := ctx.Theme()
	if s.sc.Theme() != nil {
		sc = sc.Theme().On(s.sc.Layer())
	}
	return s.On(sc)
}

// On returns the styles for drawing on sc, and remembers sc
// for [Styles.Get].
func (s *Styles[S]) On(sc style.Scope) S { s.move(sc); return s.Get() }

func (s *Styles[S]) move(sc style.Scope) {
	s.ok = s.ok && sc == s.sc
	s.sc = sc
}

// Get returns the styles for the theme and layer the petal was last drawn
// on. Before the petal is drawn, it uses the background of the
// [style.Default] theme.
func (s *Styles[S]) Get() S {
	if s.sc.Theme() == nil {
		s.sc = style.Default().Scope
	}
	if s.fixed {
		return s.finished(s.s) // ref would allocate a copy for finish
	}
	return *s.ref()
}

// ref returns the styles that Get does, for the scope of s.
func (s *Styles[S]) ref() *S {
	switch {
	case s.fixed && s.finish == nil:
		return &s.s
	case s.fixed:
		st := s.finish(s.s, s.sc) // s.s stays as the program set it
		return &st
	case s.custom != nil:
		s.s = s.finished(s.custom(s.sc))
		return &s.s
	}
	if m := anim.Motion(); !s.ok || s.motion != m {
		s.s, s.ok, s.motion = s.finished(style.Restyle(s.sc, s.own(s.sc))), true, m
	}
	return &s.s
}

func (s *Styles[S]) finished(st S) S {
	if s.finish == nil {
		return st
	}
	return s.finish(st, s.sc)
}
