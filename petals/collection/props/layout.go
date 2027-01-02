// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/plural"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// gutter is how many cells are before a label: the lead, the mark and a space.
	gutter = 3
	// leastControl is how many cells the column of controls needs. With fewer, each control
	// goes at the right edge, or under its label.
	leastControl = 14
	// wantedControl is how many of them it gets before the labels are wider than two fifths.
	wantedControl = 20
	// splitFrom is the width from which the categories go beside the settings.
	splitFrom = 64
	// footerFrom is the height from which there's a footer, and roomyFrom the one from which
	// it has all its lines, and there's a blank line under the search.
	footerFrom, roomyFrom = 11, 18
	// aboutFrom is how many cells a description needs under a label, and cardFrom how many
	// a box needs.
	aboutFrom, cardFrom = 16, 24
)

// Layout implements [bloom.Child]. The inspector fills the space it's given. It lays out
// only the settings in sight.
//
// Layout doesn't change the inspector. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	if method := ctx.WidthMethod(); method != m.method {
		m.method = method
		m.measure()
	}
	if m.rowKeys.Sync() {
		m.applyKeys()
	}
	frame := st.Frame
	if m.boxed {
		state := style.Idle
		if drawfocus.Shown(ctx, m.Focused(), m.focus) {
			state = style.Focus
		}
		frame = ctx.Theme().Frame(style.Neutral, state)
	} else if drawfocus.Shown(ctx, m.Focused(), m.focus) {
		frame = st.FrameFocused
	}
	edged := frame.GetBorderTopSize() > 0
	w := ctx.Width() - frame.GetHorizontalFrameSize()
	h := ctx.Height() - frame.GetVerticalFrameSize()

	var parts []bloom.Child
	if top := m.toolbar(st, w, !edged); top != nil {
		parts = append(parts, bloom.Fixed(1, top))
		if m.look != Grid && h >= roomyFrom {
			parts = append(parts, bloom.Fixed(1, nil))
		}
	}
	var body bloom.Child = m.list
	if len(m.entries) == 0 {
		body = m.nothing(st)
	}
	split := m.arrange == Split && w >= splitFrom
	switch {
	case split:
		side := m.sideWidth(st, w)
		body = bloom.Row(
			bloom.Fixed(side, m.pages),
			bloom.Fixed(1, bloom.Rule(lipgloss.Border{Left: st.PageLine}).Vertical().Style(st.PageLineStyle)),
			bloom.Fill(body),
		)
	case m.arrange.paged():
		parts = append(parts, bloom.Auto(m.tabs))
	}
	parts = append(parts, bloom.Fill(body))
	if st.FooterLines > 0 && !m.noFooter && h >= footerFrom {
		lines := 0
		if m.described {
			lines = st.FooterLines
		}
		if h < roomyFrom {
			lines = min(lines, 1)
		}
		parts = append(parts, bloom.Fixed(lines+2, m.footer(st, w, lines)))
	}

	node := bloom.Box(frame, bloom.Column(parts...)).ID(m.id)
	if edged && m.title != "" {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.title+" ").Style(style.Onto(st.Title, edge)).Truncate())
	}
	// With the model's focus, the Root routes keys to the node only while it has the
	// focus. With its own, the inspector takes keys only while it's focused.
	switch {
	case m.focus != nil:
		node = node.Keys(m.handlers(split)...).Focusable()
	case m.focused:
		node = node.Keys(m.handlers(split)...)
	default:
		node = node.On(on.Down(m.Focus))
	}
	return node
}

// toolbar is the line above the settings: the title if it isn't on the box, the search, and
// how many settings are set.
func (m *Model) toolbar(st *Styles, w int, titled bool) bloom.Child {
	var parts []bloom.Child
	pad := 1
	if m.look == Grid {
		pad = 0
	}
	if titled && m.title != "" {
		parts = append(parts, bloom.Auto(bloom.Text(m.title).Style(st.Title).NoWrap()))
	}
	info, infoW := m.info(st, w)
	if m.searchable {
		parts = append(parts, bloom.Fill(m.search).On(on.Down(m.OpenSearch)))
	}
	if info == nil && len(parts) == 0 {
		return nil
	}
	if !m.searchable {
		parts = append(parts, bloom.Fill(nil))
	}
	if info != nil {
		// The search keeps its width while there's a shorter note in place of the count.
		left := max(m.method.StringWidth(m.count(st, w))-infoW, 0)
		parts = append(parts, bloom.Fixed(left+infoW, bloom.Row(bloom.Fixed(left, nil), bloom.Fixed(infoW, info))))
	}
	return bloom.Row(bloom.Fixed(pad, nil), bloom.Fill(bloom.Row(parts...).Gap(2)), bloom.Fixed(pad, nil))
}

