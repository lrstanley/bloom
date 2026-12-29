// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package unfold shows a part of a petal by unfolding it from its top, and hides
// it by folding it again. What's under the part moves along.
package unfold

import (
	"math"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// Fold is how far a part has unfolded, as of when it was last shown or hidden. A
// layout moves a copy of it on, with [Fold.At]. Make one with [Rest].
type Fold struct{ p anim.Presence } //nolint:recvcheck // At moves a copy of it on, and leaves the fold as it is.

// Rest returns a fold that has been shown or hidden for a long time.
func Rest(shown bool) Fold { return Fold{resting(shown, style.Transition{}, time.Time{})} }

func resting(shown bool, tr style.Transition, now time.Time) anim.Presence {
	p := anim.NewPresence(tr.Options()...)
	if shown {
		p.ShowAt(now.Add(-time.Hour))
		p.Advance(now)
	}
	return p
}

// Shown reports whether the part shows, or is unfolding. It doesn't while it
// folds.
func (f *Fold) Shown() bool { return f.p.Shown() }

// Set shows or hides the part, moving as tr does, and returns the command that
// draws the frames of that. It does nothing if the part is already so.
func (f *Fold) Set(shown bool, tr style.Transition, now time.Time) tea.Cmd {
	if f.Shown() == shown {
		return nil
	}
	f.p.Advance(now)
	if !tr.Enabled() {
		f.p = resting(shown, tr, now)
		return nil
	}
	if !f.p.Animating() {
		f.p = resting(!shown, tr, now)
	}
	if shown {
		f.p.ShowAt(now)
	} else {
		f.p.HideAt(now)
	}
	return redraw.Frames(0, tr.Duration)
}

// At returns how far the part has unfolded at now. It's all the way there if tr,
// which the theme can change meanwhile, doesn't animate.
func (f Fold) At(tr style.Transition, now time.Time) anim.Presence {
	f.p.Advance(now)
	if f.p.Animating() && !tr.Enabled() {
		return resting(f.Shown(), tr, now)
	}
	return f.p
}

// Layout returns as much of c as shows with p, from [Fold.At], in the width of
// ctx. If tr doesn't allow moving, c only fades. Don't call it once p is hidden.
func Layout(ctx bloom.Context, p anim.Presence, tr style.Transition, c bloom.Child) bloom.Child {
	if !p.Animating() {
		return c
	}
	if tr.Move {
		h := fit.Size(ctx.Theme(), ctx.Width(), 0, c).H
		c = bloom.Column(bloom.Fixed(int(math.Ceil(float64(h)*p.Progress())), bloom.Scroll(c, 0)))
	}
	return bloom.Present(p, c, fx.Fade{})
}
