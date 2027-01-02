// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// unbounded is more room than any screen has. A layout gets that much where
// there's no limit, as when a [bloom.Scroll] that scrolls sideways measures
// what's in it.
const unbounded = 1 << 15

// grid is which items are on each row of a list.
type grid struct {
	cols, width int // how many columns there are, and how wide the list is
	rows        []gridRow
}

// gridRow is a row of a [grid]: a heading, an item over the whole width, or an
// item for each column.
type gridRow struct {
	heading int // -1 if it has items
	items   []int
}

// grid returns the rows of a list w cells wide, with gap cells between columns.
func (m *Model) grid(gap, w int) grid {
	g := grid{cols: 1, width: w}
	if w < unbounded {
		g.cols = min(max((w+gap)/(m.columnWidth+gap), 1), m.columns)
	}
	var run []int // the items since the last row over the whole width
	flush := func() {
		n := (len(run) + g.cols - 1) / g.cols
		for r := range n {
			row := gridRow{heading: -1}
			for i := r; i < len(run); i += n {
				row.items = append(row.items, run[i])
			}
			g.rows = append(g.rows, row)
		}
		run = run[:0]
	}
	for i := range m.items {
		switch it := &m.items[i]; {
		case it.heading:
			flush()
			g.rows = append(g.rows, gridRow{heading: i})
		case it.Wide:
			flush()
			g.rows = append(g.rows, gridRow{heading: -1, items: []int{i}})
		default:
			run = append(run, i)
		}
	}
	flush()
	return g
}

// find returns the row and the column of item i.
func (g *grid) find(i int) (row, col int, ok bool) {
	for r := range g.rows {
		if c := slices.Index(g.rows[r].items, i); c >= 0 {
			return r, c, true
		}
	}
	return 0, 0, false
}

// drawing holds what the items of a list share while it's laid out.
type drawing struct {
	st     *Styles
	method ansi.Method
	labelW int
	cur    int     // the item drawn under the cursor, or -1
	pens   [4]*pen // for each state of a row, made when it's first needed
}

// pen returns the pen for a row that's under the cursor, the pointer, both or
// neither.
func (d *drawing) pen(cursor, hovered bool) *pen {
	n, fill, text := 0, lipgloss.NewStyle(), &d.st.Text
	switch {
	case cursor && hovered:
		n, fill, text = 1, d.st.CursorHover, &d.st.CursorText
	case cursor:
		n, fill, text = 2, d.st.Cursor, &d.st.CursorText
	case hovered:
		n, fill = 3, d.st.Hover
	}
	if d.pens[n] == nil {
		d.pens[n] = text.onto(fill)
	}
	return d.pens[n]
}

// Layout implements [bloom.Child]. The list is as wide as it's given, and as tall
// as its rows.
//
// Layout doesn't change the list. The handlers it makes do, when they run. While
// a secret is hidden, it isn't in the layout at all, so nothing that reads the
// frame can find it.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	g := m.grid(st.ColumnGap, ctx.Width())
	colW := (g.width - st.ColumnGap*(g.cols-1)) / g.cols
	method := ctx.WidthMethod()
	d := drawing{st: st, method: method, labelW: m.labels(colW, method), cur: -1}
	if drawfocus.Shown(ctx, m.Focused(), m.focus) {
		d.cur = m.at()
	}

	rows := make([]bloom.Child, 0, len(g.rows))
	for r, row := range g.rows {
		switch {
		case row.heading >= 0:
			if r > 0 && st.GroupGap > 0 {
				rows = append(rows, bloom.Fixed(st.GroupGap, nil))
			}
			rows = append(rows, m.heading(&d, m.items[row.heading].Label, g.width))
		case g.cols == 1 || m.items[row.items[0]].Wide:
			rows = append(rows, m.row(&d, row.items[0], g.width))
		default:
			cells := make([]bloom.Child, 0, 2*g.cols)
			for c, i := range row.items {
				w := colW
				if c == g.cols-1 {
					w = g.width - (colW+st.ColumnGap)*c // what's left over
				}
				if c > 0 {
					cells = append(cells, bloom.Fixed(st.ColumnGap, nil))
				}
				cells = append(cells, bloom.Fixed(w, m.row(&d, i, w)))
			}
			rows = append(rows, bloom.Row(cells...))
		}
	}

	node := bloom.Column(rows...).ID(m.id)
	// With the model's focus, the Root gives the node keys only while it has the
	// focus. Without it, the node gets them wherever the focus is, so it has
	// handlers only while the list is focused.
	if m.active() {
		if m.focus != nil || m.focused {
			node = node.Keys(m.handlers(g)...)
		}
		if m.focus != nil {
			node = node.Focusable()
		}
	}
	// An auto slot in a column keeps the node as tall as its rows, even if it's
	// given more room.
	return bloom.Column(bloom.Auto(node))
}

