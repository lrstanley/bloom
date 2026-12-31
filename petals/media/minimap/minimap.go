// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Marks is a group of lines to mark on a [Map], such as the errors in a log.
type Marks struct {
	// Name says what the lines are. It's in the [MarkMsg] of its marks, and chooses
	// between groups in [Map.Next].
	Name string
	// Tone is the color of the marks. It also gives them their glyph, unless Glyph is
	// set, which is one cell wide.
	Tone  style.Tone
	Glyph string
	// Lines are the lines to mark, counted from 0. If they're in order, the map uses
	// them without a copy. The program can then append to them and set them again,
	// but must not change those already there.
	Lines []int
}

// MarkMsg is sent when the user goes to a mark on a [Map] that has no [Map.OnMark].
type MarkMsg struct {
	// ID is the ID of the map.
	ID bloom.ID
	// Name is the name of the mark's group, and Line its line, counted from 0.
	Name string
	Line int
}

// Map is an overview of the text in a [bloom.Viewport]. Make one with [New].
type Map struct {
	id     bloom.ID
	buf    *bloom.Buffer
	of     bloom.ID
	pos    *bloom.ViewportPos
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look

	columns     int
	linesPerDot int
	noBar       bool
	marks       []Marks
	onMark      func(MarkMsg) tea.Cmd
	onScroll    func(bloom.ViewportPos) tea.Cmd

	focus   *bloom.Focus
	focused bool
	hovered bool
	drag    drag
	at      int // the line of the mark last gone to, or -1

	drawn drawn
}

// drawn is what's kept to draw the next frame faster.
type drawn struct {
	canvas *chart.Canvas
	shape  shape
}

// The defaults.
const (
	defaultColumns = 80
	// columnsPerDot is how many columns of the text a dot covers at the map's natural
	// width.
	columnsPerDot = 4
)

// New returns a map of the text in buf, which the viewport with ID viewport shows
// scrolled to pos. The map reads pos for every frame, and changes it when the user
// scrolls with the map. pos is the position in the model that the viewport is given
// too, with [bloom.ViewportNode.At].
func New(buf *bloom.Buffer, viewport bloom.ID, pos *bloom.ViewportPos) *Map {
	m := &Map{
		id: bloom.NewID("minimap"), buf: buf, of: viewport, pos: pos,
		keys: key.NewKeys(DefaultKeyMap()), columns: defaultColumns, at: -1,
	}
	m.drawn.canvas = chart.NewCanvas(0, 0, chart.Braille)
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	return m
}

// ID returns the map's ID. It's the ID of the map's node in the frame, which can take
// focus.
func (m *Map) ID() bloom.ID { return m.id }

// SetID sets the map's ID, in place of the one it was made with. Use it to give the
// map an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Map) SetID(id bloom.ID) *Map { m.id = id; return m }

// SetMarks replaces the groups of marks. Later groups are drawn over earlier ones.
// The marks stay on their lines when the text changes, so set them again after an
// edit that moves lines.
func (m *Map) SetMarks(groups ...Marks) *Map {
	m.marks = slices.Clone(groups)
	for i := range m.marks {
		if g := &m.marks[i]; !slices.IsSorted(g.Lines) {
			g.Lines = slices.Sorted(slices.Values(g.Lines))
		}
	}
	return m
}

// LinesPerDot sets the most lines that share a row of dots. If the text is too long
// for that, the map shows a part of it, and scrolls along with the text. With 0, the
// default, as many lines share a row as it takes to have all of the text on the map.
// It has no effect on [MarksOnly].
func (m *Map) LinesPerDot(n int) *Map { m.linesPerDot = max(n, 0); return m }

// Columns sets how many columns of the text fit in the width of the map. What's past
// them isn't shown. The default is 80.
func (m *Map) Columns(n int) *Map { m.columns = max(n, 1); return m }

// Look sets what the map is drawn with. The default is [Braille].
func (m *Map) Look(l Look) *Map { m.look = l; m.styles.Reset(); return m }

// Styles sets how the map looks, whatever the theme. It replaces the styles of its
// [Map.Look].
func (m *Map) Styles(s Styles) *Map { m.styles.Set(s); return m }

// StylesFunc sets fn to return the map's styles, in place of those of its
// [Map.Look]. The scope passed to fn is for the theme and the layer the map is drawn
// on (see [bloom.Context.Theme]).
//
// fn runs each time the map is drawn. If the styles are slow to make, keep them until
// what they're made from changes.
func (m *Map) StylesFunc(fn func(sc style.Scope) Styles) *Map { m.styles.Func(fn); return m }

// KeyMap sets the keys the map handles while it has focus.
func (m *Map) KeyMap(km KeyMap) *Map { m.keys.Set(km); return m }

// Rebind makes the map look up the keys of its [KeyMap] by ID in lk, for example in
// the user's keymap.
func (m *Map) Rebind(lk key.Lookup) *Map { m.keys.Use(lk); return m }

// OnMark sets fn to run each time the user goes to a mark, for example to highlight
// its line. Without it, the map sends a [MarkMsg].
func (m *Map) OnMark(fn func(MarkMsg) tea.Cmd) *Map { m.onMark = fn; return m }

// OnScroll sets fn to run after the user scrolled the text with the map, to pos. The map
// has changed the model's position by then.
func (m *Map) OnScroll(fn func(pos bloom.ViewportPos) tea.Cmd) *Map { m.onScroll = fn; return m }

// HideBar sets whether the bar beside the lines in sight is left out, for a map that's
// next to a scrollbar. Its column stays empty, and keeps the map apart from the text. A map
// that's one column wide has the bar anyway.
func (m *Map) HideBar(hide bool) *Map { m.noBar = hide; return m }

// ShowsText reports whether the map shows the text, and not only the marks (see
// [MarksOnly]). Without the text, one or two columns are enough for it.
func (m *Map) ShowsText() bool { st := m.styles.Get(); return !st.MarksOnly }

// FocusFrom makes the map take its focus from f, the model's focus. The map is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus
// it.
//
// Without FocusFrom, only [Map.Focus] focuses the map. A click doesn't, so that the
// text beside it keeps the keys.
func (m *Map) FocusFrom(f *bloom.Focus) *Map { m.focus = f; return m }

// Focus focuses the map.
func (m *Map) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the map.
func (m *Map) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the map has focus.
func (m *Map) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Legend returns a row with the glyph of each group of marks and how many lines are
// in it, such as "◆14 ✗2", for example for the border of a box around the map. Groups
// without lines are left out. If the legend is too wide, the first groups are too,
// because the marks of the last ones are on top.
func (m *Map) Legend() bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		// The legend can be on another layer than the map.
		st := m.styles.Beside(ctx)
		var parts []bloom.Child
		for i := range m.marks {
			g := &m.marks[i]
			if len(g.Lines) == 0 {
				continue
			}
			glyph, look := st.mark(g)
			// The space keeps it apart from the one before, or from the line of a border.
			s := " " + glyph + strconv.Itoa(len(g.Lines))
			parts = append(parts, bloom.Auto(bloom.Text(s).Style(look).NoWrap()).Min(ansi.StringWidth(s)).Collapsible(i+1))
		}
		if len(parts) > 0 {
			parts = append(parts, bloom.Fixed(1, bloom.Text(" "))) // over the line of the border
		}
		return bloom.Row(parts...)
	})
}
