// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"cmp"
	"image"
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/drawfocus"
	textfit "bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/menubox"
	"bloomfx.dev/petals/internal/oneline"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minText is the fewest cells the text gets before the parts beside it are dropped to make
// room.
const minText = 12

// side is a part beside the text.
type side struct {
	node     bloom.Child
	w        int
	priority int // those with a lower one are dropped first
	before   bool
}

// Layout implements [bloom.Child]. It draws the field, with the label and the count on its top
// edge or beside it, and what's wrong with the query under it. The menu floats from the filter
// that's being typed.
//
// Layout doesn't change the query. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	st := &m.drawn
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	err := m.query.Err
	box, ink, label := st.Input.State(focused, err != nil, m.disabled)
	// The error is about a filter, so the rest isn't in its color.
	_, valid, _ := st.Input.State(focused, false, m.disabled)
	ink = ink.Foreground(valid.GetForeground())
	edged := box.GetBorderTopSize() > 0

	room := ctx.Width()
	before := m.label != "" && !edged
	if before {
		room -= m.method.StringWidth(m.label) + 1
	}
	room -= box.GetHorizontalFrameSize()

	sides := m.sides(st, ink, err != nil, edged)
	room = fit(&sides, room)

	parts := make([]bloom.Child, 0, len(sides)+1)
	x := box.GetBorderLeftSize() + box.GetPaddingLeft() // where the text starts
	for _, s := range sides {
		if s.before {
			parts = append(parts, bloom.Fixed(s.w, s.node))
			x += s.w
		}
	}
	parts = append(parts, bloom.Fill(m.text(st, ink, focused, room)))
	for _, s := range sides {
		if !s.before {
			parts = append(parts, bloom.Fixed(s.w, s.node))
		}
	}

	field := bloom.Box(box, bloom.Row(parts...)).ID(m.id)
	switch {
	case m.disabled:
	case m.focus != nil:
		field = field.Keys(m.handlers()...).Focusable()
	case m.focused:
		field = field.Keys(m.handlers()...)
	}
	if edged {
		edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
		if m.label != "" {
			field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(label, edge)).Truncate())
		}
		if m.counted {
			field = field.Edge(bloom.Top, bloom.End, bloom.Text(" "+m.count(st, edge)+" ").Style(edge).NoWrap())
		}
	}

	m.anchor(st, x, room, 1+box.GetVerticalFrameSize())
	rows := []bloom.Child{bloom.Auto(m.menu.Attach(field, body{m}))}
	if err != nil {
		rows = append(rows, bloom.Auto(bloom.Text(err.Error()).Style(st.Input.Error)))
	}
	out := bloom.Column(rows...)
	if !before {
		return out
	}
	return bloom.Row(bloom.Auto(bloom.Text(m.label).Style(label).NoWrap()), bloom.Fill(out)).Gap(1)
}

// sides returns the parts beside the text, each with a space between it and the text.
func (m *Model) sides(st *Styles, ink lipgloss.Style, invalid, edged bool) []side {
	var out []side
	if st.Mark != "" {
		s := st.Mark + " "
		t := bloom.Text(s).Style(style.Onto(st.Input.Prefix, ink)).NoWrap()
		if !m.disabled {
			t = t.On(on.Down(m.press))
		}
		out = append(out, side{t, m.method.StringWidth(s), 2, true})
	}
	if st.Input.Clear != "" && !m.disabled && !m.ed.Empty() {
		s := " " + st.Input.Clear
		out = append(out, side{
			bloom.Text(s).Style(style.Onto(st.Input.ClearStyle, ink)).NoWrap().
				HoverStyle(style.Onto(st.Input.ClearHover, ink)).
				On(on.Click(func() tea.Cmd { m.ed.SetValue(""); return tea.Batch(m.Focus(), m.after(true)) })),
			m.method.StringWidth(s), 3, false,
		})
	}
	if m.counted && !edged {
		s := " " + m.count(st, ink)
		out = append(out, side{bloom.Text(s).Style(ink).NoWrap(), m.method.StringWidth(s), 1, false})
	}
	if invalid && st.Input.Mark != "" {
		s := " " + st.Input.Mark
		out = append(out, side{bloom.Text(s).Style(style.Onto(st.Input.MarkStyle, ink)).NoWrap(), m.method.StringWidth(s), 4, false})
	}
	return out
}

