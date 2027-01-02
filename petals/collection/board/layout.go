// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is more cells than any screen has. A layout gets more than that where
	// there's no limit, as in a [bloom.Scroll] that scrolls sideways.
	unlimited = 1 << 15
	// natural is how wide a column is with no limit to the width.
	natural = 32
	// moreWidth is how wide the arrow to the columns that don't fit is, with a space.
	moreWidth = 2
	// leastSpine is how wide a collapsed column is at least.
	leastSpine = 5
)

// window is the columns in sight: from, up to but not including to. widths are how wide
// each is, without the gap after it.
type window struct {
	from, to int
	widths   []int
}

// window returns the columns to show in w cells, from the one that they're scrolled to. They
// include the one under the cursor, unless they were scrolled away from it.
func (m *Model) window(w int) window {
	n, gap := len(m.columns), m.drawn.ColumnGap
	if n == 0 {
		return window{}
	}
	need := make([]int, n)
	for i := range need {
		need[i] = m.least + gap
		if m.collapsed(i) {
			need[i] = m.spineWidth(i) + gap
		}
	}
	// upTo returns the column after the last one that fits, if from is the first.
	upTo := func(from int) int {
		room := w
		if from > 0 {
			room -= moreWidth
		}
		rest := 0
		for _, c := range need[from:] {
			rest += c
		}
		if rest <= room {
			return n
		}
		room -= moreWidth
		to := from
		for to < n && room >= need[to] {
			room -= need[to]
			to++
		}
		return max(to, from+1)
	}

	win := window{from: min(max(m.left, 0), n-1)}
	for win.from > 0 && upTo(win.from-1) == n {
		win.from-- // don't leave space at the right that a column fits in
	}
	if !m.aside {
		win.from = min(win.from, m.cur.col)
		for upTo(win.from) <= m.cur.col {
			win.from++
		}
	}
	win.to = upTo(win.from)

	// The columns that aren't collapsed share what's left.
	room, open := w, 0
	if win.from > 0 {
		room -= moreWidth
	}
	if win.to < n {
		room -= moreWidth
	}
	for i := win.from; i < win.to; i++ {
		if m.collapsed(i) {
			room -= need[i]
		} else {
			open++
			room -= gap
		}
	}
	for i := win.from; i < win.to; i++ {
		width := need[i] - gap
		if !m.collapsed(i) {
			if width = natural; w < unlimited {
				width = max(room/open, 1)
			}
			if m.most > 0 {
				width = min(width, max(m.most, m.least))
			}
			room -= width
			open--
		}
		win.widths = append(win.widths, width)
	}
	return win
}

// Layout implements [bloom.Child]. It lays out the headers of the columns that fit, and
// under them the cards in sight. It doesn't change the board, but for noting what it drew
// with. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	m.frame, m.fresh = ctx.Frame, true
	m.measure()
	p := painter{m: m, st: &m.drawn, focused: drawfocus.Shown(ctx, m.Focused(), m.focus)}
	p.glides = p.st.Glide.Enabled() && p.st.Glide.Move && !m.moved.IsZero() &&
		m.now().Sub(m.moved) < 2*p.st.Glide.Duration

	var body bloom.Child
	if len(m.columns) > 0 {
		p.win = m.window(ctx.Width())
		body = p.body()
	}
	node := bloom.Box(lipgloss.NewStyle(), body).ID(m.id).On(on.ScrollAt(func(e on.Event, dx, dy int) tea.Cmd {
		step := 1
		if m.drawn.OneLine {
			step = ctx.WheelStep()
		}
		return m.wheel(e, dx, dy*step)
	}))
	if !m.fixed {
		node = node.On(on.Drag(m.dragged))
	}
	switch {
	case m.focus != nil:
		node = node.Keys(m.handlers()...).Focusable()
	case m.focused:
		node = node.Keys(m.handlers()...)
	}
	return node
}

