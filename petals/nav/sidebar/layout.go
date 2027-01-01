// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/internal/match"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Beside returns the sidebar with page to the right of it, and an edge between them that
// can be dragged. The sidebar is as wide as it was made, and page has the rest. Where
// that leaves too little for page, the sidebar folds to the rail (see [Sidebar.PageMin]).
func (s *Sidebar[T]) Beside(page bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		st := s.styles.Ref(ctx)
		s.frame, s.size.narrow = ctx.Frame, false
		total := ctx.Width()
		if total <= 0 || total >= noLimit {
			w := s.Width()
			if s.size.at.rail {
				w = s.railWidth()
			}
			return bloom.Row(bloom.Fixed(w, s.boxed(ctx, st, s.size.at.rail, true)), s.line(st, false), bloom.Auto(page)).
				ID(s.area()).Keys(s.anywhereKeys()...)
		}
		fits := s.fits(total)
		if fits && s.peek.on && !s.peek.find {
			s.peek.on = false // the window grew
		}

		w := s.drawn(total)
		var side bloom.Child
		if !s.peek.on { // else the layer has the items, and each can be in only one place
			// On the way to the rail it's the rail only once it's there, or past it. While it
			// folds, it's cut rather than laid out narrower than it can get.
			rail, least := false, s.size.least
			if to := s.target(total); (s.size.at.rail || !fits) && w <= to {
				rail, least = true, to
			}
			side = s.boxed(ctx, st, rail, true)
			if w < least {
				side = bloom.Row(bloom.Fixed(least, side))
			}
		}
		row := bloom.Row(bloom.Fixed(w, side), s.line(st, s.size.at.rail || !fits), bloom.Fill(page))

		// The overlay is there without a layer too, as a layer comes in and goes only on
		// one that was there before.
		var over []bloom.LayerNode
		if s.peek.on {
			over = append(over, s.over(ctx, st, total))
		}
		return bloom.Overlay(row, over...).ID(s.area()).Keys(s.anywhereKeys()...)
	})
}

// over returns the whole sidebar as a layer over the page.
func (s *Sidebar[T]) over(ctx bloom.Context, st *Styles, total int) bloom.LayerNode {
	w := min(s.Width(), total-1)
	in, out := []fx.Effect{fx.Fade{}}, []fx.Effect{fx.Fade{}}
	if st.Show.Move {
		in = append(in, fx.Slide{From: fx.Left, Cells: w / 2})
	}
	if st.Hide.Move {
		out = append(out, fx.Slide{From: fx.Left, Cells: w / 2})
	}
	edge := handle.Line{Line: st.Edge.Beside.Line, LineStyle: st.Edge.Hover.Line}
	switch {
	case st.Box.GetBorderRightSize() > 0:
		edge.LineStyle = st.Edge.Idle.Line // it's one with the rest of the border
	case st.HideEdge && style.HasColor(st.Box.GetBackground()):
		edge.Line = " " // the fill ends there
	}
	side := bloom.Row(bloom.Fixed(w, s.boxed(ctx, st, false, true)), bloom.Fixed(1, st.side(edge)))
	l := bloom.Layer(side).
		ID(s.id.Sub("over")).
		Place(image.Rect(0, 0, w+1, ctx.Height())).
		On(on.ClickOutside(s.closePeek))
	if st.Show.Enabled() {
		l = l.Enter(st.Show.Options(), in...)
	}
	if st.Hide.Enabled() {
		l = l.Exit(st.Hide.Options(), out...)
	}
	return l
}

// line returns the edge between the sidebar and the page.
func (s *Sidebar[T]) line(st *Styles, folded bool) bloom.Child {
	h, e := &s.size.handle, &st.Edge
	look, glyph := &e.Idle, e.Beside.Line
	if st.HideEdge && !h.Held() && !h.Hovered() {
		glyph = " "
	}
	grip, gripLen := e.Beside.Grip, 0
	switch {
	case h.Held():
		look, glyph, gripLen = &e.Active, e.Beside.Held, e.GripLen
	case h.Hovered():
		look, gripLen = &e.Hover, e.GripLen
	}
	if folded {
		grip, gripLen = e.Beside.First, min(gripLen, 1)
	}
	node := bloom.Fixed(1, st.side(handle.Line{
		Line: glyph, Grip: grip, GripLen: gripLen, LineStyle: look.Line, GripStyle: look.Grip,
	})).ID(s.id.Sub("edge")).On(h.Mouse(s.edge())...)
	if folded {
		node = node.On(on.Click(s.ToggleRail))
	}
	return node
}