// info is what's at the end of the line above the settings, and its width.
func (m *Model) info(st *Styles, w int) (what bloom.Child, width int) {
	show := func(s string, sty lipgloss.Style) (bloom.TextNode, int) {
		n := min(m.method.StringWidth(s), max(w/2, 1))
		return bloom.Text(s).Style(sty).Truncate(), n
	}
	tone := func(t style.Tone) lipgloss.Style {
		if int(t) < len(st.Notes) {
			return st.Notes[t]
		}
		return st.Info
	}
	switch {
	case m.why != nil:
		s := st.Invalid + " " + m.why.Error()
		if len(m.failed) > 0 {
			if b := m.keys.Get().Retry; b.Enabled() {
				s += " · " + b.HelpKey() + " retry"
			}
		}
		node, n := show(s, tone(style.Danger))
		return node.Tooltip(m.why.Error()).On(on.Click(m.Retry)), n
	case m.busy && m.now().Sub(m.since) >= savingAfter:
		node, n := show("saving…", st.Info)
		return node, n
	case m.now().Before(m.note.until):
		s := m.note.text
		if m.note.tone == style.Success {
			s = "✓ " + s
		}
		node, n := show(s, tone(m.note.tone))
		return node, n
	}
	s, sty := m.count(st, w), st.Info
	if s == "" {
		return nil, 0
	}
	if !m.only && countSet(m.rows) == 0 {
		return show(s, sty)
	}
	if m.only {
		sty = st.InfoOn
	}
	node, n := show(s, sty)
	tip := "Show only what's modified"
	if m.only {
		tip = "Show every setting"
	}
	return node.HoverStyle(style.Onto(st.InfoHover, sty)).Tooltip(tip).
		On(on.Click(func() tea.Cmd { m.OnlyModified(!m.only); return nil })), n
}

// count says how many settings are set, or how many there are if none is.
func (m *Model) count(st *Styles, w int) string {
	set := countSet(m.rows)
	if set == 0 && !m.only {
		if w < 48 {
			return ""
		}
		return plural.Of(len(m.rows), "setting")
	}
	s := st.Modified + " " + strconv.Itoa(set)
	if w >= 40 {
		s += " modified"
	}
	if m.only {
		s += " ×"
	}
	return s
}

// nothing says that there are no settings to show.
func (m *Model) nothing(st *Styles) bloom.Child {
	if m.empty != nil {
		return m.empty(m.query)
	}
	s := "No settings"
	clearing := m.keys.Get().ClearSearch.HelpKey()
	switch {
	case m.query != "":
		s = "Nothing matches “" + m.query + "”"
	case m.only:
		s = "Nothing is modified"
	default:
		clearing = ""
	}
	lines := []bloom.Child{bloom.Auto(bloom.Text(s).Style(st.Empty))}
	if clearing != "" {
		lines = append(lines, bloom.Auto(bloom.Text(clearing+" shows every setting").Style(st.FooterKey)))
	}
	return bloom.Row(bloom.Fixed(gutter, nil), bloom.Fill(bloom.Column(lines...)))
}

// sideWidth returns how wide the list of categories is.
func (m *Model) sideWidth(st *Styles, w int) int {
	n := 0
	for _, s := range m.shownPages() {
		t := m.method.StringWidth(titleOf(s))
		if s != nil && s.icon != "" {
			t += m.method.StringWidth(s.icon) + 1
		}
		n = max(n, t)
	}
	n += 2*st.Pages.Pad + m.method.StringWidth(st.Pages.Lead) + 5 // with room for a count
	return min(max(n, 16), w/3)
}