// measure works out which line each lane starts on. A lane has a line for its heading,
// and then as many as its longest column has cards.
func (m *Model) measure() {
	m.starts = m.starts[:0]
	line := 0
	for lane := range m.lanes {
		m.starts = append(m.starts, line)
		line++
		if m.folded(lane) {
			continue
		}
		most := 1
		for col := range m.columns {
			if !m.collapsed(col) {
				most = max(most, len(m.cell(lane, col)))
			}
		}
		line += most
	}
	m.starts = append(m.starts, line)
}

// laneOf returns the lane that a line is in.
func (m *Model) laneOf(line int) int {
	i, ok := slices.BinarySearch(m.starts, line)
	if !ok {
		i--
	}
	return min(i, len(m.lanes)-1)
}

// lineOf returns the line that p is on.
func (m *Model) lineOf(p place) int {
	line := m.starts[p.lane]
	switch {
	case m.folded(p.lane):
		return line
	case m.collapsed(p.col):
		return line + 1
	}
	return line + 1 + p.at
}

func (m *Model) lineID(line int) bloom.ID { return m.id.Sub("line").Sub(line) }

// cardHeight returns how tall a card with a title of one line is.
func (m *Model) cardHeight() int {
	h := 1 + m.drawn.Card.GetVerticalFrameSize()
	if m.footers && !m.drawn.OneLine {
		h++
	}
	return h
}

// wheel handles the mouse wheel. It scrolls what's under the pointer, and leaves the cursor
// where it is. What can't scroll further passes the event on.
func (m *Model) wheel(e on.Event, dx, dy int) tea.Cmd {
	m.sync()
	f := m.onScreen()
	if f == nil || len(m.columns) == 0 {
		return on.Pass
	}
	if dx != 0 && m.pan(dx) {
		return nil
	}
	col, _, ok := m.columnAt(f, e.Screen.X)
	if m.laned() {
		col, ok = 0, true
	}
	if dy != 0 && ok && col >= 0 && col < len(m.columns) && m.scroll(col, dy) {
		return nil
	}
	return on.Pass
}

// click handles a click on the card with key k.
func (m *Model) click(k string) tea.Cmd {
	m.sync()
	p, ok := m.find(k, m.cur)
	if !ok {
		return nil
	}
	cmd := m.visit(p)
	if m.doubleClick || m.curKey != k { // OnMove can have moved it on
		return cmd
	}
	return tea.Batch(cmd, m.activate())
}

// pressed returns a handler that moves the cursor to what where returns as the right button
// goes down. The click then passes, for the menu that something around the board opens for
// it.
func (m *Model) pressed(where func() (place, bool)) on.Handler {
	return on.Mouse(func(e on.Event) tea.Cmd {
		if _, down := e.Msg.(tea.MouseClickMsg); !down || e.Msg.Mouse().Button != tea.MouseRight || m.Dragging() {
			return on.Pass
		}
		m.sync()
		if p, ok := where(); ok {
			cmd := m.visit(p)
			m.loose, m.aside = true, true // so that the button comes up on the same card
			if cmd != nil {
				return cmd
			}
		}
		return on.Pass
	})
}

// hovers returns a handler that notes that the pointer is over the part with the given ID.
func (m *Model) hovers(id bloom.ID) on.Handler {
	return on.Hover(func(over bool) tea.Cmd {
		if over {
			m.hover = id
		} else if m.hover == id {
			m.hover = ""
		}
		return nil
	})
}

// Card is a card as it's drawn, for [Model.Render].
type Card struct {
	// Item is the card's item, and Key its key.
	Item Item
	Key  string
	// Cursor is set for the card under the cursor, and Hovered for the one under the
	// pointer. Dragged is set while the user drags it. Focused is set while the board has
	// focus.
	Cursor, Hovered, Dragged, Focused bool
	// Ink is the styles for the card's text, already drawn onto Fill, which is the card's
	// fill.
	Ink  collection.RowText
	Fill lipgloss.Style
}

