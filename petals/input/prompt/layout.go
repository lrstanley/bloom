// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/safe"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/flex"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. It draws the composer as tall as what's in it, so put
// it at the bottom of a column for it to grow upward. The messages that wait are above
// it, and the menu floats over them.
//
// Layout doesn't change the message. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	st := &m.drawn
	parts := make([]bloom.Child, 0, 3)
	if len(m.queue) > 0 {
		parts = append(parts, bloom.Auto(m.queued(st)).Collapsible(0))
	}
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	parts = append(parts, bloom.Auto(m.menu.Attach(m.field(ctx, st, focused), body{m})))
	if m.err != nil {
		parts = append(parts, bloom.Auto(bloom.Text(safe.Lines(m.err.Error())).Style(st.Input.Error)))
	}
	return bloom.Column(parts...).Justify(flex.End)
}

// part is something on an edge of the frame, w cells wide.
type part struct {
	node bloom.Child
	w    int
}

// label returns a part that says s, which can be styled already.
func (m *Model) label(s string, st lipgloss.Style) part {
	return part{bloom.Text(s).Style(st).NoWrap(), m.method.StringWidth(s) + st.GetHorizontalFrameSize()}
}

// button returns a part that says s, and runs fn when it's clicked.
func (m *Model) button(s string, st, hover lipgloss.Style, fn func() tea.Cmd) part {
	p := m.label(s, st)
	p.node = bloom.Text(s).Style(st).NoWrap().HoverStyle(hover).On(on.Click(fn))
	return p
}

// field returns the frame with the message in it.
func (m *Model) field(ctx bloom.Context, st *Styles, focused bool) bloom.Child {
	box, _, _ := st.Input.State(focused, m.err != nil, m.IsDisabled())
	_, ink, _ := st.Input.State(focused, false, m.IsDisabled()) // the error is about sending, not about the text
	if st.Tint != nil && focused && m.err == nil && !m.IsDisabled() {
		box = st.Tint(box, m.tone())
	}
	top, bottom := box.GetBorderTopSize() > 0, box.GetBorderBottomSize() > 0
	wide := ctx.Width() - box.GetHorizontalFrameSize()
	// On the border, the parts are kept a cell away from the corners.
	edgeWide := ctx.Width() - box.GetHorizontalBorderSize() - 2

	m.area.Intercept(m.handlers()...)
	marker := m.method.StringWidth(st.Marker)
	m.mark(st, ink)
	m.area.Placeholder(m.hint(wide - marker))
	m.area.HideScrollbar(box.GetBorderRightSize() > 0)
	rows := make([]bloom.Child, 0, 4)

	// A well that can't be shaded underlines its text, but not what's around it.
	around := ink.Underline(false).Bold(false).Italic(false)
	fill, room := around, wide
	if top {
		fill, room = lipgloss.NewStyle().Background(box.GetBorderTopBackground()), edgeWide
	}
	start, end := m.partsAt(st, Top, fill, room, top)
	node := func(child bloom.Child) bloom.BoxNode { return bloom.Box(box, child).ID(m.boxID()) }
	var edges []func(bloom.BoxNode) bloom.BoxNode
	place := func(side bloom.Direction, edged bool, start, end []part) {
		if !edged {
			if len(start)+len(end) > 0 {
				rows = append(rows, bloom.Fixed(1, line(start, end, st.Space)))
			}
			return
		}
		edges = append(edges, func(n bloom.BoxNode) bloom.BoxNode {
			for _, p := range start {
				n = n.Edge(side, bloom.Start, p.node)
			}
			for _, p := range slices.Backward(end) { // they're placed from the end inward
				n = n.Edge(side, bloom.End, p.node)
			}
			return n
		})
	}
	place(bloom.Top, top, start, end)
	if len(m.attached) > 0 {
		rows = append(rows, bloom.Auto(bloom.Box(lipgloss.NewStyle().PaddingLeft(marker), m.attachments(st, around, wide-marker))).Collapsible(0))
	}
	rows = append(rows, bloom.Auto(m.area))

	fill, room = around, wide
	if bottom && top {
		fill, room = lipgloss.NewStyle().Background(box.GetBorderBottomBackground()), edgeWide
	}
	start, end = m.partsAt(st, Bottom, fill, room, bottom && top)
	if gap := st.Gap; gap > 0 && len(start)+len(end) > 0 {
		rows = append(rows, bloom.Fixed(gap, nil).Collapsible(0))
	}
	place(bloom.Bottom, bottom && top, start, end)

	n := node(bloom.Column(rows...))
	for _, edge := range edges {
		n = edge(n)
	}
	if box.GetBorderRightSize() > 0 {
		bars := st.Input.Scrollbar
		if !style.HasColor(bars.ThumbStyle.GetForeground()) {
			bars.ThumbStyle = bars.ThumbStyle.Foreground(box.GetBorderRightForeground())
		}
		n = n.Edge(bloom.Right, bloom.Stretch, bloom.ScrollbarOf(m.area.TextID()).Style(bars).HoverStyle(st.Input.ScrollbarHover))
	}
	if !m.IsDisabled() {
		n = n.On(on.Down(m.Focus))
	}

	m.anchor(ctx, st)
	start, end = m.partsAt(st, Under, lipgloss.NewStyle(), ctx.Width()-st.Under.GetHorizontalFrameSize(), false)
	if len(start)+len(end) == 0 {
		return n
	}
	return bloom.Column(bloom.Auto(n), bloom.Fixed(1+st.Under.GetVerticalFrameSize(), bloom.Box(st.Under, line(start, end, st.Space))))
}

