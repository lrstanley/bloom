// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"cmp"
	"sort"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// textMin is how much room the text needs beside the sidebar, or behind what's before
	// a block.
	textMin, blockMin = 40, 12
	// sideMin and sideMax are how wide the sidebar is.
	sideMin, sideMax = 14, 32
	// defaultWidth is how wide the text is in a layout that has no width.
	defaultWidth = 80
	// endless is how much room there is at least in a layout without an end.
	endless = 1 << 20
)

// oneLine returns s, which can have breaks, on one line.
func oneLine(s string) string { return strings.ReplaceAll(s, "\n", " ") }

// Layout implements [bloom.Child]. It lays out the blocks in sight, however long the
// document is. The others are only measured, once for each width.
//
// The view takes all of the width it can have, but no more height than the document needs. So
// in a list, or in a [bloom.Auto] slot with room for it, it shows all of it and doesn't
// scroll.
//
// It keeps what it worked out about the text, to draw the next frame faster. It doesn't
// change the view otherwise. The handlers it makes do, when they run.
func (v *View) Layout(ctx bloom.Context) bloom.Child {
	st, l := v.styles.Ref(ctx), &v.laid
	l.st = st
	v.ctx = ctx
	if method := ctx.WidthMethod(); v.method != method {
		v.method = method
		v.contents.measure()
	}
	focused := drawfocus.Shown(ctx, v.Focused(), v.focus)
	frame := st.Frame
	if focused || drawfocus.Shown(ctx, v.contents.Focused(), v.focus) && v.SidebarOpen() {
		frame = st.FrameFocused
	}
	edged := frame.GetBorderTopSize() > 0
	head, below := v.head(st), v.below(st, frame.GetBorderBottomSize() > 0)
	inBorder := frame.GetBorderRightSize() > 0

	w, h := ctx.Width(), cmp.Or(ctx.Height(), endless)
	if w == 0 || w >= endless {
		w = cmp.Or(v.maxWidth, defaultWidth) + frame.GetHorizontalFrameSize()
	}
	w = max(w-frame.GetHorizontalFrameSize(), 1)
	h -= frame.GetVerticalFrameSize() + len(below)
	if head != nil && !edged {
		h--
	}
	sideW := v.contents.width(w, false)
	l.wide = w >= textMin+sideW+2
	beside := v.hasSidebar() && l.wide && !v.shut
	if beside {
		w -= sideW + 2
	}
	if !v.noScrollbar && !inBorder && w > 1 {
		w-- // for the scrollbar, whether it shows or not, so that the text doesn't move
	}
	text := w
	if v.maxWidth > 0 {
		text = min(text, v.maxWidth)
	}
	v.measure(text, max(h, 1))
	l.h = min(max(h, 1), l.start[l.n]) // it's no taller than the text

	var side bloom.Child
	if !v.noScrollbar {
		side = v.scrollbar(st, frame)
	}
	doc := bloom.Row(bloom.Fixed(w, bloom.Row(bloom.Fixed(text, v.document(st, text, ctx.WheelStep())))))
	body := []bloom.Child{bloom.Fill(doc)}
	if side != nil && !inBorder {
		body = append(body, bloom.Fixed(1, side))
	}
	if beside {
		line := bloom.Fixed(1, bloom.Rule(lipgloss.NormalBorder()).Vertical().Style(st.Sidebar))
		contents := bloom.Fixed(sideW, v.contents)
		if v.side == Left {
			body = append([]bloom.Child{contents, line, bloom.Fixed(1, nil)}, body...)
		} else {
			body = append(body, bloom.Fixed(1, nil), line, contents)
		}
	}
	var inner bloom.Child = bloom.Row(body...)
	if v.overlaid() {
		inner = v.overText(st, inner, v.contents.width(w, true))
	}
	if head != nil && !edged || len(below) > 0 {
		var rows []bloom.Child
		if head != nil && !edged {
			rows = append(rows, bloom.Fixed(1, head))
		}
		rows = append(rows, bloom.Fill(inner))
		inner = bloom.Column(append(rows, below...)...)
	}

	node := v.edges(st, frame, bloom.Box(frame, inner).ID(v.id))
	if v.focus != nil {
		node = node.Keys(v.handlers()...).Focusable()
	} else if v.focused {
		node = node.Keys(v.handlers()...)
	}
	if side != nil && inBorder {
		node = node.Edge(bloom.Right, bloom.Stretch, side)
	}
	return node
}

