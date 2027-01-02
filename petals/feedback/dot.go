// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Dot shows the status of something by the tone of a dot, with an optional
// label and a note after it, such as "● api live". Make one with [NewDot].
//
// It can pulse while what it stands for is live (see [Dot.SetLive]). A dot
// that does belongs in the model, and is passed every message. A program can
// make any other dot each time it's drawn.
type Dot struct {
	beats

	label, note string
	tone        style.Tone
	styles      styled.Styles[DotStyles]
	live        bool
	now         func() time.Time
}

// NewDot returns a dot in the [style.Neutral] tone, labeled label. An empty
// label leaves only the dot.
func NewDot(label string) *Dot {
	d := &Dot{label: label, now: time.Now}
	d.styles = styled.New(func(sc style.Scope) DotStyles { return DotStylesFor(sc, d.tone) })
	return d
}

// Label sets the label, which names what the dot stands for.
func (d *Dot) Label(s string) *Dot { d.label = s; return d }

// Note sets what goes after the label, such as "degraded". It says in words
// what the tone shows, for people who can't tell the tones apart.
func (d *Dot) Note(s string) *Dot { d.note = s; return d }

// Tone sets the tone of the dot, such as [style.Success] for something that's
// up. The default is [style.Neutral].
func (d *Dot) Tone(t style.Tone) *Dot { d.tone = t; d.styles.Reset(); return d }

// Styles sets how the dot looks, whatever the theme. It replaces the styles of
// its [Dot.Tone].
func (d *Dot) Styles(s DotStyles) *Dot { d.styles.Set(s); return d }

// StylesFunc sets fn to return the dot's styles, in place of those of its
// [Dot.Tone]. fn runs each time the dot is drawn, with the scope of the theme
// and layer it's drawn on (see [bloom.Context.Theme]).
func (d *Dot) StylesFunc(fn func(sc style.Scope) DotStyles) *Dot {
	d.styles.Func(fn)
	return d
}

// Metronome makes the dot pulse on m's beats, rather than on those it shares
// with the program's spinners and bars. Nil goes back to sharing them. Set it
// before the dot is live.
func (d *Dot) Metronome(m *Metronome) *Dot { d.setMetronome(m); return d }

// SetLive sets whether the dot pulses, for something that's going on now, such
// as a stream that's connected. Return the command, which makes it pulse.
//
// All live dots pulse together. One that isn't laid out, for example in a
// hidden tab, causes no redraws.
func (d *Dot) SetLive(on bool) tea.Cmd {
	d.live = on
	if !on {
		return nil
	}
	return d.metronome().want()
}

// IsLive reports whether the dot is set to pulse.
func (d *Dot) IsLive() bool { return d.live }

// Update handles the beats that make the dot pulse, and reports whether it used
// msg. Pass it every message. A dot that isn't live reports a beat as not
// used, so that the program passes it on to what else moves.
func (d *Dot) Update(msg tea.Msg) (tea.Cmd, bool) {
	if !d.beat(msg) || !d.live {
		return nil, false
	}
	return d.metronome().want(), true
}

// dotFrame is how long each step of a dot's fade shows.
const dotFrame = time.Second / 10

// glyph returns the dot as it's drawn now, and how long it stays that way, or
// 0 if it doesn't change.
func (d *Dot) glyph(st *DotStyles) (s string, lasts time.Duration) {
	level := motion(st.Motion)
	if !d.live {
		return st.Dot.Render(st.Glyph), 0
	}
	at := time.Duration(d.now().UnixNano())
	switch {
	case st.Pulse <= 0 || level == anim.Off:
	case st.Blend:
		// A fade doesn't move anything, so it stays with motion reduced.
		phase := float64(at.Truncate(dotFrame)%st.Pulse) / float64(st.Pulse)
		lit := breathAt(time.Duration(phase*float64(breathe)), 0.25)
		c := blend.Mix(st.Dim.GetForeground(), st.Dot.GetForeground(), lit)
		return st.Dot.Foreground(c).Render(st.Glyph), dotFrame - at%dotFrame
	case level == anim.Full:
		half := max(st.Pulse/2, 1)
		lasts = half - at%half
		if at%st.Pulse < half {
			return st.Dot.Render(st.Glyph), lasts
		}
		return st.Dim.Render(st.Hollow), lasts
	}
	return st.Dot.Render(st.Still), 0
}

