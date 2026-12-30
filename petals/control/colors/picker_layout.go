// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"fmt"
	"image/color"
	"math"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// swatchCells is the width of a swatch with the cell after it. The cells
	// between swatches are where the cursor's brackets go.
	swatchCells = 3
	labelCells  = 4 // the width of the names in the details
	inputCells  = 18
	depthCells  = 24 // the width of what a color becomes with fewer colors
	minSquare   = 3
)

// Layout implements [bloom.Child]. The details, which are the inputs, the contrast
// and the degraded colors, go beside what the [Look] picks with, or under it where
// it's too narrow for both. When there isn't enough height, the degraded colors
// are dropped first, then the contrast, and then the swatches.
//
// Layout doesn't change the picker. The handlers it makes do, when they run.
func (m *Picker) Layout(ctx bloom.Context) bloom.Child {
	m.drawn = m.styles.In(ctx) // the inputs draw with it too
	st := &m.drawn

	w := m.w
	if w == 0 {
		w = defaultWidth
	}
	w = min(w, ctx.Width())
	left := m.pickParts(ctx, st, w)
	details, detailsW := m.detailParts(ctx, st)
	switch {
	case len(details) == 0:
		return bloom.Row(bloom.Fixed(w, bloom.Column(left...))).ID(m.id)
	case ctx.Width() < w+st.Gap+detailsW:
		left = append(append(left, bloom.Fixed(1, nil).Collapsible(1)), details...)
		return bloom.Row(bloom.Fixed(min(max(w, detailsW), ctx.Width()), bloom.Column(left...))).ID(m.id)
	}
	return bloom.Row(
		bloom.Fixed(w, bloom.Column(left...)),
		bloom.Fixed(detailsW, bloom.Column(details...)),
	).Gap(st.Gap).ID(m.id)
}

// label returns the style of a name.
func (m *Picker) label(st *PickerStyles, focused bool) lipgloss.Style {
	switch {
	case m.disabled:
		return st.LabelDisabled
	case focused:
		return st.LabelFocused
	}
	return st.Label
}

// pickParts returns the rows of what the look picks with, and of the swatches, in
// w cells.
func (m *Picker) pickParts(ctx bloom.Context, st *PickerStyles, w int) []bloom.Child {
	var rows []bloom.Child
	if m.look == Square {
		h := m.h
		if h == 0 {
			h = defaultHeight
		}
		rows = append(rows, bloom.Auto(m.square(ctx, st, w, h)).Min(min(minSquare, h)))
	}
	for _, s := range m.strips() {
		node := m.strip(ctx, st, s)
		if m.look == Sliders {
			focused := drawfocus.Visible(ctx, m.focus.Is(m.id.Sub(s.name)), m.focus)
			value := st.Value
			if m.disabled {
				value = st.LabelDisabled
			}
			node = bloom.Row(
				bloom.Auto(bloom.Text(s.name).Style(m.label(st, focused))),
				bloom.Fill(node),
				bloom.Auto(bloom.Text(fmt.Sprintf("%3.0f", s.value())).Style(value)),
			).Gap(1)
		}
		rows = append(rows, bloom.Fixed(1, node))
	}
	if m.showsSwatches() {
		if len(rows) > 0 {
			rows = append(rows, bloom.Fixed(1, nil).Collapsible(3))
		}
		rows = append(rows, bloom.Auto(m.swatchRows(ctx, st, w)).Min(1).Collapsible(4))
	}
	return rows
}