// edges puts the title, the info and the foot on the border of node, if it has one.
func (v *View) edges(st *Styles, frame lipgloss.Style, node bloom.BoxNode) bloom.BoxNode {
	if frame.GetBorderTopSize() > 0 {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		if s := v.titleText(); s != "" {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+s+" ").Style(style.Onto(st.Title, edge)).Truncate())
		}
		if s := v.infoText(); s != "" {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+s+" ").Style(style.Onto(st.Info, edge)).NoWrap())
		}
	}
	if frame.GetBorderBottomSize() > 0 {
		for i, at := range [...]bloom.Align{bloom.Start, bloom.End} {
			if v.foot[i] != nil {
				node = node.Edge(bloom.Bottom, at, v.foot[i])
			}
		}
	}
	return node
}

// overText returns text with the contents over it, w wide.
func (v *View) overText(st *Styles, text bloom.Child, w int) bloom.Child {
	at := bloom.Start
	if v.side == Right {
		at = bloom.End
	}
	return bloom.Overlay(text, bloom.Layer(bloom.Box(st.Drawer, v.contents)).ID(v.id.Sub("drawer")).Anchor(at, bloom.Stretch).
		Size(w+st.Drawer.GetHorizontalFrameSize(), 0).
		On(on.ClickOutside(func() tea.Cmd {
			v.drawer = false
			if v.contents.Focused() {
				v.Focus()
			}
			return on.Pass
		})))
}

// titleText returns the title. It can depend on what's in sight, so it's right only once
// the text is laid out, as is infoText.
func (v *View) titleText() string {
	if v.title == nil {
		return ""
	}
	return safe.Line(v.title())
}

// infoText returns what goes at the other end of the title's line.
func (v *View) infoText() string {
	switch {
	case v.info != nil:
		return safe.Line(v.info())
	case v.most() == 0:
		return ""
	}
	return strconv.Itoa(v.Percent()) + "%"
}

// head returns the line with the title and the info, or nil if there are none.
func (v *View) head(st *Styles) bloom.Child {
	if v.title == nil && v.info == nil {
		return nil
	}
	return bloom.Row(
		bloom.Fill(bloom.LayoutFunc(func(bloom.Context) bloom.Child {
			return bloom.Text(v.titleText()).Style(st.Title).Truncate()
		})),
		bloom.Auto(bloom.LayoutFunc(func(bloom.Context) bloom.Child {
			return bloom.Text(v.infoText()).Style(st.Info).NoWrap()
		})).Collapsible(1),
	).Gap(1)
}

// below returns what goes under the text: the find bar, and without a border to put it on,
// the foot. Each is one line.
func (v *View) below(st *Styles, edged bool) (rows []bloom.Child) {
	if v.find.shown {
		rows = append(rows, bloom.Fixed(1, bloom.Box(st.Find, v.findBar(st))))
	}
	if !edged && (v.foot[0] != nil || v.foot[1] != nil) {
		row := bloom.Row(bloom.Fill(v.foot[0]), bloom.Auto(v.foot[1])).Gap(1)
		rows = append(rows, bloom.Fixed(1, bloom.Box(st.Foot, row)))
	}
	return rows
}

func (v *View) scrollbar(st *Styles, frame lipgloss.Style) bloom.Child {
	look := st.Scrollbar
	if !style.HasColor(look.ThumbStyle.GetForeground()) {
		look.ThumbStyle = look.ThumbStyle.Foreground(frame.GetBorderTopForeground())
	}
	l := &v.laid
	return bloom.Scrollbar(l.start[len(l.start)-1], l.h, v.top()).Style(look).HoverStyle(st.ScrollbarHover).
		OnScroll(func(to int) tea.Cmd { v.scrollTo(to); return nil })
}

// measure works out how tall the blocks are when the text is w wide, with h lines in sight.
// Those that the program draws can change without it, which shows once they're in sight.
func (v *View) measure(w, h int) {
	l := &v.laid
	size := l.st.size(v.method)
	if l.n != len(v.blocks) || l.n == 0 || l.w != w || l.size != size {
		l.w, l.size, l.n = w, size, len(v.blocks)
		l.tall, l.own, l.start = make([]int, l.n), make([]bool, l.n), make([]int, l.n+1)
		for i := range v.blocks {
			l.tall[i] = v.tallOf(i)
		}
	} else if v.render == nil || !v.remeasure(h) {
		return
	}
	at := 0
	for i := range v.blocks {
		l.start[i] = at
		at += l.tall[i]
	}
	l.start[l.n] = at
}