// fit drops the least useful of sides until the text has enough of the room, and returns what's
// left of it.
func fit(sides *[]side, room int) int {
	for _, s := range *sides {
		room -= s.w
	}
	for room < minText && len(*sides) > 0 {
		least := 0
		for i, s := range *sides {
			if s.priority < (*sides)[least].priority {
				least = i
			}
		}
		room += (*sides)[least].w
		*sides = append((*sides)[:least:least], (*sides)[least+1:]...)
	}
	return max(room, 1)
}

// count returns how many items match, drawn onto fill.
func (m *Model) count(st *Styles, fill lipgloss.Style) string {
	n := st.Count
	if m.shown == 0 {
		n = st.CountNone
	}
	return style.Onto(n, fill).Render(strconv.Itoa(m.shown)) +
		style.Onto(st.CountOf, fill).Render(" of "+strconv.Itoa(m.total))
}

// press focuses the field and opens the menu.
func (m *Model) press() tea.Cmd { return tea.Batch(m.Focus(), m.Open()) }

// text returns the text of the field in w cells, or while there's none, the placeholder.
func (m *Model) text(st *Styles, ink lipgloss.Style, focused bool, w int) bloom.Child {
	m.pos = bloom.ViewportPos{X: oneline.Scroll(m.ed, m.pos.X, w, m.method)}
	vp := bloom.Viewport(m.ed.Buffer()).ID(m.id.Sub("text")).At(m.pos).Style(ink).
		Marks(func(int, string) []bloom.Mark { return m.marks(st) }).
		SelectionText(m.ed.CopyText).
		OnScroll(func(p bloom.ViewportPos) tea.Cmd { m.pos = p; return nil })
	if m.disabled {
		return m.hinted(st, ink, vp, false, w)
	}
	vp = vp.Caret(m.ed.Caret()).OnCaret(m.pointed).On(on.Down(m.press), on.DoubleClick(m.twice))
	if focused {
		cur := st.Input.Cursor
		vp = vp.Cursor(&cur)
	}
	return m.hinted(st, ink, vp, focused, w)
}

// hinted returns vp with the placeholder over it, if there's no text.
func (m *Model) hinted(st *Styles, ink lipgloss.Style, vp bloom.ViewportNode, focused bool, w int) bloom.Child {
	if m.placeholder == "" || !m.ed.Empty() {
		return vp
	}
	node := bloom.Text(textfit.Clip(m.placeholder, w, "…", m.method)).Style(style.Onto(st.Input.Placeholder, ink)).NoWrap()
	if focused {
		// The placeholder covers the caret, so the cursor goes on it.
		cur := st.Input.Cursor
		cur.X, cur.Y = 0, 0
		node = node.Cursor(&cur)
	}
	return bloom.Overlay(vp, bloom.Layer(node).Anchor(bloom.Start, bloom.Start))
}

// pointed runs after the mouse moved the caret or selected text. A press on a chip selects it.
func (m *Model) pointed(sel bloom.Range) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	pressed := m.pressed
	m.pressed = bloom.Range{}
	switch {
	case !sel.Empty():
	case !pressed.Empty():
		// A press that isn't dragged selects nothing, so bloom clears the selection when the
		// button comes up. Update then selects the chip again, for good. If it was done here,
		// bloom wouldn't take it for a new selection, which can be copied.
		m.again = pressed
	default:
		for _, p := range m.filters() {
			if p.chip && p.from < sel.Head.Col && sel.Head.Col < p.to {
				sel = bloom.Range{Anchor: textedit.Pos{Col: p.from}, Head: textedit.Pos{Col: p.to}}
				m.pressed = sel
				break
			}
		}
	}
	m.ed.SetRange(sel)
	cmd := m.changed()
	m.refresh()
	return cmd
}

// twice turns a chip that's double clicked back into text. The second press selects a word, which
// is the whole chip.
func (m *Model) twice() tea.Cmd {
	if m.ed.Range().Empty() || !m.byChip() {
		return nil
	}
	m.again = bloom.Range{}
	return m.reopen()
}

// marks returns how the filters in the text are drawn.
func (m *Model) marks(st *Styles) []bloom.Mark {
	parts := m.filters()
	out := make([]bloom.Mark, 0, 3*len(parts))
	for i := range parts {
		p := &parts[i]
		var fs FilterStyles
		switch {
		case m.disabled:
			fs = st.Disabled
		case !p.chip:
			fs = st.Typed(p.tone)
		case p.err != nil:
			fs = st.Invalid
		default:
			fs = st.Filter(p.tone)
		}
		if p.field == nil { // the field isn't there anymore
			out = append(out, bloom.Mark{Start: p.from, End: p.to, Style: fs.Name})
			continue
		}
		out = append(out, bloom.Mark{Start: p.from, End: p.op, Style: fs.Name})
		if p.value > p.op {
			out = append(out, bloom.Mark{Start: p.op, End: p.value, Style: fs.Op})
		}
		if p.to > p.value {
			out = append(out, bloom.Mark{Start: p.value, End: p.to, Style: fs.Value})
		}
	}
	return out
}