// painter draws a board in one layout.
type painter struct {
	m       *Model
	st      *Styles
	win     window
	focused bool
	glides  bool // whether cards glide to their places
}

// body lays out the headers over the cards.
func (p *painter) body() bloom.Child {
	m, gap := p.m, p.st.ColumnGap
	heads := p.across(p.header, func(int) bloom.Child { return nil })
	if p.win.from > 0 {
		heads[0] = p.more(p.st.MoreBefore, -1, p.win.from)
	}
	if n := len(m.columns); p.win.to < n {
		heads = append(heads, p.more(p.st.MoreAfter, 1, n-p.win.to))
	}

	var body bloom.Child
	if m.laned() {
		width := 0
		if p.win.from > 0 {
			width = moreWidth
		}
		for _, w := range p.win.widths {
			width += w + gap
		}
		body = bloom.Row(bloom.Fixed(width-gap, p.lanes()), bloom.Fixed(min(gap, 1), p.scrollbar(0)))
	} else {
		body = bloom.Row(p.across(p.column, p.scrollbar)...)
	}
	between := p.st.HeaderGap
	if m.laned() {
		between = 0
	}
	return bloom.Column(bloom.Fixed(1, bloom.Row(heads...)), bloom.Fixed(between, nil), bloom.Fill(body))
}

// across returns the slots for what cell returns for each column in sight, and for what
// between returns for the gap after it. The first slot is for the arrow to the columns
// before them, if there are any.
func (p *painter) across(cell func(col, width int) bloom.Child, between func(col int) bloom.Child) []bloom.Child {
	slots := make([]bloom.Child, 0, 2*len(p.win.widths)+2)
	if p.win.from > 0 {
		slots = append(slots, bloom.Fixed(moreWidth, nil))
	}
	gap := p.st.ColumnGap
	for i, width := range p.win.widths {
		col := p.win.from + i
		slots = append(slots, bloom.Fixed(width, cell(col, width)))
		if gap > 0 {
			slots = append(slots, bloom.Fixed(gap, bloom.Row(bloom.Fixed(1, between(col)))))
		}
	}
	return slots
}

// more returns the arrow to the n columns that don't fit on one side.
func (p *painter) more(glyph string, by, n int) bloom.Child {
	m := p.m
	text := bloom.Text(glyph).Style(p.st.Arrow).HoverStyle(p.st.TitleCursor).NoWrap()
	if by > 0 {
		text = bloom.Text(" " + glyph).Style(p.st.Arrow).HoverStyle(p.st.TitleCursor).NoWrap()
	}
	tip := strconv.Itoa(n) + " more columns"
	if n == 1 {
		tip = "1 more column"
	}
	return bloom.Fixed(moreWidth, text.Tooltip(tip).On(on.Click(func() tea.Cmd {
		m.sync()
		m.pan(by)
		return nil
	})))
}

func (p *painter) scrollbar(col int) bloom.Child {
	m := p.m
	if !m.laned() && (m.collapsed(col) || len(m.cell(0, col)) == 0) {
		return nil
	}
	return bloom.ScrollbarOf(m.listID(col)).Style(p.st.Scrollbar).HoverStyle(p.st.ScrollbarOver).
		OnScroll(func(top int) tea.Cmd {
			m.sync()
			if col < len(m.columns) {
				m.scroll(col, top-m.tops[m.listID(col)])
			}
			return nil
		})
}

// over returns only the fill of a box, for the text in it.
func over(box lipgloss.Style) lipgloss.Style {
	return lipgloss.NewStyle().Background(box.GetBackground()).Reverse(box.GetReverse())
}

// counted returns the count of a column, and its style.
func (m *Model) counted(col int) (string, lipgloss.Style) {
	n, limit := m.count(col), m.columns[col].Limit
	text := strconv.Itoa(n)
	if limit > 0 && !m.collapsed(col) {
		text += "/" + strconv.Itoa(limit)
	}
	if limit > 0 && n > limit {
		return text + m.drawn.OverMark, m.drawn.Over
	}
	return text, m.drawn.Count
}

