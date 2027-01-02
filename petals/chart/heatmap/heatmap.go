// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// MoveMsg is sent when the user moves the cursor to another cell, unless [Model.OnMove]
// is set.
type MoveMsg struct {
	Cell

	// ID is the ID of the heatmap.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens a cell, with a click or with enter, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Cell

	// ID is the ID of the heatmap.
	ID bloom.ID
}

// Model shows values as colors on a grid, with a cursor that moves from cell to cell. Make
// one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	ramp   func(style.Scope) chart.Ramp

	data   Data
	scale  *Scale      // or nil for that of the data
	fit    Scale       // to the data
	labels int         // how wide the labels of the rows are
	heads  bool        // whether a column has a label
	method ansi.Method // how the terminal measures text, as of the last layout

	cell      *image.Point // or nil for that of the look
	format    func(float64) string
	low, high string
	named     bool // low and high are set
	unkeyed   bool
	unread    bool
	caption   string
	empty     string
	tip       func(Cell) bloom.Child

	cur     image.Point
	follow  bool // the cursor stays in sight
	pointer pointer

	focus   *bloom.Focus
	focused bool

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd

	drawn dims // of the last frame, whose offset the next one goes on from
}

// pointer is where the pointer is, in cells of the terminal.
type pointer struct {
	on     bool
	at     image.Point
	recent bool // it moved since a key did
}

// New returns a heatmap of data, from [NewMatrix] or [NewDays]. The cursor starts at the
// first cell, or at the last day.
func New(data Data) *Model {
	m := &Model{
		id: bloom.NewID("heatmap"), keys: key.NewKeys(DefaultKeyMap()), format: feedback.Number, empty: "No data", follow: true,
	}
	m.styles = styled.New(func(sc style.Scope) Styles {
		st := StylesFor(sc, m.look)
		if m.ramp != nil {
			st.Ramp = m.ramp(sc)
		}
		return st
	})
	return m.SetData(data)
}

// ID returns the heatmap's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the heatmap's ID, in place of the one it was made with. Use it to give the
// heatmap an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// SetData replaces the values, for example when there are new ones. The cursor stays on
// its day, or in a matrix, at its row and column.
func (m *Model) SetData(data Data) *Model {
	if data == nil {
		data = NewMatrix()
	}
	was, _ := m.data.(*Days)
	m.data = data
	switch days, _ := data.(*Days); {
	case days == nil:
		m.cur = data.near(m.cur)
	case was != nil && len(was.values) > 0:
		m.cur = days.place(was.date(m.cur).Sub(days.from))
	default:
		m.cur = days.place(len(days.values) - 1)
	}
	m.measure()
	m.heads = false
	for i := 0; i < data.size().X && !m.heads; i++ {
		m.heads = data.column(i, i == 0) != ""
	}
	return m.rescale()
}

// measure works out how wide the labels of the rows are.
func (m *Model) measure() {
	m.labels = 0
	for i := range m.data.size().Y {
		m.labels = max(m.labels, m.method.StringWidth(m.data.row(i)))
	}
}

func (m *Model) rescale() *Model {
	s := m.data.scale()
	if m.scale != nil {
		s = *m.scale
	}
	m.fit = s.fit(m.data)
	return m
}

// Scale sets which color a value has. The default is [Continuous] for a [Matrix], and
// [Quantiles] with 5 colors for [Days].
func (m *Model) Scale(s Scale) *Model { m.scale = &s; return m.rescale() }

// Look sets what the cells are drawn with. The default is [Squares].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Ramp sets fn to return the colors of the values, such as [chart.Heat]. The default goes
// from faint to the primary tone. To have them green, as on GitHub:
//
//	m.Ramp(func(sc style.Scope) chart.Ramp { return chart.Sequential(sc, style.Success) })
func (m *Model) Ramp(fn func(sc style.Scope) chart.Ramp) *Model {
	m.ramp = fn
	m.styles.Reset()
	return m
}

// CellSize sets how many columns and rows of the terminal a cell takes, with the gap of
// [Squares] included. With [Half], rows are halves. If either is 0, cells are as large as
// the room allows that way. The default is 2×1, or with Half, 1×1.
func (m *Model) CellSize(columns, rows int) *Model {
	m.cell = &image.Point{X: max(columns, 0), Y: max(rows, 0)}
	return m
}