// labels returns how wide the labels are in a column w cells wide.
func (m *Model) labels(w int, method ansi.Method) int {
	n := m.labelWidth
	for i := range m.items {
		if !m.items[i].heading {
			n = max(n, method.StringWidth(m.items[i].Label))
		}
	}
	return min(n, max(w*2/5, 0))
}

// heading draws the title of a group, and the rule after it.
func (m *Model) heading(d *drawing, title string, w int) bloom.Child {
	text := bloom.Text(d.st.Heading.Render(title)).Truncate()
	if w >= unbounded || d.st.Rule == "" || w <= d.method.StringWidth(title)+1 {
		return bloom.Fixed(1, text)
	}
	rule := bloom.Rule(lipgloss.Border{Top: d.st.Rule}).Style(d.st.RuleStyle)
	return bloom.Fixed(1, bloom.Row(text, bloom.Fill(rule)).Gap(1))
}

// row draws item i in w cells: its label, its value, and what goes after that.
func (m *Model) row(d *drawing, i, w int) bloom.Child {
	it, st := &m.items[i], d.st
	does := m.copies(it) || m.reveals(it)
	cursor, hovered := i == d.cur, does && i == m.hovered
	p := d.pen(cursor, hovered)

	var cells []bloom.Child
	if d.labelW > 0 {
		label, pad := p.Label.Render(it.Label), p.gap(d.labelW-d.method.StringWidth(it.Label))
		if st.LabelsRight {
			label = pad + label
		} else {
			label += pad
		}
		cells = append(cells, bloom.Fixed(d.labelW, bloom.Text(label).Truncate()), bloom.Fixed(st.Gap, nil))
		w -= d.labelW + st.Gap
	}
	room := 0 // how many cells are left after the value
	if it.Child != nil && !it.Secret {
		cells = append(cells, bloom.Fill(it.Child))
	} else {
		var value []bloom.Child
		value, room = m.value(d, it, p, w)
		cells = append(cells, value...)
	}

	// Without room to say that the value was copied, that covers the end of the
	// row, so that the value never moves.
	var over bloom.Child
	switch copied := m.copied == it.Key && m.now().Before(m.copiedUntil); {
	case copied && room < 2+d.method.StringWidth(st.Copied):
		// It takes the clicks there, which would press a button that it covers.
		over = bloom.Box(p.fill, bloom.Text(p.gap(1)+p.Done.Render(st.Copied)).NoWrap()).On(m.click(it.Key))
	case copied:
		cells = append(cells, bloom.Text(p.gap(2)+p.Done.Render(st.Copied)).NoWrap())
	case (cursor || hovered) && m.copies(it) && room >= 2+d.method.StringWidth(st.CopyHint):
		cells = append(cells, bloom.Text(p.gap(2)+p.Hint.Render(st.CopyHint)).NoWrap())
	}

	var body bloom.Child = bloom.Row(cells...)
	if over != nil {
		body = bloom.Overlay(body, bloom.Layer(over).Anchor(bloom.End, bloom.Start))
	}
	// As a scope, the item stays in the frame while a bloom.Scroll has it out of
	// sight, so that Frame.Reveal can find it. The scope is never pushed.
	slot := bloom.Auto(bloom.Box(p.fill, body)).ID(m.id.Sub(i)).Scope()
	if does {
		slot = slot.On(m.events(i)...)
	}
	return slot
}

// value draws the value of it in w cells, with its badges and its note, and after
// it the button of a secret. room is how many cells are left.
func (m *Model) value(d *drawing, it *Item, p *pen, w int) (cells []bloom.Child, room int) {
	st, wrap := d.st, it.Wrap || m.wrap
	var text string
	if it.Secret && it.Value != "" && !m.Revealed(it.Key) {
		text = p.Mask.Render(st.Mask) + after(st, it, p, wrap)
	} else {
		text = shown(st, it, p, wrap)
	}

	textW, _ := canvas.Measure(text, d.method)
	tail, tailW := m.buttons(d, it, p, textW, w)
	textW = min(textW, max(w-tailW, 0))
	node := bloom.Text(text)
	if !wrap {
		node = node.Truncate()
	}
	return append([]bloom.Child{bloom.Fixed(textW, node)}, tail...), w - textW - tailW
}

// leastValue is how many cells of a secret's value, or of its mask, its button
// leaves. With less room, there's no button.
const leastValue = 6