// square returns the square of w×h cells.
func (m *Picker) square(ctx bloom.Context, st *PickerStyles, w, h int) bloom.Child {
	id := m.areaID()
	cell := func(w, h int) (x, y int) {
		return int(math.Round(m.at.s * float64(w-1))), int(math.Round((1 - m.at.v) * float64(h-1)))
	}
	f := m.colorField(ctx, st, id, w, h)
	f.key.hue = m.at.h
	f.thumb = cell
	f.at = func(x, y float64) RGB { return hsv{m.at.h, x, 1 - y}.rgb() }
	node := bloom.Drawable(f).ID(id)
	if m.disabled {
		return node
	}
	return node.On(
		m.onDrag(cell, func(e on.Event) hsv {
			return hsv{m.at.h, portion(e.X, e.W), 1 - portion(e.Y, e.H)}
		}),
		on.Scroll(func(_, dy int) tea.Cmd {
			if !m.focus.Is(id) || dy == 0 {
				return on.Pass
			}
			return m.turn(float64(-5 * dy))
		}),
	).Keys(m.areaHandlers()...).Focusable()
}

// strip returns strip s, as wide as there's room for.
func (m *Picker) strip(ctx bloom.Context, st *PickerStyles, s strip) bloom.Child {
	id := m.id.Sub(s.name)
	cell := func(w, _ int) (x, y int) { return int(math.Round(s.value() / s.high * float64(w-1))), 0 }
	return bloom.LayoutFunc(func(room bloom.Context) bloom.Child {
		f := m.colorField(ctx, st, id, min(room.Width(), 1<<10), 1)
		f.across, f.thumb = true, cell
		if s.ring {
			f.at = func(x, _ float64) RGB { return hsv{360 * x, 1, 1}.rgb() }
			f.on = hsv{s.value(), 1, 1}.rgb()
		} else {
			// The strip changes with the other two channels, but not with its own.
			f.key.rest = s.to(0).rgb()
			f.at = func(x, _ float64) RGB { return s.to(x * s.high).rgb() }
		}
		node := bloom.Drawable(f).ID(id)
		if m.disabled {
			return node
		}
		return node.On(
			m.onDrag(cell, func(e on.Event) hsv { return s.to(portion(e.X, e.W) * s.high) }),
			on.Scroll(func(dx, dy int) tea.Cmd {
				if !m.focus.Is(id) || dx == dy {
					return on.Pass
				}
				return m.step(s, float64(dx-dy)*max(s.high/100, 1))
			}),
		).Keys(m.stripHandlers(s)...).Focusable()
	})
}

// portion returns how far cell x is along n of them, from 0 to 1.
func portion(x, n int) float64 { return share(float64(x) / float64(max(n-1, 1))) }

// colorField returns a field of colors for the part of the picker with the given
// ID, without its colors.
func (m *Picker) colorField(ctx bloom.Context, st *PickerStyles, id bloom.ID, w, h int) *colorField {
	f := &colorField{
		key: planeKey{gray: m.disabled}, on: m.Value(), mark: st.Thumb, shaded: st.Shaded,
		size: bloom.Size{W: w, H: h},
	}
	if drawfocus.Visible(ctx, m.focus.Is(id), m.focus) {
		f.mark = st.ThumbFocused
	}
	if m.planes[id] == nil {
		m.planes[id] = &plane{}
	}
	f.plane = m.planes[id]
	return f
}

// plane holds the colors of a colorField, two for each cell. They're kept from
// frame to frame, because most frames don't change them.
type plane struct {
	key    planeKey
	colors []color.Color
}

// planeKey is what the colors of a plane depend on.
type planeKey struct {
	w, h int
	hue  float64
	rest RGB
	gray bool
}

// colorField draws colors that change along each axis, with two of them in each
// cell, and a thumb on one of the cells.
type colorField struct {
	size   bloom.Size
	across bool                      // the two colors of a cell are side by side, and not one over the other
	at     func(x, y float64) RGB    // the color at x and y, which go from 0 to 1
	thumb  func(w, h int) (x, y int) // the cell of the thumb
	mark   string
	on     RGB // the color under the mark
	shaded bool

	key   planeKey
	plane *plane
}

// Measure implements [bloom.Measurer].
func (f *colorField) Measure(bloom.Size) bloom.Size { return f.size }