// anchor puts the menu under what it completes, so that the suggestions are lined up with it. The
// text is at x in the field, in w cells, and the field is h rows tall.
func (m *Model) anchor(st *Styles, x, w, h int) {
	line := m.ed.Line(0)
	at := m.method.StringWidth(line[:min(m.place.from, len(line))]) - m.pos.X
	x += min(max(at, 0), w-1)
	m.menu.At(image.Rect(x, 0, x+1, h)).Shift(-st.Menu.GetBorderLeftSize() - st.Menu.GetPaddingLeft() - m.inset(&st.List))
}

// inset returns how many cells go before the text of a row.
func (m *Model) inset(st *list.Styles) int { return m.method.StringWidth(st.Rows.Lead) + st.Rows.Pad }

// listStyles returns the styles of the menu's rows. While enter wouldn't take the suggestion, the
// cursor's row is drawn as in a list without focus.
func (m *Model) listStyles() list.Styles {
	st := m.drawn.List
	st.Rows.Chosen = ""
	if !m.enters() {
		rs := &st.Rows
		rs.Cursor, rs.CursorHover, rs.LeadStyle, rs.CursorText = rs.CursorBlurred, rs.CursorBlurredHover, rs.LeadBlurred, rs.Text
	}
	return st
}

// widths are those of the widest of the suggestions, whether or not they match what's typed, so
// that the menu keeps its width as they get fewer. Those of texts are by [ansi.Method], since the
// terminal's can change while the menu is open.
type widths struct {
	text, detail [2]int
	count        int
}

func (w *widths) add(text, detail string, count int) {
	for _, method := range [...]ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		// A cell takes at least a byte, so most of many values don't have to be measured.
		if len(text) > w.text[method] {
			w.text[method] = max(w.text[method], method.StringWidth(text))
		}
		if len(detail) > w.detail[method] {
			w.detail[method] = max(w.detail[method], method.StringWidth(detail))
		}
	}
	if count > 0 {
		w.count = max(w.count, len(strconv.Itoa(count)))
	}
}

// row returns what's in row r of the menu: the text, the detail beside it, and the count at the
// end.
func (m *Model) row(r list.Row) bloom.Child {
	if r.Index >= len(m.rows) {
		return nil
	}
	s, count := &m.rows[r.Index], m.wide.count
	title, detail := m.wide.text[m.method], m.wide.detail[m.method]
	base := r.TextStyle()
	text := bloom.Text(match.Highlight(s.text, s.pos, base, r.Ink.Match)).Style(base).Truncate()
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		room := ctx.Width()
		parts := make([]bloom.Child, 0, 3)
		var end bloom.Child
		if count > 0 {
			end = bloom.Fixed(count+2, bloom.Text(pad(strconv.Itoa(s.count), count+2)).
				Style(style.Onto(m.drawn.Number, base)).NoWrap())
			room -= count + 2
		}
		if detail == 0 || room < title+4 {
			parts = append(parts, bloom.Fill(text))
		} else {
			parts = append(parts, bloom.Fixed(title+2, text),
				bloom.Fill(bloom.Text(s.detail).Style(r.Ink.Muted).Truncate()))
		}
		if end != nil {
			parts = append(parts, end)
		}
		return bloom.Row(parts...)
	})
}

// pad returns s, a number, with spaces before it to fill w cells.
func pad(s string, w int) string { return strings.Repeat(" ", max(w-len(s), 0)) + s }

// body is the content of the menu. It's as big as what's in it.
type body struct{ m *Model }

