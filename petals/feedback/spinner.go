// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"math"
	"strconv"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Outcome is how the work a [Spinner] waited on ended, or [Running] while it
// hasn't ended.
type Outcome uint8

// Outcomes.
const (
	// Running is work that hasn't finished.
	Running Outcome = iota
	// Succeeded is work that finished as it should: ✓.
	Succeeded
	// Failed is work that didn't finish: ✗.
	Failed
	// Warned is work that finished, with something to look at: !.
	Warned
	// Canceled is work that was stopped before it finished: –.
	Canceled
)

var outcomeNames = [...]string{"running", "succeeded", "failed", "warned", "canceled"} //nolint:goconst // each type names its own states.

// String returns the outcome's name, such as "succeeded".
func (o Outcome) String() string {
	if int(o) < len(outcomeNames) {
		return outcomeNames[o]
	}
	return "outcome(" + strconv.Itoa(int(o)) + ")"
}

// breathe is how long one cycle of fading in and out takes, which
// [SpinnerStyles.Still] does in place of a wide spin while motion is reduced.
const breathe = 1600 * time.Millisecond

// breathAt returns how lit a breathing glyph is at el. It goes from floor to
// 1 and back once each breathe.
func breathAt(el time.Duration, floor float64) float64 {
	ph := float64(el%breathe) / float64(breathe)
	return floor + (1-floor)*(0.5-0.5*math.Cos(2*math.Pi*ph))
}

// Spinner shows that something is working. It's a small animated glyph with
// an optional label and the time spent. When the work ends, the glyph is
// replaced by a mark of how it went, such as ✓. Make one with [NewSpinner].
//
// A spinner takes no keys or focus. Start it, return the command, and pass
// it every message.
//
// It's drawn again only when what it draws changes, for example with each
// frame of its spin. While it isn't laid out, for example in a hidden tab,
// it isn't drawn again at all. The spinners in a program share their beats,
// so a page of them is drawn as often as one: see [Metronome].
type Spinner struct {
	beats

	label  string
	styles styled.Styles[SpinnerStyles]
	look   spinnerLook

	delay     time.Duration
	after     time.Duration // time spent is shown once it reaches after, or never if negative
	slowAfter time.Duration

	now      func() time.Time
	started  time.Time
	ended    time.Time
	spinning bool
	outcome  Outcome
}

// NewSpinner returns a spinner with the default styles, labeled label.
// An empty label leaves only the glyph. The spinner doesn't spin until
// it's started.
func NewSpinner(label string) *Spinner {
	s := &Spinner{label: label, now: time.Now, after: -1}
	s.look.spin = QuadGap
	s.styles = styled.New(s.look.styles)
	return s
}

// shimmerEvery is how long the band of light set by [Spinner.Shimmer] takes
// to sweep across the label.
const shimmerEvery = 1600 * time.Millisecond

// spinnerLook holds the options of a spinner that its styles are made from.
type spinnerLook struct {
	spin                       Spin
	tones                      []style.Tone
	shimmer, ellipsis, reverse bool
	entrance                   time.Duration
}

// styles returns the styles made from the options in l, for drawing on sc.
func (l *spinnerLook) styles(sc style.Scope) SpinnerStyles {
	st := SpinnerStylesFor(sc, l.spin, l.tones...)
	if l.shimmer {
		st.Shimmer = shimmerEvery
	}
	st.Ellipsis, st.Reverse, st.Entrance = l.ellipsis, l.reverse, l.entrance
	return st
}

// Label sets the label, for example to say what's being done now. An empty
// label shows none.
func (s *Spinner) Label(label string) *Spinner { s.label = label; return s }

// Text returns the label.
func (s *Spinner) Text() string { return s.label }

// Spin sets the frames the spinner turns through, such as [Snake] or
// [Scanner](6). The default is [QuadGap].
func (s *Spinner) Spin(sp Spin) *Spinner { s.look.spin = sp; return s.restyle() }

// Tone sets the tone of the spin. Given more than one tone, it colors
// the spin with a gradient of them that flows across it. The default
// is [style.Primary].
func (s *Spinner) Tone(tones ...style.Tone) *Spinner { s.look.tones = tones; return s.restyle() }

// Shimmer sets whether a band of light sweeps across the label while the
// spinner spins.
func (s *Spinner) Shimmer(enabled bool) *Spinner { s.look.shimmer = enabled; return s.restyle() }

// Ellipsis sets whether dots that count up follow the label while the
// spinner spins.
func (s *Spinner) Ellipsis(enabled bool) *Spinner { s.look.ellipsis = enabled; return s.restyle() }

// Reverse sets whether the spin, the flow of the gradient, and the shimmer
// all run backwards.
func (s *Spinner) Reverse(enabled bool) *Spinner { s.look.reverse = enabled; return s.restyle() }

