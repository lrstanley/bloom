// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package palette

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/capital"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layer returns the palette's layer, for an app that places the layer itself
// because [Model.Attach] doesn't fit. Use it only while the palette is open,
// and bind the key that opens the palette with [Model.Handlers].
//
// The layer is modal: it stops keys and clicks from reaching what's under
// it, except for [key.Binding.Priority] bindings. A click outside it closes
// the palette.
//
//	var layers []bloom.LayerNode
//	if m.palette.IsOpen() {
//		layers = append(layers, m.palette.Layer())
//	}
//	return bloom.Overlay(page, layers...).Keys(m.palette.Handlers()...)
func (m *Model) Layer() bloom.LayerNode {
	// Make the styles once for this layout. The rows and the query are drawn
	// with them too.
	m.drawn = m.st()
	st := &m.drawn
	km := m.km()
	l := bloom.Layer(body{m}).ID(m.id).Modal().
		On(on.ClickOutside(m.clickOutside)).
		Keys(key.Do(km.Close, m.Back))
	var from fx.Direction
	switch st.Shape {
	case Dialog:
		l = l.Anchor(bloom.Center, bloom.Start).Offset(0, st.Top)
	case Sheet:
		l, from = l.Anchor(bloom.Center, bloom.Start), fx.Top
	case Inline:
		l, from = l.Anchor(bloom.Center, bloom.End), fx.Bottom
	}
	if len(st.Backdrop) > 0 {
		l = l.Backdrop(st.Backdrop...)
	}
	effect := func(tr style.Transition) fx.Effect {
		if tr.Move && from != 0 {
			return fx.Slide{From: from}
		}
		return fx.Fade{}
	}
	if st.Open.Enabled() {
		l = l.Enter(st.Open.Options(), effect(st.Open))
	}
	if st.Close.Enabled() {
		l = l.Exit(st.Close.Options(), effect(st.Close))
	}
	return l
}

// body is the palette's box and everything in it: the query, the commands or
// the text that says none match, and the parts around them. It measures to
// the rows it shows, so the palette is no taller than they need.
type body struct{ m *Model }

// Measure implements [bloom.Measurer]. A dialog is as wide as the styles'
// Width, and the other shapes are as wide as the screen. The height is that
// of the rows, up to the styles' Rows, plus the parts around them.
func (b body) Measure(avail bloom.Size) bloom.Size {
	m := b.m
	st := &m.drawn
	w, tall := avail.W, avail.H
	around := 2 // the query, and the line beside it
	if st.Shape == Dialog {
		// Leave at least a cell at either edge of the screen.
		w = max(w-2, 1)
		if st.Width > 0 {
			w = min(w, st.Width)
		}
		// Keep all of it on the screen, below where it starts.
		tall = max(tall-st.Top, 1)
		around = dialogAround
		if m.tabbed() {
			around += 2
		}
	}
	h := around + m.rows() + st.Box.GetVerticalFrameSize()
	return bloom.Size{W: w, H: min(h, tall)}
}

// rows returns how many lines the commands take, up to the styles' Rows. The
// text that says there are none takes one line.
func (m *Model) rows() int {
	st := &m.drawn
	rows := max(m.list.Len(), 1)
	if st.Rows > 0 {
		rows = min(rows, st.Rows)
	}
	return rows + st.List.Rows.Gap*(rows-1)
}

// Layout implements [bloom.Child].
func (b body) Layout(ctx bloom.Context) bloom.Child {
	m := b.m
	st := &m.drawn
	// Show what the complete key would type.
	m.in.SetSuggestion(m.ghost())
	if st.Shape == Dialog {
		return bloom.Box(st.Box, m.dialog(ctx))
	}

	parts := []bloom.Child{bloom.Fixed(1, m.queryRow()), bloom.Fixed(1, m.rule()), bloom.Fill(m.commands(ctx))}
	side := bloom.Bottom
	if st.Shape == Inline {
		parts[0], parts[2] = parts[2], parts[0]
		side = bloom.Top
	}
	box := bloom.Box(st.Box, bloom.Column(parts...))
	if lv := m.top(); lv != nil && lv.first && len(m.modes) > 0 && m.in.Value() == "" {
		return box.Edge(side, bloom.Start, m.modeHints())
	}
	return box.Edge(side, bloom.End, m.bar)
}