// buttons returns what goes after a secret that's textW cells wide, if w cells
// have room for both, and its width. That's the button that reveals or hides it,
// and the time that it has left. For the time, the value is never cut.
func (m *Model) buttons(d *drawing, it *Item, p *pen, textW, w int) (cells []bloom.Child, width int) {
	if !m.reveals(it) || !m.keys.Get().Reveal.Enabled() {
		return nil, 0
	}
	const gap = 2
	k := it.Key
	label, sty := d.st.Show, p.Button
	if m.Revealed(k) {
		label, sty = d.st.Hide, p.ButtonHide
	}
	width = gap + d.method.StringWidth(label)
	if w-width < min(textW, leastValue) {
		return nil, 0
	}
	cells = []bloom.Child{
		bloom.Fixed(gap, nil),
		bloom.Text(label).Style(sty).NoWrap().HoverStyle(p.ButtonHover).
			On(on.Click(func() tea.Cmd { m.clicked(k); return m.toggle(k) })),
	}
	if left := m.left(k); left > 0 {
		s := d.st.Countdown + strconv.Itoa(left) + "s"
		if n := gap + d.method.StringWidth(s); textW+width+n <= w {
			cells = append(cells, bloom.Fixed(gap, nil), bloom.Text(s).Style(sty).NoWrap())
			width += n
		}
	}
	return cells, width
}

// left returns how many seconds a revealed secret has left, rounded up, once it's
// time to count down to it. At other times, it returns 0.
func (m *Model) left(k string) int {
	until := m.revealed[k]
	d := until.Sub(m.now())
	if until.IsZero() || d > countdownFrom {
		return 0
	}
	return int((max(d, 0) + time.Second - 1) / time.Second)
}

// shown returns the value of it as text, with the mark before it, and its badges
// and its note after it.
func shown(st *Styles, it *Item, p *pen, wrap bool) string {
	sty := p.Value
	if it.Tone != style.Neutral {
		sty = toned(p.Tones, it.Tone, sty)
	}
	s := it.Value
	if it.Mark != "" {
		s = strings.TrimSpace(it.Mark + " " + s)
	}
	if s == "" && len(it.Badges) == 0 && it.Note == "" {
		return p.Empty.Render(st.Empty)
	}
	return lines(s, sty, wrap) + after(st, it, p, wrap)
}

// after returns what goes after the value of it: its badges and its note.
func after(st *Styles, it *Item, p *pen, wrap bool) string {
	var sb strings.Builder
	sep := func(n int) {
		if sb.Len() > 0 || it.Value != "" || it.Mark != "" {
			sb.WriteString(p.gap(n))
		}
	}
	for i, b := range it.Badges {
		if i == 0 {
			sep(2)
		} else {
			sep(1)
		}
		s := st.BadgeOpen + b.Text + st.BadgeClose
		if wrap {
			s = strings.ReplaceAll(s, " ", "\u00a0") // a badge stays on one line
		}
		sb.WriteString(toned(p.Badges, b.Tone, p.Value).Render(s))
	}
	if it.Note != "" {
		sep(2)
		sb.WriteString(lines(it.Note, p.Note, wrap))
	}
	return sb.String()
}

// lines draws s in sty. It keeps the line breaks in s only if it wraps, and
// draws each line on its own, because Lip Gloss would make them equally long.
func lines(s string, sty lipgloss.Style, wrap bool) string {
	if s == "" {
		return ""
	}
	ls := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if !wrap {
		return sty.Render(strings.Join(ls, " "))
	}
	for i, l := range ls {
		ls[i] = sty.Render(l)
	}
	return strings.Join(ls, "\n")
}

// click returns what a click on the item with key k does. It copies the item, or
// reveals a secret in a list that isn't [Model.Copyable].
func (m *Model) click(k string) on.Handler {
	return on.Click(func() tea.Cmd {
		m.clicked(k)
		if m.noCopy {
			return m.toggle(k)
		}
		return m.Copy(k)
	})
}

// events returns the handlers of item i.
func (m *Model) events(i int) []on.Handler {
	return []on.Handler{
		m.click(m.items[i].Key),
		on.Hover(func(over bool) tea.Cmd {
			switch {
			case over:
				m.hovered = i
			case m.hovered == i:
				m.hovered = -1
			}
			return nil
		}),
	}
}

// clicked moves the cursor to the item with key k, and focuses a list that keeps
// its own focus. With the model's focus, the Root moves the focus on a click.
func (m *Model) clicked(k string) {
	m.SetCursor(k)
	if m.focus == nil {
		m.focused = true
	}
}
