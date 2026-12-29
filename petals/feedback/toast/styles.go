// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toast

import (
	"strconv"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Variant is how a toast is drawn: as a [Card], a [Bar] or a [Pill].
type Variant uint8

// Variants.
const (
	// Card is a box with a border in its tone. It holds the glyph and
	// title, then the detail, the actions and the countdown, each below the
	// last. The countdown is a thin line that empties as the toast's time
	// runs out.
	Card Variant = iota
	// Bar is a card without a border, on the fill of the raised layer. A bar
	// down its left edge, in its tone, sets it apart.
	Bar
	// Pill is one line, filled with its tone: the glyph, the title, the
	// detail and the actions. Its fill is its countdown, and drains from the
	// end as the toast's time runs out. It drains only where the fill can be
	// told from the soft fill of its tone.
	Pill
)

var variantNames = [...]string{"card", "bar", "pill"}

// String returns the variant's name, such as "card".
func (v Variant) String() string {
	if int(v) < len(variantNames) {
		return variantNames[v]
	}
	return "variant(" + strconv.Itoa(int(v)) + ")"
}

// Look is how toasts of one tone are drawn.
type Look struct {
	// Box draws the toast around its content: its fill, border and padding.
	// Focused is used instead while the toast has the focus. It must look
	// different from Box even without color, for example by a heavier
	// border. Both should take the same space, so nothing moves when the
	// focus does.
	Box, Focused lipgloss.Style
	// Glyph goes before the title, such as "✓", and Mark draws it. Mark also
	// draws a toast's own [Toast.Glyph].
	Glyph string
	Mark  lipgloss.Style
	// Title draws the first line of the toast, and Detail the second.
	Title, Detail lipgloss.Style
	// Count draws the number of times the toast was shown, such as "×3".
	Count lipgloss.Style
	// Close draws the × that dismisses the toast. It shows while the toast
	// is under the pointer or has the focus.
	Close lipgloss.Style
	// Countdown draws the bar of a [Card] or [Bar] toast that empties as its
	// time runs out.
	Countdown feedback.ProgressStyles
	// Drained draws the part of a [Pill] whose time has run out: its
	// fill and its text. The pill drains only if this fill can be told
	// from Box's.
	Drained lipgloss.Style
	// Action draws the toast's buttons.
	Action control.ButtonStyles
}

// Styles is how a [Stack]'s toasts look, and how they come and go. Get one
// from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Variant is how each toast is laid out.
	Variant Variant
	// Tones holds the look of a toast in each tone. A tone that isn't in it
	// takes the [style.Neutral] look.
	Tones map[style.Tone]Look
	// Close is the glyph that dismisses a toast on a click, such as "×". If
	// it's empty, no glyph shows, but [KeyMap] Dismiss still works.
	Close string
	// More draws the count of the toasts that wait, such as "+4 more": see
	// [Stack.Queue].
	More lipgloss.Style
	// Spinner is how a [Loading] toast's glyph moves.
	Spinner feedback.SpinnerStyles
	// Countdown sets whether toasts show their time running out: with a bar
	// on a [Card] or [Bar] toast, and with the draining fill of a [Pill].
	Countdown bool
	// Gap is the number of rows between toasts.
	Gap int
	// MinWidth and MaxWidth limit the stack's width. Within them and the
	// screen, the stack is as wide as its widest toast needs. They don't
	// apply to a [Pill], which has its own width.
	MinWidth, MaxWidth int
	// Enter is how a toast comes in. It slides from the edge it sits on, or
	// only fades if the transition doesn't allow moving. The toasts around
	// it also take Enter's time to glide out of its way or into its place.
	// Leave is how a toast goes, which is by fading. If either is the zero
	// value, it happens at once.
	Enter, Leave style.Transition
}

// DefaultStyles returns the styles for [Card] toasts in theme t.
func DefaultStyles(t *style.Theme) Styles { return StylesFor(t, Card) }

// StylesFor returns the styles for toasts drawn as v in theme t, on the
// [style.Raised] layer. Each tone has its own glyph, so a toast can be read
// without color:
//
//	neutral  •    primary   ◆    secondary  ◇
//	info     i    success   ✓    warning    !    danger  ✗
//
// A focused [Card] has a heavy border in the primary tone, and a focused
// [Bar] has a full bar in it. A focused [Pill] is marked as [style.Focused]
// does, usually with an underline. Toasts come in with the theme's
// [style.MotionToast] transition, and go with its [style.MotionClose].
func StylesFor(t *style.Theme, v Variant) Styles {
	sc := t.On(style.Raised)
	s := Styles{
		Variant:   v,
		Tones:     make(map[style.Tone]Look, len(style.Tones())),
		Close:     "×",
		More:      sc.Filled(sc.Muted()).Padding(0, 1),
		Spinner:   feedback.SpinnerStylesFor(sc, feedback.Dots, style.Primary),
		Countdown: true,
		Gap:       1,
		MinWidth:  28,
		MaxWidth:  56,
		Enter:     t.Motion(style.MotionToast),
		Leave:     t.Motion(style.MotionClose),
	}
	if v == Pill {
		s.Gap, s.MinWidth = 0, 0
	}
	for _, tone := range style.Tones() {
		s.Tones[tone] = lookFor(t, sc, v, tone)
	}
	return s
}