// side returns edge as the right side of the box around the sidebar, with its corners and
// its fill.
func (s *Styles) side(edge handle.Line) bloom.Child {
	b := s.Box.GetBorderStyle()
	line := lipgloss.NewStyle().Foreground(s.Box.GetBorderRightForeground())
	var top, bottom bloom.Child
	if s.Box.GetBorderRightSize() > 0 {
		if s.Box.GetBorderTopSize() > 0 {
			top = bloom.Fixed(1, bloom.Text(b.TopRight).Style(line))
		}
		if s.Box.GetBorderBottomSize() > 0 {
			bottom = bloom.Fixed(1, bloom.Text(b.BottomRight).Style(line))
		}
	}
	var fill lipgloss.Style
	if bg := s.Box.GetBackground(); style.HasColor(bg) {
		fill = fill.Background(bg)
	}
	return bloom.Box(fill, bloom.Column(top, bloom.Fill(edge), bottom))
}

// boxed returns the sidebar, as the rail or not, in the box around it. beside leaves out
// the right side of the border, which the edge is in place of.
func (s *Sidebar[T]) boxed(ctx bloom.Context, st *Styles, rail, beside bool) bloom.Child {
	s.scope = ctx.Theme().On(st.Layer)
	frame := st.Box.UnsetMargins()
	if beside {
		frame = frame.BorderRight(false)
	}
	box := bloom.Box(frame, bloom.Fill(s.column(st, rail))).Theme(s.scope)
	if !st.titled() || !s.named() {
		return box
	}
	if rail {
		icon := centered(s.initial(), s.iconWidth())
		return box.Edge(bloom.Top, bloom.Start, bloom.Text(" "+st.Title.Render(icon)+" ").NoWrap())
	}
	return box.Edge(bloom.Top, bloom.Start, bloom.Row(
		bloom.Fixed(1, bloom.Text(" ")),
		bloom.Auto(bloom.Text(s.heading()).Style(st.Title).Truncate()),
		bloom.Fixed(1, bloom.Text(" ")),
	))
}

// titled reports whether the title is on the border.
func (s *Styles) titled() bool { return s.Box.GetBorderTopSize() > 0 }

// inset returns how many cells the box takes from the sidebar's width. That's without the
// right side of its border, as the edge is in place of that.
func (s *Styles) inset() int {
	return s.Box.GetHorizontalBorderSize() - s.Box.GetBorderRightSize() + s.Box.GetHorizontalPadding()
}

// heading returns the title with its icon, and initial what the rail has of it.
func (s *Sidebar[T]) heading() string {
	if s.title.icon != "" && s.title.text != "" {
		return s.title.icon + " " + s.title.text
	}
	return s.title.icon + s.title.text
}

func (s *Sidebar[T]) initial() string {
	if s.title.icon == "" {
		return initial(s.title.text)
	}
	return s.title.icon
}

// Measure implements [bloom.Measurer]. The sidebar is as wide as it was chosen to be, and
// as tall as what's in it.
func (s *Sidebar[T]) Measure(avail bloom.Size) bloom.Size {
	st := s.styles.Get()
	w, rail := s.Width(), s.size.at.rail || avail.W < s.size.least
	if rail {
		w = s.railWidth()
	}
	p := painter[T]{Sidebar: s, st: &st, rail: rail, w: w - st.inset(), icon: s.iconWidth(), scope: s.scope}
	h := st.Box.GetVerticalBorderSize() + st.Box.GetVerticalPadding()
	if s.named() && !st.titled() {
		h += titleRows
	}
	h += p.tall(p.custom(s.header)) + p.tall(p.custom(s.footer))
	sh := s.settled(rail)
	sh.draw, sh.icons = p.custom, p.iconsWidth()
	rows, bottom := s.rows(false, sh), s.rows(true, sh)
	h += p.filterRows(roomy, rows)
	for _, n := range append(p.heights(rows), p.heights(bottom)...) {
		h += n
	}
	if len(rows) > 0 && len(bottom) > 0 {
		h++
	}
	return bloom.Size{W: min(w+st.Box.GetBorderRightSize(), avail.W), H: min(h, avail.H)}
}