// renderPage draws a category in the list of them.
func (m *Model) renderPage(r collection.Row) bloom.Child {
	pages := m.shownPages()
	if r.Index >= len(pages) {
		return nil
	}
	s := pages[r.Index]
	st := m.styles.Get()
	ink := r.Ink.Text
	note := m.pageNote(s)
	if m.query != "" && note == "" {
		ink = r.Ink.Disabled
	}
	title := titleOf(s)
	if s != nil && s.icon != "" {
		title = s.icon + " " + title
	}
	cells := []bloom.Child{bloom.Fill(bloom.Text(title).Style(ink).Truncate())}
	if note != "" {
		sty := style.Onto(st.PageCount, r.Fill)
		if m.query != "" || r.Fill.GetReverse() {
			sty = r.Ink.Muted
		}
		cells = append(cells, bloom.Fixed(1, nil), bloom.Auto(bloom.Text(note).Style(sty).NoWrap()))
	}
	return bloom.Row(cells...)
}

// footer describes what's under the cursor.
func (m *Model) footer(st *Styles, w, lines int) bloom.Child {
	rule := bloom.Fixed(1, bloom.Rule(lipgloss.Border{Top: "─"}).Style(st.FooterRule))
	pad := func(c bloom.Child) bloom.Child {
		return bloom.Row(bloom.Fixed(1, nil), bloom.Fill(c), bloom.Fixed(1, nil))
	}
	e := m.at()
	if e == nil {
		return bloom.Column(rule)
	}
	var title, name, help, side string
	if r := e.row; e.kind == settingEntry {
		title, help = r.label, r.help
		if m.showKeys {
			name = r.key
		}
		switch {
		case r.why != "":
			side = st.Lock + " " + r.why
		case r.source != "":
			side = st.Overridden + " set by " + r.source + " for now"
		case r.c.HasValue():
			side = "default " + r.text(r.def)
		}
	} else {
		title, help, side = e.sec.title, e.sec.help, plural.Of(len(e.sec.rows), "setting")
	}
	// Where there's no room for it all, the key goes first.
	side = fit.Clip(side, max(w/2, 1), "…", m.method)
	room := w - 2 - m.method.StringWidth(title) - m.method.StringWidth(side) - 2
	head := []bloom.Child{bloom.Auto(bloom.Text(title).Style(st.FooterTitle).Truncate())}
	if name != "" && m.method.StringWidth(name) < room {
		head = append(head, bloom.Auto(bloom.Text(name).Style(st.FooterKey).NoWrap()))
	}
	head = append(head, bloom.Fill(nil))
	if side != "" && room >= 0 {
		head = append(head, bloom.Auto(bloom.Text(side).Style(st.FooterText).NoWrap()))
	}
	return bloom.Column(
		rule,
		bloom.Fixed(1, pad(bloom.Row(head...).Gap(1))),
		bloom.Fixed(lines, pad(fit.Lines(help, st.FooterText, max(lines, 1)))),
	)
}

// render draws a row of the list.
func (m *Model) render(r collection.Row) bloom.Child {
	if r.Index >= len(m.entries) {
		return nil
	}
	i := r.Index
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		st, e := m.styles.Ref(ctx), &m.entries[i]
		d := drawing{m: m, ctx: ctx, st: st, e: e, w: ctx.Width(), cursor: r.Cursor, focused: r.Focused, hovered: r.Hovered}
		var node bloom.Child
		gap := 0
		switch e.kind {
		case headerEntry:
			node = d.header()
			if prev := i - 1; i > 0 && (m.entries[prev].kind != headerEntry || m.look == Cards) {
				gap = st.GroupGap
			}
		case headingEntry:
			node = d.heading()
			if i > 0 && m.entries[i-1].kind != headerEntry {
				gap = st.GroupGap
			}
		case settingEntry:
			node = d.setting()
			if !e.first || m.arrange == Flat && i > 0 && m.look != Cards {
				gap = st.Gap
			}
		}
		if gap > 0 {
			node = bloom.Column(bloom.Fixed(gap, nil), bloom.Auto(node))
		}
		// With a width of its own, the list doesn't measure the row in a narrower space too.
		return bloom.Row(bloom.Fixed(ctx.Width(), node))
	})
}

// drawing draws a row of the list.
type drawing struct {
	m                        *Model
	ctx                      bloom.Context
	st                       *Styles
	e                        *entry
	w                        int
	cursor, focused, hovered bool

	fill lipgloss.Style
	text *Text
}

