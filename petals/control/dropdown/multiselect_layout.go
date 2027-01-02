// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"math"
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/menubox"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// searchText is the placeholder of the menu's search.
	searchText = "filter…"
	// minPick is the fewest cells that an option picked is cut to. With less
	// room, the field only says how many are picked.
	minPick = 8
	// minSearch is the fewest cells the menu keeps for the text in its search.
	minSearch = 8
	// tipPicks is the most options that the tooltip of a field's badge names.
	tipPicks = 20
)

// Measure implements [bloom.Measurer]. The width fits the placeholder, or two of
// the widest options and how many more there are, with what sits beside them. It
// stays the same as what's picked changes. The height fits the field, and the
// error under it if that shows.
//
// With [MultiSelect.HidePicked], the width fits what's picked, and the height as
// many lines as that needs in the width there is.
func (m *MultiSelect[T]) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	box, _, _ := st.State(false, m.ShowsErr(), m.disabled)
	w := m.wide.by[m.method].label
	if !m.listed() {
		w += tagWidth("", &st.Tag, m.method)
	}
	if m.ordered {
		w += m.placeWidth() + 1
	}
	if n := min(len(m.opts), 2); n > 0 {
		w = n*w + (n-1)*m.gap(&st)
	}
	if n := len(m.opts); n > 2 && !m.hide {
		w += 1 + badgeWidth(more(n-2), &st.More, m.method)
	}
	w = max(w, m.method.StringWidth(m.placeholder))
	if m.hide {
		w = max(w, m.lineWidth(m.picks, avail.W, &st))
	}
	inner := w
	w += box.GetHorizontalFrameSize()
	beside := func(s string) {
		if n := m.method.StringWidth(s); n > 0 {
			w += 1 + n
		}
	}
	if m.ShowsErr() {
		beside(st.Mark)
	}
	beside(strings.TrimSpace(st.Marks.Mark(m.status).Prefix))
	if m.status.Runs() {
		beside(st.Arrow)
	}
	if m.label != "" && box.GetBorderTopSize() == 0 {
		w += m.method.StringWidth(m.label) + 1
	}
	h := 1 + box.GetVerticalFrameSize()
	if m.hide {
		h += len(m.wrap(inner-max(w-avail.W, 0), avail.H, &st)) - 1
	}
	if m.ShowsErr() {
		h++
	}
	return bloom.Size{W: min(w, avail.W), H: min(h, avail.H)}
}

// Layout implements [bloom.Child]. It draws the field with what's picked on one
// line, or with [MultiSelect.HidePicked] on as many as it needs, and its label on
// the top border or before the field. The error goes under the field once it shows,
// and the menu floats from the field while it's open.
//
// Layout doesn't change the multi-select. The handlers it makes do, when they
// run.
func (m *MultiSelect[T]) Layout(ctx bloom.Context) bloom.Child {
	// The menu and the tags draw with the styles of this layout, so that they are
	// built only once.
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	st := &m.drawn
	m.km()
	open := m.menu.IsOpen()
	focused := open || drawfocus.Visible(ctx, m.Focused(), m.focus)
	box, ink, labelStyle := st.State(focused, m.ShowsErr(), m.disabled)
	edged := box.GetBorderTopSize() > 0

	parts := []bloom.Child{bloom.Fill(m.picked(ink))}
	beside := func(s string, sty lipgloss.Style) {
		if s != "" {
			s = " " + s
			parts = append(parts, bloom.Auto(bloom.Text(s).Style(style.Onto(sty, ink)).NoWrap()).Min(m.method.StringWidth(s)))
		}
	}
	if m.ShowsErr() {
		beside(st.Mark, st.MarkStyle)
	}
	mk := st.Marks.Mark(m.status)
	beside(strings.TrimSpace(mk.Prefix), mk.PrefixStyle)
	switch {
	case !m.status.Runs():
	case open:
		beside(st.ArrowOpen, st.ArrowStyle)
	default:
		beside(st.Arrow, st.ArrowStyle)
	}

	tip := feedback.Tip(m.status, m.why)
	field := bloom.Box(box, bloom.Row(parts...)).ID(m.id).Tooltip(tip).TooltipOpen(tip != "" && m.pinned())
	switch {
	case m.disabled:
	case m.focus != nil:
		field = field.On(on.Click(m.toggle)).Keys(m.handlers(ctx.Frame)...).Focusable()
	case m.focused:
		// Without the model's focus, the node would get keys wherever the focus
		// is, so it's given them only while the field is focused.
		field = field.On(on.Click(m.toggle)).Keys(m.handlers(ctx.Frame)...)
	default:
		field = field.On(on.Click(func() tea.Cmd { m.focused = true; return m.toggle() }))
	}
	if edged && m.label != "" {
		edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
		field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(labelStyle, edge)).Truncate())
	}

	rows := []bloom.Child{bloom.Auto(m.menu.Attach(field, multiBody[T]{m}))}
	if m.ShowsErr() {
		rows = append(rows, bloom.Auto(bloom.Text(m.Err().Error()).Style(st.Error)))
	}
	out := bloom.Column(rows...)
	if m.label == "" || edged {
		return out
	}
	return bloom.Row(bloom.Auto(bloom.Text(m.label).Style(labelStyle).NoWrap()), bloom.Fill(out)).Gap(1)
}