// named reports whether the sidebar has a title.
func (s *Sidebar[T]) named() bool { return s.title.icon != "" || s.title.text != "" }

// Layout implements [bloom.Child]. It lays out the sidebar without an edge, in the width
// it's given. It's the rail if it was folded, or if that's less than its [Sidebar.Limits].
// Use [Sidebar.Beside] for one that the user can resize.
func (s *Sidebar[T]) Layout(ctx bloom.Context) bloom.Child {
	st := s.styles.Ref(ctx)
	s.frame, s.peek.on = ctx.Frame, false
	s.size.narrow = ctx.Width() > 0 && ctx.Width() < s.size.least
	return bloom.Row(bloom.Fill(s.boxed(ctx, st, s.size.at.rail || s.size.narrow, false))).Keys(s.anywhereKeys()...)
}

const (
	// titleRows is how many rows the title takes, with the gap under it.
	titleRows = 2
	// roomy is the fewest rows that the title is shown in.
	roomy = 8
	// scrolling is the fewest rows for the items over the sections at the bottom.
	scrolling = 4
)

// painter draws the rows of a sidebar.
type painter[T comparable] struct {
	*Sidebar[T]

	st      *Styles
	rail    bool
	w, h    int         // the size inside the box
	icon    int         // the cells for an icon in the rail
	scope   style.Scope // what it's drawn on
	focused bool        // whether the keys are on the row at cur, and that shows
	cur     at[T]
	hints   map[T]string
}

// column returns what's in the box: the title, the header, the items, and the footer. The
// header and the footer aren't in the node of the items, as the focus can go to them.
func (s *Sidebar[T]) column(st *Styles, rail bool) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p := painter[T]{Sidebar: s, st: st, rail: rail, w: ctx.Width(), h: ctx.Height(), icon: s.iconWidth(), scope: ctx.Theme()}
		if p.h <= 0 {
			p.h = noLimit
		}
		var title bloom.Child
		header, footer := p.custom(s.header), p.custom(s.footer)
		tall, low, room := p.tall(header), p.tall(footer), p.h-scrolling
		if s.named() && !st.titled() && p.h >= roomy && titleRows+tall+low <= room {
			title = bloom.Fixed(titleRows, p.top())
		}
		if tall+low > room {
			header, tall = nil, 0
		}
		if low > room {
			footer, low = nil, 0
		}
		return bloom.Column(title, bloom.Fixed(tall, header), bloom.Fill(p.body()), bloom.Fixed(low, footer))
	})
}

// body returns the node of the items.
func (p painter[T]) body() bloom.Child {
	s := p.Sidebar
	r, ok := s.current()
	node := bloom.Auto(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		if ok && drawfocus.Visible(ctx, s.Focused(), s.focus) {
			p.focused, p.cur = true, r.at()
		}
		if !p.rail {
			p.hints = s.hints()
		}
		s.match() // the program can have changed the items
		return p.items(ctx)
	})).ID(s.id)
	if s.focus != nil {
		node = node.Focusable()
	}
	// An open menu takes every key, so help lists only the menu's.
	if (s.focus != nil || s.focused) && !s.menu.IsOpen() {
		node = node.Keys(s.focusedKeys(&r, ok)...)
	}
	return node
}

// heights returns how many lines each of rows takes.
func (p *painter[T]) heights(rows []row[T]) []int {
	out := make([]int, len(rows))
	for i := range rows {
		out[i] = 1
		if r := &rows[i]; r.kind == customRow || r.item != nil && r.item.Draw != nil {
			out[i] = p.tall(p.row(r))
		}
	}
	return out
}