// paint finds the row's fill and the styles of what's on it.
func (d *drawing) paint(rest lipgloss.Style) {
	st := d.st
	text := &st.Text
	d.fill = rest
	switch {
	case d.cursor && d.focused:
		d.fill, text = st.Cursor, &st.CursorText
		if d.hovered {
			d.fill = st.CursorHover
		}
	case d.cursor:
		d.fill = st.CursorBlurred
	case d.hovered:
		d.fill = st.Hover
	}
	d.text = text
	if d.cursor || d.hovered || d.e.kind == headerEntry {
		onto := text.onto(d.fill)
		d.text = &onto
	}
}

// lead returns the cell at the left edge of the row.
func (d *drawing) lead() bloom.Child {
	n := max(d.m.method.StringWidth(d.st.Lead), 1)
	if !d.cursor || d.st.Lead == "" {
		return bloom.Fixed(n, nil)
	}
	sty := d.st.LeadBlurred
	if d.focused {
		sty = d.st.LeadStyle
	}
	if !d.fill.GetReverse() {
		sty = style.Onto(sty, d.fill)
	}
	sty = lipgloss.NewStyle().Foreground(sty.GetForeground()).Background(sty.GetBackground())
	return bloom.Fixed(n, bloom.Box(lipgloss.NewStyle(), lead{d.st.Lead, sty, n}).Opaque())
}

// lead draws a glyph that's w cells wide on each line of the space it's given. It asks for
// no height of its own.
type lead struct {
	glyph string
	style lipgloss.Style
	w     int
}

// Measure implements [bloom.Measurer].
func (l lead) Measure(bloom.Size) bloom.Size { return bloom.Size{W: l.w} }

// Layout implements [bloom.Child].
func (l lead) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Height() <= 0 {
		return nil
	}
	return bloom.Text(strings.TrimSuffix(strings.Repeat(l.glyph+"\n", ctx.Height()), "\n")).Style(l.style).NoWrap()
}

// header draws the row of a category.
func (d *drawing) header() bloom.Child {
	m, st, s := d.m, d.st, d.e.sec
	d.paint(st.Header)
	arrow := st.Folded
	if !s.closed || m.filtered() {
		arrow = st.Unfolded
	}
	ink := style.Onto(st.HeaderText, d.fill)
	title := s.title
	if s.icon != "" {
		title = s.icon + " " + title
	}
	cells := []bloom.Child{
		d.lead(),
		bloom.Auto(bloom.Text(arrow + " ").Style(style.Onto(st.FoldStyle, d.fill)).NoWrap()),
		bloom.Auto(bloom.Text(title).Style(ink).Truncate()),
	}
	count, sty := "", style.Onto(st.Count, d.fill)
	n := s.set()
	switch {
	case m.query != "":
		count, sty = strconv.Itoa(m.hits[s])+" found", d.text.Help
	case n > 0 && d.w < 40:
		count = strconv.Itoa(n)
	case n > 0:
		count = strconv.Itoa(n) + " modified"
	}
	if d.fill.GetReverse() {
		sty = d.text.Help
	}
	if count != "" {
		cells = append(cells, bloom.Fixed(2, nil), bloom.Auto(bloom.Text(count).Style(sty).NoWrap()))
	}
	cells = append(cells, bloom.Fill(nil))
	if n > 0 && (d.cursor && d.focused || d.hovered) {
		cells = append(cells, bloom.Auto(d.reset(st.Reset+" reset all", "Reset all of "+s.title,
			func() tea.Cmd { return m.reset(s.rows, s.title) })), bloom.Fixed(1, nil))
	}
	return bloom.Box(d.fill, bloom.Row(cells...)).On(on.Click(func() tea.Cmd {
		cmd := m.pressed(s.key)
		if !m.filtered() {
			s.closed = !s.closed
			m.refresh()
		}
		return cmd
	}))
}

// pressed moves the cursor to the row with the given key, and the keys to the rows.
func (m *Model) pressed(key string) tea.Cmd {
	cmd := m.setPart(rowsPart)
	if row, ok := m.list.Cursor(); !ok || row.Key != key {
		m.list.SetCursor(key)
		cmd = tea.Batch(cmd, m.moved())
	}
	return cmd
}