// spineWidth returns how wide a collapsed column is.
func (m *Model) spineWidth(col int) int {
	text, _ := m.counted(col)
	return max(m.method.StringWidth(m.drawn.Collapsed+" "+text)+m.drawn.Header.GetHorizontalFrameSize(), leastSpine)
}

// header lays out the header of a column. A click on it collapses or expands the column.
func (p *painter) header(col, _ int) bloom.Child {
	m, st, c := p.m, p.st, &p.m.columns[col]
	id, k := m.columnID(col), c.key()
	box := st.Header
	if m.hover == id {
		box = st.HeaderHover
	}
	fill := over(box)
	ink := func(s string, in lipgloss.Style) bloom.SlotNode {
		return fit.Sep(s, style.Onto(in, fill), m.method)
	}

	count, cs := m.counted(col)
	title := st.Title
	if p.focused && col == m.cur.col {
		title = st.TitleCursor
	}
	var parts []bloom.Child
	if m.collapsed(col) {
		parts = []bloom.Child{ink(st.Collapsed+" ", st.Arrow), ink(count, cs)}
	} else {
		parts = []bloom.Child{
			bloom.Auto(bloom.Text(c.Title).Style(style.Onto(title, fill)).Truncate()),
			ink(st.CountSep, st.Count), ink(count, cs), bloom.Space(), ink(" "+st.Expanded, st.Arrow),
		}
	}
	node := bloom.Auto(bloom.Box(box, bloom.Row(parts...))).ID(id).
		On(m.hovers(id), on.Click(func() tea.Cmd { m.sync(); return m.toggleColumn(k) }))
	switch n := m.count(col); {
	case c.Limit > 0 && n > c.Limit:
		return node.Tooltip(c.Title + " has " + strconv.Itoa(n) + " cards, and its limit is " + strconv.Itoa(c.Limit))
	case m.collapsed(col):
		return node.Tooltip(c.Title)
	}
	return node
}

// column lays out the cards of a column, on a board without lanes.
func (p *painter) column(col, width int) bloom.Child {
	m := p.m
	if m.collapsed(col) {
		return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			return p.spine(0, col, width, 0, ctx.Height(), ctx.Height())
		})
	}
	n := len(m.cell(0, col))
	if n == 0 {
		return bloom.Column(bloom.Auto(p.vacant(0, col)))
	}
	id := m.listID(col)
	list := bloom.List(n, func(at int) bloom.Child { return p.card(place{0, col, at}) }).
		ID(id).Offset(m.tops[id]).Gap(p.st.Gap)
	if col == m.cur.col && !m.loose {
		list = list.Keep(m.cur.at)
	}
	return list
}

// lanes lays out the lanes, line by line. The cards on a line are the next one of each
// column.
func (p *painter) lanes() bloom.Child {
	m := p.m
	id := m.listID(0)
	list := bloom.List(m.starts[len(m.lanes)], p.line).ID(id).Offset(m.tops[id]).Gap(p.st.Gap).
		Sticky(func(i int) int {
			if at := m.starts[m.laneOf(i)]; at < i {
				return at
			}
			return -1
		}, nil)
	if !m.loose {
		list = list.Keep(m.lineOf(m.cur))
	}
	return list
}