// dialogAround is how many lines a dialog has around its commands. They are
// the title, the line under it, the query, the line over the keys, the keys,
// and a blank line on either side of the commands. The modes' tabs and the
// blank line over them aren't counted.
const dialogAround = 7

// dialog returns the contents of a [Dialog]'s box. If the screen is too
// short for all of it, parts are dropped so that the query and some of the
// commands stay in sight. The blank lines go first, then the title, the
// keys, and the tabs.
func (m *Model) dialog(ctx bloom.Context) bloom.Child {
	blank := func() bloom.Child { return bloom.Fixed(1, nil).Collapsible(1) }
	parts := []bloom.Child{bloom.Fixed(1, m.titleRow()).Collapsible(2)}
	if m.tabbed() {
		parts = append(parts, blank(), bloom.Fixed(1, m.tabs()).Collapsible(6))
	}
	return bloom.Column(append(
		parts,
		bloom.Fixed(1, m.rule()).Collapsible(5),
		bloom.Fixed(1, m.queryRow()),
		blank(),
		bloom.Fill(m.commands(ctx)).Min(min(m.rows(), 4)),
		blank(),
		bloom.Fixed(1, m.rule()).Collapsible(3),
		bloom.Fixed(1, m.bar).Collapsible(4),
	)...)
}

// commands returns the rows with their scrollbar, or the text that says
// there are none.
func (m *Model) commands(ctx bloom.Context) bloom.Child {
	st := &m.drawn
	switch {
	case m.list.Len() == 0 && m.loading:
		// The query's row says that they are loading.
		return nil
	case m.list.Len() == 0:
		lead := st.List.Rows.Pad + ansi.StringWidth(st.List.Rows.Lead)
		return bloom.Text(strings.Repeat(" ", lead) + m.empty(m.top())).Style(st.Empty).Truncate()
	}
	return bloom.Row(bloom.Fill(m.list), bloom.Fixed(1, m.list.Scrollbar(ctx)))
}

// rule returns a line across the palette.
func (m *Model) rule() bloom.Child {
	st := &m.drawn
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Text(strings.Repeat(st.RuleChar, ctx.Width())).Style(st.Rule).NoWrap()
	})
}

// titleRow returns the title of a [Dialog]'s top page, after the titles of
// the pages under it. A click on a title goes back to its page. If the top
// page is a mode, it is left out, because its tab marks it.
func (m *Model) titleRow() bloom.Child {
	st := &m.drawn
	stack := m.stack
	if lv := m.top(); lv != nil && lv.prefix != "" {
		stack = stack[:len(stack)-1]
	}
	parts := make([]bloom.Child, 0, 2*len(stack))
	for i, lv := range stack {
		name := lv.page.Title
		if lv.first {
			name = st.Title
		}
		if name == "" {
			continue
		}
		back := on.Click(func() tea.Cmd { return m.backTo(i + 1) })
		if i == len(stack)-1 {
			parts = append(parts, bloom.Auto(bloom.Text(st.TitleStyle.Render(name)).NoWrap().On(back)))
			continue
		}
		parts = append(parts,
			bloom.Auto(bloom.Text(name).Style(st.TitleUnder).NoWrap().On(back)),
			bloom.Auto(bloom.Text(st.TitleSep).Style(st.TitleUnder).NoWrap()))
	}
	return bloom.Row(parts...)
}

// tabbed reports whether a [Dialog] lists the modes as tabs: on its first
// page, and in a mode.
func (m *Model) tabbed() bool {
	lv := m.top()
	return lv != nil && len(m.modes) > 0 && (lv.first || lv.prefix != "" && len(m.stack) == 2)
}