// Layout implements [bloom.Child]. The dot is one line at its natural size. If
// the label and the note don't fit, they're cut with "…", and all of them are
// in a tooltip.
func (d *Dot) Layout(ctx bloom.Context) bloom.Child {
	st := d.styles.Ref(ctx)
	glyph, lasts := d.glyph(st)
	if d.live {
		d.metronome().laidOut(lasts)
	}
	parts := []bloom.Child{fixed(glyph, ctx.WidthMethod())}
	text := ""
	if d.label != "" {
		text = st.Label.Render(d.label)
	}
	if d.note != "" {
		if text != "" {
			text += " "
		}
		text += st.Note.Render(d.note)
	}
	if text != "" {
		parts = append(parts, bloom.Auto(bloom.Text(text).Truncate()))
	}
	return natural(bloom.Row(parts...).Gap(st.Gap))
}

// DotStyles is how a [Dot] looks and pulses. Make them with [DotStylesFor].
type DotStyles struct {
	// Glyph is the dot, such as "●". Dot draws it.
	Glyph string
	Dot   lipgloss.Style
	// Gap is the number of cells between the dot and what's after it.
	Gap int
	// Label draws the label, and Note draws the note after it.
	Label, Note lipgloss.Style

	// Pulse is how long a live dot takes to fade and come back, such as 1.6
	// seconds. Zero turns the pulse off.
	Pulse time.Duration
	// Blend is whether colors can be mixed. A live dot then fades from Dot to
	// Dim and back. Otherwise it changes between Glyph in Dot and Hollow in
	// Dim.
	Blend  bool
	Hollow string
	Dim    lipgloss.Style
	// Still takes the place of a live dot that can't pulse, such as "◉",
	// because motion is off, or is reduced and colors can't be mixed.
	Still string
	// Motion is how much the dot moves. If the program's level, set with
	// [anim.SetMotion], allows less motion, that level applies instead.
	Motion anim.MotionLevel
}

// DefaultDotStyles returns the styles of a dot in the [style.Neutral] tone,
// for drawing on sc.
func DefaultDotStyles(sc style.Scope) DotStyles { return DotStylesFor(sc, style.Neutral) }

// DotStylesFor returns the styles of a dot in tone t, for drawing on sc. The
// label is body text, and the note is muted.
//
// The dot is "●". Where no color can be drawn, its shape shows the tone
// instead: "○" for neutral, "◆" for info, "▲" for warning and "✗" for danger.
// They keep that shape while they're live, even if they can't pulse.
func DotStylesFor(sc style.Scope, t style.Tone) DotStyles {
	th := sc.Theme()
	s := DotStyles{
		Glyph:  "●",
		Dot:    sc.ToneText(t),
		Gap:    1,
		Label:  sc.Text(),
		Note:   sc.Muted(),
		Pulse:  breathe,
		Hollow: "○",
		Dim:    sc.Subtle(),
		Still:  "◉",
		Motion: th.MotionLevel(),
	}
	if th.Depth() == style.DepthNone {
		switch t {
		case style.Neutral:
			s.Glyph, s.Still = "○", "○"
		case style.Info:
			s.Glyph, s.Still = "◆", "◆"
		case style.Warning:
			s.Glyph, s.Still = "▲", "▲"
		case style.Danger:
			s.Glyph, s.Still = "✗", "✗"
		case style.Primary, style.Secondary, style.Success:
		}
	}
	s.Blend = th.Depth() <= style.Depth256 && blend.Mixable(s.Dot.GetForeground(), s.Dim.GetForeground())
	return s
}
