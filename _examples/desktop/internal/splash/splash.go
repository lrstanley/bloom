// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package splash is what the terminal shows while the desktop starts up and
// shuts down. Starting up shows a logo and a progress bar. The desktop then
// opens from its middle row and fades in, like an old CRT turning on.
// Shutting down plays the same in reverse.
package splash

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/theme"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

// on is the value the power rests at while the desktop is on. The splash runs
// while the power goes from 0 to 1. The desktop turns on while it goes from 1
// to on, which is the last fifth of the time.
const on = 1.25

// Splash shows the splash, and holds the power of the desktop behind it.
type Splash struct {
	st theme.Styles

	// power runs from 0 to 1 while the splash starts up, and then on to the
	// constant on while the desktop turns on. To shut down, it runs back to
	// 0.
	power anim.Value
}

// New returns the splash, with the desktop off.
func New() *Splash {
	s := &Splash{}
	s.power = anim.NewValue(0, s.options()...)
	return s
}

// SetStyles sets the styles the splash is drawn with. The splash keeps its
// own copy, which a [theme.ChangeMsg] in Update replaces.
func (s *Splash) SetStyles(st theme.Styles) *Splash {
	s.st = st
	return s
}

func (s *Splash) options() []anim.Option {
	return []anim.Option{anim.Duration(2 * time.Second), anim.Ease(anim.Linear)}
}

// Skip turns the desktop on at once, without the splash. It is for tests.
func (s *Splash) Skip() { s.power = anim.NewValue(on, s.options()...) }

// Start starts the desktop up.
func (s *Splash) Start() tea.Cmd { return s.power.To(on) }

// Shutdown shuts the desktop down. The desktop closes to the splash, whose
// progress bar runs back down.
func (s *Splash) Shutdown() tea.Cmd { return s.power.To(0) }

// Off reports whether the desktop is shutting down or has shut down. It is
// also true before [Splash.Start] is called.
func (s *Splash) Off() bool { return s.power.Target() == 0 }

// On reports whether the desktop has finished starting up.
func (s *Splash) On() bool { return s.power.Float() >= on }

// Done reports whether the desktop has finished shutting down, so that the
// program can quit.
func (s *Splash) Done() bool { return s.Off() && s.power.Float() <= 0 }

// Update advances the power, and takes the styles of a new theme.
func (s *Splash) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(theme.ChangeMsg); ok {
		s.st = *msg.Styles
	}
	return s.power.Update(msg)
}

// Screen returns what the terminal shows. That is the splash, or the desktop,
// which may be turning on or off. It calls desktop to lay out the desktop,
// but only when the desktop shows.
func (s *Splash) Screen(desktop func() bloom.Child) bloom.Child {
	p := s.power.Float()
	if p >= 1 {
		// Once the desktop is on, drop the CRT effects, because they would
		// only cost a pass over the screen on every frame. Keep the
		// Transition, so that the paths of the nodes in it don't change.
		var crt []fx.Effect
		if p < on {
			crt = []fx.Effect{fx.Unfold{}, fx.Fade{}}
		}
		return bloom.Transition(anim.OutCubic(min((p-1)/(on-1), 1)), desktop(), crt...)
	}
	const width = theme.SplashWidth
	word := "starting up…"
	if s.Off() {
		word = "shutting down…"
	}
	return bloom.Centered(bloom.Column(
		bloom.Transition(min(p*3, 1), bloom.Text("❀ bloom").Style(s.st.SplashLogo), fx.Decode{}),
		bloom.Text(""),
		feedback.NewProgress().Styles(s.st.SplashBar).Set(p).Readouts(0).Width(width),
		bloom.Text(word).Style(s.st.SplashWord),
	))
}
