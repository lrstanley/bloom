// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/drawfocus"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// maxDots is how many pages [PaginatorDots] shows a dot for. With more, nobody can
// tell which one is filled, and each costs a node.
const maxDots = 50

// gapSlot stands for a "…" in place of the index of a page.
const gapSlot = -1

// pageSlots returns the pages to show the numbers of when the user is on page at:
// the first and last one, and around on either side of at. The rest is a gapSlot,
// which always stands for at least two pages.
//
// There are always as many slots, whichever page the user is on, so that they don't
// move the buttons after them.
func pageSlots(at, pages, around int) []int {
	n := 2*around + 5 // the first, the last, and two gaps
	slots := make([]int, 0, min(n, pages))
	from, to := at-around, at+around
	switch {
	case pages <= n:
		from, to = 0, pages-1
	case from <= 2:
		from, to = 0, n-3
	case to >= pages-3:
		from, to = pages-n+2, pages-1
	}
	if from > 0 {
		slots = append(slots, 0, gapSlot)
	}
	for i := from; i <= to; i++ {
		slots = append(slots, i)
	}
	if to < pages-1 {
		slots = append(slots, gapSlot, pages-1)
	}
	return slots
}

// pageFit is what of a paginator fits.
type pageFit struct {
	sizes, ranges  bool
	steps, words   bool // the buttons beside the pages, and their labels
	compact        bool // "3 / 12", in place of numbers or dots
	around         int
	label, of, key bool // what's beside the field for the number of a page
}

// pageDraw holds what the parts of a paginator share while they're laid out.
type pageDraw struct {
	st      *PaginatorStyles
	fit     pageFit
	focused bool
	pages   int
	cells   []pageCell // of the pages, as they fit
	method  ansi.Method
	// How wide the select and the range are.
	pickW, rangeW int
}

// Layout implements [bloom.Child]. It lays the paginator out in a row, at its own
// width. Where there's little room, the labels of the buttons go first, then the
// range, and then pages, until only "3 / 12" is left.
//
// Layout doesn't change what the paginator shows. The handlers it makes do, when
// they run.
func (p *Paginator) Layout(ctx bloom.Context) bloom.Child {
	// The select and the field draw with the styles of this layout, so that they are
	// built only once.
	p.drawn = p.styles.In(ctx)
	st := &p.drawn
	d := &pageDraw{
		st: st, pages: p.Pages(), method: ctx.WidthMethod(),
		focused: drawfocus.Visible(ctx, p.Focused(), p.focus),
	}
	if len(p.sizes) > 0 {
		d.pickW = p.pick.Measure(bloom.Size{W: noLimit, H: noLimit}).W // fits its widest option
	}
	if p.ranges != nil {
		// As wide as the widest one there is, so that it doesn't move the pages.
		d.rangeW = max(d.method.StringWidth(p.rangeText()), d.method.StringWidth(p.ranges(p.total, p.total, p.total)))
	}
	room := ctx.Width()
	if room >= noLimit {
		room = 0
	}
	p.shrink(d, room)

	parts := make([]bloom.Child, 0, 3)
	if d.fit.sizes {
		row := []bloom.Child{bloom.Fixed(d.pickW, p.pick)}
		if w := d.method.StringWidth(st.SizeLabel); w > 0 {
			label := bloom.Text(st.SizeLabel).Style(p.dim(st, st.SizeStyle)).NoWrap()
			row = []bloom.Child{bloom.Fixed(w, label), row[0]}
		}
		parts = append(parts, bloom.Auto(bloom.Row(row...).Gap(1).Align(bloom.Center)))
	}
	if d.fit.ranges {
		text := bloom.Text(p.rangeText()).Style(p.dim(st, st.Range)).NoWrap()
		parts = append(parts, bloom.Fixed(d.rangeW, text))
	}

	node := bloom.Auto(bloom.Row(p.body(d)...).Align(bloom.Center)).ID(p.id)
	if !p.disabled && !p.jumping {
		node = node.On(on.Scroll(p.wheel))
		if p.focus != nil || p.focused {
			node = node.Keys(p.focusedKeys()...)
		}
	}
	if p.focus != nil && !p.disabled {
		node = node.Focusable()
	}
	parts = append(parts, node)

	// Bind the keys that work wherever the focus is on a node around the paginator
	// that can't take focus. The row keeps its own size, however much room it's given.
	row := bloom.Row(parts...).Gap(st.Gap).Align(bloom.Center)
	return bloom.Column(bloom.Auto(bloom.Row(bloom.Auto(row)))).Keys(p.anywhereKeys()...)
}