// heading draws the title of a group.
func (d *drawing) heading() bloom.Child {
	title := bloom.Auto(bloom.Text(d.e.text).Style(style.Onto(d.st.Heading, d.head())).Truncate())
	cells := []bloom.Child{bloom.Fixed(gutter, nil), title}
	if d.st.Look == Cards {
		cells[0] = bloom.Fixed(2, nil)
	}
	if d.st.Rule != "" && d.w > d.m.method.StringWidth(d.e.text)+gutter+2 {
		rule := bloom.Rule(lipgloss.Border{Top: d.st.Rule}).Style(d.st.RuleStyle)
		cells = append(cells, bloom.Fixed(1, nil), bloom.Fill(rule), bloom.Fixed(1, nil))
	}
	return bloom.Box(d.head(), bloom.Row(cells...))
}

// head returns the fill of a heading. In a grid it has that of a category, unless it's in
// one that has a row of its own.
func (d *drawing) head() lipgloss.Style {
	if d.st.Look == Grid && d.m.arrange != Sections {
		return d.st.Header
	}
	return lipgloss.NewStyle()
}

// setting draws a setting, with its control.
func (d *drawing) setting() bloom.Child {
	m, st, r := d.m, d.st, d.e.row
	d.paint(lipgloss.NewStyle())
	sc := d.ctx.Theme()
	lit := d.cursor && d.focused
	if lit && !d.fill.GetReverse() {
		sc = sc.On(style.SelectedRow)
	}
	card := lipgloss.NewStyle()
	boxed := st.Look == Cards && d.w >= cardFrom
	if boxed {
		card = d.card()
		d.w -= card.GetHorizontalFrameSize()
	}
	var body bloom.SlotNode
	switch st.Look {
	case Lines:
		body = d.oneLine(sc)
	case Grid:
		body = d.gridLine(sc)
	case Detailed, Cards:
		body = d.detailed(sc)
	}
	fill := d.fill
	if fill.GetReverse() {
		fill = lipgloss.NewStyle() // only the label has it
	}
	rows := []bloom.Child{body}
	if r.err != nil {
		rows = append(rows, bloom.Auto(bloom.Row(
			bloom.Fixed(gutter, nil),
			bloom.Fill(bloom.Text(st.Invalid+" "+r.err.Error()).Style(style.Onto(st.Text.Failed, fill))),
			bloom.Fixed(1, nil),
		)))
	}
	node := bloom.Box(fill, bloom.Column(rows...)).Theme(sc).ID(m.id.Sub(r.key))
	if boxed {
		return bloom.Box(card, node)
	}
	return node
}

// card returns the part of the box around a group that's around this setting. Under each
// but the last is a line to the next.
func (d *drawing) card() lipgloss.Style {
	b := d.st.Card
	if !d.e.last {
		b.BottomLeft, b.BottomRight = b.MiddleLeft, b.MiddleRight
	}
	return lipgloss.NewStyle().Border(b, d.e.first, true, true, true).
		BorderForeground(d.st.CardStyle.GetForeground()).BorderBackground(d.st.CardStyle.GetBackground())
}

// mark is what's before the label.
func (d *drawing) mark() bloom.Child {
	m, st, r := d.m, d.st, d.e.row
	glyph, tip := "", ""
	switch {
	case r.failed:
		return bloom.Text(st.Failed).Style(d.text.Failed).NoWrap().HoverStyle(d.text.ResetHover).
			Tooltip("This isn't saved. Click to try again.").On(on.Click(m.Retry))
	case r.source != "":
		return bloom.Text(st.Overridden).Style(d.text.Overridden).NoWrap().Tooltip("Set by " + r.source + " for now")
	case r.set && r.differs():
		glyph, tip = st.Modified, "Modified. Click to reset to "+r.text(r.def)+"."
	case r.set:
		glyph, tip = st.Same, "Set to its default. Click to unset."
	}
	if glyph == "" || r.disabled() {
		return nil
	}
	return bloom.Text(glyph).Style(d.text.Modified).NoWrap().HoverStyle(d.text.ResetHover).Tooltip(tip).
		On(on.Click(func() tea.Cmd { return m.resetRow(r) }))
}

func (m *Model) resetRow(r *Row) tea.Cmd {
	cmd := m.pressed(r.key)
	return tea.Batch(cmd, m.reset([]*Row{r}, ""))
}

