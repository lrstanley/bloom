// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/parts"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// PieLook is what a [Pie] is drawn as.
type PieLook uint8

const (
	// Donut is a ring, with the total or the slice pointed at in the middle.
	Donut PieLook = iota
	// Disc is a whole circle.
	Disc
	// Strip is a bar of one row.
	Strip
)

var pieLookNames = [...]string{"donut", "disc", "strip"}

// String returns the look's name, such as "donut".
func (l PieLook) String() string {
	if int(l) < len(pieLookNames) {
		return pieLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// PieLooks returns every look, for example for a picker.
func PieLooks() []PieLook { return []PieLook{Donut, Disc, Strip} }

// Slice is one of the parts of a [Pie].
type Slice struct {
	// Label says what the slice is, and tells it from the others when they're
	// replaced. A slice without one isn't in the legend.
	Label string
	// Value is how large the slice is. One that's less than zero or isn't a number
	// counts as zero.
	Value float64
	// Tone gives the slice a color that means something. Zero, which is
	// [style.Neutral], takes the next of the theme's colors.
	Tone style.Tone
}

// value returns the value that counts.
func (s *Slice) value() float64 {
	if s.Value > 0 && finite(s.Value) {
		return s.Value
	}
	return 0
}

// Share is a [Slice] as a part of its [Pie].
type Share struct {
	Slice

	// Index is the place of the slice in the pie, or -1 for all of the pie. That one's
	// Value is the total.
	Index int
	// Of is what all of the slices add up to.
	Of float64
}

// Percent writes how much of the pie it is, such as "27%".
func (s Share) Percent() string { return parts.Percent(s.value(), s.Of) }

// Pie shows the parts of a whole, as a donut, a disc or a bar of one row, with a legend.
// Make one with [NewPie].
//
//	    ⢀⣀⣤⣤⣤⣤⣀⡀
//	  ⣠⣾⣿⣿⣿⣿⣿⣿⣿⣿⣷⣄
//	⢀⣾⣿⣿⡿⠛⠉⠁⠈⠉⠛⢿⣿⣿⣷⡀    ● compute  6720  42%
//	⣼⣿⣿⡟ total  ⢻⣿⣿⣧    ● storage  4320  27%
//	⣿⣿⣿⡁  16k   ⢈⣿⣿⣿    ● network  2880  18%
//	⢻⣿⣿⣧        ⣼⣿⣿⡟    ● other    2080  13%
//	⠈⢿⣿⣿⣷⣤⣀⡀⢀⣀⣤⣾⣿⣿⡿⠁
//	  ⠙⢿⣿⣿⣿⣿⣿⣿⣿⣿⡿⠋
//	    ⠈⠉⠛⠛⠛⠛⠉⠁
//
// Pointing at a slice, or at its name in the legend, makes it larger and shows it in the
// middle. With [Pie.OnSelect], a click selects it, for example to filter by it.
//
// It's as large as fits in its room and in [Pie.Width].
type Pie struct {
	id     bloom.ID
	styles styled.Styles[PieStyles]
	look   PieLook
	marker Marker
	keys   key.Keys[PieKeyMap]

	slices []Slice
	total  float64
	format func(float64) string
	whole  string // what the total is called
	empty  string
	width  int

	legend    Legend
	legendSet bool // by Legend, rather than the default of the look
	center    func(Share) bloom.Child
	onSelect  func(Share) tea.Cmd

	focus   *bloom.Focus
	focused bool

	cur      int // the slice that the keys are on, or -1
	selected int // or -1
	pointer  piePointer

	glide  glides // the fractions of the slices
	lift   lifts  // how far each slice sticks out
	now    func() time.Time
	drawn  drawnPie
	method ansi.Method // how the terminal measures text, as of the last layout
}

// piePointer is where the pointer is: on a name in the legend, or a cell of the circle.
// After a key, it's nowhere until it moves.
type piePointer struct {
	name int // or -1
	on   bool
	x, y int
}

// NewPie returns a donut of the slices in of, which go around from the top, in order.
func NewPie(of ...Slice) *Pie {
	m := &Pie{
		id:       bloom.NewID("pie"),
		keys:     key.NewKeys(DefaultPieKeyMap()),
		format:   pieNumber,
		whole:    "total",
		empty:    "No data",
		cur:      -1,
		selected: -1,
		pointer:  piePointer{name: -1},
		now:      time.Now,
	}
	m.drawn.canvas = NewCanvas(0, 0, Braille)
	m.styles = styled.New(func(sc style.Scope) PieStyles { return PieStylesFor(sc, m.look, m.marker) })
	return m.Set(of...)
}

// pieNumber is the default format of a [Pie] and a [Stat].
func pieNumber(v float64) string { return compactText(v, digitsFrom(v, 4), v) }

// ID returns the pie's ID. It's the ID of the pie's node in the frame, which takes focus.
func (m *Pie) ID() bloom.ID { return m.id }

// SetID sets the pie's ID, in place of the one it was made with. Use it to give the pie
// an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Pie) SetID(id bloom.ID) *Pie { m.id = id; return m }

// Set replaces the slices. What's selected stays with its label, and if that's gone,
// nothing is selected anymore.
func (m *Pie) Set(to ...Slice) *Pie {
	m.replace(to)
	m.glide = glides{to: m.fractions()}
	return m
}

// To is [Pie.Set], but the slices glide to their new sizes, and new ones grow from
// nothing. Run the command that it returns, which draws the frames of that.
func (m *Pie) To(to ...Slice) tea.Cmd {
	now, tr := m.now(), m.styles.Get().Glide
	was := m.glide.all(tr, now)
	from := make([]float64, len(to))
	for i, old := range m.replace(to) {
		if old >= 0 {
			from[i] = was[old]
		}
	}
	left := m.glide.since.Add(tr.Duration).Sub(now) // of the glide it takes over from
	m.glide = glides{to: m.fractions()}
	if !tr.Enabled() || !tr.Move || slices.Equal(from, m.glide.to) {
		return nil
	}
	m.glide.from, m.glide.since = from, now
	return redraw.Frames(left, tr.Duration)
}

// replace replaces the slices, and returns where each of them was before, or -1. The
// pointer stays where it is, whichever slice that's on now.
func (m *Pie) replace(next []Slice) (was []int) {
	was = make([]int, len(next))
	for i := range next {
		was[i] = placeOf(m.slices, i, next[i].Label)
	}
	moved := func(i int) int {
		if i < 0 {
			return -1
		}
		return placeOf(next, i, m.slices[i].Label)
	}
	m.cur, m.selected = moved(m.cur), moved(m.selected)
	m.slices, m.total = slices.Clone(next), 0
	for i := range m.slices {
		m.total += m.slices[i].value()
	}
	return was
}

// placeOf returns where the slice with a label is that was at i, or -1. One without
// a label can only be in the same place.
func placeOf(of []Slice, i int, label string) int {
	at := parts.Match(of, i, func(s *Slice) bool { return s.Label == label })
	if label == "" && at != i {
		return -1
	}
	return at
}

func (m *Pie) fractions() []float64 {
	out := make([]float64, len(m.slices))
	for i := range out {
		if m.total > 0 {
			out[i] = m.slices[i].value() / m.total
		}
	}
	return out
}

// Look sets what the pie is drawn as. The default is [Donut].
func (m *Pie) Look(l PieLook) *Pie { m.look = l; m.styles.Reset(); return m }

// Marker sets what a circle is drawn with, for fonts without braille. The default is
// [Braille]. A [Strip] works in every font.
func (m *Pie) Marker(k Marker) *Pie { m.marker = k; m.styles.Reset(); return m }

// Width limits how wide the circle or the strip is, in cells. Zero, the default, fills
// the room it's given. A circle is half as many cells high.
func (m *Pie) Width(cells int) *Pie { m.width = max(cells, 0); return m }

// Legend sets where the names of the slices go, with their values and percents. The
// default is [LegendRight], or for a [Strip], [LegendBottom].
//
// [LegendRight] has a line for each slice, with the values in columns. It goes below the
// pie if there's no room beside it, as for a strip. The others put as many names on
// a line as fit.
func (m *Pie) Legend(l Legend) *Pie { m.legend, m.legendSet = l, true; return m }

// Format sets fn to write the values, for example with a unit. By default, they have up
// to four digits, such as 6720 or 43.2k.
func (m *Pie) Format(fn func(v float64) string) *Pie {
	if fn == nil {
		fn = pieNumber
	}
	m.format = fn
	return m
}

// TotalLabel sets what the middle of a [Donut] calls the total. The default is "total".
func (m *Pie) TotalLabel(s string) *Pie { m.whole = s; return m }

// Center sets fn to return what's in the middle of a [Donut], in place of a label and
// a value. s is the slice that's pointed at or selected. If there's none, its Index is
// -1, and its Value the total. What doesn't fit in the hole is cut.
func (m *Pie) Center(fn func(s Share) bloom.Child) *Pie { m.center = fn; return m }

// EmptyText sets what the pie says when the slices add up to nothing. The default is "No
// data".
func (m *Pie) EmptyText(s string) *Pie { m.empty = s; return m }

// OnSelect lets the user select a slice, with a click on it or on its name, or with
// a key, and sets fn to run when they do. The others fade. Doing it again selects
// nothing, and so does a click in the middle of a [Donut]. The Index of s is then -1.
//
// Without it, a click is left to the nodes around the pie.
func (m *Pie) OnSelect(fn func(s Share) tea.Cmd) *Pie { m.onSelect = fn; return m }

// Select selects slice i, or nothing if there's no such slice, such as -1. It doesn't run
// the function of [Pie.OnSelect].
func (m *Pie) Select(i int) *Pie {
	if m.selected = i; i < 0 || i >= len(m.slices) {
		m.selected = -1
	}
	return m
}

// Selected returns the slice that's selected. If there's none, its Index is -1, and its
// Value the total.
func (m *Pie) Selected() Share { return m.share(m.selected) }

// Pointed returns the slice that the pointer or the keys are on. If there's none, its
// Index is -1, and its Value the total.
func (m *Pie) Pointed() Share { return m.share(m.lit()) }

// share returns slice i, or all of the pie.
func (m *Pie) share(i int) Share {
	if i < 0 || i >= len(m.slices) {
		return Share{Label: m.whole, Value: m.total, Index: -1, Of: m.total}
	}
	return Share{Slice: m.slices[i], Index: i, Of: m.total}
}

// Styles sets how the pie looks, whatever the theme. It replaces the styles of its
// [Pie.Look] and [Pie.Marker].
func (m *Pie) Styles(st PieStyles) *Pie { m.styles.Set(st); return m }

// StylesFunc sets fn to return the pie's styles, in place of those of its [Pie.Look] and
// [Pie.Marker]. The scope passed to fn is for the theme and the layer the pie is drawn
// on (see [bloom.Context.Theme]).
//
// fn runs each time the pie is drawn. If the styles are slow to make, keep them until
// what they're made from changes.
func (m *Pie) StylesFunc(fn func(sc style.Scope) PieStyles) *Pie { m.styles.Func(fn); return m }

// KeyMap sets the keys the pie handles while it has focus.
func (m *Pie) KeyMap(km PieKeyMap) *Pie { m.keys.Set(km); return m }

// Rebind makes the pie look up the keys of its [PieKeyMap] by ID in lk, for example in
// the user's keymap.
func (m *Pie) Rebind(lk key.Lookup) *Pie { m.keys.Use(lk); return m }

// FocusFrom makes the pie take its focus from f, the model's focus. The pie is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the pie keeps its own focus, which [Pie.Focus], [Pie.Blur] and
// a click change. If a node around the pie can take the model's focus, the pie is then
// drawn focused only while the nearest such node has that focus (see
// [bloom.Context.Focus]).
func (m *Pie) FocusFrom(f *bloom.Focus) *Pie { m.focus = f; return m }

// Focus focuses the pie.
func (m *Pie) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the pie.
func (m *Pie) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the pie has focus.
func (m *Pie) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}
