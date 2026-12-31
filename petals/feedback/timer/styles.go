// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"image/color"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/gauge"
	"bloomfx.dev/petals/media/fig"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Styles is how a [Timer] looks. Make them with [StylesFor].
type Styles struct {
	// Calm, Warn and Danger draw the time by how close to zero it is (see
	// [Timer.Thresholds]), and its bar or ring. Their marks go after the time, for
	// where there are no colors.
	Calm, Warn, Danger gauge.Level
	// Still draws the time, and the bar or ring, before the timer starts and while
	// it's paused.
	Still lipgloss.Style

	// Digits is how large digits look. Their colors are those of the time.
	Digits fig.Styles
	// Bar is how the bar looks. If its [feedback.Bar] has no glyph for what's full,
	// there's no bar.
	Bar feedback.ProgressStyles
	// Ring is how the ring looks.
	Ring gauge.ArcStyles

	// Ready, Running, Paused, Done and Expired are the marks of the timer's states.
	// The state's name is drawn in the style of its mark.
	Ready, Running, Paused, Done, Expired feedback.OutcomeMark

	// Title draws the title, and Label draws it before an [Inline] time.
	Title, Label lipgloss.Style
	// Lap draws the names of laps and the time on the stopwatch when they ended,
	// and LapTime how long they took. Faster and Slower draw how that compares to
	// the lap before, and Best marks the fastest. Rest draws the line that counts
	// the laps there's no room for.
	Lap, LapTime, Faster, Slower, Best, Rest lipgloss.Style
	// Control draws the controls, and ControlHover those under the pointer. Kbd
	// draws their keys.
	Control, ControlHover lipgloss.Style
	Kbd                   key.Kbd
	// Gap is the number of cells between the parts of an [Inline] timer. There are
	// twice as many between the columns of laps.
	Gap int

	// Box is drawn around the timer if it's [Timer.Boxed], and BoxFocused while it
	// also has focus.
	Box, BoxFocused lipgloss.Style
}

// StylesFor returns the styles of a timer in tone with bar, for drawing on sc.
// [style.Neutral] is the color of text. A countdown changes to the
// [style.Warning] tone, and then to [style.Danger]. A timer that stands still is
// muted.
func StylesFor(sc style.Scope, bar feedback.Bar, tone style.Tone) Styles {
	ring := gauge.ArcStylesFor(sc, tone)
	levels := ring.Levels
	levels.Calm.Fill = sc.ToneText(tone)
	if tone == style.Neutral {
		levels.Calm.Fill = sc.Text()
	}
	// The ring gets its colors from the levels here, and a tenth of a ring should
	// still show as one.
	ring.Thickness = 0.2
	spin := feedback.DefaultSpinnerStyles(sc)
	mark := func(glyph string, st lipgloss.Style) feedback.OutcomeMark {
		return feedback.OutcomeMark{Glyph: glyph, Style: st}
	}
	return Styles{
		Calm:         levels.Calm,
		Warn:         levels.Warn,
		Danger:       levels.Danger,
		Still:        sc.Muted(),
		Digits:       fig.StylesFor(sc, fig.Segment, tone),
		Bar:          feedback.ProgressStylesFor(sc, bar, tone),
		Ring:         ring,
		Ready:        mark("○", sc.Subtle()),
		Running:      mark("●", sc.ToneText(style.Success)),
		Paused:       mark("■", sc.ToneText(style.Warning)),
		Done:         spin.Succeeded,
		Expired:      spin.Failed,
		Title:        sc.Heading(),
		Label:        sc.Muted(),
		Lap:          sc.Muted(),
		LapTime:      sc.Text(),
		Faster:       sc.ToneText(style.Success),
		Slower:       sc.ToneText(style.Warning),
		Best:         sc.ToneText(style.Success).Bold(true),
		Rest:         sc.Subtle(),
		Control:      sc.Muted(),
		ControlHover: sc.Text().Underline(true),
		Kbd:          key.Bare(sc, style.Idle),
		Gap:          1,
		Box:          sc.Frame(style.Neutral, style.Idle).Padding(0, 1),
		BoxFocused:   sc.Frame(style.Neutral, style.Focus).Padding(0, 1),
	}
}

// ink is a [fig.Paint] that draws every character alike.
type ink struct {
	color color.Color // or nil
	faint bool
}

func newInk(st lipgloss.Style) ink {
	p := ink{faint: st.GetFaint()}
	if c := st.GetForeground(); style.HasColor(c) {
		p.color = c
	}
	return p
}

// Shade implements [fig.Paint].
func (p ink) Shade(_ *fig.Figure, _ fig.Cell) uv.Style {
	s := uv.Style{Fg: p.color}
	if p.faint {
		s.Attrs = uv.AttrFaint
	}
	return s
}