// reset is a button that resets something.
func (d *drawing) reset(text, tip string, fn func() tea.Cmd) bloom.TextNode {
	return bloom.Text(text).Style(d.text.Reset).HoverStyle(d.text.ResetHover).NoWrap().Tooltip(tip).On(on.Click(fn))
}

// resetButton returns the button that resets the setting, which takes w cells at most. It's
// nil if it isn't set.
func (d *drawing) resetButton(w int) (button bloom.Child, width int) {
	m, st, r := d.m, d.st, d.e.row
	if !r.set || r.disabled() || w <= 0 {
		return nil, 0
	}
	text := st.Reset
	if def := st.Reset + " " + fit.Clip(r.text(r.def), maxDefault, "…", m.method); d.m.method.StringWidth(def) <= w {
		text = def
	}
	return d.reset(text, "Reset to "+r.text(r.def), func() tea.Cmd { return m.resetRow(r) }), d.m.method.StringWidth(text)
}

// label is the setting's label, with its tag, in w cells. Where that's too few, the title of
// the category before it is cut first.
func (d *drawing) label(w int) bloom.TextNode {
	r := d.e.row
	sty := d.text.Label
	if r.disabled() {
		sty = d.text.Disabled
	}
	s := match.Highlight(r.label, d.e.hits, sty, d.text.Match)
	plain := r.label
	if sec := r.sec.root(); d.m.arrange == Flat && sec != nil {
		title := sec.title
		if room := w - d.labelWidth() - d.m.method.StringWidth(between); d.m.method.StringWidth(title) > room {
			title = fit.Clip(title, max(room, 0), "…", d.m.method)
		}
		if title == sec.title || d.m.method.StringWidth(title) > 3 {
			s = d.text.Category.Render(title+between) + s
		}
		plain = sec.title + between + plain
	}
	if r.tag != "" {
		s += d.text.Label.Render(" ") + d.text.Tag.Render(r.tag)
	}
	return bloom.Text(s).Truncate().Tooltip(r.tip(plain))
}

// labelIn is the label where [Model.Align] has it, in a column of w cells.
func (d *drawing) labelIn(w int) bloom.Child {
	label := d.label(w)
	if d.m.labels == lipgloss.Left {
		return label
	}
	used := d.labelWidth()
	if sec := d.e.row.sec.root(); d.m.arrange == Flat && sec != nil {
		used += d.m.method.StringWidth(sec.title + between)
	}
	return bloom.Row(bloom.Fixed(spare(w, used, d.m.labels), nil), bloom.Fill(label))
}

// spare returns how many of w cells are before something that takes used of them, at pos.
func spare(w, used int, pos lipgloss.Position) int {
	return int(float64(max(w-used, 0)) * min(max(float64(pos), 0), 1))
}

// labelWidth is the width of the label with its tag, without its category.
func (d *drawing) labelWidth() int {
	r := d.e.row
	w := d.m.method.StringWidth(r.label)
	if r.tag != "" {
		w += 1 + d.m.method.StringWidth(r.tag)
	}
	return w
}

// tip returns the tooltip of a locked setting's label, or nothing for the default one.
func (r *Row) tip(label string) string {
	if r.why != "" {
		return label + " is " + r.why
	}
	return ""
}

// under fills a part of the row in reverse video, which the rest of it isn't.
func (d *drawing) under(c bloom.Child) bloom.Child {
	if !d.fill.GetReverse() {
		return c
	}
	return bloom.Box(d.fill, c)
}

// size returns the size of the control in a row with room for w cells. If all is set, the
// control gets all of them if it takes as many as there are.
//
// Each row then has a fixed size. Otherwise the layout finds it by laying the control out
// several times.
func (d *drawing) size(sc style.Scope, w int, all bool) bloom.Size {
	w = max(w, 1)
	greedy := d.greedy()
	if greedy && !all {
		w = min(w, d.wide())
	}
	s := fit.SizeOn(d.ctx, sc, w, 0, d.e.row.c.Child)
	if greedy {
		s.W = w
	}
	return bloom.Size{W: s.W, H: max(s.H, 1)}
}