func (p *painter) line(i int) bloom.Child {
	m := p.m
	lane := m.laneOf(i)
	at := i - m.starts[lane] - 1
	if at < 0 {
		return bloom.Auto(p.heading(lane)).ID(m.lineID(i))
	}
	lines := m.starts[lane+1] - m.starts[lane] - 1
	cells := p.across(func(col, width int) bloom.Child {
		switch n := len(m.cell(lane, col)); {
		case m.collapsed(col):
			return p.spineIn(lane, col, width, at, lines)
		case at < n:
			return p.card(place{lane, col, at})
		case n == 0 && at == 0:
			return p.vacant(lane, col)
		}
		return nil
	}, func(int) bloom.Child { return nil })
	// A line is as tall as a card even if its cards are all in columns that are out of sight.
	// It isn't known how tall the program's own cards are.
	h := m.cardHeight()
	if m.render != nil {
		h = 1
	}
	tall := bloom.Fixed(0, bloom.Column(bloom.Fixed(h, nil)))
	return bloom.Auto(bloom.Row(append(cells, tall)...)).ID(m.lineID(i))
}

// heading lays out the heading of a lane. A click on it folds or unfolds the lane.
func (p *painter) heading(lane int) bloom.Child {
	m, st := p.m, p.st
	id, k := m.laneID(lane), m.lanes[lane].key()
	arrow, box, title := st.Expanded, st.Lane, st.LaneTitle
	if m.folded(lane) {
		arrow = st.Collapsed
	}
	switch {
	case p.focused && m.folded(lane) && lane == m.cur.lane:
		box, title = st.LaneCursor, st.SpineCursor
	case m.hover == id:
		box = st.LaneHover
	}
	fill := over(box)
	ink := func(s string, in lipgloss.Style) bloom.SlotNode {
		return fit.Sep(s, style.Onto(in, fill), m.method)
	}
	return bloom.Auto(bloom.Box(box, bloom.Row(
		ink(arrow+" ", st.Arrow),
		bloom.Auto(bloom.Text(m.lanes[lane].Title).Style(style.Onto(title, fill)).Truncate()),
		ink("  "+strconv.Itoa(m.laneLen(lane)), st.Arrow),
		bloom.Space(),
	))).ID(id).On(m.hovers(id), on.Click(func() tea.Cmd { m.sync(); return m.toggleLane(k) }))
}

// spineIn lays out the part of a collapsed column that's beside line at of a lane, which
// has as many lines as given. The title goes on from line to line if it's known how tall
// they are, and otherwise it's all on the first.
func (p *painter) spineIn(lane, col, width, at, lines int) bloom.Child {
	m := p.m
	h := m.cardHeight()
	switch {
	case m.render == nil && (m.titleLines == 1 || p.st.OneLine):
		return p.spine(lane, col, width, at*h, h, lines*h)
	case at > 0:
		return p.spine(lane, col, width, 0, 0, 0)
	}
	return p.spine(lane, col, width, 0, h, h)
}

// spine lays out a collapsed column, with its title down it. It's for the h rows from row at
// on, of as many as total in which the title has to fit.
func (p *painter) spine(lane, col, width, at, h, total int) bloom.Child {
	m, st := p.m, p.st
	id, k := m.columnID(col), m.columns[col].key()
	in := st.Spine
	switch {
	case p.focused && col == m.cur.col && lane == m.cur.lane:
		in = st.SpineCursor
	case m.hover == id:
		in = st.SpineHover
	}
	var rows []string
	for rest := strings.ToUpper(m.columns[col].Title); rest != ""; {
		g, w := ansi.FirstGraphemeCluster(rest, m.method)
		if g == "" {
			break
		}
		rows, rest = append(rows, strings.Repeat(" ", max((width-w)/2, 0))+g), rest[len(g):]
	}
	if len(rows) > total {
		rows = rows[:max(total, 0)]
		if total > 1 {
			rows[total-1] = strings.Repeat(" ", width/2) + "⋮"
		}
	}
	rows = rows[min(at, len(rows)):min(at+h, len(rows))]
	return bloom.Text(strings.Join(rows, "\n")).Style(in).NoWrap().Tooltip(m.columns[col].Title).
		On(m.hovers(id), on.Click(func() tea.Cmd { m.sync(); return m.toggleColumn(k) }))
}