// remeasure measures the blocks in sight again, and reports whether one has another height
// now.
func (v *View) remeasure(h int) (changed bool) {
	l := &v.laid
	top := v.top()
	i := min(l.at(top), l.n-1)
	for y := l.start[i]; i < l.n && y < top+h; i++ {
		if tall := v.tallOf(i); tall != l.tall[i] {
			l.tall[i], changed = tall, true
		}
		y += l.tall[i]
	}
	return changed
}

// tallOf returns how tall block i is, with the gap under it, and notes whether the program
// draws it.
func (v *View) tallOf(i int) int {
	l, b := &v.laid, v.blocks[i]
	w := v.widthOf(b, l.w)
	if v.render != nil {
		own := v.render(b.Block)
		if l.own[i] = own != nil; l.own[i] {
			return v.ctx.Measure(w, 0, own).H + b.gap
		}
	}
	c := b.cache
	if c.tallW != w || c.tallSize != l.size {
		p := painter{st: l.st, b: b, w: w, method: v.method}
		c.tall, c.tallW, c.tallSize = p.height(v.ctx), w, l.size
	}
	return c.tall + b.gap
}

// leads returns what's drawn before b in a text that's w wide. Where there's little room,
// that's only for the innermost of what b is in.
func (v *View) leads(b *block, w int) []lead {
	ls, sum := b.leads, 0
	for i := range ls {
		sum += ls[i].width
	}
	for len(ls) > 0 && w-sum < min(blockMin, w/2) {
		sum -= ls[0].width
		ls = ls[1:]
	}
	return ls
}

// widthOf returns how wide b is in a text that's w wide.
func (v *View) widthOf(b *block, w int) int {
	for _, l := range v.leads(b, w) {
		w -= l.width
	}
	return max(w, 1)
}

// most returns how many lines the text scrolls at most.
func (v *View) most() int {
	l := &v.laid
	if l.n == 0 || l.h == 0 {
		return 0
	}
	return max(l.start[l.n]-l.h, 0)
}

// top returns the line at the top of the view.
func (v *View) top() int {
	l := &v.laid
	if l.n == 0 {
		return 0
	}
	i, row := v.pos.block, v.pos.row
	if i >= l.n {
		return v.most()
	}
	if of := v.pos.of; of > 0 && of != l.tall[i] {
		row = row * l.tall[i] / of
	}
	return min(l.start[i]+row, v.most())
}

// at returns the block that line is on.
func (l *laid) at(line int) int {
	return max(sort.Search(l.n, func(i int) bool { return l.start[i+1] > line }), 0)
}

// posAt returns the position that has line at the top.
func (v *View) posAt(line int) pos {
	l := &v.laid
	if l.n == 0 {
		return v.pos
	}
	i := min(l.at(line), l.n-1)
	return pos{block: i, row: line - l.start[i], of: l.tall[i]}
}

// here returns what's at the top of the view.
func (v *View) here() pos { return v.posAt(v.top()) }

// scrollTo puts line at the top, and reports whether that's another than before.
func (v *View) scrollTo(line int) bool {
	was := v.top()
	line = min(max(line, 0), v.most())
	v.pinned = ""
	v.pos = v.posAt(line)
	return line != was
}

// document returns the text that's in sight.
func (v *View) document(st *Styles, w, step int) bloom.Child {
	l := &v.laid
	if l.n == 0 {
		return nil
	}
	top := v.top()
	first := min(l.at(top), l.n-1)
	cut := top - l.start[first] // how many lines of it are above the view
	list := bloom.List(l.n, func(i int) bloom.Child { return v.block(st, i, w) }).Offset(first)
	if !v.noSelect {
		list = list.Selectable()
	}
	return bloom.Scroll(bloom.Column(bloom.Fixed(l.h+cut, list)), cut).On(on.Scroll(func(_, dy int) tea.Cmd {
		if !v.scrollTo(v.top() + dy*step) {
			return on.Pass
		}
		return nil
	}))
}

// block returns block i, with what's before it and the lines under it.
func (v *View) block(st *Styles, i, w int) bloom.Child {
	b := v.blocks[i]
	leads := v.leads(b, w)
	cut := len(b.leads) - len(leads)
	tall := v.laid.tall[i] - b.gap
	row := make([]bloom.Child, 0, len(leads)+1)
	for j := range leads {
		row = append(row, bloom.Fixed(leads[j].width, drawLead(st, &leads[j], true)))
	}
	row = append(row, bloom.Fill(v.content(i, v.widthOf(b, w))))
	if b.gap == 0 {
		return bloom.Fixed(tall, bloom.Row(row...))
	}
	gap := make([]bloom.Child, 0, len(leads)+1)
	for j := range leads {
		if j+cut < b.under {
			gap = append(gap, bloom.Fixed(leads[j].width, drawLead(st, &leads[j], false)))
		}
	}
	gap = append(gap, bloom.Fill(bloom.Text(" ")))
	return bloom.Column(bloom.Fixed(tall, bloom.Row(row...)), bloom.Fixed(b.gap, bloom.Row(gap...)))
}

