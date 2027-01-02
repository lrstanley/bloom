// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"math"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is the room of a view without a limit to it, as when a [bloom.Scroll]
	// measures what's in it.
	unlimited = 1 << 15
	// leastWidth and mostWidth are how wide a column is that has the width of what's in it. That's
	// measured in the first fitRows rows.
	leastWidth, mostWidth, fitRows = 8, 24, 1000
	// leastScrolled is how much room the other columns have at least beside the frozen ones, and
	// leastBody how many rows.
	leastScrolled, leastBody = 12, 2
	// nameWidth is how wide the name of the cell is in the formula bar at least.
	nameWidth = 5
)

// fitted keeps how wide the columns are for what's in them.
type fitted struct {
	version uint64
	method  ansi.Method
	cols    map[int]int
}

// placed is a column in sight.
type placed struct {
	col  int
	x, w int // with the space around the text
	sep  int // how wide the separator after it is
}

// drawn is how the view was last laid out, for the handlers.
type drawn struct {
	method    ansi.Method
	w, h      int // the room of the grid
	pad       int
	sep       int // how wide a separator is
	frozenSep int
	head      int // how many rows the letters take
	gutter    int // how wide the numbers of the rows are, with what's after them
	frozen    Ref // how many columns and rows are, which can be fewer than they should be
	across    []placed
	rows      int // how many of the others are in sight
	top, left int // the first of them
	maxTop    int
	maxLeft   int
	follow    bool // the cursor is brought into sight
}

// colAt returns the column at x, or the one nearest to it.
func (d *drawn) colAt(x int) int {
	col := 0
	for i := range d.across {
		if c := &d.across[i]; i == 0 || c.x <= x {
			col = c.col
		}
	}
	return col
}

// rowAt returns the row at y under the letters, or the one nearest to it.
func (d *drawn) rowAt(y int) int {
	if y = max(y, 0); y < d.frozen.Row {
		return y
	}
	return d.top + min(y-d.frozen.Row, max(d.rows-1, 0))
}

// place returns where a cell is drawn. If it's scrolled out of sight, that's at the edge it's past.
func (d *drawn) place(at Ref) (x, y, w int) {
	c := d.across[0]
	for _, o := range d.across {
		if o.col <= at.Col && (o.col >= d.left || at.Col < d.left) {
			c = o
		}
	}
	y = at.Row
	if y >= d.frozen.Row {
		y = d.frozen.Row + max(min(at.Row-d.top, d.rows-1), 0)
	}
	return c.x, d.head + y, c.w
}

// shown returns what a cell shows.
func (v *View) shown(at Ref, val Value) string {
	if val.Kind == Number {
		return safe.Line(v.format(at, val.Number))
	}
	return safe.Line(val.String())
}

// widthOf returns how wide a column is, without the space around its text.
func (v *View) widthOf(col int) int {
	if w := v.widths[col]; w > 0 {
		return w
	}
	f := &v.fitted
	if f.cols == nil || f.version != v.sheet.version || f.method != v.drawn.method {
		*f = fitted{v.sheet.version, v.drawn.method, map[int]int{}}
	}
	w, ok := f.cols[col]
	if !ok {
		w = leastWidth
		for at, c := range v.sheet.within(Range{Ref{col, 0}, Ref{col, fitRows - 1}}) {
			v.sheet.resolve(c)
			if w = max(w, f.method.StringWidth(v.shown(at, c.val))); w >= mostWidth {
				w = mostWidth
				break
			}
		}
		f.cols[col] = w
	}
	return w
}

// fits returns the first of the columns up to last that fit in w cells together, which is last if none do.
func (v *View) fits(last, w int) int {
	d := &v.drawn
	for col := last; ; col-- {
		if w -= v.widthOf(col) + 2*d.pad; w < 0 {
			return min(col+1, last)
		}
		if col == 0 {
			return 0
		}
		w -= d.sep
	}
}