// mark puts the markers before the text, which is drawn in ink.
func (m *Model) mark(st *Styles, ink lipgloss.Style) {
	sty := st.Input.Prompt
	if st.MarkerStyle != nil && !m.IsDisabled() {
		sty = st.MarkerStyle(m.tone())
	}
	first, rest := style.Onto(sty, ink).Render(st.Marker), style.Onto(sty, ink).Render(st.MarkerRest)
	m.area.PromptFunc(m.method.StringWidth(st.Marker), func(row bloom.GutterRow) string {
		if row.Line == 0 && !row.Continued {
			return first
		}
		return rest
	})
}

// hint returns the placeholder. In a composer that starts with one row, it's cut to fit in w
// cells rather than wrapped out of sight.
func (m *Model) hint(w int) string {
	if m.rows > 1 {
		return m.placeholder
	}
	return fit.Clip(m.placeholder, max(w, 1), "…", m.method)
}

// line returns start and end at either end of a row, with space cells between parts.
func line(start, end []part, space int) bloom.Child {
	var row []bloom.Child
	for _, p := range start {
		row = append(row, bloom.Auto(p.node))
	}
	row = append(row, bloom.Fill(nil))
	for _, p := range end {
		row = append(row, bloom.Auto(p.node))
	}
	return bloom.Row(row...).Gap(space)
}

// anchor puts the menu above the word it completes, with the suggestions lined up with it.
func (m *Model) anchor(ctx bloom.Context, st *Styles) {
	h := 1
	if f := ctx.Frame(); f != nil {
		if r, ok := f.Rect(m.boxID()); ok {
			h = max(r.Dy(), 1)
		}
	}
	if m.menu.IsOpen() && m.complete.source >= 0 {
		m.place(ctx.Frame()) // the word can have moved, for example if the text is measured another way
	}
	x := min(m.x, max(ctx.Width()-1, 0))
	m.menu.At(image.Rect(x, 0, x+1, h)).
		Shift(-st.Menu.GetBorderLeftSize() - st.Menu.GetPaddingLeft() - m.inset(st))
}