// control returns the slot of the control in a row, which is w cells wide.
func (d *drawing) control(w int) bloom.SlotNode {
	m, r := d.m, d.e.row
	return bloom.Fixed(w, r.c.Child).On(on.Down(func() tea.Cmd { return m.pressed(r.key) }))
}

// greedy reports whether the control takes all the width there is, as a text input and
// a slider do.
func (d *drawing) greedy() bool { return d.e.row.c.Fills }

// wide returns how wide such a control is.
func (d *drawing) wide() int {
	if d.e.row.width > 0 {
		return d.e.row.width
	}
	return d.st.ControlWidth
}

// oneLine is the [Lines] look.
func (d *drawing) oneLine(sc style.Scope) bloom.SlotNode {
	m, r := d.m, d.e.row
	labelW := m.sizes.label
	if m.arrange == Flat {
		labelW = m.sizes.flat
	}
	room := d.w - gutter - 1 // for all but the gutter and a space at the end
	labelW = min(labelW, max(room*2/5, room-2-wantedControl-2))
	room -= labelW + 2
	if room < leastControl || labelW < m.sizes.label && d.w < splitFrom {
		return d.detailed(sc)
	}

	head := []bloom.Child{d.lead(), bloom.Fixed(1, d.mark()), bloom.Fixed(1, nil), bloom.Fixed(labelW, d.labelIn(labelW))}
	if r.below {
		size := d.size(sc, d.w-gutter-2, true)
		return bloom.Fixed(1+size.H, bloom.Column(bloom.Fixed(1, d.under(bloom.Row(head...))), bloom.Fill(d.beneath(size.W))))
	}
	def := m.sizes.def + 2
	if room < d.st.ControlWidth+2+def {
		def = min(max(room-leastControl-1, 0), 1) // only the button
	}
	if left := room - d.st.ControlWidth - 2 - def - m.sizes.key - 2; m.showKeys && left >= 0 && def > 1 {
		key := bloom.Text(r.key).Style(d.text.Key).Truncate()
		head = append(head, bloom.Fixed(2, nil), bloom.Fixed(m.sizes.key, key))
		room -= m.sizes.key + 2
	}
	ctl := room
	if def > 0 {
		ctl -= def + 1
	}
	cells := []bloom.Child{bloom.Auto(d.under(bloom.Row(head...))), bloom.Fixed(2, nil)}
	if d.fill.GetReverse() {
		// The fill goes on up to the control.
		cells = []bloom.Child{bloom.Auto(d.under(bloom.Row(append(head, bloom.Fixed(1, nil))...))), bloom.Fixed(1, nil)}
	}
	size := d.size(sc, ctl, false)
	cells = append(cells, bloom.Fixed(spare(ctl, size.W, m.controls), nil), d.control(size.W), bloom.Fill(nil))
	cells = append(cells, d.tail(def)...)
	return bloom.Fixed(size.H, bloom.Row(cells...))
}

// tail is the button that resets the setting, at the end of the row, in w cells.
func (d *drawing) tail(w int) []bloom.Child {
	if d.fill.GetReverse() {
		d.text = &d.st.Text
	}
	btn, n := d.resetButton(w)
	if btn == nil {
		return []bloom.Child{bloom.Fixed(1, nil)}
	}
	// The glyphs line up.
	return []bloom.Child{bloom.Fixed(n, btn), bloom.Fixed(max(w-n, 0)+1, nil)}
}

// gridLine is the [Grid] look.
func (d *drawing) gridLine(sc style.Scope) bloom.SlotNode {
	labelW := d.m.sizes.label
	if d.m.arrange == Flat {
		labelW = d.m.sizes.flat
	}
	cut := labelW+gutter >= d.w/2
	labelW = min(labelW+gutter+1, d.w/2)
	head := bloom.Row(d.lead(), bloom.Fixed(1, d.mark()), bloom.Fixed(1, nil), bloom.Fill(d.labelIn(labelW-gutter-1)), bloom.Fixed(1, nil))
	room := max(d.w-labelW-5, 1) // without the line, and the button at the end
	if room < leastControl || cut && d.w < splitFrom {
		return d.detailed(sc)
	}
	cols := lipgloss.NewStyle().Border(lipgloss.Border{Left: d.st.Column}, false, false, false, true).
		BorderForeground(d.st.ColumnStyle.GetForeground())
	size := d.size(sc, room, true)
	value := append([]bloom.Child{bloom.Fixed(1+spare(room, size.W, d.m.controls), nil), d.control(size.W), bloom.Fill(nil)}, d.tail(1)...)
	return bloom.Fixed(size.H, bloom.Row(bloom.Fixed(labelW, d.under(head)), bloom.Fill(bloom.Box(cols, bloom.Row(value...)))))
}