// place works out what's in sight, for the room there is.
func (v *View) place() {
	d := &v.drawn
	cols, rows := v.size()
	d.gutter = len(strconv.Itoa(rows)) + 2 + d.sep

	d.frozen = Ref{min(v.frozen.Col, cols-1), min(v.frozen.Row, rows-1)}
	if d.h-d.head-d.frozen.Row < leastBody {
		d.frozen.Row = 0
	}
	start := d.gutter
	for col := range d.frozen.Col {
		start += v.widthOf(col) + 2*d.pad + d.sep
		if start+leastScrolled > d.w {
			d.frozen.Col, start = 0, d.gutter
			break
		}
	}
	if d.frozen.Col > 0 {
		start += d.frozenSep - d.sep
	}

	room := max(d.h-d.head-d.frozen.Row, 1)
	d.maxTop = max(rows-room, d.frozen.Row)
	d.maxLeft = max(v.fits(cols-1, d.w-start), d.frozen.Col)
	if d.follow {
		to := v.at
		if v.edit != nil && v.edit.point != nil {
			to = v.edit.point.head
		}
		if to.Row >= d.frozen.Row {
			d.top = min(max(d.top, to.Row-room+1), to.Row)
		}
		if to.Col >= d.frozen.Col {
			d.left = min(max(d.left, v.fits(to.Col, d.w-start)), to.Col)
		}
	}
	d.top = max(min(d.top, d.maxTop), d.frozen.Row)
	d.left = max(min(d.left, d.maxLeft), d.frozen.Col)
	d.rows = min(room, rows-d.top)

	d.across = d.across[:0]
	x := d.gutter
	for col := 0; col < cols; col++ {
		if col == d.frozen.Col {
			col = d.left
		}
		c := placed{col: col, x: x, w: v.widthOf(col) + 2*d.pad, sep: d.sep}
		if col == d.frozen.Col-1 {
			c.sep = d.frozenSep
		}
		if x >= d.w && len(d.across) > 0 {
			break
		}
		c.w = max(min(c.w, d.w-x), 1)
		c.sep = max(min(c.sep, d.w-x-c.w), 0)
		d.across = append(d.across, c)
		x += c.w + c.sep
	}
}

// Layout implements [bloom.Child]. It lays out the cells in sight, however large the sheet is.
//
// It remembers where they are, for the handlers it makes. It doesn't change the view otherwise. The
// handlers do, when they run.
func (v *View) Layout(ctx bloom.Context) bloom.Child {
	st := v.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, v.Focused(), v.focus)
	frame := st.Frame
	if focused {
		frame = st.FrameFocused
	}
	topped, footed := frame.GetBorderTopSize() > 0, frame.GetBorderBottomSize() > 0
	title, info := safe.Line(v.title), safe.Line(v.info)
	if v.noTitle {
		title, info = "", ""
	}
	headed := (title != "" || info != "") && !topped

	room := func(all, taken int) int {
		if all <= 0 || all >= unlimited {
			return unlimited
		}
		return max(all-taken, 1)
	}
	around := frame.GetVerticalFrameSize()
	for _, row := range [...]bool{headed, !v.noBar, !v.noStatus && !footed} {
		if row {
			around++
		}
	}
	w, h := room(ctx.Width(), frame.GetHorizontalFrameSize()), room(ctx.Height(), around)
	grid, bar := v.grid(ctx, st, frame, w, h, focused)

	rows := make([]bloom.Child, 0, 4)
	if headed {
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text(title).Style(st.Title).Truncate()),
			bloom.Auto(bloom.Text(info).Style(st.Info).NoWrap()).Collapsible(1),
		).Gap(1)))
	}
	if !v.noBar {
		rows = append(rows, bloom.Fixed(1, v.bar(st, ctx.WidthMethod())))
	}
	rows = append(rows, bloom.Fill(grid))
	if !v.noStatus && !footed {
		rows = append(rows, bloom.Fixed(1, bloom.Text(v.status(st, lipgloss.NewStyle())).Truncate()))
	}
	node := bloom.Box(frame, bloom.Column(rows...)).ID(v.id)
	if v.focus != nil {
		node = node.Keys(v.handlers()...).Focusable()
	} else if v.focused {
		node = node.Keys(v.handlers()...)
	}
	if topped {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		if title != "" {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(style.Onto(st.Title, edge)).Truncate())
		}
		if info != "" {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+info+" ").Style(style.Onto(st.Info, edge)).NoWrap())
		}
	}
	if footed && !v.noStatus {
		edge := lipgloss.NewStyle().Background(frame.GetBorderBottomBackground())
		if s := v.status(st, edge); s != "" {
			node = node.Edge(bloom.Bottom, bloom.Start, bloom.Text(edge.Render(" ")+s+edge.Render(" ")).Truncate())
		}
	}
	if bar != nil {
		node = node.Edge(bloom.Right, bloom.Stretch, bar)
	}
	return node
}