// partsAt returns what goes at a place: at the start the modes, and the note or the hints, and
// at the end the counter, the badge and the buttons. What there's no room for is left out, the
// hints first. With edged, text has a space on either side, to keep it off the line it's on.
func (m *Model) partsAt(st *Styles, at Place, fill lipgloss.Style, room int, edged bool) (start, end []part) {
	text := func(s string, sty lipgloss.Style) part {
		sty = style.Onto(sty, fill)
		if edged {
			sty = sty.Padding(0, 1)
		}
		return m.label(s, sty)
	}
	pad, space := 0, 1
	if edged {
		pad = 2
	} else {
		space = st.Space
		room -= space // on the other side of what fills the line
	}
	add := func(p part) {
		if p.w <= room {
			end = append([]part{p}, end...)
			room -= p.w + space
		}
	}
	enabled, pl := !m.IsDisabled(), st.Places

	if enabled && pl.Buttons == at {
		for _, p := range m.buttons(st, fill) {
			add(p)
		}
	}
	badge := part{}
	if pl.Badge == at {
		badge = m.badgePart(st, fill)
	}
	if len(m.modes) > 0 && pl.Modes == at {
		p := m.modesPart(st, fill, room-badge.w-space)
		start = append(start, p)
		room -= p.w + space
	}
	if badge.w > 0 && room >= min(badge.w, 6) {
		badge.w = min(badge.w, room)
		badge.node = bloom.Fixed(badge.w, badge.node)
		add(badge)
	}
	if !enabled {
		return start, end
	}
	noted := false
	if s := m.noteText(); pl.Note == at && s != "" && room > pad { // more important than the counter
		p := text(fit.Clip(s, room-pad, "…", m.method), st.Note)
		start, noted = append(start, p), true
		room -= p.w + space
	}
	if s := m.length(); pl.Counter == at && s != "" {
		add(text(s, st.Counter))
	}
	if noted || pl.Hints != at {
		return start, end
	}
	if s := m.hints(st, fill, room-pad); s != "" {
		start = append(start, text(s, lipgloss.NewStyle()))
	}
	return start, end
}

// badgePart returns the badge. Its width is 0 if there's none.
func (m *Model) badgePart(st *Styles, fill lipgloss.Style) part {
	if m.badge == "" {
		return part{}
	}
	s := safe.Line(m.badge)
	sty := style.Onto(st.Badge, fill).Padding(st.Badge.GetPadding())
	p := m.label(s, sty)
	t := bloom.Text(s).Style(sty).Truncate()
	if m.onBadge != nil && !m.IsDisabled() {
		t = t.HoverStyle(style.Onto(st.BadgeHover, fill).Padding(st.Badge.GetPadding())).
			On(on.Click(func() tea.Cmd { return tea.Batch(m.Focus(), m.onBadge()) }))
	}
	p.node = t
	return p
}

// modesPart returns the modes, or without room for all of them, the one that's on.
func (m *Model) modesPart(st *Styles, fill lipgloss.Style, room int) part {
	modes := m.modeParts(st, fill)
	if st.OneMode {
		return modes[m.mode]
	}
	w := 0
	row := make([]bloom.Child, 0, len(modes))
	for _, p := range modes {
		w += p.w
		row = append(row, bloom.Fixed(p.w, p.node))
	}
	if w > room {
		return modes[m.mode]
	}
	return part{bloom.Row(row...), w}
}

// tone returns the tone of the mode that's on.
func (m *Model) tone() style.Tone {
	if len(m.modes) == 0 {
		return style.Primary
	}
	return m.modes[m.mode].Tone
}

func (m *Model) modeParts(st *Styles, fill lipgloss.Style) []part {
	out := make([]part, len(m.modes))
	for i, mode := range m.modes {
		s, sty := safe.Line(mode.Name), style.Onto(st.ModeOff, fill).Padding(st.ModeOff.GetPadding())
		if i == m.mode {
			s = st.ModeMark + s
			if !m.IsDisabled() {
				sty = st.Mode(mode.Tone)
				if st.OneMode {
					sty = style.Onto(sty, fill)
				}
			}
			if st.OneMode && len(m.modes) > 1 && !m.IsDisabled() {
				hover := style.Onto(st.ModeHover, fill)
				out[i] = m.button(s, sty, hover, func() tea.Cmd { return tea.Batch(m.Focus(), m.pickMode((i+1)%len(m.modes))) })
				continue
			}
		}
		if i == m.mode || m.IsDisabled() {
			out[i] = m.label(s, sty)
			continue
		}
		hover := style.Onto(st.ModeHover, fill).Padding(st.ModeOff.GetPadding())
		out[i] = m.button(s, sty, hover, func() tea.Cmd { return tea.Batch(m.Focus(), m.pickMode(i)) })
	}
	return out
}