// detailed is the [Detailed] look, and what's in the boxes of [Cards]. It's also [Lines]
// and [Grid] where there's no room for a column of controls, without the descriptions.
func (d *drawing) detailed(sc style.Scope) bloom.SlotNode {
	r := d.e.row
	room := max(d.w-gutter-2, 1)
	space := room
	if beside := min(room-2-d.labelWidth(), room*3/5); d.greedy() && !r.below && beside >= leastControl {
		space = beside // it gets narrower rather than going under the label
	}
	size := d.size(sc, space, r.below)
	w, h := size.W, size.H
	under := r.below || w > room*3/5 || w+2+d.labelWidth() > room

	labelW := room
	if !under {
		labelW -= w + 2
	}
	head := []bloom.Child{bloom.Auto(d.label(labelW))}
	if n := labelW - d.labelWidth() - 2; d.cursor && d.focused || d.hovered {
		if btn, _ := d.resetButton(min(n, maxDefault+2)); btn != nil {
			head = append(head, bloom.Auto(btn))
		}
	}
	title := d.under(bloom.Row(bloom.Fixed(1, d.mark()), bloom.Fixed(1, nil), bloom.Fill(bloom.Row(head...).Gap(2))))
	side := []bloom.Child{d.lead()}
	about := d.about()

	rows := make([]bloom.Child, 0, 3)
	switch {
	case under:
		// The control goes under all of it.
		rows = append(rows, bloom.Fixed(1, bloom.Row(append(side, bloom.Fill(title), bloom.Fixed(2, nil))...)))
	case h > 1:
		// A tall control has all of it beside itself.
		text := bloom.Column(bloom.Fixed(1, title), bloom.Auto(bloom.Row(bloom.Fixed(gutter-1, nil), bloom.Fill(bloom.Column(about...)))))
		return bloom.Auto(bloom.Row(append(side, bloom.Fill(text), bloom.Fixed(2, nil), d.control(w), bloom.Fixed(2, nil))...)).Min(h)
	default:
		rows = append(rows, bloom.Fixed(1, bloom.Row(append(side, bloom.Fill(title), bloom.Fixed(2, nil), d.control(w), bloom.Fixed(2, nil))...)))
	}
	if len(about) > 0 {
		rows = append(rows, bloom.Auto(bloom.Row(d.lead(), bloom.Fixed(gutter-1, nil), bloom.Fill(bloom.Column(about...)), bloom.Fixed(2, nil))))
	}
	if under {
		rows = append(rows, bloom.Fixed(h, d.beneath(w)))
	}
	if len(about) == 0 {
		n := 1
		if under {
			n += h
		}
		return bloom.Fixed(n, bloom.Column(rows...))
	}
	return bloom.Auto(bloom.Column(rows...))
}

// about is what's under the label: the description, and what else there is to know.
func (d *drawing) about() []bloom.Child {
	r, text := d.e.row, d.text
	if d.st.Look == Lines || d.st.Look == Grid || d.w-gutter-2 < aboutFrom {
		return nil // the footer has it, or there's no room for it
	}
	if d.fill.GetReverse() {
		text = &d.st.Text
	}
	var lines []bloom.Child
	add := func(s string, sty lipgloss.Style) { lines = append(lines, bloom.Auto(bloom.Text(s).Style(sty))) }
	if r.help != "" {
		add(r.help, text.Help)
	}
	if r.source != "" {
		add(d.st.Overridden+" Set by "+r.source+" for now.", text.Overridden)
	}
	if r.why != "" {
		add(d.st.Lock+" This is "+r.why+".", text.Disabled)
	}
	return lines
}

// beneath is the control on lines of its own, under the label.
func (d *drawing) beneath(w int) bloom.Child {
	return bloom.Row(d.lead(), bloom.Fixed(gutter-1, nil), d.control(w), bloom.Fill(nil))
}