// Entrance makes the spinner fill in gradually over d once it shows. The
// cells of the spin and the characters of the label appear one at a time, in
// random order. Zero, the default, shows it all at once.
func (s *Spinner) Entrance(d time.Duration) *Spinner { s.look.entrance = d; return s.restyle() }

func (s *Spinner) restyle() *Spinner { s.styles.Reset(); return s }

// Styles sets how the spinner looks, whatever the theme. It replaces
// the styles made by the spinner's other options, such as
// [Spinner.Spin] and [Spinner.Tone].
func (s *Spinner) Styles(st SpinnerStyles) *Spinner { s.styles.Set(st); return s }

// StylesFunc sets fn to return the spinner's styles, in place of those made
// by its other options, such as [Spinner.Spin] and [Spinner.Tone]. It's
// called each time the spinner is drawn, with the scope of the theme and
// layer the spinner is drawn on (see [bloom.Context.Theme]). If the styles
// are slow to make, have fn keep them until what they're made from changes.
func (s *Spinner) StylesFunc(fn func(sc style.Scope) SpinnerStyles) *Spinner {
	s.styles.Func(fn)
	return s
}

func (s *Spinner) st() SpinnerStyles { return s.styles.Get() }

// Delay keeps the spinner hidden for d after it starts, so that it doesn't
// flash for work that's done sooner. A finished spinner shows whether or not
// d has passed.
func (s *Spinner) Delay(d time.Duration) *Spinner { s.delay = d; return s }

// ShowElapsed shows the time spent after the label, such as "12s" or
// "1m04s", once it reaches after. Zero shows it from the start. A negative
// value hides it, which is the default. The time stops counting when the
// spinner finishes.
func (s *Spinner) ShowElapsed(after time.Duration) *Spinner {
	s.after = after
	return s
}

// SlowAfter draws the time spent in [SpinnerStyles.Slow] once it's past d.
// By default that's the warning tone. Use it to point out work that takes
// longer than it should. If d is zero, the time never changes style.
func (s *Spinner) SlowAfter(d time.Duration) *Spinner { s.slowAfter = d; return s }

// Metronome makes the spinner move on m's beats. It then shares beats only
// with the spinners and bars that were also given m, not with the rest of
// the program's. Nil goes back to sharing the program's beats. Set it before
// the spinner starts.
func (s *Spinner) Metronome(m *Metronome) *Spinner { s.setMetronome(m); return s }

// Start starts the spinner as [Running], with the time spent at zero. It
// also restarts one that finished. Return the command, which makes it spin.
func (s *Spinner) Start() tea.Cmd {
	s.started, s.ended = s.now(), time.Time{}
	s.spinning, s.outcome = true, Running
	return s.metronome().want()
}

// Finish stops the spinner with outcome o, and keeps the time spent. The
// mark for o replaces the spin. For [Running], there's no mark, and
// [SpinnerStyles.Still] shows instead. If the spinner isn't spinning, Finish
// does nothing, and the spinner keeps the outcome it had.
func (s *Spinner) Finish(o Outcome) *Spinner {
	if !s.spinning {
		return s
	}
	s.spinning, s.outcome, s.ended = false, o, s.now()
	return s
}

// Spinning reports whether the spinner has started and hasn't finished.
func (s *Spinner) Spinning() bool { return s.spinning }

// Outcome returns how the spinner finished, or [Running] while it hasn't.
func (s *Spinner) Outcome() Outcome { return s.outcome }

// Elapsed returns the time from when the spinner started to now, or to when
// it finished. It's 0 if the spinner never started.
func (s *Spinner) Elapsed() time.Duration {
	switch {
	case s.started.IsZero():
		return 0
	case s.spinning:
		return s.now().Sub(s.started)
	}
	return s.ended.Sub(s.started)
}

// Update handles the spinner's beats, and reports whether it used msg. Pass
// it every message.
//
// A spinner that isn't spinning reports a beat as not used. The program then
// passes the beat on to the next spinner sharing it, which may be spinning.
func (s *Spinner) Update(msg tea.Msg) (tea.Cmd, bool) {
	if !s.beat(msg) || !s.spinning {
		return nil, false
	}
	// Ask for the next beat, which comes when what the spinner draws
	// changes.
	return s.metronome().want(), true
}

// motion returns how much a spinner or bar moves now. That's the lower of l,
// from its styles, and the program's level.
func motion(l anim.MotionLevel) anim.MotionLevel { return max(l, anim.Motion()) }

// formatElapsed formats the time spent, such as "12s", "1m04s" or "1h02m".
func formatElapsed(d time.Duration) string {
	sec := int(max(d, 0) / time.Second)
	switch {
	case sec < 60:
		return strconv.Itoa(sec) + "s"
	case sec < 3600:
		return strconv.Itoa(sec/60) + "m" + pad2(sec%60) + "s"
	}
	return strconv.Itoa(sec/3600) + "h" + pad2(sec/60%60) + "m"
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