// Measure implements [bloom.Measurer].
func (b body) Measure(avail bloom.Size) bloom.Size {
	m, st := b.m, &b.m.drawn
	w := m.wide.text[m.method]
	if detail := m.wide.detail[m.method]; detail > 0 {
		w += 2 + detail
	}
	if m.wide.count > 0 {
		w += 2 + m.wide.count
	}
	for _, s := range append(m.hints(), m.none()) {
		w = max(w, m.method.StringWidth(s))
	}
	if m.place.field != nil {
		// The menu keeps its width once the line with the operators goes away.
		w = max(w, m.method.StringWidth(operators(m.place.field)))
	}
	if len(m.rows) > 0 {
		// On the border, it has a space on either side.
		w = max(w, m.method.StringWidth(m.foot(lipgloss.NewStyle(), lipgloss.NewStyle()))+2)
	}
	w += 2*st.List.Rows.Pad + m.method.StringWidth(st.List.Rows.Lead) + st.Menu.GetHorizontalFrameSize()
	h := min(m.tall(st)+m.under(st)+st.Menu.GetVerticalFrameSize(), avail.H)
	if m.barBeside(st, h) {
		w++
	}
	return bloom.Size{W: min(w, avail.W), H: h}
}

// tall returns how many lines the suggestions take before they scroll, or what's there without
// any.
func (m *Model) tall(st *Styles) int {
	n := len(m.rows)
	if n == 0 {
		return min(len(m.none()), 1)
	}
	if st.MenuRows > 0 {
		n = min(n, st.MenuRows)
	}
	return menubox.RowsTall(n, st.List.Rows.Gap)
}

// under returns how many lines go under the suggestions.
func (m *Model) under(st *Styles) int {
	n := len(m.hints())
	if len(m.rows) > 0 && st.Menu.GetBorderBottomSize() == 0 {
		n++
	}
	return n
}

// barBeside reports whether the scrollbar goes in a column beside the suggestions, in a menu
// that's h rows tall.
func (m *Model) barBeside(st *Styles, h int) bool {
	return menubox.BarBeside(&st.Menu, menubox.RowsTall(len(m.rows), st.List.Rows.Gap), h, m.under(st))
}

// none returns what the menu says when none of the values match, or "".
func (m *Model) none() string {
	if f := m.place.field; len(m.rows) == 0 && f != nil && f.Strict {
		return "no " + f.Name + " matches"
	}
	return ""
}

// Layout implements [bloom.Child].
func (b body) Layout(ctx bloom.Context) bloom.Child {
	m, st := b.m, &b.m.drawn
	in := m.inset(&st.List)
	line := func(s string, sty lipgloss.Style) bloom.Child {
		return bloom.Fixed(1, bloom.Row(bloom.Fixed(in, nil), bloom.Fill(bloom.Text(s).Style(sty).Truncate())))
	}
	var parts []bloom.Child
	if len(m.rows) > 0 {
		var rows bloom.Child = m.list
		if m.barBeside(st, ctx.Height()) {
			rows = bloom.Row(bloom.Fill(m.list), bloom.Fixed(1, m.list.Scrollbar(ctx)))
		}
		parts = append(parts, bloom.Fill(rows))
	} else if s := m.none(); s != "" {
		parts = append(parts, line(s, st.Empty))
	}
	for _, s := range m.hints() {
		parts = append(parts, line(s, st.Hint))
	}
	edged := st.Menu.GetBorderBottomSize() > 0
	if len(m.rows) > 0 && !edged {
		parts = append(parts, line(m.foot(st.Keys, st.KeysFor), lipgloss.NewStyle()))
	}
	node := bloom.Box(st.Menu, bloom.Column(parts...))
	if len(m.rows) == 0 {
		return node
	}
	if edged {
		edge := lipgloss.NewStyle().Background(st.Menu.GetBorderBottomBackground())
		foot := m.foot(style.Onto(st.Keys, edge), style.Onto(st.KeysFor, edge))
		node = node.Edge(bloom.Bottom, bloom.End, bloom.Text(" "+foot+" ").Style(edge).NoWrap())
	}
	if st.Menu.GetBorderRightSize() > 0 {
		node = menubox.BarOnBorder(node, &st.Menu, m.list.Scrollbar(ctx), st.List.Rows.Scrollbar)
	}
	return node
}

// foot returns the keys at the bottom of the menu, and what they do.
func (m *Model) foot(keys, what lipgloss.Style) string {
	km := m.km()
	take := km.Accept
	if m.enters() {
		take = km.Submit
	}
	name := func(k, label string) string {
		if k == "" {
			return ""
		}
		return keys.Render(k) + what.Render(" "+label)
	}
	first := name(take.Glyph(), cmp.Or(km.Accept.Label, "accept"))
	second := ""
	if !m.moved && m.past.HasHistory() && (m.past.Walking() || m.past.CanGoBack(m.Text())) {
		second = name(km.Older.Glyph(), km.Older.Label)
	}
	if first == "" || second == "" {
		return first + second
	}
	return first + what.Render(" · ") + second
}