func total(heights []int) int {
	n := 0
	for _, h := range heights {
		n += h
	}
	return n
}

// items returns the filter, the items that scroll, and the sections at the bottom.
func (p *painter[T]) items(ctx bloom.Context) bloom.Child {
	sh := p.moving(p.rail, p.st)
	sh.draw, sh.icons = p.custom, p.iconsWidth()
	rows, bottom := p.rows(false, sh), p.rows(true, sh)
	if p.Filtered() && len(rows)+len(bottom) == 0 {
		rows = []row[T]{{kind: noteRow, text: "nothing matches"}}
	}
	height := ctx.Height()
	if height <= 0 {
		height = noLimit
	}
	var filter, gutter bloom.Child
	if n := p.filterRows(height, rows); n > 0 {
		filter, gutter = bloom.Fixed(n, p.filterLine()), bloom.Fixed(n, nil)
		height -= n
	}
	low := total(p.heights(bottom))
	if len(bottom) > 0 && len(rows) > 0 {
		gap := []row[T]{{sec: bottom[0].sec}}
		if height < low+1+min(len(rows), scrolling) {
			rows, bottom, low = slices.Concat(rows, gap, bottom), nil, 0
		} else {
			bottom, low = append(gap, bottom...), low+1
		}
	}

	id := p.id.Sub("items")
	if p.rail {
		id = p.id.Sub("rail")
	}
	list, up, down := p.list(ctx, id, rows, height-low)
	foot := make([]bloom.Child, len(bottom))
	for i := range bottom {
		foot[i] = bloom.Auto(p.row(&bottom[i]))
	}
	bar := bloom.ScrollbarOf(id).Style(p.st.Scrollbar).HoverStyle(p.st.ScrollbarHover).
		OnScroll(func(first int) tea.Cmd { p.scrolled, p.offset = true, first; return nil })
	return bloom.Row(
		bloom.Fill(bloom.Column(filter, bloom.Fill(list), bloom.Fixed(low, bloom.Column(foot...)))),
		bloom.Fixed(1, bloom.Column(gutter, up, bloom.Fill(bar), down, bloom.Fixed(low, nil))),
	)
}

// list returns rows in a list h lines tall that keeps the row that was last moved to or
// clicked in sight, or else the current page. up and down go over and under the scrollbar,
// if something that asks to be seen is out of sight there.
func (p *painter[T]) list(ctx bloom.Context, id bloom.ID, rows []row[T], h int) (list, up, down bloom.Child) {
	heights := p.heights(rows)
	heads := make([]int, len(rows)) // the header that stays over each
	for i, at := 0, -1; i < len(rows); i++ {
		if rows[i].kind == gapRow {
			at = -1
		}
		heads[i] = at
		if rows[i].kind == headerRow {
			at, heads[i] = i, -1
		}
	}
	head := func(i int) int { return heads[i] }
	n := bloom.List(len(rows), func(i int) bloom.Child { return p.row(&rows[i]) }).ID(id)
	if p.loose || p.rail || h < scrolling {
		head = func(int) int { return -1 }
	} else {
		n = n.Sticky(head, nil)
	}

	first, keep := p.offset, -1
	if !p.scrolled {
		first = 0
		if f := ctx.Frame(); f != nil {
			if v, ok := f.List(id); ok {
				first = v.First
			}
		}
		if p.moved {
			keep = p.shownAt(rows, p.cursor)
		} else if p.chosen {
			keep = p.shownAt(rows, onItem(p.value))
		}
		if keep >= 0 {
			top := keep
			for top > 0 && rows[top-1].kind != itemRow && rows[top-1].kind != moreRow && rows[top-1].kind != lessRow {
				top-- // show the header of a section with its first item
			}
			first = min(first, top)
		}
	}
	w := look(heights, h, first, keep, head)
	last, step := look(heights, h, len(rows), -1, head).first, ctx.WheelStep()
	n = n.Offset(w.first).On(on.Scroll(func(_, dy int) tea.Cmd { return p.scroll(w.first, last, dy*step) }))

	arrow := func(below bool, glyph string) bloom.Child {
		at, tone := p.far(rows, w, below)
		if at < 0 || glyph == "" {
			return nil
		}
		node := bloom.Fixed(1, bloom.Text(glyph).Style(p.st.badge(tone, &p.st.Idle)).NoWrap()).
			On(on.Click(func() tea.Cmd {
				p.scrolled, p.offset = true, look(heights, h, w.first, at, head).first
				return nil
			}))
		if r := &rows[at]; r.item != nil {
			node = node.Tooltip(r.item.name(), bloom.TipSide(bloom.Right))
		}
		return node
	}
	return n, arrow(false, p.st.Up), arrow(true, p.st.Down)
}

