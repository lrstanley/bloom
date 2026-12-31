// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"slices"
	"strconv"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/parts"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Part is one of the parts of a [Split].
type Part struct {
	// Label says what the part is, such as "cached". A part without one isn't
	// in the legend.
	Label string
	Value float64
	// Tone gives the part a color that means something. Zero, which is
	// [style.Neutral], takes the next of the theme's colors.
	Tone style.Tone
}

// Legend is where the names of the parts of a [Split] are.
type Legend uint8

// Legends.
const (
	// LegendWrap puts the names on the line under the bar, and on more lines if
	// they don't fit. It's the default.
	LegendWrap Legend = iota
	// LegendList puts each name on a line of its own, with the values in
	// a column.
	LegendList
	// LegendNone shows no names. A tooltip on each part has its name and value.
	LegendNone
)

// String returns the legend's name, such as "wrap".
func (l Legend) String() string {
	if names := [...]string{"wrap", "list", "none"}; int(l) < len(names) {
		return names[l]
	}
	return "legend(" + strconv.Itoa(int(l)) + ")"
}

// Split is one bar that shows what something is made of, such as how memory is
// used, with a legend under it. Make one with [NewSplit].
//
//	██████████████████▒▒▒▒▒▒▒▒░░░░░░░░░░░░
//	█ used 9.4 GB  ▒ cached 4.1 GB  ░ free 6.5 GB
//
// The bar fills the room it's given, so put it in a Fill slot. However small
// a part is, it has at least a cell, as long as there's room for all of them.
// A tooltip on each part has its name, its value, and its percent.
//
// It takes no keys or focus. Keep it in the model, and pass it every message,
// for the frames of [Split.To]. For parts to point at or select, or a circle of them, see
// the Pie of [bloomfx.dev/petals/chart].
type Split struct {
	styles styled.Styles[SplitStyles]

	parts  []Part
	total  float64
	rest   string
	format Format
	legend Legend
	length int
	glide  glide
}

// NewSplit returns a bar of parts, which together are all of it until
// [Split.Total] says otherwise.
func NewSplit(of ...Part) *Split {
	s := &Split{format: Percent, glide: newGlide()}
	s.styles = styled.New(SplitStylesFor)
	return s.Set(of...)
}

// Set sets all of the parts, and the bar jumps to their values.
func (s *Split) Set(of ...Part) *Split {
	s.parts = slices.Clone(of)
	s.glide.set(s.fractions())
	return s
}

// To sets all of the parts, and the bar springs to their values. Return the
// command, which moves it. Each part springs from the size that the one with
// its label had, and a new part grows from nothing.
func (s *Split) To(of ...Part) tea.Cmd {
	from := make([]anim.Value, len(of))
	for i := range of {
		if was := parts.Match(s.parts, i, func(o *Part) bool { return o.Label == of[i].Label }); was >= 0 {
			from[i] = s.glide.springs[was]
		}
	}
	s.parts = slices.Clone(of)
	st := s.styles.Get()
	return s.glide.move(from, s.fractions(), [2]float64{st.Frequency, st.Damping}, st.Motion)
}

// Total sets how much there is in all, such as the size of a disk. What the
// parts leave of it is drawn as the track. Zero, the default, is for what the
// parts add up to, which is also the total if they add up to more.
func (s *Split) Total(n float64) *Split {
	s.total = max(n, 0)
	s.glide.set(s.fractions())
	return s
}

// Rest names what the parts leave of the total, such as "free". Without a name,
// it isn't in the legend.
func (s *Split) Rest(label string) *Split { s.rest = label; return s }

// Format sets how the values are written. The default is [Percent].
func (s *Split) Format(f Format) *Split {
	if f == nil {
		f = Percent
	}
	s.format = f
	return s
}

// Legend sets where the names of the parts are. The default is [LegendWrap].
func (s *Split) Legend(l Legend) *Split { s.legend = l; return s }

// Length sets how long the bar is, in cells. Zero, the default, fills the room
// it's given.
func (s *Split) Length(cells int) *Split { s.length = max(cells, 0); return s }

// Styles sets how the bar looks, whatever the theme.
func (s *Split) Styles(st SplitStyles) *Split { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles. It runs each time the bar is drawn,
// with the scope of the theme and layer it's drawn on (see
// [bloom.Context.Theme]).
//
// [bloom.Context.Theme]: https://pkg.go.dev/bloomfx.dev/bloom#Context.Theme
func (s *Split) StylesFunc(fn func(sc style.Scope) SplitStyles) *Split {
	s.styles.Func(fn)
	return s
}

// Update handles the frames of the bar as it springs, and reports whether it
// used msg. Pass it every message.
func (s *Split) Update(msg tea.Msg) (tea.Cmd, bool) { return s.glide.update(msg) }

// value returns the value of a part, which is zero if it's less or isn't
// a number.
func (p *Part) value() float64 {
	if p.Value > 0 {
		return p.Value
	}
	return 0
}

// sums returns what the parts add up to, and the total.
func (s *Split) sums() (used, total float64) {
	for i := range s.parts {
		used += s.parts[i].value()
	}
	return used, max(s.total, used)
}

func (s *Split) fractions() []float64 {
	_, total := s.sums()
	out := make([]float64, len(s.parts))
	for i := range s.parts {
		out[i] = fraction(s.parts[i].value(), total)
	}
	return out
}