// more returns the text of the badge for n more options picked.
func more(n int) string { return "+" + strconv.Itoa(n) }

// badgeWidth returns how wide a badge with text s is in st.
func badgeWidth(s string, st *feedback.BadgeStyles, method ansi.Method) int {
	return method.StringWidth(st.Open+s+st.Close) + st.Face.GetHorizontalPadding()
}

// face returns the styles in st of the tag of option o.
func (m *MultiSelect[T]) face(o int, st *MultiSelectStyles) feedback.TagStyles {
	face := st.Tag
	switch {
	case !m.opens():
		face = st.TagDisabled
	case m.opts[o].Disabled:
		face.Mark, face.Gap = "", 0
	case m.selected(o):
		face = st.TagSelected
	}
	return face
}

// tagFace returns the styles that the tag of option o is drawn in.
func (m *MultiSelect[T]) tagFace(o int) feedback.TagStyles {
	face := m.face(o, &m.drawn)
	if m.ordered {
		// The option's place goes before the tag, on the same fill, so the tag
		// starts with only a space.
		face.Idle.Open, face.Idle.Face = "", face.Idle.Face.PaddingLeft(1)
	}
	return face
}

// placeText returns option o's place in the order, drawn on the fill of its tag or
// on ink.
func (m *MultiSelect[T]) placeText(o int, ink lipgloss.Style) string {
	n := strconv.Itoa(m.place[o])
	if m.listed() {
		return style.Onto(m.drawn.Number, ink).Render(n)
	}
	tag := m.face(o, &m.drawn)
	st := &tag.Idle
	face := st.Face.UnsetPadding()
	number := style.Onto(m.drawn.Number, face)
	if m.selected(o) {
		number = face.Bold(true) // the number's own color is that of the fill
	}
	return st.Bracket.Render(st.Open) + face.Render(strings.Repeat(" ", st.Face.GetPaddingLeft())) + number.Render(n)
}

// gap returns how many cells go between two options in the field.
func (m *MultiSelect[T]) gap(st *MultiSelectStyles) int {
	if m.listed() {
		return 2 // a comma and a space, or two spaces after a place in the order
	}
	return st.Gap
}

// pickWidth returns how wide option o is in the field.
func (m *MultiSelect[T]) pickWidth(o int, st *MultiSelectStyles) int {
	w := 0
	if m.ordered {
		w = 1 + len(strconv.Itoa(m.place[o])) // with the space after it
	}
	if m.listed() {
		return w + m.method.StringWidth(m.opts[o].Label)
	}
	face := m.face(o, st)
	return w + tagWidth(m.opts[o].Label, &face, m.method)
}

// lineWidth returns how wide the options in picks are on one line. It stops at the
// first that makes them at least enough cells wide.
func (m *MultiSelect[T]) lineWidth(picks []int, enough int, st *MultiSelectStyles) int {
	w := 0
	for i, o := range picks {
		if i > 0 {
			w += m.gap(st)
		}
		if w += m.pickWidth(o, st); w >= enough {
			break
		}
	}
	return w
}