// drawLead returns what's before a block, or before the lines under it.
func drawLead(st *Styles, l *lead, beside bool) bloom.Child {
	if l.quote {
		look := st.QuoteLine
		if l.note {
			look = levelOf(st.Notes, l.tone)
		}
		return bloom.Row(bloom.Fixed(1, bloom.Rule(lipgloss.Border{Left: st.QuoteBar}).Vertical().Style(look)))
	}
	if !beside || !l.first {
		return nil
	}
	s, look := "", st.Bullet
	switch l.marker {
	case bullet:
		s = level(st.Bullets, l.depth)
	case number:
		s, look = strings.Repeat(" ", max(l.width-1-len(l.text), 0))+l.text, st.Number
	case taskOpen:
		s, look = st.TaskOpen, st.Open
	case taskDone:
		s, look = st.TaskDone, st.Done
	case noMarker:
	}
	return bloom.Text(s).Style(look).NoWrap()
}

// painter returns what paints block i at width w.
func (v *View) painter(i, w int) painter {
	b := v.blocks[i]
	p := painter{st: v.laid.st, looks: v.looks, b: b, w: w, method: v.method}
	if b.Kind == Code && !b.cache.read {
		b.cache.parts, b.cache.read = nil, true
		if v.lang != nil {
			name := b.Lang
			if name == "" {
				name = b.cache.guess(b.Text)
			}
			if h := v.lang(name); h != nil {
				b.cache.parts = highlight(h, name, b.Text, b.cache.was)
			}
		}
	}
	if b.cache.parts != nil {
		p.tokens = b.cache.parts.tokens
	}
	return p
}

// content returns block i without what's before it.
func (v *View) content(i, w int) bloom.Child {
	b := v.blocks[i]
	if v.laid.own[i] {
		return v.render(b.Block)
	}
	k := paintKey{i: i, w: w, method: v.method, looks: v.looks, search: v.search.rev, match: -1, copied: v.copied.block == i && time.Now().Before(v.copied.until)}
	found, first := v.search.in(i)
	if at := v.search.at - first; len(found) > 0 && at >= 0 && at < len(found) {
		k.match = at
	}
	if len(found) == 0 {
		k.search = 0
	}
	if v.target.on && v.target.block == i {
		k.current = v.target.link + 1
	}
	if v.hover.on && v.hover.block == i {
		k.hover = v.hover.link
	}
	c := b.cache
	if c.drawn == nil || c.at != k {
		p := v.painter(i, w)
		p.current, p.hover, p.copied = max(k.current-1, 0), k.hover, k.copied
		p.chosen = k.current > 0
		p.id = v.id + "/copy-" + bloom.ID(strconv.Itoa(i))
		p.copy = func() tea.Cmd { return v.copyCode(i) }
		for j, m := range found {
			look := p.st.Match
			if j == k.match {
				look = p.st.MatchCurrent
			}
			p.marks = append(p.marks, mark{m.from, m.to, look})
		}
		c.at, c.drawn = k, p.content()
	}
	if len(b.links) == 0 {
		return c.drawn
	}
	return bloom.Box(lipgloss.NewStyle(), c.drawn).On(
		on.Mouse(func(e on.Event) tea.Cmd {
			n := v.linkAt(i, w, e.X, e.Y)
			t := target{block: i, link: n, on: n > 0}
			at := press{t, e.X, e.Y}
			switch msg := e.Msg.(type) {
			case tea.MouseMotionMsg:
				v.hover = t
			case tea.MouseClickMsg:
				if v.pressed = (press{}); msg.Button == tea.MouseLeft {
					v.pressed = at
				}
			case tea.MouseReleaseMsg:
				// A click handler would wait, in case it's a double click that selects.
				if was := v.pressed; n > 0 && was == at {
					v.pressed = press{}
					return v.followLink(t)
				}
			}
			return on.Pass
		}),
		on.Hover(func(in bool) tea.Cmd {
			if !in && v.hover.block == i {
				v.hover = target{}
			}
			return nil
		}),
	)
}