// noteText returns what goes in place of the keys, if there's something to say.
func (m *Model) noteText() string {
	switch {
	case m.note != "":
		return safe.Line(m.note)
	case m.dropped == 1:
		return "1 hidden character removed"
	case m.dropped > 1:
		return strconv.Itoa(m.dropped) + " hidden characters removed"
	}
	return ""
}

// buttons returns the buttons at the end, the last one first.
func (m *Model) buttons(st *Styles, fill lipgloss.Style) []part {
	km := m.km()
	name := func(b key.Binding, what string) string {
		return strings.TrimSpace(cmp.Or(what, b.Label) + " " + b.Glyph())
	}
	press := func(fn func() tea.Cmd) func() tea.Cmd {
		return func() tea.Cmd { return tea.Batch(m.Focus(), fn()) }
	}
	var out []part
	switch blank := m.blank(); {
	case m.busy && !blank:
		out = append(out, m.button(name(km.Submit, "queue"), st.Send, st.SendHover, press(m.Submit)))
	case m.busy:
	case !blank:
		out = append(out, m.button(name(km.Submit, ""), st.Send, st.SendHover, press(m.Submit)))
	case len(m.queue) > 0:
		out = append(out, m.button(name(km.Submit, "send next"), st.Send, st.SendHover, press(m.Submit)))
	default:
		off := style.Onto(st.SendOff, fill).Padding(st.SendOff.GetPadding())
		out = append(out, m.label(name(km.Submit, ""), off))
	}
	if m.busy {
		out = append(out, m.button(name(km.Stop, ""), st.Stop, st.StopHover, press(m.Stop)))
	}
	return out
}

// hints returns the keys to know about that fit in room cells.
func (m *Model) hints(st *Styles, fill lipgloss.Style, room int) string {
	km := m.km()
	hint, what := style.Onto(st.Hint, fill), style.Onto(st.HintFor, fill)
	out := ""
	add := func(glyph, label string) bool {
		if glyph == "" {
			return true
		}
		s := hint.Render(glyph) + what.Render(" "+label)
		if out != "" {
			s = out + what.Render(" · ") + s
		}
		if m.method.StringWidth(s) > room {
			return false
		}
		out = s
		return true
	}
	if !add(m.newlineKey(), km.Edit.Newline.Label) {
		return out
	}
	switch {
	case len(m.queue) > 0 && m.bare():
		if !add(km.EditQueued.Glyph(), km.EditQueued.Label) {
			return out
		}
	case m.history != nil && len(m.history.Values()) > 0:
		if !add(km.Older.Glyph(), "history") {
			return out
		}
	}
	if len(m.modes) > 1 {
		add(km.Mode.Glyph(), km.Mode.Label)
	}
	return out
}

// newlineKey returns the key that starts a line, to name in the hints. Until the terminal
// says that it can tell shift+enter apart from enter, it's another one.
func (m *Model) newlineKey() string {
	b := m.km().Edit.Newline
	if !m.enhanced && b.Enabled() && b.Help == "" {
		for _, k := range b.Keys {
			if k != "shift+enter" && k != "ctrl+enter" {
				return key.Format(k)
			}
		}
	}
	return b.Glyph()
}

// attachments returns the attachments on as many lines as they take, in w cells.
func (m *Model) attachments(st *Styles, ink lipgloss.Style, w int) bloom.Child {
	face := style.Onto(st.Attachment, ink)
	if m.IsDisabled() {
		face = style.Onto(st.AttachmentOff, ink)
	}
	out := make([]bloom.Child, len(m.attached))
	for i, a := range m.attached {
		s := " " + strings.TrimSpace(cmp.Or(a.Mark, st.AttachmentMark)+" "+safe.Line(a.Name)) + " "
		if m.IsDisabled() {
			out[i] = bloom.Row(bloom.Fixed(min(m.method.StringWidth(s), w), bloom.Text(s).Style(face).Truncate()))
			continue
		}
		rm := st.Remove + " "
		rmw := m.method.StringWidth(rm)
		out[i] = bloom.Row(
			bloom.Fixed(min(m.method.StringWidth(s), max(w-rmw, 1)), bloom.Text(s).Style(face).Truncate()),
			bloom.Fixed(rmw, bloom.Text(rm).Style(style.Onto(st.RemoveStyle, face)).NoWrap().
				HoverStyle(style.Onto(st.RemoveHover, face)).
				On(on.Click(func() tea.Cmd { m.Detach(i); return m.Focus() }))),
		)
	}
	return bloom.Wrap(out...).Gap(1, 0)
}