// wrap splits the options picked into lines that fit in room cells. An option
// wider than that has a line of its own. There's always one line, which is empty
// if nothing is picked. If most is above zero, there are no more lines than that,
// and the options after them are left out.
func (m *MultiSelect[T]) wrap(room, most int, st *MultiSelectStyles) [][]int {
	var lines [][]int
	from, used := 0, 0
	for i, o := range m.picks {
		w := m.pickWidth(o, st)
		if i > from && used+m.gap(st)+w > room {
			lines = append(lines, m.picks[from:i])
			if len(lines) == most {
				return lines
			}
			from, used = i, 0
		}
		if i > from {
			used += m.gap(st)
		}
		used += w
	}
	return append(lines, m.picks[from:])
}

// fit returns how many of the options picked fit in room cells, with the badge
// that says how many more there are.
func (m *MultiSelect[T]) fit(room int) int {
	used, n := 0, 0
	for i, o := range m.picks {
		if i > 0 {
			used += m.gap(&m.drawn)
		}
		used += m.pickWidth(o, &m.drawn)
		if used > room {
			break
		}
		rest := len(m.picks) - i - 1
		if rest == 0 || used+1+badgeWidth(more(rest), &m.drawn.More, m.method) <= room {
			n = i + 1
		}
	}
	return n
}

// picked returns what the field shows: the options picked that fit on its line
// and how many more there are, or the placeholder. With [MultiSelect.HidePicked],
// it shows all of them.
func (m *MultiSelect[T]) picked(ink lipgloss.Style) bloom.Child {
	st := &m.drawn
	if len(m.picks) == 0 {
		return bloom.Text(m.placeholder).Style(style.Onto(st.Placeholder, ink)).Truncate()
	}
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		room := ctx.Width()
		if room <= 0 { // drawn at its natural size
			room = math.MaxInt
		}
		if m.hide {
			var lines []bloom.Child
			for _, picks := range m.wrap(room, ctx.Height(), st) {
				lines = append(lines, bloom.Fixed(1, bloom.Row(append(m.tags(picks, room, ink), bloom.Space())...)))
			}
			return bloom.Column(lines...)
		}
		n := m.fit(room)
		cut := 0 // the room for an option that's cut
		if n == 0 {
			if cut = room; len(m.picks) > 1 {
				cut -= 1 + badgeWidth(more(len(m.picks)-1), &st.More, m.method)
			}
			if cut < minPick && len(m.picks) > 1 {
				return m.moreBadge(0, room)
			}
			n = 1
		}
		var line []bloom.Child
		if m.listed() {
			w := cut
			if w == 0 {
				w = m.lineWidth(m.picks[:n], math.MaxInt, st)
			}
			line = []bloom.Child{bloom.Fixed(w, bloom.Text(m.text(n, ink)).Style(ink).Truncate())}
		} else {
			line = m.tags(m.picks[:n], cut, ink)
		}
		if n < len(m.picks) {
			line = append(line, blank(1, ink), bloom.Auto(m.moreBadge(n, room)))
		}
		return bloom.Row(append(line, bloom.Space())...)
	})
}

// blank returns n cells of the field's fill.
func blank(n int, ink lipgloss.Style) bloom.Child {
	return bloom.Fixed(n, bloom.Text(strings.Repeat(" ", n)).Style(ink).NoWrap())
}

// tags returns the options in picks as tags. If cut isn't zero, it's the most cells
// that a tag takes up.
func (m *MultiSelect[T]) tags(picks []int, cut int, ink lipgloss.Style) []bloom.Child {
	line := make([]bloom.Child, 0, 3*len(picks)+3)
	for i, o := range picks {
		if i > 0 && m.drawn.Gap > 0 {
			line = append(line, blank(m.drawn.Gap, ink))
		}
		w := m.pickWidth(o, &m.drawn)
		if cut > 0 {
			w = min(w, cut)
		}
		if m.ordered {
			s := m.placeText(o, ink)
			line = append(line, bloom.Fixed(m.method.StringWidth(s), bloom.Text(s).NoWrap()))
			w -= m.method.StringWidth(s)
		}
		// It's opaque, so that a tag stands out from a field in reverse video.
		line = append(line, bloom.Fixed(w, bloom.Box(lipgloss.NewStyle(), m.chips[o]).Opaque()))
	}
	return line
}

// text returns the first n options picked as text.
func (m *MultiSelect[T]) text(n int, ink lipgloss.Style) string {
	vs := m.drawn.Value
	if !m.disabled && !m.status.Runs() {
		vs = m.drawn.Struck
	}
	vs = style.Onto(vs, ink)
	var b strings.Builder
	for i, o := range m.picks[:n] {
		switch {
		case m.ordered:
			if i > 0 {
				b.WriteString(ink.Render("  "))
			}
			b.WriteString(m.placeText(o, ink) + ink.Render(" "))
		case i > 0:
			b.WriteString(ink.Render(", "))
		}
		b.WriteString(vs.Render(m.opts[o].Label))
	}
	return b.String()
}