// grid returns the cells, and the scrollbar if that goes on the border.
func (v *View) grid(ctx bloom.Context, st *Styles, frame lipgloss.Style, w, h int, focused bool) (grid, bar bloom.Child) {
	d := &v.drawn
	edged := frame.GetBorderRightSize() > 0
	if !v.noScrollbar && !edged {
		w = max(w-1, 1)
	}
	d.method = ctx.WidthMethod()
	d.w, d.h, d.pad = w, h, max(st.Pad, 0)
	d.sep = d.method.StringWidth(st.Separator)
	if d.frozenSep = d.method.StringWidth(st.FrozenSeparator); d.frozenSep == 0 {
		d.frozenSep = d.sep
	}
	if d.head = 1; st.Rule != "" {
		d.head = 2
	}
	v.place()

	p := v.painter(st, focused)
	cells := bloom.Drawable(p).ID(v.id.Sub("grid")).On(
		on.Drag(v.onDrag), on.DoubleClick(v.onDoubleClick), on.ScrollAt(v.onWheel(ctx.WheelStep())),
		on.Mouse(v.onMouse), on.Hover(v.onHover),
	)
	if tip := v.tip(); tip != "" {
		cells = cells.Tooltip(tip)
	}
	grid = cells
	if v.edit != nil {
		grid = bloom.Overlay(cells, v.field(st))
	}
	if v.noScrollbar {
		return grid, nil
	}
	_, rows := v.size()
	bars := st.Scrollbar
	if !style.HasColor(bars.ThumbStyle.GetForeground()) {
		bars.ThumbStyle = bars.ThumbStyle.Foreground(frame.GetBorderTopForeground())
	}
	bar = bloom.Scrollbar(rows-d.frozen.Row, d.rows, d.top-d.frozen.Row).Style(bars).HoverStyle(st.ScrollbarHover).
		OnScroll(func(row int) tea.Cmd { v.scroll(0, row+d.frozen.Row-d.top); return nil })
	if edged {
		return grid, bar
	}
	return bloom.Row(bloom.Fill(grid), bloom.Fixed(1, bar)), nil
}

// field returns the input over the cell that's edited. It gets wider with what's typed.
func (v *View) field(st *Styles) bloom.LayerNode {
	e, d := v.edit, &v.drawn
	e.in.Intercept(v.editHandlers()...)
	x, y, w := d.place(e.at)
	box, _, _ := st.Edit.State(true, false, false)
	want := d.method.StringWidth(e.in.Editor().Line(0)) + 1 + box.GetHorizontalFrameSize()
	w = max(w, min(want, d.w-x))
	if w < want {
		x = max(min(x, d.w-want), 0) // then it goes over the cells before it too
		w = min(want, d.w-x)
	}
	return bloom.Layer(e.in).Anchor(bloom.Start, bloom.Start).Offset(x, y).Size(w, 1)
}

// tip returns the whole value of the cell under the pointer, if it doesn't fit.
func (v *View) tip() string {
	d := &v.drawn
	if !v.hover.on || v.press.held || v.edit != nil {
		return ""
	}
	p, at := v.under(v.hover.x, v.hover.y)
	if p != onCell {
		return ""
	}
	val := v.sheet.Value(at)
	s := v.shown(at, val)
	if _, _, w := d.place(at); d.method.StringWidth(s) > w-2*d.pad {
		return s
	}
	return ""
}

// bar returns the formula bar.
func (v *View) bar(st *Styles, method ansi.Method) bloom.Child {
	name := v.at.String()
	sign, text := " "+st.SignText+" ", safe.Line(v.sheet.Text(v.at))
	var result bloom.Child
	if v.edit != nil {
		name = v.edit.at.String()
		text = v.edit.in.Value()
		if val := v.edit.preview; val.Kind != Empty {
			result = bloom.Text("  " + st.Arrow + " " + v.shown(v.edit.at, val)).Style(st.Result).NoWrap()
		}
	}
	parts := []bloom.Child{
		bloom.Fixed(max(len(name), nameWidth)+1, bloom.Text(" "+name).Style(st.Name)),
		bloom.Fixed(method.StringWidth(sign), bloom.Text(sign).Style(st.Sign).NoWrap()),
		bloom.Auto(bloom.Text(text).Style(st.Bar).Truncate()),
	}
	if result != nil {
		parts = append(parts, bloom.Auto(result).Collapsible(1))
	}
	return bloom.Row(parts...).On(on.Click(func() tea.Cmd { return tea.Batch(v.pressed(), v.Edit()) }))
}

// status returns the status, for drawing on a fill. It's "" if there's nothing to say.
func (v *View) status(st *Styles, fill lipgloss.Style) string {
	var b strings.Builder
	add := func(sty lipgloss.Style, s string) {
		if b.Len() > 0 {
			b.WriteString(fill.Render("  "))
		}
		b.WriteString(style.Onto(sty, fill).Render(s))
	}
	if r := v.Selection(); r.From != r.To && v.edit == nil {
		s := v.Stats()
		add(st.StatusRange, r.String())
		if s.Numbers > 0 {
			write := func(n float64) string { return v.shown(v.at, NumberOf(n)) }
			add(st.StatusSum, "Σ "+write(s.Sum))
			add(st.Status, "avg "+write(short(s.Avg())))
		}
		add(st.Status, strconv.Itoa(s.Cells)+" cells")
		return b.String()
	}
	at, val := v.at, v.sheet.Value(v.at)
	if v.edit != nil {
		at, val = v.edit.at, v.edit.preview
	}
	if val.Kind == Failed {
		add(st.StatusError, at.String()+": "+safe.Line(val.Err.Reason))
	}
	return b.String()
}

// short rounds n to 6 digits, or to a whole number if that takes more.
func short(n float64) float64 {
	if n == 0 {
		return 0
	}
	return roundTo(n, max(5-math.Floor(math.Log10(math.Abs(n))), 0))
}