// scroll moves the items by rows for the wheel, from first in the last frame to no further
// than last. At either end, it leaves the wheel to what's around the sidebar.
func (s *Sidebar[T]) scroll(first, last, by int) tea.Cmd {
	if s.scrolled {
		first = min(s.offset, last) // it may have moved more than once since the last frame
	}
	to := max(min(first+by, last), 0)
	if to == first {
		return on.Pass
	}
	s.scrolled, s.offset = true, to
	return nil
}

// top returns the title, which lines up with the items.
func (p *painter[T]) top() bloom.Child {
	if p.rail {
		return bloom.Text("  " + p.st.Title.Render(centered(p.initial(), p.icon))).NoWrap()
	}
	return bloom.Row(bloom.Fixed(2, nil), bloom.Fill(bloom.Text(p.heading()).Style(p.st.Title).Truncate()))
}

// row returns r.
func (p *painter[T]) row(r *row[T]) bloom.Child {
	quiet := func(text string, st lipgloss.Style) bloom.Child {
		return bloom.Row(bloom.Text(spaces(2+total(r.indent))).NoWrap(), bloom.Fill(bloom.Text(text).Style(st).Truncate()))
	}
	switch r.kind {
	case itemRow:
		switch {
		case r.item.Draw != nil:
			return p.drawn(r)
		case p.rail:
			return p.railItem(r)
		}
		return p.item(r)
	case headerRow:
		return p.header(r)
	case customRow:
		return r.draw
	case noteRow:
		return quiet(r.text, p.st.Note)
	case moreRow, lessRow:
		return p.more(r)
	case gapRow:
	}
	if p.rail && p.st.Break != "" {
		return bloom.Text("  " + p.st.BreakStyle.Render(strings.Repeat(p.st.Break, p.icon+1))).NoWrap()
	}
	return bloom.Text(" ")
}

// header returns the header of a section.
func (p *painter[T]) header(r *row[T]) bloom.Child {
	sec, look := r.sec, p.st.Section
	behind := p.behind(r)
	focused, hovered := p.on(r)
	switch {
	case focused:
		look = p.st.SectionFocus
	case hovered && r.folds:
		look = p.st.SectionHover
	case p.chosen && slices.ContainsFunc(behind, func(it *Item[T]) bool {
		return it.has(p.value)
	}):
		look = p.st.SectionActive
	}
	parts := []bloom.Child{bloom.Fixed(2, nil), bloom.Auto(bloom.Text(sec.Title).Style(look).Truncate())}
	if r.folds {
		mark := p.st.Opened
		if !p.IsSectionOpen(sec.Title) {
			mark = p.st.Closed
		}
		parts = append(parts, bloom.Fixed(1+cells(mark), bloom.Text(" "+mark).Style(look.UnsetUnderline()).NoWrap()))
	}
	parts = append(parts, bloom.Fill(nil))
	if it := loudest(behind); it != nil {
		parts = append(parts, bloom.Text(" "+p.st.badge(it.Tone, &p.st.Idle).Render(p.st.Dot)).NoWrap())
	}
	if n := len(walkable(sec.Items)); n > 0 && len(behind) > 0 {
		parts = append(parts, bloom.Text(" "+p.st.Idle.Hint.Render(strconv.Itoa(n))).NoWrap())
	}
	acts, _ := p.actions(sec.Actions, &p.st.Idle, focused || hovered)
	parts = append(parts, acts...)
	if r.find {
		open := Action{Icon: filterMark, Label: "Filter", Always: true, Run: p.OpenFilter}
		acts, _ = p.actions([]Action{open}, &p.st.Idle, false)
		parts = append(parts, acts...)
	}
	return p.node(r, bloom.Row(append(parts, bloom.Fixed(1, nil))...))
}