// Format sets fn to write the values, for example with a unit. The default is
// [feedback.Number].
func (m *Model) Format(fn func(v float64) string) *Model { m.format = fn; return m }

// Legend sets whether the colors are under the cells, from the lowest to the highest. It's
// on by default.
func (m *Model) Legend(show bool) *Model { m.unkeyed = !show; return m }

// LegendText sets what's at the ends of the legend. The default is the lowest value and
// the highest, or for [Quantiles] and [Breaks], "Less" and "More".
func (m *Model) LegendText(low, high string) *Model {
	m.low, m.high, m.named = clean(low), clean(high), true
	return m
}

// Readout sets whether the cell under the pointer or the cursor is written beside the
// legend, with its value. It's on by default. To write it elsewhere, use [Model.Pointed].
func (m *Model) Readout(show bool) *Model { m.unread = !show; return m }

// Caption sets what's in place of the readout while there's no cell to write, such as
// what the values are, or their total.
func (m *Model) Caption(s string) *Model { m.caption = clean(s); return m }

// Tip sets fn to return what a box beside the cell under the pointer or the cursor shows,
// for more than fits in the readout. If fn returns nil, there's no box. There's none by
// default.
func (m *Model) Tip(fn func(Cell) bloom.Child) *Model { m.tip = fn; return m }

// EmptyText sets what the heatmap says without data. The default is "No data".
func (m *Model) EmptyText(s string) *Model { m.empty = clean(s); return m }

// Styles sets how the heatmap looks, whatever the theme. It replaces the styles of its
// [Model.Look] and [Model.Ramp].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the heatmap's styles, in place of those of its
// [Model.Look] and [Model.Ramp]. The scope passed to fn is for the theme and the layer
// the heatmap is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the heatmap is drawn. If the styles are slow to make, keep them until
// what they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the heatmap handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the heatmap look up the keys of its [KeyMap] by ID in lk, for example in
// the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// OnMove sets fn to run when the user moves the cursor to another cell. Without it, the
// heatmap sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens a cell, for example to show what's behind
// its value. Without it, the heatmap sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// Cursor returns the cell under the cursor. It reports false if there are no cells.
func (m *Model) Cursor() (Cell, bool) { return m.cellOf(m.cur) }

func (m *Model) cellOf(c image.Point) (Cell, bool) {
	if _, ok := m.data.at(c); !ok {
		return Cell{Value: math.NaN()}, false
	}
	return m.data.cell(c), true
}

// SetCursor moves the cursor to a cell, or the one nearest to it, and brings it into
// sight. It doesn't send a [MoveMsg].
func (m *Model) SetCursor(row, column int) *Model {
	m.cur, m.follow = m.data.near(image.Pt(column, row)), true
	return m
}

// SetDate moves the cursor to a day, or the one nearest to it, as [Model.SetCursor] does.
// It does nothing in a heatmap of a [Matrix].
func (m *Model) SetDate(d datetime.Date) *Model {
	if days, ok := m.data.(*Days); ok {
		m.cur, m.follow = days.place(d.Sub(days.from)), true
	}
	return m
}

// Pointed returns the cell that the readout is about: the one under the pointer, or the
// one under the cursor if a key moved it since. It reports false if there's none, as
// without focus.
func (m *Model) Pointed() (Cell, bool) {
	if c, ok := m.pointed(m.Focused()); ok {
		return m.cellOf(c)
	}
	return Cell{Value: math.NaN()}, false
}

func (m *Model) pointed(focused bool) (c image.Point, ok bool) {
	if c, ok = m.over(); ok && (m.pointer.recent || !focused) {
		return c, true
	}
	_, ok = m.data.at(m.cur)
	return m.cur, ok && focused
}

// FocusFrom makes the heatmap take its focus from f, the model's focus. The heatmap is
// then focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus
// it.
//
// Without FocusFrom, the heatmap keeps its own focus, which [Model.Focus], [Model.Blur]
// and a click change. If a node around it can take the model's focus, the heatmap is then
// drawn focused only while the nearest such node has that focus (see
// [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the heatmap.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the heatmap.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the heatmap has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}
