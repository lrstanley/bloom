// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. It lays out the explorer in its frame: the
// title and info, the filter's line while it shows, the rows in sight, the path
// of the value under the cursor, and the scrollbar.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	// The rows are drawn with the styles of this layout, which are built once
	// for it.
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	m.inks = inks{}
	m.frame = ctx.Frame
	st, k := m.drawn.shell(), m.keys.Get().shell()
	var around shell.Around
	if n := m.cursor(); n != nil && !m.noPath {
		around.Foot, around.FootLines = m.pathLine(n), 1
	}
	return m.sh.Layout(ctx, &st, &k, m.handlers(), around)
}

// Scrollbar returns the explorer's scrollbar, for placing somewhere other than
// where the explorer puts it. For example, it can go on the edge of a box that
// the program draws around the explorer. Use it with [Model.HideScrollbar]. ctx
// is the context of the layout the scrollbar is placed in.
func (m *Model) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	return m.sh.Scrollbar(ctx, m.styles.Beside(ctx).Rows.Scrollbar)
}

// pathLine returns the line under the rows: the path to n, whose parts go to the
// values n is in, and the keys that copy.
func (m *Model) pathLine(n *node) bloom.Child {
	var crumbs []nav.Crumb[string]
	if len(m.docs) > 1 {
		crumbs = append(crumbs, nav.Crumb[string]{Value: n.root().id(), Label: "doc " + strconv.Itoa(n.root().index+1) + " "})
	}
	for _, at := range n.path()[1:] {
		crumbs = append(crumbs, nav.Crumb[string]{Value: at.id(), Label: shown(at.step())})
	}
	if len(crumbs) == 0 {
		crumbs = append(crumbs, nav.Crumb[string]{Value: n.id(), Label: "."})
	}
	m.path.SetCrumbs(crumbs...)
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return m.pathCells(ctx.Width(), crumbs) })
}

// pathCells lays out the path's line in width cells. If they don't fit, the hints
// make way for the path, and then the label does. The path folds last.
func (m *Model) pathCells(width int, crumbs []nav.Crumb[string]) bloom.Child {
	st := &m.drawn
	pad := m.method.StringWidth(st.Rows.Lead) + st.Rows.Pad
	room := width - pad - st.Rows.Pad
	for i := range crumbs {
		room -= m.method.StringWidth(crumbs[i].Label)
	}
	const label, gap = "path ", 2

	var end []bloom.Child
	wide := 0
	add := func(s string, ls lipgloss.Style, click func() tea.Cmd) {
		c := bloom.Text(s).Style(ls).NoWrap()
		if click != nil {
			c = c.On(on.Click(click))
		}
		end = append(end, bloom.Fixed(m.method.StringWidth(s), c))
		wide += m.method.StringWidth(s)
	}
	copied := m.copied != "" && m.now().Before(m.copiedUntil)
	if copied {
		add("✓ copied "+m.copied, st.Copied, nil)
	} else {
		km := m.keys.Get()
		if km.CopyPath.Enabled() {
			add(km.CopyPath.HelpKey()+" path", st.PathHint, m.CopyPath)
		}
		if km.CopyValue.Enabled() {
			if wide > 0 {
				add(" · ", st.PathHint, nil)
			}
			add(km.CopyValue.HelpKey()+" value", st.PathHint, m.CopyValue)
		}
	}

	line := []bloom.Child{bloom.Fixed(pad, nil)}
	// What was copied shows even if the path has to fold for it.
	fits := room >= len(label)+gap+wide
	if fits || (!copied && room >= len(label)) {
		line = append(line, bloom.Fixed(len(label), bloom.Text(label).Style(st.PathLabel)))
	}
	line = append(line, bloom.Fill(m.path))
	if wide > 0 && (fits || copied) {
		line = append(append(line, bloom.Fixed(gap, nil)), end...)
	}
	return bloom.Row(append(line, bloom.Fixed(st.Rows.Pad, nil))...)
}

// inks are the token styles drawn onto the fills of the rows. They're made as
// rows need them, once per layout. Only the rows under the cursor and the pointer
// have fills of their own.
type inks struct {
	plain, cursor     Tokens
	hasPlain, hasCurs bool
}

// ink returns the token styles for row r.
func (m *Model) ink(r *collection.Row) *Tokens {
	switch {
	case r.Cursor && r.Focused:
		if !m.inks.hasCurs {
			m.inks.cursor, m.inks.hasCurs = m.drawn.CursorTokens.onto(r.Fill), true
		}
		return &m.inks.cursor
	case r.Cursor, r.Hovered:
		t := m.drawn.Tokens.onto(r.Fill)
		return &t
	}
	if !m.inks.hasPlain {
		m.inks.plain, m.inks.hasPlain = m.drawn.Tokens.onto(r.Fill), true
	}
	return &m.inks.plain
}

// content returns the content of the collection's row r: its indent, its arrow,
// and the value.
func (m *Model) content(r collection.Row) bloom.Child {
	at := rowOf(r.Source, r.Index)
	if at.of == nil {
		return nil
	}
	st := &m.drawn.Rows
	w := writer{ink: m.ink(&r), yaml: m.syntax == YAML}

	guide := st.GuideStyle
	arrow := st.BranchStyle
	if r.Cursor && r.Focused {
		guide, arrow = st.CursorBranchStyle, st.CursorBranchStyle
	}
	line := make([]bloom.Child, 0, 4)
	cell := func(s string, ls lipgloss.Style) {
		if n := m.method.StringWidth(s); n > 0 {
			line = append(line, bloom.Fixed(n, bloom.Text(s).Style(ls).NoWrap()))
		}
	}
	level := st.Guide.Pipe
	if level == "" {
		level = strings.Repeat(" ", m.method.StringWidth(st.Indent))
	}
	cell(strings.Repeat(level, r.Depth), style.Onto(guide, r.Fill))
	mark, wide := "", max(m.method.StringWidth(st.Expanded), m.method.StringWidth(st.Collapsed))
	switch {
	case at.closer || !r.Branch:
	case r.Expanded:
		mark = st.Expanded
	default:
		mark = st.Collapsed
	}
	if wide > 0 {
		cell(mark+strings.Repeat(" ", wide+1-m.method.StringWidth(mark)), style.Onto(arrow, r.Fill))
	}

	if at.closer {
		w.punct(closing(at.of.of.Kind))
		w.comma(at.of)
	} else {
		w.row(at.of, &r, m.found.text)
	}
	text := bloom.Text(w.b.String()).Truncate()
	if !r.Branch || at.closer {
		return bloom.Row(append(line, bloom.Fill(text))...)
	}
	// The count keeps its place, and the value gives way to it.
	count := "  " + countOf(at.of.of)
	return bloom.Row(append(
		line, bloom.Auto(text),
		bloom.Fixed(m.method.StringWidth(count), bloom.Text(count).Style(w.ink.Count).NoWrap()),
		bloom.Space(),
	)...)
}

// countOf says how many values are in n.
func countOf(n *Node) string {
	what := "item"
	if n.Kind == Object {
		what = "key"
	}
	if len(n.Children) != 1 {
		what += "s"
	}
	return strconv.Itoa(len(n.Children)) + " " + what
}