// vacant lays out what shows in a column with no cards, as tall as one.
func (p *painter) vacant(lane, col int) bloom.Child {
	m, st := p.m, p.st
	here := place{lane: lane, col: col}
	// There can be fewer lanes and columns by the time of the click.
	where := func() (place, bool) { return here, lane < m.laneCount() && col < len(m.columns) }
	in := st.Empty
	if p.focused && m.cur == here {
		in = st.EmptyCursor
	}
	h := m.cardHeight()
	indent := strings.Repeat(" ", st.Card.GetBorderLeftSize()+st.Card.GetPaddingLeft())
	return bloom.Auto(bloom.Column(
		bloom.Fixed((h-1)/2, nil),
		bloom.Fixed(1, bloom.Text(indent+m.empty).Style(in).Truncate()),
		bloom.Fixed(h-1-(h-1)/2, nil),
	)).ID(m.emptyID(lane, col)).On(
		on.Click(func() tea.Cmd {
			m.sync()
			if at, ok := where(); ok {
				return m.visit(at)
			}
			return nil
		}),
		m.pressed(where),
	)
}

// card lays out the card at a place.
func (p *painter) card(at place) bloom.Child {
	m, st := p.m, p.st
	i := m.itemAt(at)
	if i < 0 {
		return nil
	}
	it := m.items[i]
	k := it.key()
	id := m.cardID(k)
	c := Card{Item: it, Key: k, Cursor: at == m.cur, Focused: p.focused}
	c.Dragged = c.Cursor && m.Dragging()
	c.Hovered = m.hover == id && !m.Dragging()

	box, ink := st.Card, st.Text
	switch {
	case c.Dragged:
		box, ink = st.Dragged, st.CursorText
	case c.Cursor && c.Focused:
		box, ink = st.Cursor, st.CursorText
	case c.Cursor:
		box = st.CursorBlurred
	case c.Hovered && !it.Disabled:
		box = st.Hover
	}
	c.Fill = over(box)
	c.Ink = ink.Onto(c.Fill)

	draw := m.Content
	if m.render != nil {
		draw = m.render
	}
	node := bloom.Auto(bloom.Box(box, draw(c))).ID(id).On(
		m.hovers(id),
		on.Click(func() tea.Cmd { return m.click(k) }),
		m.pressed(func() (place, bool) { return m.find(k, at) }),
	)
	if m.doubleClick {
		node = node.On(on.DoubleClick(func() tea.Cmd {
			if m.curKey != k {
				return nil
			}
			return m.activate()
		}))
	}
	// A line of a lane cuts what glides out of it, so there, the cards that only make room
	// don't glide.
	if p.glides && (c.Cursor || !m.laned()) {
		node = node.Animate(st.Glide.Options()...).MoveWith(fx.Func(glide))
	}
	return node
}

// glide draws a card on its way from where it was. In the frame, the card is already where
// it goes, unlike with a slot that only animates. So that's where the pointer finds it, and
// where a menu for it opens.
func glide(s *canvas.Surface, t float64) {
	d := s.From.Min.Sub(s.Rect().Min)
	s.Offset = s.Offset.Add(image.Pt(
		int(math.Round(float64(d.X)*(1-t))),
		int(math.Round(float64(d.Y)*(1-t))),
	))
}