// more returns the row that shows the rest of a section, or hides it again.
func (p *painter[T]) more(r *row[T]) bloom.Child {
	focused, hovered := p.on(r)
	lk := p.st.row(false, false, focused, hovered)
	label := onFill(lk, lk.Hint)
	if focused {
		label = onFill(lk, lk.Label)
	}
	lead := lk.Row.Render("  ")
	loud := loudest(r.hidden)
	if p.rail {
		mark := " "
		if loud != nil {
			mark = onFill(lk, p.st.badge(loud.Tone, lk)).Render(p.st.Dot)
		}
		text := lead + label.Render(centered(p.st.Rest, p.icon)) + mark
		node, open := p.anchor(r, bloom.Text(text).NoWrap())
		if open {
			return node
		}
		return node.Tooltip(strings.TrimSpace(r.sec.Title+" · "+strconv.Itoa(len(r.hidden))+" more"), bloom.TipSide(bloom.Right))
	}
	text := p.st.Less + " fewer"
	if r.kind == moreRow {
		text = p.st.More + " " + strconv.Itoa(len(r.hidden)) + " more"
	}
	parts := []bloom.Child{bloom.Text(lead + label.Render(text)).NoWrap(), bloom.Fill(nil)}
	if loud != nil {
		parts = append(parts, bloom.Text(onFill(lk, p.st.badge(loud.Tone, lk)).Render(p.st.Dot)).NoWrap())
	}
	return p.node(r, bloom.Box(lk.Row, bloom.Row(append(parts, bloom.Fixed(1, nil))...)))
}

// drawn returns the row of an item that the program draws.
func (p *painter[T]) drawn(r *row[T]) bloom.Child {
	lk, active := p.looks(r)
	focused, hovered := p.on(r)
	in := p.state()
	in.Active, in.Focused, in.Hovered, in.Row = active, focused, hovered, *lk
	in.Row.Icon, in.Row.Label, in.Row.Hint = onFill(lk, lk.Icon), onFill(lk, lk.Label), onFill(lk, lk.Hint)
	c := r.item.Draw(in)
	if c == nil {
		if p.rail {
			return p.railItem(r)
		}
		return p.item(r)
	}
	var bar bloom.Child
	if active && p.st.Bar != "" {
		bar = bloom.Rule(lipgloss.Border{Left: p.st.Bar}).Vertical().Style(onFill(lk, p.st.BarStyle))
	}
	parts := []bloom.Child{bloom.Fixed(1, bar), bloom.Fixed(1+total(r.indent), nil), bloom.Fill(c)}
	node, _ := p.anchor(r, bloom.Box(lk.Row, bloom.Row(parts...)))
	return node
}

// anchor returns c as the node of a row, with the menu of the rail beside it if it was
// opened there, and whether that's open.
func (p *painter[T]) anchor(r *row[T], c bloom.Child) (node bloom.SlotNode, open bool) {
	if !p.rail || r.at() != p.menuAt {
		return p.node(r, c), false
	}
	return p.node(r, p.menu.Attach(c)), p.menu.IsOpen()
}

// on reports whether the keys and the pointer are on the row.
func (p *painter[T]) on(r *row[T]) (focused, hovered bool) {
	return p.focused && r.at() == p.cur, p.hover == p.rowID(r)
}

// active reports whether an item is the current page, or a closed branch that the page is
// in.
func (p *painter[T]) active(it *Item[T]) bool {
	return p.chosen && (it.Value == p.value || !p.unfolded(it) && it.holds(p.value))
}

// looks returns how the row of an item looks now, and whether it's [painter.active].
func (p *painter[T]) looks(r *row[T]) (lk *RowLook, active bool) {
	it := r.item
	active = p.active(it)
	focused, hovered := p.on(r)
	return p.st.row(it.Disabled, active, focused, hovered), active
}