// summary returns msg in one line, for the queue. Of a long one, it has only the start, which is
// more than fits on any screen.
func summary(msg *Message, mark string) string {
	const most = 4096
	text := msg.Shown()
	words := strings.Fields(safe.Line(text[:min(len(text), most)]))
	for _, a := range msg.Attachments {
		words = append(words, cmp.Or(a.Mark, mark), safe.Line(a.Name))
	}
	return strings.Join(words, " ")
}

// queued returns the box of the messages that wait.
func (m *Model) queued(st *Styles) bloom.Child {
	n := len(m.queue)
	shown := min(n, max(st.QueueRows, 1))
	numbers := len(strconv.Itoa(shown)) + 1
	rows := make([]bloom.Child, 0, shown+2)
	for i := range shown {
		text := bloom.Text(summary(&m.queue[i], st.AttachmentMark)).Style(st.QueueText).Truncate()
		number := bloom.Text(strconv.Itoa(i + 1)).Style(st.QueueNumber)
		if m.IsDisabled() {
			rows = append(rows, bloom.Row(bloom.Fixed(numbers, number), bloom.Fill(text)))
			continue
		}
		rows = append(rows, bloom.Row(
			bloom.Fixed(numbers, number),
			bloom.Fill(text.HoverStyle(st.QueueHover).On(on.Click(func() tea.Cmd { return tea.Batch(m.editQueued(i), m.Focus()) }))),
			bloom.Fixed(m.method.StringWidth(st.Remove)+1, bloom.Text(" "+st.Remove).Style(st.RemoveStyle).HoverStyle(st.RemoveHover).
				On(on.Click(func() tea.Cmd { m.unqueue(i); return m.Focus() }))),
		))
	}

	edge := lipgloss.NewStyle().Background(st.Queue.GetBorderTopBackground())
	title := style.Onto(st.QueueTitle, edge).Render("queued · " + strconv.Itoa(n))
	if m.paused {
		title += style.Onto(st.QueuePaused, edge).Render(" · paused")
	}
	more := ""
	if n > shown {
		more = style.Onto(st.QueueMore, edge).Render("+" + strconv.Itoa(n-shown) + " more")
	}
	if st.Queue.GetBorderTopSize() == 0 {
		rows = append([]bloom.Child{bloom.Row(bloom.Fill(bloom.Text(title).Truncate()), bloom.Auto(bloom.Text(more).NoWrap()))}, rows...)
		return bloom.Box(st.Queue, bloom.Column(rows...))
	}
	box := bloom.Box(st.Queue, bloom.Column(rows...)).
		Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(edge).Truncate())
	if more != "" {
		box = box.Edge(bloom.Bottom, bloom.Start, bloom.Text(" "+more+" ").Style(edge).Truncate())
	}
	return box
}

// marks returns the function that draws the commands in the text, and the word that the
// menu completes.
func (m *Model) marks(style.Scope) func(int, string) []bloom.Mark {
	known := m.drawn.Known
	lead, chips := m.lead(), m.area.Editor().Chips()
	return func(at int, text string) []bloom.Mark {
		var out []bloom.Mark
		if c := &m.complete; c.source >= 0 && !c.dropped && m.menu.IsOpen() && c.from.Line == at {
			if end := c.from.Col + len(m.from.Trigger) + len(c.typed); end <= len(text) {
				out = append(out, bloom.Mark{Start: c.from.Col, End: end, Style: known})
			}
		}
		// One that overlaps the menu's word isn't drawn.
		for _, c := range m.commandsIn(at, lead, chips) {
			out = append(out, bloom.Mark{Start: c.start, End: c.end, Style: known})
		}
		return out
	}
}