// Content returns what's in card c without [Model.Render]. That is the item's title, and
// under it the labels, or the reason it's disabled, and the initials of the assignee.
//
// Use it in [Model.Render] to draw the default content with more around it, for example a
// progress bar under it.
func (m *Model) Content(c Card) bloom.Child {
	it, st := &c.Item, &m.drawn
	in := c.Ink.Text
	if it.Disabled {
		in = c.Ink.Disabled
	}
	if st.OneLine {
		title := bloom.Text(it.Title).Style(in).Truncate()
		// The title keeps at least 12 cells, or its full width if that's less, while
		// the labels give way.
		least := min(m.method.StringWidth(it.Title), 12)
		return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			who, whoWidth := m.assignee(&c)
			about, width := m.labels(&c, ctx.Width()-least-1-whoWidth-min(whoWidth, 1))
			row := []bloom.Child{bloom.Fill(title)}
			if width > 0 {
				row = append(row, bloom.Fixed(width, about))
			}
			if whoWidth > 0 {
				row = append(row, bloom.Fixed(whoWidth, who))
			}
			return bloom.Row(row...).Gap(1)
		})
	}

	title := bloom.Fixed(1, bloom.Text(it.Title).Style(in).Truncate())
	if m.titleLines > 1 {
		title = bloom.Auto(fit.Lines(it.Title, in, m.titleLines))
	}
	if !m.footers {
		return bloom.Column(title)
	}
	return bloom.Column(title, bloom.Fixed(1, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		who, width := m.assignee(&c)
		about, _ := m.labels(&c, ctx.Width()-width-min(width, 1))
		return bloom.Row(bloom.Fill(about), bloom.Fixed(width, who)).Gap(min(width, 1))
	})))
}

// tone returns the style of something on card c in tone t.
func (m *Model) tone(c *Card, t style.Tone) lipgloss.Style {
	in := m.drawn.Label
	switch {
	case c.Item.Disabled:
		return c.Ink.Disabled
	case c.Dragged || c.Cursor && c.Focused:
		in = m.drawn.CursorLabel
	}
	if in == nil {
		return c.Ink.Muted
	}
	return style.Onto(in(t), c.Fill)
}

// assignee returns the initials of who works on c, and how wide they are.
func (m *Model) assignee(c *Card) (who bloom.Child, width int) {
	name := c.Item.Assignee
	if name == "" {
		return nil, 0
	}
	text := m.drawn.AssigneeOpen + feedback.Initials(name) + m.drawn.AssigneeClose
	in := m.tone(c, feedback.AvatarTone(name))
	return bloom.Text(text).Style(in.Bold(true)).NoWrap().Tooltip(name), m.method.StringWidth(text)
}

// labels returns the labels of c that fit in w cells, or the reason it's disabled, and how
// wide they are. It says how many labels don't fit. The first is cut if it doesn't fit, as
// long as enough of it is left to tell what it is.
func (m *Model) labels(c *Card, w int) (line bloom.Child, width int) {
	it, st := &c.Item, &m.drawn
	if it.Disabled && it.Reason != "" {
		text := st.Locked + it.Reason
		return bloom.Text(text).Style(c.Ink.Disabled).Truncate(), min(m.method.StringWidth(text), max(w, 0))
	}
	if w <= 0 || len(it.Labels) == 0 {
		return nil, 0
	}
	var b strings.Builder
	shown := 0
	for i, l := range it.Labels {
		text := st.LabelMark + l.Text
		if i > 0 {
			text = " " + text
		}
		// Keep room to say how many are left.
		room := w - width
		if left := len(it.Labels) - i - 1; left > 0 {
			room -= len(" +" + strconv.Itoa(left))
		}
		if i == 0 && room >= m.method.StringWidth(st.LabelMark)+4 {
			text = fit.Clip(text, room, "…", m.method)
		}
		n := m.method.StringWidth(text)
		if n > room {
			break
		}
		b.WriteString(m.tone(c, l.Tone).Render(text))
		width += n
		shown++
	}
	rest := len(it.Labels) - shown
	if rest == 0 {
		return bloom.Text(b.String()).NoWrap(), width
	}
	text := "+" + strconv.Itoa(rest)
	if shown > 0 {
		text = " " + text
	}
	b.WriteString(c.Ink.Muted.Render(text))
	all := make([]string, len(it.Labels))
	for i, l := range it.Labels {
		all[i] = l.Text
	}
	return bloom.Text(b.String()).NoWrap().Tooltip(strings.Join(all, ", ")), width + len(text)
}
