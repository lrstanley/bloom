// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"slices"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/limit"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Meter is one of the values of [Meters].
type Meter struct {
	// Label says what the value is of, such as "disk".
	Label string
	Value float64
	// Max is the value of a full meter. Zero is for 1, so that values are
	// fractions.
	Max float64
	// Warn and Danger are the thresholds of this meter, in place of those of
	// [Meters.Thresholds], if either is set.
	Warn, Danger float64
}

func (m *Meter) most() float64 {
	if m.Max > 0 {
		return m.Max
	}
	return 1
}

func (m *Meter) fraction() float64 { return fraction(m.Value, m.most()) }

// Meters show how full things are, such as disks, each with a label, a bar and
// its value. Make them with [NewMeters].
//
//	disk ███████████░░░░ 72%
//	mem  ██████░░░░░░░░░ 41%
//
// The labels and the values are in columns, so the bars line up. The bars fill
// the room they're given, so put the meters in a Fill slot. [Meters.Vertical]
// stands them side by side.
//
// Meters take no keys or focus. Keep them in the model, and pass them every
// message, for the frames of [Meters.To].
type Meters struct {
	styles styled.Styles[MetersStyles]
	bar    feedback.Bar
	tones  []style.Tone

	meters   []Meter
	limits   limit.Limits
	format   Format
	values   bool
	vertical bool
	length   int
	glide    glide
}

// NewMeters returns meters in the [style.Primary] tone, with the percent after
// each.
func NewMeters(meters ...Meter) *Meters {
	m := &Meters{bar: feedback.BlockBar, format: Percent, values: true, glide: newGlide()}
	m.styles = styled.New(func(sc style.Scope) MetersStyles { return MetersStylesFor(sc, m.bar, m.tones...) })
	return m.Set(meters...)
}

// Set sets all of the meters, and the bars jump to their values.
func (m *Meters) Set(meters ...Meter) *Meters {
	m.meters = slices.Clone(meters)
	m.glide.set(m.fractions())
	return m
}

// To sets all of the meters, such as each time they're measured, and the bars
// spring to their values. Return the command, which moves them. A bar springs
// from where the meter with its label was. That of a new meter jumps.
func (m *Meters) To(meters ...Meter) tea.Cmd {
	from := make([]anim.Value, len(meters))
	for i := range meters {
		from[i] = anim.NewValue(meters[i].fraction())
		if was := match(m.meters, i, func(o *Meter) bool { return o.Label == meters[i].Label }); was >= 0 {
			from[i] = m.glide.springs[was]
		}
	}
	m.meters = slices.Clone(meters)
	st := m.styles.Get()
	return m.glide.move(from, m.fractions(), [2]float64{st.Bar.Frequency, st.Bar.Damping}, st.Bar.Motion)
}

// match returns the index of the item that is, or -1 if there's none. The one
// at i comes first, because labels can be the same.
func match[T any](items []T, i int, is func(*T) bool) int {
	if i < len(items) && is(&items[i]) {
		return i
	}
	for j := range items {
		if is(&items[j]) {
			return j
		}
	}
	return -1
}

func (m *Meters) fractions() []float64 {
	out := make([]float64, len(m.meters))
	for i := range m.meters {
		out[i] = m.meters[i].fraction()
	}
	return out
}

// Thresholds colors each meter by how full it is. It's in the success tone at
// first, in the warning tone from warn, and in the danger tone from danger.
// Both are fractions of the meter from 0 to 1, and zero leaves one out.
//
// If danger is less than warn, less is worse, such as for a battery: with 0.3
// and 0.1, the meter is in the warning tone at 30% or less.
//
// Without colors, a "!" after the value says that it's past warn, and "!!"
// that it's past danger.
func (m *Meters) Thresholds(warn, danger float64) *Meters {
	m.limits = limit.Limits{Warn: warn, Danger: danger}
	return m
}

// Tone sets the tone of the bars. More than one makes a gradient across the
// whole bar, whose last tone only shows in a full one, for example from cool to
// hot. The default is [style.Primary]. Meters with thresholds have the colors
// of those instead.
func (m *Meters) Tone(tones ...style.Tone) *Meters {
	m.tones = tones
	m.styles.Reset()
	return m
}

// Bar sets what the bars are drawn with, such as [feedback.LineBar] or
// [feedback.SegmentBar]. The default is [feedback.BlockBar].
//
// [feedback.LineBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
// [feedback.SegmentBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
// [feedback.BlockBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
func (m *Meters) Bar(b feedback.Bar) *Meters {
	m.bar = b
	m.styles.Reset()
	return m
}

// Format sets how the values are written. The default is [Percent].
func (m *Meters) Format(f Format) *Meters {
	if f == nil {
		f = Percent
	}
	m.format = f
	return m
}

// Values sets whether each meter shows its value. Without it, the value is in
// a tooltip on the bar. The default is true.
func (m *Meters) Values(enabled bool) *Meters { m.values = enabled; return m }

// Vertical sets whether the meters stand side by side and fill from the bottom,
// with their values over them and their labels under them. It suits many meters
// with short labels, such as the cores of a CPU. In little room, the values are
// left out first, and then the labels.
func (m *Meters) Vertical(enabled bool) *Meters { m.vertical = enabled; return m }

// Length sets how long the bars are, in cells. Zero, the default, fills the
// room that the meters are given.
func (m *Meters) Length(cells int) *Meters { m.length = max(cells, 0); return m }

// Styles sets how the meters look, whatever the theme. It replaces the styles
// of [Meters.Tone] and [Meters.Bar].
func (m *Meters) Styles(s MetersStyles) *Meters { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles, in place of those of [Meters.Tone]
// and [Meters.Bar]. fn runs each time the meters are drawn, with the scope of
// the theme and layer they're drawn on (see [bloom.Context.Theme]).
//
// [bloom.Context.Theme]: https://pkg.go.dev/bloomfx.dev/bloom#Context.Theme
func (m *Meters) StylesFunc(fn func(sc style.Scope) MetersStyles) *Meters {
	m.styles.Func(fn)
	return m
}

// Update handles the frames of the bars as they spring, and reports whether it
// used msg. Pass it every message.
func (m *Meters) Update(msg tea.Msg) (tea.Cmd, bool) { return m.glide.update(msg) }