// bar returns the cell before an item, and the space after it.
func (p *painter[T]) bar(lk *RowLook, active bool) string {
	if active && p.st.Bar != "" {
		return onFill(lk, p.st.BarStyle).Render(p.st.Bar) + lk.Row.Render(" ")
	}
	return lk.Row.Render("  ")
}

// onFill returns st on the fill of lk. A fill in reverse video has no color to show from
// behind the text, so every part of a row is drawn with it.
func onFill(lk *RowLook, st lipgloss.Style) lipgloss.Style { return st.Inherit(lk.Row) }

// node returns c as the node of a row, with its handlers.
func (p *painter[T]) node(r *row[T], c bloom.Child) bloom.SlotNode {
	id := p.rowID(r)
	hs := []on.Handler{on.Hover(func(over bool) tea.Cmd {
		if over {
			p.hover = id
		} else if p.hover == id {
			p.hover = ""
		}
		return nil
	})}
	if r.kind != headerRow || r.folds {
		hs = append(hs, on.Click(func() tea.Cmd { return p.press(r) }))
	}
	if p.onContext != nil {
		hs = append(hs, on.RightClickAt(func(e on.Event) tea.Cmd {
			if r.stop() {
				p.moveTo(r.at())
			}
			return p.context(r, e.Screen)
		}))
	}
	return bloom.Auto(c).ID(id).On(hs...)
}

// arrow returns the mark after the label of a branch, or "" if it isn't one.
func (p *painter[T]) arrow(it *Item[T]) string {
	switch {
	case !it.branch():
		return ""
	case p.unfolded(it):
		return p.st.Opened
	}
	return p.st.Closed
}

// item returns the row of an item: a bar, the lines of the branches it's in, its icon, its
// label, and at the end its badge, its key and its actions.
func (p *painter[T]) item(r *row[T]) bloom.Child {
	it := r.item
	lk, active := p.looks(r)
	focused, hovered := p.on(r)
	var lead strings.Builder
	lead.WriteString(p.bar(lk, active))
	used := 2
	for _, w := range r.indent {
		guide := ansi.Truncate(p.st.Guide, w, "")
		lead.WriteString(onFill(lk, p.st.GuideStyle).Render(guide) + lk.Row.Render(spaces(w-ansi.StringWidth(guide))))
		used += w
	}
	if r.icons > 0 {
		lead.WriteString(onFill(lk, lk.Icon.UnsetUnderline()).Render(it.Icon) +
			lk.Row.Render(spaces(r.icons-ansi.StringWidth(it.Icon)+1)))
		used += r.icons + 1
	}

	arrow := p.arrow(it)
	content := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		label, hint := it.name(), p.hints[it.Value]
		badge, tone := p.badgeOf(r)
		acts, actsW := p.actions(it.Actions, lk, focused || hovered)
		if actsW > 0 && (focused || hovered) {
			hint = "" // they're in its place
		}
		// least is how much of the label stays before the badge and the key go.
		least, arrowW := min(ansi.StringWidth(label), 8), 0
		if arrow != "" {
			arrowW = ansi.StringWidth(arrow) + 1
		}
		room := ctx.Width() - used - arrowW - 1
		if ctx.Width() <= 0 || ctx.Width() >= noLimit {
			room = noLimit
		}
		end := func() int {
			w := actsW
			for _, s := range []string{badge, hint} {
				if s != "" {
					w += ansi.StringWidth(s) + 1
				}
			}
			return w
		}
		if least+end() > room {
			hint = ""
		}
		if badge != "" && least+end() > room {
			badge = p.st.Dot // it still says that there's one
		}
		if least+end() > room {
			badge = ""
		}
		if least+end() > room {
			acts, actsW = nil, 0
		}
		name := min(ansi.StringWidth(label), max(room-end(), 0))
		parts := []bloom.Child{
			bloom.Text(lead.String()).NoWrap(),
			bloom.Fixed(name, p.label(it, lk)),
		}
		if arrow != "" {
			mark := bloom.Text(lk.Row.Render(" ") + onFill(lk, lk.Label.UnsetUnderline()).Render(arrow)).NoWrap()
			parts = append(parts, bloom.Fixed(arrowW, mark).On(on.Click(func() tea.Cmd { return p.toggle(it) })))
		}
		if room < noLimit {
			parts = append(parts, bloom.Text(lk.Row.Render(spaces(room-name-end()))).NoWrap())
		}
		var tail strings.Builder
		if badge != "" {
			tail.WriteString(lk.Row.Render(" ") + onFill(lk, p.st.badge(tone, lk)).Render(badge))
		}
		if hint != "" {
			tail.WriteString(lk.Row.Render(" ") + onFill(lk, lk.Hint).Render(hint))
		}
		parts = append(append(parts, bloom.Text(tail.String()).NoWrap()), acts...)
		return bloom.Row(append(parts, bloom.Text(lk.Row.Render(" ")).NoWrap())...)
	})
	node := p.node(r, content)
	switch {
	case it.Disabled && it.Why != "":
		return node.Tooltip(it.Why)
	case it.Tip != "":
		return node.Tooltip(it.Tip)
	}
	return node
}