// shrink sets what fits in room cells, or everything if room is 0. It starts with
// only what the pages have, or the field in their place, because each step lays them
// out again.
func (p *Paginator) shrink(d *pageDraw, room int) {
	f := &d.fit
	*f = pageFit{
		sizes: len(p.sizes) > 0, ranges: p.ranges != nil,
		steps: !p.jumping, words: !p.jumping, around: max(d.st.Around, 0),
		compact: p.jumping || d.st.Look == PaginatorCompact || d.st.Look == PaginatorDots && d.pages > maxDots,
		label:   p.jumping, of: p.jumping, key: p.jumping,
	}
	for p.width(d) > room && room > 0 {
		switch {
		case f.words:
			f.words = false
		case f.ranges:
			f.ranges = false
		case f.label:
			f.label = false
		case f.key:
			f.key = false
		case f.of:
			f.of = false
		case !f.compact && f.around > 0 && d.st.Look == PaginatorNumbers:
			f.around--
		case !f.compact:
			f.compact = true
		case f.sizes:
			f.sizes = false
		case f.steps:
			f.steps = false
		default:
			return
		}
	}
}

// width lays out the pages with what d.fit says of them, and returns how wide the
// paginator is then.
func (p *Paginator) width(d *pageDraw) int {
	f, w := &d.fit, 0
	if f.sizes {
		w += d.pickW + d.st.Gap
		if n := d.method.StringWidth(d.st.SizeLabel); n > 0 {
			w += n + 1
		}
	}
	if f.ranges {
		w += d.rangeW + d.st.Gap
	}
	d.cells = p.cells(d)
	for _, c := range d.cells {
		w += c.w
	}
	return w
}

// rangeText returns which items the page shows.
func (p *Paginator) rangeText() string {
	from, to := p.Bounds()
	return p.ranges(min(from+1, p.total), to, p.total)
}

// dim returns st, or the style of a disabled paginator if it is one.
func (p *Paginator) dim(st *PaginatorStyles, sty lipgloss.Style) lipgloss.Style {
	if !p.disabled {
		return sty
	}
	return st.Disabled.Padding(0, sty.GetPaddingRight(), 0, sty.GetPaddingLeft()).Bold(sty.GetBold())
}

// pageCell is one of the parts that the pages are laid out in: a page, a button
// beside them, or a piece of text.
type pageCell struct {
	w     int
	text  string      // styled
	child bloom.Child // in place of text
	id    bloom.ID    // "" for text
	part  pagePart
	run   func() tea.Cmd // nil if a click does nothing
	tip   string
}

// cell returns text drawn in sty, in at least w cells without the padding of sty. The
// text goes to the end of them, as numbers do.
func cell(sty lipgloss.Style, text string, w int, method ansi.Method) pageCell {
	pad := func(n int) string {
		if n == 0 {
			return ""
		}
		return sty.UnsetPadding().UnsetUnderline().Render(strings.Repeat(" ", n))
	}
	left, right := sty.GetPaddingLeft()+max(w-method.StringWidth(text), 0), sty.GetPaddingRight()
	out := pad(left) + sty.UnsetPadding().Render(text) + pad(right)
	return pageCell{w: method.StringWidth(out), text: out}
}

// cells returns the parts of the pages, or of the field in their place.
func (p *Paginator) cells(d *pageDraw) []pageCell {
	if p.jumping {
		return p.jumpCells(d)
	}
	st := d.st
	var out []pageCell
	step := func(part pagePart, name, text string, to int) {
		if text == "" || !d.fit.steps {
			return
		}
		sty := st.StepDisabled
		switch {
		case p.reach(to) && p.hovered == part:
			sty = st.StepHover
		case p.reach(to):
			sty = st.Step
		}
		c := cell(p.dim(st, sty), text, 0, d.method)
		c.part, c.id = part, p.id.Sub(name)
		if p.reach(to) {
			c.run = func() tea.Cmd { return p.Go(to) }
		}
		out = append(out, c)
	}
	prev, next := st.Prev, st.Next
	if d.fit.words && prev != "" && st.PrevLabel != "" {
		prev += " " + st.PrevLabel
	}
	if d.fit.words && next != "" && st.NextLabel != "" {
		next = st.NextLabel + " " + next
	}

	step(prevPart, "prev", prev, p.at-1)
	switch {
	case d.fit.compact:
		out = append(out, p.count(d))
	case st.Look == PaginatorDots:
		for i := range d.pages {
			dot := st.Dot
			if i == p.at {
				dot = st.DotCurrent
			}
			out = append(out, p.page(d, i, dot, max(d.method.StringWidth(st.Dot), d.method.StringWidth(st.DotCurrent))))
		}
	default:
		out = append(out, p.numbers(d)...)
	}
	step(nextPart, "next", next, p.at+1)
	return out
}

