// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"sort"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The least lines that the picker needs for what's beside the glyphs. With fewer, the
// preview goes first, then the tabs, and then the details.
const (
	linesForTabs    = 7
	linesForPreview = 12
	linesForDetails = 4

	previewLines = 3

	minName = 12 // the least cells of a name that are of use
)

// Layout implements [bloom.Child]. It lays out the search while it shows, the tabs,
// the glyphs in sight, and the details of the one under the cursor.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.drawn, m.frame = m.styles.In(ctx), ctx.Frame
	if method := ctx.WidthMethod(); method != m.method {
		m.method = method
		m.measure()
	}
	m.rows.Grid(m.grid())
	m.tabs.Select(m.set())

	h := ctx.Height() - m.drawn.Frame.GetVerticalFrameSize()
	if ctx.Height() <= 0 {
		h = linesForPreview // it's being measured, without a limit
	}
	var around shell.Around
	if len(m.sets) > 1 && !m.noTabs && h >= linesForTabs {
		around.Head, around.HeadLines = m.tabs, 1
	}
	if !m.noDetails && m.rows.Len() > 0 && h >= linesForDetails {
		switch {
		case m.drawn.Preview && h >= linesForPreview:
			around.Foot, around.FootLines = bloom.Column(bloom.Fixed(1, nil), bloom.Fixed(previewLines, m.details(ctx.Theme()))), previewLines+1
		default:
			around.Foot, around.FootLines = m.oneLine(ctx.Theme()), 1
		}
	}
	rows := m.drawn.rows()
	st, k := m.drawn.shell(&rows), m.keys.Get().shell()
	return m.sh.Layout(ctx, &st, &k, m.handlers(), around)
}

// ink is how a glyph in the grid is drawn.
type ink uint8

const (
	inkGlyph ink = iota
	inkFound
	inkDim
	inkStandIn
	inkCursor
	inkCursorBlurred
)

// line draws a line of glyphs, each width cells wide. Those next to each other that
// look the same are one run of text, because there can be thousands on screen.
func (m *Model) line(rows []collection.Row, width int) bloom.Child {
	if m.drawn.Names {
		return m.names(rows, width)
	}
	st := &m.drawn
	var out, run strings.Builder
	was, over := inkGlyph, false
	flush := func() {
		if run.Len() > 0 {
			out.WriteString(m.inkOf(was, over).Render(run.String()))
			run.Reset()
		}
	}
	for i := range rows {
		it := &m.src.all[m.src.shown[rows[i].Index]]
		face, stand, w := it.face(st, m.method)
		is, hovered := m.inkFor(&rows[i], it, stand)
		if is != was || hovered != over {
			flush()
			was, over = is, hovered
		}
		pad(&run, face, w, width)
	}
	flush()
	return bloom.Text(out.String()).NoWrap()
}

// names draws a line of glyphs with the name beside each.
func (m *Model) names(rows []collection.Row, width int) bloom.Child {
	st := &m.drawn
	var out strings.Builder
	for i := range rows {
		r := &rows[i]
		it := &m.src.all[m.src.shown[r.Index]]
		face, stand, w := it.face(st, m.method)
		is, hovered := m.inkFor(r, it, stand)
		ink := m.inkOf(is, hovered)
		name, letters := st.Name, st.Letters
		switch {
		case r.Cursor:
			name, letters = ink, ink.Underline(true)
		case !it.hit:
			name = st.Dim
		case hovered:
			name, letters = style.Onto(name, st.Hover), style.Onto(letters, st.Hover)
		}
		var cell strings.Builder
		lead := min(m.cellWidth(), width)
		pad(&cell, face, w, lead)
		room := width - max(lead, 1+w)
		full := it.plain.Name
		text := fit.Clip(full, max(room, 0), "…", m.method)
		var pos []int
		if it.hit {
			pos = m.query.letters(it.plain)
			// Only the letters that weren't cut off.
			kept := len(strings.TrimSuffix(text, "…"))
			if text == full {
				kept = len(full)
			}
			pos = pos[:sort.SearchInts(pos, kept)]
		}
		if i > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(ink.Render(cell.String()))
		out.WriteString(collection.Highlight(text, pos, name, letters))
		if space := room - m.method.StringWidth(text); space > 0 {
			out.WriteString(name.Render(strings.Repeat(" ", space)))
		}
	}
	return bloom.Text(out.String()).NoWrap()
}

// inkFor returns how to draw it, the glyph of row r, and whether it shows that the
// pointer is over it. stand is set if what shows stands in for it.
func (m *Model) inkFor(r *collection.Row, it *item, stand bool) (is ink, over bool) {
	switch {
	case r.Cursor && r.Focused:
		return inkCursor, false
	case r.Cursor:
		return inkCursorBlurred, false
	case !it.hit:
		return inkDim, false
	case stand:
		is = inkStandIn
	case m.query.text != "":
		is = inkFound
	}
	return is, r.Hovered
}

// inkOf returns the style of is, on the fill of the glyph under the pointer if over is
// set.
func (m *Model) inkOf(is ink, over bool) lipgloss.Style {
	st := &m.drawn
	s := [...]lipgloss.Style{st.Glyph, st.Found, st.Dim, st.StandIn, st.Cursor, st.CursorBlurred}[is]
	if over {
		return style.Onto(s, st.Hover)
	}
	return s
}

// pad writes face, which takes w cells, with the space around it to b, width cells in
// all.
func pad(b *strings.Builder, face string, w, width int) {
	b.WriteByte(' ')
	b.WriteString(face)
	for range width - 1 - w {
		b.WriteByte(' ')
	}
}

