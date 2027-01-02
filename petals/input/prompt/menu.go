// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"cmp"
	"strings"

	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/menubox"
	"bloomfx.dev/petals/internal/safe"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// body is the content of the menu. It's as big as what's in it.
type body struct{ m *Model }

// inset returns how many cells go before the text of a row.
func (m *Model) inset(st *Styles) int {
	return m.method.StringWidth(st.List.Rows.Lead) + st.List.Rows.Pad
}

// icon returns the icon of it, in the style for row r, or "" if there's none.
func (m *Model) icon(r *finder.Row, it Item) string {
	if m.from.Icon == nil {
		return ""
	}
	glyph, tone := m.from.Icon(it)
	if glyph == "" {
		return ""
	}
	sty := m.drawn.Icon
	if r.Cursor {
		sty = m.drawn.CursorIcon
	}
	if r.Ink.Text.GetReverse() || r.Fill.GetReverse() || sty == nil {
		// In reverse video, a glyph's own color would fill its cell.
		return r.TextStyle().Render(glyph + " ")
	}
	return style.Onto(sty(tone), r.Fill).Render(glyph + " ")
}

// row returns what's in row r of the menu: the name, and beside it what it's for.
func (m *Model) row(r finder.Row) bloom.Child {
	it, base := itemOf(r.Item), r.TextStyle()
	lead := m.icon(&r, it)
	if lead == "" {
		lead = base.Render(m.from.Trigger)
	}
	if strings.HasSuffix(it.Name, "/") {
		base = base.Bold(true)
	}
	text := lead + match.Highlight(r.Text, r.Matches, base, r.Ink.Match)
	if args := argsOf(&it); args != "" {
		text += r.Ink.Muted.Render(args)
	}
	name, detail := int(m.wide.name[m.method].Load()), m.wide.detail[m.method].Load()
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		title := bloom.Text(text).Style(base).Truncate()
		if detail == 0 || ctx.Width() < name+8 {
			return title
		}
		return bloom.Row(bloom.Fixed(name+2, title),
			bloom.Fill(bloom.Text(safe.Line(it.Detail)).Style(r.Ink.Muted).Truncate()))
	})
}

// title returns the menu's title.
func (m *Model) title() string { return m.from.Title }

// status returns the line under the suggestions, and whether it's an error.
func (m *Model) status() (string, bool) {
	if err := m.failed(); err != nil {
		return safe.Reason(err), true
	}
	if m.searching() && m.finder.Matches() == 0 {
		return "searching…", false
	}
	return "", false
}

// around returns how many lines go around the suggestions.
func (m *Model) around(st *Styles) int {
	n := 0
	if s, _ := m.status(); s != "" {
		n++
	}
	if m.title() != "" && st.Menu.GetBorderTopSize() == 0 {
		n++
	}
	if m.finder.Matches() > 0 && st.Menu.GetBorderBottomSize() == 0 {
		n++
	}
	return n
}

// barBeside reports whether the scrollbar goes in a column beside the suggestions, in a
// menu that's h rows tall.
func (m *Model) barBeside(st *Styles, h int) bool {
	return menubox.BarBeside(&st.Menu, menubox.RowsTall(m.finder.Matches(), st.List.Rows.Gap), h, m.around(st))
}

// Measure implements [bloom.Measurer].
func (b body) Measure(avail bloom.Size) bloom.Size {
	m, st := b.m, &b.m.drawn
	w := int(m.wide.name[m.method].Load())
	if detail := int(m.wide.detail[m.method].Load()); detail > 0 {
		w += 2 + detail
	}
	status, _ := m.status()
	w = max(w, m.method.StringWidth(status), m.method.StringWidth(m.title())+2)
	n := m.finder.Matches()
	if n > 0 {
		w = max(w, m.method.StringWidth(m.foot(lipgloss.NewStyle(), lipgloss.NewStyle()))+2)
	}
	if st.MenuRows > 0 {
		n = min(n, st.MenuRows)
	}
	w += st.List.Rows.Pad + m.inset(st) + st.Menu.GetHorizontalFrameSize()
	h := min(menubox.RowsTall(n, st.List.Rows.Gap)+m.around(st)+st.Menu.GetVerticalFrameSize(), avail.H)
	if m.barBeside(st, h) {
		w++
	}
	return bloom.Size{W: min(w, avail.W), H: h}
}

// Layout implements [bloom.Child].
func (b body) Layout(ctx bloom.Context) bloom.Child {
	m, st := b.m, &b.m.drawn
	in := m.inset(st)
	line := func(s string, sty lipgloss.Style) bloom.Child {
		return bloom.Fixed(1, bloom.Row(bloom.Fixed(in, nil), bloom.Fill(bloom.Text(s).Style(sty).Truncate())))
	}
	found := m.finder.Parts(ctx)
	title, some := m.title(), found.Matches > 0
	top, bottom := st.Menu.GetBorderTopSize() > 0, st.Menu.GetBorderBottomSize() > 0

	var parts []bloom.Child
	if title != "" && !top {
		parts = append(parts, line(title, st.Title))
	}
	if some {
		rows := found.Rows(m.row)
		if m.barBeside(st, ctx.Height()) {
			rows = bloom.Row(bloom.Fill(rows), bloom.Fixed(1, found.Scrollbar()))
		}
		parts = append(parts, bloom.Fill(rows))
	}
	if s, bad := m.status(); s != "" {
		sty := st.Status
		if bad {
			sty = st.StatusErr
		}
		parts = append(parts, line(s, sty))
	}
	if some && !bottom {
		parts = append(parts, line(m.foot(st.Keys, st.KeysFor), lipgloss.NewStyle()))
	}

	node := bloom.Box(st.Menu, bloom.Column(parts...))
	edge := lipgloss.NewStyle().Background(st.Menu.GetBorderTopBackground())
	if title != "" && top {
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(style.Onto(st.Title, edge)).Truncate())
	}
	if some && bottom {
		foot := m.foot(style.Onto(st.Keys, edge), style.Onto(st.KeysFor, edge))
		node = node.Edge(bloom.Bottom, bloom.End, bloom.Text(" "+foot+" ").Style(edge).NoWrap())
	}
	if some && st.Menu.GetBorderRightSize() > 0 {
		node = menubox.BarOnBorder(node, &st.Menu, found.Scrollbar(), st.List.Rows.Scrollbar)
	}
	return node
}

// foot returns the keys at the bottom of the menu, and what they do.
func (m *Model) foot(keys, what lipgloss.Style) string {
	km := m.km()
	out := ""
	for _, k := range [][2]string{
		{km.Accept.Glyph(), cmp.Or(km.Accept.Label, "accept")},
		{km.Close.Glyph(), cmp.Or(km.Close.Label, "close")},
	} {
		if k[0] == "" {
			continue
		}
		if out != "" {
			out += what.Render(" · ")
		}
		out += keys.Render(k[0]) + what.Render(" "+k[1])
	}
	return out
}