// page returns the cell of page i, which shows text in w cells.
func (p *Paginator) page(d *pageDraw, i int, text string, w int) pageCell {
	sty := d.st.Page
	switch {
	case i == p.at && d.focused:
		sty = d.st.CurrentFocused
	case i == p.at:
		sty = d.st.Current
	case p.reach(i) && p.hovered == pagePart(i):
		sty = d.st.PageHover
	}
	c := cell(p.dim(d.st, sty), text, w, d.method)
	c.id, c.part = p.id.Sub(i), pagePart(i)
	if p.reach(i) {
		c.run = func() tea.Cmd { return p.Go(i) }
	}
	return c
}

// numbers returns the cells of [PaginatorNumbers]. Each is as wide as what it shows
// on any page, so that the button that goes to the next one stays under the pointer.
func (p *Paginator) numbers(d *pageDraw) []pageCell {
	label := func(i int) string {
		if i == gapSlot {
			return d.st.More
		}
		return strconv.Itoa(i + 1)
	}
	slots := pageSlots(p.at, d.pages, d.fit.around)
	// The numbers are the largest on the last page. What's a gap there is a number on
	// the first one, and the reverse.
	first, last := pageSlots(0, d.pages, d.fit.around), pageSlots(d.pages-1, d.pages, d.fit.around)
	out := make([]pageCell, len(slots))
	for k, i := range slots {
		w := max(d.method.StringWidth(label(first[k])), d.method.StringWidth(label(last[k])))
		if i != gapSlot {
			out[k] = p.page(d, i, label(i), w)
			continue
		}
		part, name := lessPart, "less"
		if k > 1 {
			part, name = morePart, "more"
		}
		sty := d.st.Page
		if p.jumps() && p.hovered == part {
			sty = d.st.PageHover
		}
		out[k] = cell(p.dim(d.st, sty), d.st.More, w, d.method)
		out[k].id, out[k].part = p.id.Sub(name), part
		out[k].tip = strconv.Itoa(slots[k-1]+2) + "–" + strconv.Itoa(slots[k+1])
		if p.jumps() {
			out[k].run = p.Jump
		}
	}
	return out
}

// count returns the cell of [PaginatorCompact].
func (p *Paginator) count(d *pageDraw) pageCell {
	current, rest := d.st.CountCurrent, d.st.Count
	if d.focused {
		current = d.st.CountFocused
	}
	if p.jumps() && p.hovered == countPart {
		rest = d.st.CountHover
	}
	n := strconv.Itoa(d.pages)
	c := cell(p.dim(d.st, current), strconv.Itoa(p.at+1), len(n), d.method)
	rest = p.dim(d.st, rest)
	c.text += rest.UnsetUnderline().Render(" "+d.st.Of+" ") + rest.Render(n)
	c.w, c.part, c.id = d.method.StringWidth(c.text), countPart, p.id.Sub("count")
	if p.jumps() {
		c.run = p.Jump
	}
	return c
}

// jumpCells returns the cells of the field for the number of a page, and what's
// beside it.
func (p *Paginator) jumpCells(d *pageDraw) []pageCell {
	st := d.st
	var out []pageCell
	if d.fit.label && st.JumpLabel != "" {
		out = append(out, cell(st.JumpStyle, st.JumpLabel+" ", 0, d.method))
	}
	// One more, for the caret past the number.
	w := max(digits(d.pages), 2) + 1 + st.Field.Focused.GetHorizontalFrameSize()
	out = append(out, pageCell{w: w, child: p.field})
	if d.fit.of {
		out = append(out, cell(st.JumpStyle, " "+strings.TrimSpace(st.JumpOf+" "+strconv.Itoa(d.pages)), 0, d.method))
	}
	if d.fit.key && st.Enter != "" {
		sty := st.EnterStyle
		if p.hovered == enterPart {
			sty = st.EnterHover
		}
		c := cell(sty, st.Enter, 0, d.method)
		c.part, c.id, c.run = enterPart, p.id.Sub("enter"), p.submit
		out = append(out, pageCell{w: 1, text: " "}, c)
	}
	return out
}

// body returns the cells laid out in a row, with their events.
func (p *Paginator) body(d *pageDraw) []bloom.Child {
	row := make([]bloom.Child, len(d.cells))
	for k := range d.cells {
		c := &d.cells[k]
		if c.child == nil {
			c.child = bloom.Text(c.text).NoWrap()
		}
		slot := bloom.Fixed(c.w, c.child)
		if c.id != "" {
			slot = slot.ID(c.id).Tooltip(c.tip).On(p.over(c.part))
		}
		if c.run != nil {
			slot = slot.On(on.Click(c.run))
		}
		row[k] = slot
	}
	return row
}

// over returns the handler that keeps track of whether the pointer is on part.
func (p *Paginator) over(part pagePart) on.Handler {
	return on.Hover(func(over bool) tea.Cmd {
		switch {
		case over:
			p.hovered = part
		case p.hovered == part:
			p.hovered = noPart
		}
		return nil
	})
}