// Draw implements [uv.Drawable].
func (f *colorField) Draw(scr uv.Screen, area uv.Rectangle) {
	w, h := area.Dx(), area.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	f.fill(w, h)
	glyph := "▀"
	if f.across {
		glyph = "▌"
	}
	tx, ty := f.thumb(w, h)
	under := f.on
	if f.key.gray {
		under = under.gray()
	}
	var cell uv.Cell // one for all, because it escapes
	for y := range h {
		for x := range w {
			a, b := f.plane.colors[2*(y*w+x)], f.plane.colors[2*(y*w+x)+1]
			cell = uv.Cell{Content: glyph, Width: 1}
			if f.shaded {
				cell.Content = Of(a).shade()
			} else {
				cell.Style.Fg, cell.Style.Bg = a, b
			}
			if x == tx && y == ty {
				cell.Content = f.mark
				if !f.shaded {
					cell.Style.Fg, cell.Style.Bg = under.ink(), under
				}
			}
			scr.SetCell(area.Min.X+x, area.Min.Y+y, &cell)
		}
	}
}

// fill has the plane hold the colors for w×h cells. Those in the middle of the
// cells at the ends are the ends of the range, so that a click there gets them.
func (f *colorField) fill(w, h int) {
	f.key.w, f.key.h = w, h
	p := f.plane
	if p.key == f.key {
		return
	}
	p.key, p.colors = f.key, p.colors[:0]
	along := func(i int, off float64, n int) float64 { return share((float64(i) + off) / float64(max(n-1, 1))) }
	for y := range h {
		for x := range w {
			for _, off := range [...]float64{-0.25, 0.25} {
				dx, dy := 0.0, off
				if f.across {
					dx, dy = off, 0
				}
				c := f.at(along(x, dx, w), along(y, dy, h))
				if f.key.gray {
					c = c.gray()
				}
				p.colors = append(p.colors, c)
			}
		}
	}
}

// swatchRows returns the palette, and under it the recent colors, in w cells.
func (m *Picker) swatchRows(ctx bloom.Context, st *PickerStyles, w int) bloom.Child {
	cols := m.columns(w)
	m.drawnCols = cols
	all, palette := m.swatches(), len(m.colors())
	cursor := -1
	if id := m.swatchesID(); drawfocus.Visible(ctx, m.focus.Is(id), m.focus) && !m.disabled {
		cursor = m.swatchAt()
	}
	var rows []bloom.Child
	for _, r := range swatchSpans(palette, len(all), cols) {
		if r.from == palette {
			rows = append(rows, bloom.Text(" recent").Style(m.label(st, false)))
		}
		rows = append(rows, m.swatchRow(st, all, r, cursor))
	}
	out := bloom.Column(rows...).ID(m.swatchesID())
	if m.disabled {
		return out
	}
	return out.Keys(m.swatchHandlers()...).Focusable()
}

// swatchRow returns the swatches of row r. Between them are the
// brackets of the cursor.
func (m *Picker) swatchRow(st *PickerStyles, all []RGB, r span, cursor int) bloom.Child {
	row := make([]bloom.Child, 0, 2*(r.to-r.from)+1)
	between := func(i int) {
		switch {
		case cursor == i && i < r.to:
			row = append(row, bloom.Auto(bloom.Text(st.CursorOpen).Style(st.Cursor)))
		case cursor == i-1 && i > r.from:
			row = append(row, bloom.Auto(bloom.Text(st.CursorClose).Style(st.Cursor)))
		default:
			row = append(row, bloom.Fixed(1, nil))
		}
	}
	for i := r.from; i < r.to; i++ {
		between(i)
		c, checked := all[i], all[i] == m.Value()
		node := bloom.Text(m.swatch(st, c, checked)).NoWrap()
		if !m.disabled {
			node = node.On(on.Click(func() tea.Cmd { return m.clicked(i) })).Tooltip(c.String())
		}
		row = append(row, bloom.Auto(node))
	}
	between(r.to)
	return bloom.Row(row...)
}