// shown returns the glyph that the details are about: the one under the pointer while
// the pointer moves, and otherwise the one under the cursor.
func (m *Model) shown() *item {
	if m.pointing {
		if r, ok := m.rows.Hovered(); ok {
			if it := &m.src.all[m.src.shown[r.Index]]; it.glyph != nil {
				return it
			}
		}
	}
	return m.at()
}

// details returns a preview of a glyph, with what there is to know about it.
func (m *Model) details(sc style.Scope) bloom.Child {
	it, st := m.shown(), &m.drawn
	if it == nil {
		return m.nothing()
	}
	face, stand, fw := it.face(st, m.method)
	ink := st.PreviewBox.GetBorderTopForeground()
	fs := lipgloss.NewStyle().Foreground(ink).Bold(true)
	if stand {
		fs = st.StandIn
	}
	w := m.cellWidth() + st.PreviewBox.GetHorizontalFrameSize()
	var padded strings.Builder
	pad(&padded, face, fw, m.cellWidth())
	box := bloom.Box(st.PreviewBox, bloom.Text(padded.String()).Style(fs).NoWrap())
	return bloom.Row(
		bloom.Fixed(w, box),
		bloom.Fill(bloom.Column(
			bloom.Fixed(1, m.name(it)),
			bloom.Fixed(1, m.facts(it, true)),
			bloom.Fixed(1, m.actions(sc, it)),
		)),
	).Gap(1)
}

// oneLine returns the details of a glyph on one line. If they don't fit, there's only
// the name.
func (m *Model) oneLine(sc style.Scope) bloom.Child {
	it := m.shown()
	if it == nil {
		return m.nothing()
	}
	end := m.facts(it, false)
	if m.said(it) {
		end = bloom.Text(m.drawn.Copied).Style(m.drawn.Done).NoWrap()
	}
	face, _, _ := it.face(&m.drawn, m.method)
	// The glyph is in the grid as well, but there it can be far from its name.
	return bloom.Row(
		bloom.Fixed(1, nil),
		bloom.Auto(bloom.Text(face).Style(m.drawn.FullName).NoWrap()),
		bloom.Fill(m.name(it)).Min(minName),
		bloom.Auto(end).Min(fit.Size(sc, 0, 1, end).W).Collapsible(1),
	).Gap(1)
}

// nothing says that the search matches nothing. The glyphs are all still there, so
// nothing else does.
func (m *Model) nothing() bloom.Child {
	if m.query.text == "" {
		return nil
	}
	st := &m.drawn
	return bloom.Text(st.Empty.Render(m.sh.NoMatch+" ") + st.Query.Render(m.query.text)).Truncate()
}

func (m *Model) name(it *item) bloom.Child {
	st := &m.drawn
	return bloom.Text(collection.Highlight(it.glyph.Name, m.query.letters(it.plain), st.FullName, st.FullNameLetters)).
		Truncate().Tooltip(it.glyph.Name)
}

// facts returns the code points of it, its bytes if all is set, and its width.
func (m *Model) facts(it *item, all bool) bloom.Child {
	st, g := &m.drawn, it.glyph
	text := g.CodePoints()
	if all {
		text += st.Dot + g.Bytes()
	}
	cells, ws := strconv.Itoa(it.width)+" cells", st.Fits
	if it.width == 1 {
		cells = "1 cell"
	}
	if it.odd {
		ws = st.Wide
	}
	return bloom.Row(
		bloom.Auto(bloom.Text(text).Style(st.Detail).Truncate().Tooltip(text)),
		fit.Sep(st.Dot, st.Detail, m.method),
		fit.Sep(cells, ws, m.method),
	)
}

// said reports whether the details say that it was copied.
func (m *Model) said(it *item) bool { return m.copied == it.key && m.now().Before(m.copiedUntil) }

// actions returns what can be done with it, which a click does too. What doesn't fit
// is left out, but for what enter does.
func (m *Model) actions(sc style.Scope, it *item) bloom.Child {
	st := &m.drawn
	hint := func(b key.Binding, run func() tea.Cmd) bloom.Child {
		return st.Actions.Hint(b, feedback.Allowed, "").HoverStyle(st.ActionHover).On(on.Click(run))
	}
	if it != m.at() {
		b := m.sh.RowKeys().Activate
		if !it.hit || !b.Enabled() || m.double {
			return nil
		}
		return st.Actions.Hint(key.New("", b.Label, "click"), feedback.Allowed, "")
	}
	var cells []bloom.Child
	add := func(c bloom.Child) {
		if len(cells) > 0 {
			c = bloom.Row(fit.Sep(st.Dot, st.Detail, m.method), bloom.Auto(c))
		}
		cells = append(cells, c)
	}
	if b := m.sh.RowKeys().Activate; b.Enabled() {
		add(hint(b, m.rows.Activate))
	}
	switch b := m.keys.Get().Copy; {
	case m.said(it):
		add(bloom.Text(st.Copied).Style(st.Done).NoWrap())
	case b.Enabled():
		add(hint(b, m.Copy))
	}
	if b := m.keys.Get().Tone; b.Enabled() && it.plain.Toned != nil {
		add(hint(b, m.NextTone))
	}
	for i, c := range cells {
		if cells[i] = bloom.Auto(c); i > 0 {
			cells[i] = bloom.Auto(c).Min(fit.Size(sc, 0, 1, c).W).Collapsible(1)
		}
	}
	return bloom.Row(cells...)
}