// label returns the label of an item, with the letters that the filter matched.
func (p *painter[T]) label(it *Item[T], lk *RowLook) bloom.Child {
	text, look := it.name(), onFill(lk, lk.Label)
	pos := p.filter.hits[it.Value]
	if len(pos) == 0 {
		return bloom.Text(text).Style(look).Truncate()
	}
	hit := onFill(lk, p.st.Match)
	if lk.PlainBadge {
		hit = look.Underline(true)
	}
	return bloom.Text(match.Highlight(text, pos, look, hit)).Truncate()
}

// badgeOf returns the badge of an item. A branch without one has a dot for the loudest of
// those that it hides.
func (p *painter[T]) badgeOf(r *row[T]) (badge string, tone style.Tone) {
	if r.item.Badge != "" {
		return r.item.Badge, r.item.Tone
	}
	if it := loudest(p.behind(r)); it != nil {
		return p.st.Dot, it.Tone
	}
	return "", style.Neutral
}

// railItem returns the row of an item in the rail: a bar, its icon and the mark of its
// badge. Its tooltip has the rest.
func (p *painter[T]) railItem(r *row[T]) bloom.Child {
	it := r.item
	lk, active := p.looks(r)
	icon := it.Icon
	if icon == "" {
		icon = initial(it.name())
	}
	badge, tone := p.badgeOf(r)
	mark := p.st.mark(badge)
	text := p.bar(lk, active) + onFill(lk, lk.Icon).Render(centered(icon, p.icon)) +
		onFill(lk, p.st.badge(tone, lk)).Render(mark) + lk.Row.Render(spaces(1-ansi.StringWidth(mark)))

	node, open := p.anchor(r, bloom.Text(text).NoWrap())
	if open {
		return node
	}
	tip := it.name()
	if it.Badge != "" {
		tip += " · " + it.Badge
	}
	switch {
	case it.Disabled && it.Why != "":
		tip += "\n" + it.Why
	case it.Tip != "":
		tip += "\n" + it.Tip
	}
	return node.Tooltip(tip, bloom.TipSide(bloom.Right))
}

// mark returns what stands for a badge in one cell.
func (s *Styles) mark(badge string) string {
	digits := []string{"¹", "²", "³", "⁴", "⁵", "⁶", "⁷", "⁸", "⁹"}
	switch {
	case badge == "":
		return ""
	case len(badge) == 1 && badge[0] >= '1' && badge[0] <= '9':
		return digits[badge[0]-'1']
	}
	return s.Dot
}

// initial returns the first letter of text.
func initial(text string) string { return ansi.Truncate(strings.ToUpper(text), 1, "") }

// centered returns s in the middle of w cells.
func centered(s string, w int) string {
	room := max(w-ansi.StringWidth(s), 0)
	return spaces(room/2) + s + spaces(room-room/2)
}

// cells returns how many cells s takes.
func cells(s string) int { return ansi.StringWidth(s) }

func spaces(n int) string { return strings.Repeat(" ", max(n, 0)) }