// tabs returns a tab for the first page and for each mode, with the open one
// marked. A click on a tab opens it. If the tabs don't all fit, the modes
// that aren't open show only their prefixes.
func (m *Model) tabs() bloom.Child {
	st := &m.drawn
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		all := append([]mode{{name: st.ModeAll}}, m.modes...)
		width := 0
		for _, md := range all {
			width += ansi.StringWidth(strings.TrimSpace(md.prefix+" "+md.name)) + 2
		}
		parts := make([]bloom.Child, 0, len(all))
		for _, md := range all {
			open := md.prefix == m.top().prefix
			prefix, name := md.prefix, capital.First(md.name)
			if width > ctx.Width() && !open && prefix != "" {
				name = ""
			}
			ps, ns := st.ModePrefix, st.ModeName
			if open {
				ps, ns = st.ModeOpen, st.ModeOpen
			}
			s := ns.Render(" ")
			if prefix != "" {
				s += ps.Render(prefix) + ns.Render(" ")
			}
			if name != "" {
				s += ns.Render(name + " ")
			}
			parts = append(parts, bloom.Auto(bloom.Text(s).NoWrap().
				On(on.Click(func() tea.Cmd { return m.switchMode(md.prefix) }))))
		}
		return bloom.Row(parts...)
	})
}

// empty returns what the page lv says when no command matches the query.
func (m *Model) empty(lv *level) string {
	if lv != nil && lv.page.Empty != "" {
		return lv.page.Empty
	}
	return "No matches"
}

// queryRow returns the row with the prompt, the crumbs of the open pages,
// and the query. A [Dialog] has no crumbs.
func (m *Model) queryRow() bloom.Child {
	st := &m.drawn
	fill := lipgloss.NewStyle()
	if bg := st.Input.Field.GetBackground(); style.HasColor(bg) {
		fill = fill.Background(bg)
	}
	parts := make([]bloom.Child, 0, len(m.stack)+3)
	text := func(s string, sty lipgloss.Style) bloom.SlotNode {
		return bloom.Fixed(ansi.StringWidth(s), bloom.Text(s).Style(style.Onto(sty, fill)).NoWrap())
	}
	prompt, crumbs := st.Prompt, m.stack
	if st.Shape == Dialog {
		// The title and the tabs say which page this is.
		crumbs = nil
		if lv := m.top(); lv != nil && lv.prefix != "" {
			prompt = lv.prefix
		}
	} else {
		parts = append(parts, text(" ", fill))
	}
	if prompt != "" {
		parts = append(parts, text(prompt+" ", st.PromptStyle))
	}
	for i, lv := range crumbs {
		name := lv.page.Title
		if lv.prefix != "" {
			name = lv.prefix
		}
		if name == "" {
			continue
		}
		crumb := st.Crumb.Render(name)
		w := ansi.StringWidth(crumb)
		// A click on a crumb goes back to its page.
		node := bloom.Text(crumb).NoWrap().On(on.Click(func() tea.Cmd { return m.backTo(i + 1) }))
		parts = append(parts, bloom.Fixed(w, node).Collapsible(1), text(st.CrumbSep, st.PromptStyle))
	}
	parts = append(parts, bloom.Fill(m.in))
	if m.loading {
		// More commands are loading.
		parts = append(parts, text(" ", fill), bloom.Auto(m.spinner).Collapsible(2))
	}
	parts = append(parts, text(" ", fill))
	return bloom.Row(parts...)
}

// modeHints returns the modes listed on the edge of a [Sheet] or [Inline]. A
// click on a mode opens it.
func (m *Model) modeHints() bloom.Child {
	st := &m.drawn
	edge := lipgloss.NewStyle()
	if bg := st.Box.GetBorderTopBackground(); style.HasColor(bg) {
		edge = edge.Background(bg)
	}
	parts := make([]bloom.Child, 0, 2*len(m.modes)+1)
	parts = append(parts, bloom.Text(" ").Style(edge))
	for i, md := range m.modes {
		s := style.Onto(st.ModePrefix, edge).Render(md.prefix) + style.Onto(st.ModeName, edge).Render(" "+md.name)
		if i < len(m.modes)-1 {
			s += style.Onto(st.ModeName, edge).Render(st.ModeSep)
		} else {
			s += edge.Render(" ")
		}
		parts = append(parts, bloom.Auto(bloom.Text(s).NoWrap().On(on.Click(func() tea.Cmd { return m.switchMode(md.prefix) }))))
	}
	return bloom.Row(parts...)
}