// swatch draws a swatch of c, with a mark if it's the picker's color.
func (m *Picker) swatch(st *PickerStyles, c RGB, checked bool) string {
	if m.disabled {
		c = c.gray()
	}
	if !checked {
		return c.swatch(swatchCells-1, st.Shaded)
	}
	if st.Shaded {
		return st.Check + c.shade()
	}
	return lipgloss.NewStyle().Foreground(c.ink()).Background(c).Render(st.Check + " ")
}

// detailParts returns the rows of the inputs, of the contrast and of the degraded
// colors, and how wide they are.
func (m *Picker) detailParts(ctx bloom.Context, st *PickerStyles) (rows []bloom.Child, w int) {
	c := m.Value()
	row := func(name string, focused bool, value bloom.Child) bloom.Child {
		return bloom.Row(bloom.Fixed(labelCells, bloom.Text(name).Style(m.label(st, focused))), bloom.Fill(value)).Gap(1)
	}
	if m.has(Inputs) {
		w = labelCells + 1 + inputCells
		shown := c
		if m.disabled {
			shown = c.gray()
		}
		m.inputs[0].field.Suffix(shown.swatch(sampleCells, st.Shaded))
		for _, e := range m.inputs {
			focused := drawfocus.Shown(ctx, e.field.Focused(), m.focus)
			r := row(e.name, focused, e.field)
			if box, _, _ := st.Input.State(focused, false, m.disabled); e.field.ShowsErr() || box.GetVerticalFrameSize() > 0 {
				rows = append(rows, bloom.Auto(r).Min(1))
			} else {
				rows = append(rows, bloom.Fixed(1, r)) // without measuring it, which lays it out twice more
			}
		}
	}
	space := func(priority int) {
		if len(rows) > 0 {
			rows = append(rows, bloom.Fixed(1, nil).Collapsible(priority))
		}
	}
	bg, known := m.background(st)
	if m.has(Readable) && known {
		space(2)
		w = max(w, labelCells+1+depthCells)
		rows = append(rows, bloom.Fixed(1, row("text", false, m.readable(st, c, bg))).Collapsible(2))
	}
	if m.has(Depths) {
		if !m.has(Readable) || !known {
			space(1)
		}
		w = max(w, labelCells+1+depthCells)
		for _, d := range c.degrade() {
			s := d.name
			if !m.disabled && !st.Shaded {
				s = lipgloss.NewStyle().Foreground(d.color).Render("██") + " " + st.Note.Render(s)
			} else {
				s = m.label(st, false).Render(s)
			}
			rows = append(rows, bloom.Fixed(1, row(d.depth, false, bloom.Text(s).Truncate().Tooltip(d.about))).Collapsible(1))
		}
	}
	return rows, w
}

// background returns the background that the contrast is measured against, if
// it's known.
func (m *Picker) background(st *PickerStyles) (RGB, bool) {
	switch {
	case m.on != nil:
		return *m.on, true
	case st.Page != nil:
		return Of(st.Page), true
	}
	return RGB{}, false
}

// readable returns a sample of text in c on bg, with the contrast and its grade.
func (m *Picker) readable(st *PickerStyles, c, bg RGB) bloom.Child {
	ratio := Contrast(c, bg)
	grade, look := "fails ✗", st.Fail
	switch {
	case ratio >= 7:
		grade, look = "AAA ✓", st.Pass
	case ratio >= 4.5:
		grade, look = "AA ✓", st.Pass
	case ratio >= 3:
		grade, look = "AA if large", st.Partial
	}
	number, sample := st.Value, lipgloss.NewStyle().Foreground(c).Background(bg)
	if m.disabled {
		number, look = st.LabelDisabled, st.LabelDisabled
		sample = lipgloss.NewStyle().Foreground(c.gray()).Background(bg.gray())
	}
	// It's rounded down, so that 4.46 doesn't read as a pass of 4.5.
	s := number.Render(fmt.Sprintf("%.1f:1", math.Floor(10*ratio)/10)) + " " + look.Render(grade)
	if !st.Shaded {
		s = sample.Render("Aa") + " " + s
	}
	return bloom.Text(s).Truncate().Tooltip("contrast on " + bg.String())
}