// moreBadge returns the badge for the options picked after the first n, which it
// names in its tooltip. If the field shows none before it, it says how many are
// picked.
func (m *MultiSelect[T]) moreBadge(n, room int) bloom.Child {
	rest := m.picks[n:]
	text := more(len(rest))
	if n == 0 {
		text = strconv.Itoa(len(rest))
		if s := text + " picked"; badgeWidth(s, &m.drawn.More, m.method) <= room {
			text = s
		}
	}
	names := make([]string, 0, min(len(rest), tipPicks)+1)
	for _, o := range rest[:min(len(rest), tipPicks)] {
		names = append(names, m.opts[o].Label)
	}
	if left := len(rest) - tipPicks; left > 0 {
		names = append(names, "and "+strconv.Itoa(left)+" more")
	}
	return feedback.NewBadge(text).Styles(m.drawn.More).Tooltip(strings.Join(names, ", "))
}

// multiBody is the content of the open menu. At its top is the search, with how
// many options are picked and the button that picks all. The options are under it,
// with their scrollbar and the hint of the one under the cursor. The key that
// picks one, and the button that picks none, are on the bottom border, or on a
// line at the end of a menu without one.
//
// The menu is as tall as all of the options need, up to its limit, so that it stays
// the same as the search leaves fewer, or as those picked leave it.
type multiBody[T comparable] struct{ m *MultiSelect[T] }

// Measure implements [bloom.Measurer].
func (b multiBody[T]) Measure(avail bloom.Size) bloom.Size {
	m := b.m
	st := &m.drawn
	rs := &st.List.Rows
	marks := m.indent()
	if !m.hide {
		marks = markWidth(m.method, rs.Check, rs.Uncheck, rs.Partial)
		if m.ordered {
			marks += m.placeWidth() + 1
		}
	}
	w := m.wide.rowWidth(&st.List, marks, m.method)
	side := m.inset() + rs.Pad
	total := len(m.opts)
	w = max(w,
		side+m.searchWidth()+m.method.StringWidth(m.count(total))+2+m.method.StringWidth(named(m.km().All, true)),
		side+m.method.StringWidth(m.hint(false, false)+" · "+named(m.km().None, true)),
	)
	if m.hide {
		w = max(w, side+m.method.StringWidth(m.hint(true, false)+" · "+named(m.km().None, true)))
	}
	n := max(m.tall, 1) // at least one, for what it says when it's empty
	if st.MenuRows > 0 {
		n = min(n, st.MenuRows)
	}
	h := min(headLines+menubox.RowsTall(n, rs.Gap)+m.footLines()+st.Menu.GetVerticalFrameSize(), avail.H)
	if m.barBeside(n, h) {
		w++
	}
	return bloom.Size{W: min(w+st.Menu.GetHorizontalFrameSize(), avail.W), H: h}
}

// Layout implements [bloom.Child].
func (b multiBody[T]) Layout(ctx bloom.Context) bloom.Child {
	m := b.m
	st := &m.drawn
	var options bloom.Child = m.rows
	if m.barBeside(len(m.src.items), ctx.Height()) {
		options = bloom.Row(bloom.Fill(m.rows), bloom.Fixed(1, m.rows.Scrollbar(ctx)))
	}
	parts := []bloom.Child{bloom.Fixed(1, m.head()), bloom.Fixed(1, m.rule()), bloom.Fill(options)}
	if n := m.wide.hintLines(&st.MenuStyles); n > 0 {
		var hint bloom.Child
		if r, ok := m.rows.Cursor(); ok {
			if o := index(r.Item.Key); o >= 0 {
				hint = hintLine(m.opts[o].Hint, &st.List, st.Hint, st.HintLines, m.method)
			}
		}
		parts = append(parts, bloom.Fixed(n, hint))
	}
	edged := st.Menu.GetBorderBottomSize() > 0
	if !edged {
		// What's on the line starts with a space of its own.
		foot := append([]bloom.Child{bloom.Fixed(m.inset()-1, nil)}, m.foot(lipgloss.NewStyle())...)
		parts = append(parts, bloom.Fixed(1, bloom.Row(foot...)))
	}
	node := bloom.Box(st.Menu, bloom.Column(parts...))
	if edged {
		edge := lipgloss.NewStyle().Background(st.Menu.GetBorderBottomBackground())
		node = node.Edge(bloom.Bottom, bloom.End, bloom.Row(append([]bloom.Child{bloom.Space()}, m.foot(edge)...)...))
	}
	if !m.noScrollbar && st.Menu.GetBorderRightSize() > 0 {
		node = menubox.BarOnBorder(node, &st.Menu, m.rows.Scrollbar(ctx), st.List.Rows.Scrollbar)
	}
	return node
}