// lookFor returns the look of a toast in tone, drawn as v on sc.
func lookFor(t *style.Theme, sc style.Scope, v Variant, tone style.Tone) Look {
	l := Look{
		Glyph:     tones.Glyph(tone),
		Mark:      sc.ToneText(tone).Bold(true),
		Title:     sc.Text().Bold(true),
		Detail:    sc.Muted(),
		Count:     sc.Subtle(),
		Close:     sc.Subtle(),
		Countdown: feedback.ProgressStylesFor(sc, feedback.LineBar, tone),
		Action:    control.ButtonStylesFor(sc, strong(tone), style.Soft),
	}
	if tone == style.Neutral {
		l.Mark = sc.Muted().Bold(true)
		l.Countdown = feedback.ProgressStylesFor(sc, feedback.LineBar, style.Primary)
	}
	// The countdown's bar never springs, because it's set directly as time
	// runs out.
	l.Countdown.Frequency = 0
	switch v {
	case Card:
		l.Box = sc.Frame(tone, style.Idle).Padding(0, 1)
		l.Focused = sc.Frame(style.Neutral, style.Focus).Border(heavier(t.Border())).Padding(0, 1)
	case Bar:
		rail := lipgloss.Border{Left: "▎"}
		l.Box = sc.Fill().Border(rail, false, false, false, true).
			BorderForeground(sc.ToneText(tone).GetForeground()).
			BorderBackground(sc.Fill().GetBackground()).Padding(0, 1)
		l.Focused = l.Box.Border(lipgloss.Border{Left: "█"}, false, false, false, true).
			BorderForeground(sc.ToneText(style.Primary).GetForeground())
	case Pill:
		fill := sc.Tone(strong(tone), style.Solid, style.Idle)
		l.Box = fill.Padding(0, 1)
		l.Focused = style.Focused(fill).Padding(0, 1)
		// Text on the solid fill takes the fill's own colors, and its
		// reverse video if it has it. Only the weight differs between
		// the parts.
		ink := style.Onto(lipgloss.NewStyle(), fill.UnsetBold())
		l.Mark, l.Title = ink.Bold(true), ink.Bold(true)
		l.Detail, l.Count, l.Close = ink, ink, ink
		l.Drained = sc.Tone(strong(tone), style.Soft, style.Idle)
		l.Action = control.ButtonStylesFor(sc, strong(tone), style.Soft)
	}
	return l
}

// strong returns the tone for the parts of a toast drawn strongly: its
// buttons and the fill of a [Pill]. That's the toast's own tone. A neutral
// toast uses the primary tone, because a neutral fill would look disabled.
func strong(t style.Tone) style.Tone {
	if t == style.Neutral {
		return style.Primary
	}
	return t
}

// heavier returns a heavier border than b for a focused box, so the focus
// shows without color. That's a thick border for a light or rounded one, and
// a double border for one that's already thick.
func heavier(b lipgloss.Border) lipgloss.Border {
	switch b.Top {
	case "━", "═":
		return lipgloss.DoubleBorder()
	}
	return lipgloss.ThickBorder()
}

// look returns the look of tone t, or of [style.Neutral] if t has none.
func (s *Styles) look(t style.Tone) *Look {
	if l, ok := s.Tones[t]; ok {
		return &l
	}
	l := s.Tones[style.Neutral]
	return &l
}

// Durations is how long toasts show before they go on their own. Set them
// with [Stack.Durations]. If Error or Action is zero, Default is used in
// its place.
type Durations struct {
	// Default is for a toast without actions, and Error is for one in the
	// danger tone.
	Default, Error time.Duration
	// Action is for a toast with actions, in any tone, so there's time to
	// use them.
	Action time.Duration
}

// DefaultDurations returns 4 seconds for a toast, 8 for an error, and 10 for
// a toast with actions.
func DefaultDurations() Durations {
	return Durations{Default: 4 * time.Second, Error: 8 * time.Second, Action: 10 * time.Second}
}

// of returns how long t shows: its own duration if it set one, or else the
// one in d that applies to it.
func (d Durations) of(t *Toast) time.Duration {
	switch {
	case t.duration != 0:
		return t.duration
	case len(t.actions) > 0 && d.Action != 0:
		return d.Action
	case t.tone == style.Danger && d.Error != 0:
		return d.Error
	}
	return d.Default
}