// rowStyles returns the styles of the menu's rows. While the keys act on a tag in the
// field, the cursor's row is drawn as in a list without focus.
func (m *MultiSelect[T]) rowStyles() collection.Styles {
	rs := m.drawn.List.Rows
	if m.sel >= 0 {
		rs.Cursor, rs.CursorHover, rs.LeadStyle = rs.CursorBlurred, rs.CursorBlurredHover, rs.LeadBlurred
	}
	return rs
}

// indent returns how many cells go before the options in a menu without check
// boxes, to set them off from the headings of their groups.
func (m *MultiSelect[T]) indent() int {
	if m.hide && m.wide.by[m.method].group > 0 {
		return 2
	}
	return 0
}

// inset returns how many cells go before the options' marks, which the search
// lines up with.
func (m *MultiSelect[T]) inset() int {
	rs := &m.drawn.List.Rows
	return m.method.StringWidth(rs.Lead) + rs.Pad
}

// headLines is how many lines the menu has over the options.
const headLines = 2

// footLines returns how many lines the menu has under the options.
func (m *MultiSelect[T]) footLines() int {
	n := m.wide.hintLines(&m.drawn.MenuStyles)
	if m.drawn.Menu.GetBorderBottomSize() == 0 {
		n++
	}
	return n
}

// barBeside reports whether the scrollbar goes in a column beside n rows of
// options, in a menu h rows tall.
func (m *MultiSelect[T]) barBeside(n, h int) bool {
	return !m.noScrollbar && menubox.BarBeside(&m.drawn.Menu, menubox.RowsTall(n, m.drawn.List.Rows.Gap), h, headLines+m.footLines())
}

// placeWidth returns how many cells the menu keeps for an option's place in the
// order.
func (m *MultiSelect[T]) placeWidth() int {
	n := len(m.opts)
	if m.max > 0 {
		n = min(n, m.max)
	}
	return len(strconv.Itoa(max(n, len(m.picks))))
}

// searchWidth returns the fewest cells that the search takes up, with the space
// after it.
func (m *MultiSelect[T]) searchWidth() int {
	if !m.searchable {
		return 0
	}
	return m.method.StringWidth(m.drawn.SearchMark) + 1 + minSearch + 2
}

// count returns how many of n picked options the menu says there are.
func (m *MultiSelect[T]) count(n int) string {
	if m.max > 0 {
		return strconv.Itoa(n) + "/" + strconv.Itoa(m.max)
	}
	return strconv.Itoa(n) + " picked"
}

// named returns the name of what b does, after its key if keyed is set.
func named(b key.Binding, keyed bool) string {
	if h := b.HelpKey(); keyed && h != "" && b.Enabled() {
		return h + " " + b.Label
	}
	return b.Label
}

// action returns the button of b, which runs fn. It's dim while there's nothing
// for it to do. Its key goes before it only if the key would run it now.
func (m *MultiSelect[T]) action(b key.Binding, keyed, can bool, fn func() tea.Cmd, fill lipgloss.Style) bloom.Child {
	st := &m.drawn
	if !can {
		return bloom.Text(b.Label).Style(style.Onto(st.ActionOff, fill)).NoWrap()
	}
	return bloom.Row(
		bloom.Auto(bloom.Text(strings.TrimSuffix(named(b, keyed), b.Label)).Style(style.Onto(st.Keys, fill)).NoWrap()),
		bloom.Auto(bloom.Text(b.Label).Style(style.Onto(st.Action, fill)).NoWrap().
			HoverStyle(style.Onto(st.ActionHover, fill))),
	).On(on.Click(fn))
}

// whole returns a slot for t that a row drops rather than cuts. Those with the
// lowest priority go first.
func whole(t bloom.TextNode, priority int, method ansi.Method) bloom.SlotNode {
	return bloom.Auto(t.NoWrap()).Min(method.StringWidth(t.String())).Collapsible(priority)
}

// head returns the line at the top of the menu.
func (m *MultiSelect[T]) head() bloom.Child {
	st := &m.drawn
	line := []bloom.Child{bloom.Fixed(m.inset(), nil)}
	if m.searchable {
		if st.SearchMark != "" {
			line = append(line, whole(bloom.Text(st.SearchMark+" ").Style(st.Search.Prefix), 3, m.method))
		}
		var search bloom.Child = m.search
		if m.sel >= 0 {
			// Keys go to the selected tag, so hide the cursor by covering it. The
			// search is empty then, and shows its placeholder.
			search = bloom.Overlay(search, bloom.Layer(bloom.Text(searchText).Style(st.Search.Placeholder)).
				Anchor(bloom.Start, bloom.Start).Inert())
		}
		line = append(line, bloom.Fill(search).Min(minSearch))
	}
	counter := st.Search.Counter
	if m.full() {
		counter = st.Search.CounterFull
	}
	count := m.count(len(m.picks))
	line = append(line, whole(bloom.Text(count).Style(counter), 2, m.method))
	if !m.searchable {
		line = append(line, bloom.Space())
	}
	// The button keeps its width when it's dim, so that the count stays in place.
	all := bloom.Row(bloom.Space(), bloom.Auto(m.action(m.km().All, true, m.canAll, m.all, lipgloss.NewStyle())))
	return bloom.Row(append(line,
		bloom.Fixed(2+m.method.StringWidth(named(m.km().All, true)), all).Collapsible(1),
		bloom.Fixed(st.List.Rows.Pad, nil),
	)...)
}

// rule returns the line between the search and the options.
func (m *MultiSelect[T]) rule() bloom.Child {
	rs := &m.drawn.List.Rows
	return bloom.Rule(lipgloss.Border{Top: rs.SeparatorChar}).Style(rs.Separator)
}

// hint returns the key that picks an option, or takes it away. That's the key that
// removes a tag while one is selected. spaced is set while a space is typed
// instead.
func (m *MultiSelect[T]) hint(selected, spaced bool) string {
	if selected {
		return named(m.km().Remove, true)
	}
	b := m.toggleKey()
	if spaced {
		for _, k := range b.Keys {
			if !key.TypesText(k) {
				return b.WithKeys(k).HelpKey() + " " + b.Label
			}
		}
	}
	return named(b, true)
}

// foot returns what's at the bottom of the menu, drawn on fill, with a space on
// either side. What there's no room for is left out.
func (m *MultiSelect[T]) foot(fill lipgloss.Style) []bloom.Child {
	km := m.km()
	// A key bound to both picks all while it can.
	keyed := !m.canAll || km.All.HelpKey() != km.None.HelpKey()
	keys := style.Onto(m.drawn.Keys, fill)
	space := func() bloom.Child { return bloom.Fixed(1, bloom.Text(" ").Style(fill).NoWrap()) }
	none := bloom.Row(space(), bloom.Auto(m.action(km.None, keyed, m.canNone, m.none, fill)), space())
	return []bloom.Child{
		whole(bloom.Text(" "+m.hint(m.sel >= 0, m.typesSpace())+" ·").Style(keys), 1, m.method),
		bloom.Auto(none).Min(2 + m.method.StringWidth(named(km.None, keyed && m.canNone))).Collapsible(2),
	}
}

// row returns an option's row in the menu, with its place in the order if that
// matters.
func (m *MultiSelect[T]) row(r collection.Row) bloom.Child {
	i := index(r.Item.Key)
	if i < 0 {
		return nil
	}
	line := optionRow(&m.opts[i], r, r.Matches, &m.wide, m.drawn.List.Rows.Locked)
	if n := m.indent(); n > 0 {
		return bloom.Row(bloom.Fixed(n, nil), bloom.Fill(line))
	}
	if !m.ordered || m.hide {
		return line
	}
	var place bloom.Child
	if n := m.place[i]; n > 0 {
		place = bloom.Text(strconv.Itoa(n)).Style(style.Onto(m.drawn.RowNumber, r.TextStyle())).NoWrap()
	}
	return bloom.Row(bloom.Fixed(m.placeWidth()+1, place), bloom.Fill(line))
}
