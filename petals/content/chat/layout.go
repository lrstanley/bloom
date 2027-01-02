// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/tones"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const (
	// groupIndent is how far the calls of a group are from its line.
	groupIndent = 2
	// defaultWidth is how wide the conversation is in a layout that has no width.
	defaultWidth = 80
	// shineEvery is how long the light takes to run over something once.
	shineEvery = 1800 * time.Millisecond
)

// Layout implements [bloom.Child]. It lays out only what's in sight, however long the
// conversation is.
//
// It keeps what it worked out about the texts, to draw the next frame faster. It doesn't
// change the conversation otherwise. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	st, l := m.styles.Ref(ctx), &m.laid
	w, h := ctx.Width(), ctx.Height()
	if w == 0 || w > endless {
		w = defaultWidth
	}
	if h > endless {
		h = 0
	}
	bar := m.opts.Scrollbar && w > 1 && h > 0
	if bar {
		w -= 2 // it has a space before it, whether it shows or not
	}
	w = max(w, 1)
	m.frame++
	l.ctx = ctx
	if sc, method := ctx.Theme(), ctx.WidthMethod(); l.st == nil || l.sc != sc || l.looks != m.looks || l.w != w || m.method != method {
		// The row that was at the top stays there, as good as that goes when lines wrap
		// elsewhere.
		was := 0
		if l.st != nil && !m.follow && m.at.unit < len(m.units) {
			was = m.rows(m.at.unit)
		}
		if l.looks != m.looks {
			m.undiff()
		}
		l.sc, l.st, l.looks, l.w, m.method = sc, st, m.looks, w, method
		m.remeasure()
		if was > 0 {
			m.at.row = m.at.row * m.rows(m.at.unit) / was
		}
	}
	l.st = st
	full := h
	finds := m.find.shown && h != 1
	if finds && h > 1 {
		h--
	}
	if h == 0 {
		for u := range m.units {
			h += m.rows(u)
		}
		h = max(h, 1)
	}
	if l.full != full { // and not because of the find bar
		l.full, m.holds = full, false
	}
	l.h = h
	l.lit = drawfocus.Shown(ctx, m.Focused(), m.focus)
	if len(m.late) > 0 && !m.smooth() {
		m.reveal()
	}
	m.settle(h)
	if len(m.kept) > 2*keepViews {
		m.forget(keepViews)
	}

	var inner bloom.Child
	switch {
	case len(m.units) == 0 && m.empty != nil:
		inner = m.empty
	case len(m.units) == 0:
		inner = bloom.Centered(bloom.Text("No messages").Style(st.Empty))
	case bar:
		inner = bloom.Row(bloom.Fixed(w, m.document(ctx.WheelStep())), bloom.Fixed(1, nil), bloom.Fixed(1, m.scrollbar()))
	default:
		inner = bloom.Row(bloom.Fixed(w, m.document(ctx.WheelStep())))
	}
	var layers []bloom.LayerNode
	if pin := m.pin(); pin != nil {
		layers = append(layers, bloom.Layer(pin).Anchor(bloom.Start, bloom.Start).Size(w, 1))
	}
	if !m.follow && l.behind > full-h && h > 2 { // the find bar isn't worth it
		layers = append(layers, m.latest(ctx.Width()-w))
	}
	if c := m.chip(ctx.Width() - w); c != nil {
		layers = append(layers, *c)
	}
	var all bloom.Child = bloom.Overlay(inner, layers...)
	if finds {
		all = bloom.Column(bloom.Fixed(h, all), bloom.Fixed(1, m.findBar()))
	}
	node := bloom.Box(lipgloss.NewStyle(), all).ID(m.id)
	if m.focus != nil {
		if len(m.units) == 0 && !m.Focused() {
			return node // there's nothing to go to, other than what an app shows instead
		}
		return node.Keys(m.handlers()...).Focusable()
	}
	if m.focused {
		return node.Keys(m.handlers()...)
	}
	return node
}

// document returns what's in sight.
func (m *Model) document(step int) bloom.Child {
	l, n := &m.laid, len(m.units)
	if l.blank > 0 {
		n++ // for a list that has to fill what it's in, or it goes further up
	}
	list := bloom.List(n, m.item).Offset(l.first).ID(m.TextID()).Selectable()
	doc := bloom.Scroll(bloom.Column(bloom.Fixed(l.h+l.cut, list)), l.cut).On(on.Scroll(func(_, dy int) tea.Cmd {
		if !m.Scroll(dy * step) {
			return on.Pass
		}
		return nil
	}))
	if lit := m.light(); lit.does() {
		return bloom.Transition(1, doc, lit)
	}
	return doc
}

func (m *Model) scrollbar() bloom.Child {
	l := &m.laid
	return bloom.Scrollbar(m.tall.total(), l.h, m.top()).Style(l.st.Scrollbar).HoverStyle(l.st.ScrollOn).
		OnScroll(func(to int) tea.Cmd {
			if to >= m.tall.total()-l.h {
				m.ScrollToEnd()
				return nil
			}
			u, row := m.tall.at(to)
			m.goTo(place{u, row})
			return nil
		})
}

// top returns about which row of the whole is at the top.
func (m *Model) top() int { return m.tall.above(m.laid.first) + m.laid.cut }

// latest returns the button that goes to the end. right is how far it's from the side.
func (m *Model) latest(right int) bloom.LayerNode {
	st := m.laid.st
	text := "latest"
	if n := m.Unseen(); n > 0 {
		text = strconv.Itoa(n) + " new"
	}
	if st.LatestMark != "" {
		text = st.LatestMark + " " + text
	}
	button := bloom.Text(text).Style(st.Latest).HoverStyle(st.LatestHover).NoWrap().ID(m.id.Sub("latest")).
		On(on.Down(func() tea.Cmd { m.ScrollToEnd(); return nil }))
	return bloom.Layer(button).Anchor(bloom.End, bloom.End).Offset(-right, 0)
}

// chip returns the button that copies the message under the pointer, for a look that has no
// names and so nowhere else to put it.
func (m *Model) chip(right int) *bloom.LayerNode {
	l, st := &m.laid, m.laid.st
	if st.Names || st.Copy.Text == "" || m.hover < l.first || m.hover > l.last || m.hover >= len(m.units) {
		return nil
	}
	u := m.hover
	e := m.units[u].e
	if e.Text() == "" {
		return nil
	}
	y := m.rowOf(e.first)
	if e.index > 0 {
		y += st.Gap
	}
	text, look := st.Copy.Text, st.Latest
	if m.copied == e.first && m.now().Before(m.until) {
		text = st.Copied.Text
	}
	button := bloom.Text(text).Style(look).HoverStyle(st.LatestHover).NoWrap().ID(m.id.Sub("copy")).On(
		on.Down(func() tea.Cmd { return m.copy(e.first, e.Text()) }),
		on.Hover(func(over bool) tea.Cmd {
			if m.hover = u; !over {
				m.hover = -1
			}
			return nil
		}),
	)
	layer := bloom.Layer(button).Anchor(bloom.End, bloom.Start).Offset(-right, max(y, 0))
	return &layer
}

// pin returns the line that has the user's message, if the answer to it is in sight and it
// isn't.
func (m *Model) pin() bloom.Child {
	l := &m.laid
	if !m.opts.Pin || len(m.units) == 0 || l.h < 6 {
		return nil
	}
	for i := m.units[l.first].e.index; i >= 0; i-- {
		e := m.entries[i]
		if e.role != User {
			continue
		}
		if e.end() >= l.first {
			return nil
		}
		text, _, _ := strings.Cut(strings.TrimSpace(e.Text()), "\n")
		line := bloom.Row(
			bloom.Fixed(m.method.StringWidth(l.st.PinMark.Text), mark(l.st.PinMark)),
			bloom.Fill(bloom.Text(clean(text)).Style(l.st.Pin.Padding(0)).Truncate()),
		)
		return bloom.Box(l.st.Pin, line).ID(m.id.Sub("pin")).On(on.Down(func() tea.Cmd { m.ScrollTo(e.index); return nil }))
	}
	return nil
}

// item returns a unit for the list. One that's partly in sight has only those rows laid out.
func (m *Model) item(u int) bloom.Child {
	if u == len(m.units) && m.laid.blank > 0 {
		return bloom.Column(bloom.Fixed(m.laid.blank, nil))
	}
	if u >= len(m.units) {
		return nil // it was removed since the last frame
	}
	rows := m.rows(u)
	if rows == 0 {
		return nil
	}
	l := &m.laid
	from, to := 0, rows
	if u >= l.first && u <= l.last {
		at := m.tall.above(u) - m.tall.above(l.first) - l.cut
		if a, b := max(-at, 0), min(rows, l.h-at); a < b {
			from, to = a, b
		}
	} else if len(m.kept) > 4*keepViews {
		// It's for what's copied, which can be all of the conversation.
		m.frame++
		m.forget(keepViews)
	}
	x := &m.units[u]
	full := max(m.measured(u), rows)
	if x.part >= 0 && m.turning(u) != nil {
		_, full = m.segsOf(u, full)
	}
	child := m.unitChild(u, full, from, to)
	if full > rows {
		// It's unfolding, and a layout with less room would squeeze it.
		child = bloom.Scroll(bloom.Column(bloom.Fixed(full, child)), 0)
	}
	return bloom.Column(bloom.Fixed(rows, child)).On(on.Hover(func(over bool) tea.Cmd {
		if over {
			m.hover = u
		} else if m.hover == u {
			m.hover = -1
		}
		return nil
	})).ID(m.unitID(x))
}

func (m *Model) unitID(x *unit) bloom.ID {
	return m.id.Sub("unit").Sub(strconv.Itoa(x.e.index)).Sub(strconv.Itoa(int(x.part)))
}

// emptyRow is a row that's an empty line in what's copied.
var emptyRow = bloom.Text(" ")

// unitChild returns the rows of a unit from one up to another, in the place that they have. It's
// so many rows tall in all.
func (m *Model) unitChild(u, full, from, to int) bloom.Child {
	x, st := &m.units[u], m.laid.st
	e, role := x.e, m.roleOf(x.e)
	var rows []bloom.Child
	out := 0 // the rows over the panel
	switch x.part {
	case nameUnit:
		if e.index > 0 {
			out = st.Gap
		}
		if top := role.Panel.GetPaddingTop(); top > 0 {
			rows = append(rows, bloom.Fixed(top, nil))
		}
		if st.Names {
			rows = append(rows, m.nameRow(u))
		}
	case endUnit:
		if m.works(e) {
			if m.worded(e) && st.PartGap > 0 {
				rows = append(rows, bloom.Fixed(st.PartGap, nil))
			}
			rows = append(rows, m.workRow(e))
		}
		if end := role.Panel.GetPaddingBottom(); end > 0 {
			rows = append(rows, bloom.Fixed(end, nil))
		}
	default:
		if x.gap > 0 {
			rows = append(rows, bloom.Fixed(int(x.gap), emptyRow))
		}
		rows = m.partRows(u, rows, from, to)
	}
	tall := full - out
	body := bloom.Row(
		bloom.Fixed(role.railWidth(m.method), m.rail(u, tall, max(from-out, 0), to-out)),
		bloom.Fill(bloom.Column(rows...)),
	)
	panel := lipgloss.NewStyle().PaddingLeft(role.Panel.GetPaddingLeft()).PaddingRight(role.Panel.GetPaddingRight())
	if bg := role.Panel.GetBackground(); style.HasColor(bg) {
		panel = panel.Background(bg)
	}
	if out == 0 {
		return bloom.Box(panel, body)
	}
	// It starts where the text does, for when it's selected.
	gap := bloom.Fixed(out, bloom.Row(bloom.Fixed(role.railWidth(m.method), nil), bloom.Fill(emptyRow)))
	if tall == 0 {
		return gap
	}
	return bloom.Column(gap, bloom.Fixed(tall, bloom.Box(panel, body)))
}

// rail returns what's before the rows of a unit, which is rows tall. Only those from one up to
// another are drawn.
func (m *Model) rail(u, rows, from, to int) bloom.Child {
	x := &m.units[u]
	role := m.roleOf(x.e)
	look, first := role.Rail, role.Mark
	if m.cur >= 0 && m.cur < len(m.units) && m.units[m.cur].e == x.e && m.laid.lit {
		look.Style, first.Style = role.RailCurrent, role.RailCurrent
	}
	if first.Text == "" || !m.leads(u) {
		first = look
	}
	at := int(x.gap) // the first row that isn't empty
	if x.part < 0 {
		at = 0
	}
	if look.Text == first.Text {
		if strings.TrimSpace(look.Text) == "" {
			return nil
		}
		return bloom.Column(bloom.Fixed(from, nil), bloom.Fixed(max(to-from, 0), m.column(look)))
	}
	return bloom.Column(
		bloom.Fixed(at, m.column(look)), bloom.Fixed(1, mark(first)), bloom.Fixed(max(rows-at-1, 0), m.column(look)),
	)
}

// leads reports whether a unit has the first line of its message.
func (m *Model) leads(u int) bool {
	x := &m.units[u]
	switch x.part {
	case nameUnit:
		return m.laid.st.Names
	case endUnit:
		return !m.laid.st.Names && !m.worded(x.e) && m.works(x.e)
	}
	if m.laid.st.Names {
		return false
	}
	for i := range x.part {
		if !x.e.hides(int(i)) {
			return false
		}
	}
	return true
}

// mark returns a glyph that isn't a part of the text. Put it in a slot as wide as it is.
func mark(g Glyph) bloom.Child { return ink(g.Style.Render(g.Text)) }

// ink returns a styled line that isn't a part of the text, so a selection leaves it out.
func ink(s string) bloom.Child { return bloom.Text(s).NoWrap().Unselectable() }

// fixedInk returns a line in a slot that's as wide as it is.
func (m *Model) fixedInk(s string) bloom.SlotNode {
	return bloom.Fixed(m.method.StringWidth(s), ink(s))
}

// column returns a glyph that's repeated down its slot.
func (m *Model) column(g Glyph) bloom.Child {
	if strings.TrimSpace(g.Text) == "" {
		return nil
	}
	return bloom.Drawable(repeated{canvas.Parse(g.Style.Render(g.Text), m.method)})
}

// repeated is a row that's on every row of what it's drawn in.
type repeated struct{ row *canvas.Canvas }

// Draw implements [uv.Drawable].
func (r repeated) Draw(s uv.Screen, in uv.Rectangle) {
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := range min(r.row.Width(), in.Dx()) {
			if c := r.row.CellAt(x, 0); c != nil && c.Width > 0 {
				s.SetCell(in.Min.X+x, y, c)
			}
		}
	}
}

// called returns what a message's sender is called.
func (e *Entry) called() string {
	switch {
	case e.name != "":
		return clean(e.name)
	case e.role == User:
		return "you"
	}
	return e.role.String()
}

func (m *Model) nameRow(u int) bloom.Child {
	e, st := m.units[u].e, m.laid.st
	role := m.roleOf(e)
	look := role.Name
	if u == m.cur && m.laid.lit {
		look = look.Underline(true)
	}
	parts := []bloom.Child{bloom.Auto(bloom.Text(e.called()).Style(look).Truncate())}
	if m.opts.Times && !e.time.IsZero() {
		parts = append(parts, m.fixedInk(" "+st.Time.Render(e.time.Format("15:04"))))
	}
	parts = append(parts, bloom.Fill(nil))
	if c := m.copyButton(u, e.Text); c != nil {
		parts = append(parts, c)
	}
	return bloom.Fixed(1, bloom.Row(parts...))
}

// copyButton returns the button that copies text from a unit, while the pointer or the keys
// are on that or its message, or nil.
func (m *Model) copyButton(u int, text func() string) bloom.Child {
	x, st := &m.units[u], m.laid.st
	w := m.copyWidth()
	if w == 0 {
		return nil
	}
	if m.copied == u && m.now().Before(m.until) {
		return bloom.Fixed(w, ink(strings.Repeat(" ", w-m.method.StringWidth(st.Copied.Text))+st.Copied.Style.Render(st.Copied.Text)))
	}
	near := func(v int) bool {
		if v < 0 || v >= len(m.units) || m.units[v].e != x.e {
			return false
		}
		return v == u || x.part == nameUnit
	}
	if !near(m.hover) && (!m.laid.lit || !near(m.cur)) {
		return bloom.Fixed(w, nil)
	}
	button := bloom.Text(st.Copy.Text).Style(st.Copy.Style).HoverStyle(st.CopyHover).NoWrap().ID(m.unitID(x).Sub("copy")).
		On(m.tap(func() tea.Cmd { return m.copy(u, text()) }))
	return bloom.Fixed(w, bloom.Row(bloom.Fill(nil), bloom.Auto(button))).Unselectable()
}

// workRow says that a message is being written, and for how long.
func (m *Model) workRow(e *Entry) bloom.Child {
	st := m.laid.st
	parts := []bloom.Child{m.fixedInk(m.statusMark(Running) + " "), m.shining(m.working, st.Working)}
	if d := m.now().Sub(e.started).Truncate(time.Second); d > 0 && m.opts.Times {
		parts = append(parts, m.fixedInk(" "+st.Took.Render(lasted(d))))
	}
	return bloom.Fixed(1, bloom.Row(parts...))
}

// shining returns a label that light runs over, if that much moves.
func (m *Model) shining(s string, look lipgloss.Style) bloom.Child {
	label := m.fixedInk(look.Render(s))
	if c := m.laid.st.Shine; m.opts.Effects == Lively && m.smooth() && c != nil {
		t := float64(m.now().UnixNano()%int64(shineEvery)) / float64(shineEvery)
		return bloom.Fixed(m.method.StringWidth(s), bloom.Transition(t, label, shine{c}))
	}
	return label
}

// statusMark returns the mark of a call.
func (m *Model) statusMark(s Status) string {
	st := m.laid.st
	g := &st.Status[min(s, Canceled)]
	if s == Running && m.turns() && st.Spin.Len() > 0 {
		at := time.Duration(m.now().UnixNano() % int64(st.Spin.Period()))
		return g.Style.Render(st.Spin.Text(st.Spin.Index(at)))
	}
	return g.Style.Render(g.Text)
}

// lasted returns d in as few characters as tell enough.
func lasted(d time.Duration) string {
	switch {
	case d < time.Second && d >= 0:
		if d < 50*time.Millisecond {
			return strconv.Itoa(int(d.Milliseconds())) + "ms"
		}
		return strconv.FormatFloat(d.Seconds(), 'f', 1, 64) + "s"
	case d < 10*time.Second && d%time.Second != 0:
		return strconv.FormatFloat(d.Seconds(), 'f', 1, 64) + "s"
	case d < time.Minute:
		return strconv.Itoa(int(d.Seconds())) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m " + strconv.Itoa(int(d.Seconds())%60) + "s"
	}
	return strconv.Itoa(int(d.Hours())) + "h " + strconv.Itoa(int(d.Minutes())%60) + "m"
}

// partRows adds the rows of a part to rows. Those out of from and to aren't drawn.
func (m *Model) partRows(u int, rows []bloom.Child, from, to int) []bloom.Child {
	x := &m.units[u]
	e, i := x.e, int(x.part)
	v := m.viewOf(e.parts[i])
	segs, _ := m.segsOf(u, v.rows+int(x.gap))
	in := 0
	if _, n := e.group(i); n > 1 {
		in = groupIndent
	}
	at := int(x.gap)
	for j := range segs {
		s := &segs[j]
		// One that's out of sight still has a row, so that a selection can start or end in
		// it, and so that what's copied has it.
		a := min(max(from-at, 0), s.rows-1)
		b := min(max(to-at, a+1), s.rows)
		at += s.rows
		c := m.segment(u, v, segs, j, a, b)
		if in > 0 && s.kind != groupSeg {
			c = bloom.Row(bloom.Fixed(in, nil), bloom.Fill(c))
		}
		if a == 0 && b == s.rows {
			rows = append(rows, bloom.Fixed(s.rows, bloom.Column(bloom.Fixed(0, nil), bloom.Fixed(s.rows, c))))
			continue
		}
		rows = append(rows, bloom.Fixed(s.rows, bloom.Column(bloom.Fixed(a, nil), bloom.Fixed(b-a, c))))
	}
	return rows
}

// segment returns the rows from a up to b of segs[j], which are those of unit u.
func (m *Model) segment(u int, v *view, segs []seg, j, a, b int) bloom.Child {
	s := &segs[j]
	x, st := &m.units[u], m.laid.st
	e, p := x.e, x.of()
	w := m.room(e, m.laid.w)
	if _, n := e.group(int(x.part)); n > 1 && s.kind != groupSeg {
		w -= groupIndent
	}
	in := m.indent(w)
	switch s.kind {
	case proseSeg:
		switch prose := v.prose.(type) {
		case *plain:
			m.markIn(prose.flow, p, inText, 0)
		case Finder:
			prose.Mark(m.matching(p, inProse))
		}
		return v.prose.Part(a, b)
	case headSeg:
		return m.headLine(u, w, s, a, b)
	case groupSeg:
		return m.groupHead(u)
	case outputSeg:
		look := &st.Output
		if p.kind == reasoningPart {
			look = &st.Thoughts
		}
		m.markIn(s.flow, p, inText, s.first)
		fw := m.inner(w)
		if s.num > 0 {
			n := numberWidth(p.lastNumber())
			return m.under(in, w, fw, s.flow.view(max(fw-n, 1), s.from+a, look, st.Code).Gutter(n, func(r bloom.GutterRow) string {
				if r.Line < 0 || r.Continued {
					return ""
				}
				t := strconv.Itoa(s.num + r.Line)
				return st.Number.Render(strings.Repeat(" ", max(n-1-len(t), 0)) + t)
			}))
		}
		return m.under(in, w, fw, s.flow.view(fw, s.from+a, look, st.Code))
	case moreSeg:
		// It's a part of the text, so that what's copied says that it isn't all.
		button := bloom.Text(s.rest()).Style(st.More).HoverStyle(st.MoreHover).NoWrap().ID(m.unitID(x).Sub("more").Sub(strconv.Itoa(j))).
			On(m.tap(func() tea.Cmd { return m.toggle(u) }))
		return m.under(in, w, m.inner(w), bloom.Row(bloom.Auto(button)))
	case diffSeg:
		v.diff.Mark(m.matching(p, inDiff))
		return bloom.Row(bloom.Fixed(in, nil), bloom.Fill(v.diff.Part(a, b)))
	case imageSeg:
		if p.kind == imagePart {
			in = 0
		}
		if s.cols == 0 {
			return bloom.Row(bloom.Fixed(in, nil), bloom.Fixed(2, ink(st.More.Render("▣"))),
				bloom.Fill(bloom.Text(clean(s.pic.AltText())).Style(st.More).Truncate()))
		}
		return bloom.Scroll(bloom.Column(bloom.Fixed(s.rows, bloom.Row(
			bloom.Fixed(in, nil), bloom.Fixed(s.cols, s.pic.Max(s.cols, s.rows)),
		))), a)
	case noticeSeg:
		return m.notice(p, w)
	case widgetSeg:
		return p.own.Child
	}
	return nil
}

// lastNumber returns the number of the last line of what came back.
func (p *part) lastNumber() int {
	ends := len(p.text) - len(strings.TrimRight(p.text, "\n"))
	return p.tool.Line + p.size.lines - 1 - ends
}

// rest says how much doesn't show.
func (s *seg) rest() string {
	switch {
	case s.more == 0 && s.over: // the line that shows is long
		return "… the start of the line"
	case s.more == 0:
		return "… the rest of the line"
	}
	text := "… " + strconv.Itoa(s.more)
	if s.over {
		text += " earlier"
	} else {
		text += " more"
	}
	if s.more == 1 {
		return text + " line"
	}
	return text + " lines"
}

// markIn has the matches of a search marked in a text of p that starts with line first.
func (m *Model) markIn(f *flow, p *part, in spotKind, first int) {
	st := m.laid.st
	f.found = found{what: m.find.what, match: st.Match, current: st.MatchCurrent}
	if sp := m.current(p); sp.in == in {
		sp.line -= first
		f.found.at = sp
	}
}

// under returns what's under a name and wide columns wide, with a line down its side. A layout
// can try other widths for what has none, and a long line would be wrapped again for each.
func (m *Model) under(in, w, wide int, c bloom.Child) bloom.Child {
	return bloom.Row(bloom.Fixed(in, nil), bloom.Fixed(m.bar(w), m.column(m.laid.st.Bar)), bloom.Fixed(wide, c))
}

// notice returns a line with a notice in it.
func (m *Model) notice(p *part, w int) bloom.Child {
	n, st := &p.note, m.laid.st
	look := st.Notice(n.Tone)
	text := m.marked(clean(n.Text), look, m.current(p))
	if n.Tone != style.Neutral {
		text = look.Render(tones.Glyph(n.Tone)+" ") + text
	}
	rest := w - m.method.StringWidth(text) - 2
	line := ""
	if rest > 0 && st.NoticeLine.Text != "" {
		line = st.NoticeLine.Style.Render(strings.Repeat(st.NoticeLine.Text, rest/m.method.StringWidth(st.NoticeLine.Text)))
	}
	return bloom.Row(bloom.Auto(bloom.Text(text).Truncate()), bloom.Fixed(1, nil), bloom.Fill(ink(line)))
}

// tap returns a handler for a click on something in the text. That of [on.Click] waits there
// until it can't be a double click anymore, which selects a word. This one doesn't, so that
// what's unfolded does so at once. A double click unfolds it and folds it again.
func (m *Model) tap(fn func() tea.Cmd) on.Handler {
	return on.Mouse(func(e on.Event) tea.Cmd {
		at := image.Pt(e.Msg.Mouse().X, e.Msg.Mouse().Y)
		switch msg := e.Msg.(type) {
		case tea.MouseClickMsg:
			m.pressed, m.down = at, msg.Button == tea.MouseLeft
			return nil
		case tea.MouseReleaseMsg:
			if down := m.down; down {
				if m.down = false; at == m.pressed {
					return fn()
				}
			}
		}
		return on.Pass
	})
}

// arrow returns what's before something that can be unfolded.
func (m *Model) arrow(u int, can, open bool) string {
	st := m.laid.st
	g := st.Fold
	if open {
		g = st.Unfold
	}
	w := max(m.method.StringWidth(st.Fold.Text), m.method.StringWidth(st.Unfold.Text))
	if w == 0 {
		return ""
	}
	if !can {
		return strings.Repeat(" ", w+1)
	}
	if u == m.cur && m.laid.lit {
		g.Style = st.Current
	}
	return g.Style.Render(g.Text) + strings.Repeat(" ", w+1-m.method.StringWidth(g.Text))
}

// headLook returns the style of the name on a line that can be unfolded.
func (m *Model) headLook(u int, can bool, look lipgloss.Style) lipgloss.Style {
	st := m.laid.st
	switch {
	case u == m.cur && m.laid.lit:
		return style.Onto(st.Current, look)
	case u == m.hover && can:
		return style.Onto(st.Hover, look)
	}
	return look
}

// line makes the row of something that can be unfolded: lead is before its name, text is the
// name and what's after it, and notes say how it went.
func (m *Model) line(lead string, text bloom.Child, notes string, can bool, toggle func() tea.Cmd, more ...bloom.Child) bloom.Child {
	parts := []bloom.Child{m.fixedInk(lead), bloom.Auto(text)}
	if notes != "" {
		parts = append(parts, bloom.Fixed(2, nil), m.fixedInk(notes))
	}
	return m.opens(bloom.Fixed(1, bloom.Row(append(append(parts, bloom.Fill(nil)), more...)...)), can, toggle)
}

// opens has a click on row unfold something, if it can be.
func (m *Model) opens(row bloom.SlotNode, can bool, toggle func() tea.Cmd) bloom.Child {
	if can {
		return row.On(m.tap(toggle))
	}
	return row
}

// leadWidth returns how wide what's before the name of a tool is.
func (m *Model) leadWidth() int {
	st := m.laid.st
	n := m.method.StringWidth(st.Status[Done].Text) + 1
	if w := max(m.method.StringWidth(st.Fold.Text), m.method.StringWidth(st.Unfold.Text)); w > 0 {
		n += w + 1
	}
	return n
}

// headLine returns the line of a call or a thought, in w columns. That of a command has a row
// for each of those that show of it, and those from a up to b are drawn.
func (m *Model) headLine(u, w int, s *seg, a, b int) bloom.Child {
	x, st := &m.units[u], m.laid.st
	e, i := x.e, int(x.part)
	p := e.parts[i]
	t := p.tool
	can := m.foldable(e, i)
	first, n := e.group(i)
	if n > 1 && first == i {
		can = p.text != "" // the group's own line is for the rest
	}
	toggle := func() tea.Cmd { return m.toggle(u) }
	if p.kind == reasoningPart {
		lead := m.arrow(u, can, m.reasoning(p) >= Preview)
		look := m.headLook(u, can, st.Reasoning)
		if p.tail {
			took := ""
			if d := m.now().Sub(t.Started).Truncate(time.Second); d > 0 && m.opts.Times {
				took = st.Took.Render(lasted(d))
			}
			return m.line(lead, m.shining("Thinking", look), took, can, toggle)
		}
		text := "Thought"
		if took := t.Took.Round(100 * time.Millisecond); took > 0 && m.opts.Times {
			text += " for " + lasted(took)
		}
		return m.line(lead, ink(look.Render(text)), "", can, toggle)
	}

	called := clean(t.Name)
	name := m.headLook(u, can, st.Tool).Render(called)
	lead := m.arrow(u, can, m.detail(p) >= Preview || len(t.Diff) > 0 && m.diffs(p) >= Preview) + m.statusMark(t.Status) + " "
	left := w - m.method.StringWidth(lead) - m.method.StringWidth(called) - 2
	var copies bloom.Child
	if w >= narrow && (m.has(p) || t.Arg != "") {
		copies = m.copyButton(u, p.copies)
	}
	if s.flow == nil {
		if t.Arg != "" {
			name += " " + m.marked(clean(t.Arg), st.Arg, m.current(p))
		}
		return m.line(lead, bloom.Text(name).Truncate(), m.notes(p, left), can, toggle, copies)
	}

	// The command is a column of its own, so that what's selected of it is as it was. What's
	// after it is beside its first row, and not in the row itself, since the others can be
	// longer.
	m.markIn(s.flow, p, inArg, 0)
	cols := m.commandWidth(t, w)
	at := m.method.StringWidth(lead) + m.method.StringWidth(called) + 1
	text := bloom.Row(bloom.Fixed(m.method.StringWidth(lead), ink(lead)),
		bloom.Fixed(at-1-m.method.StringWidth(lead), bloom.Column(bloom.Fixed(1, bloom.Text(name).NoWrap()))),
		bloom.Fixed(1, nil), bloom.Fixed(cols, s.flow.view(cols, 0, &st.Arg, st.Code)))
	if a > 0 {
		// The name is out of sight, but what's copied still has it.
		return m.opens(bloom.Fixed(b-a, bloom.Scroll(bloom.Column(bloom.Fixed(b, text)), a)), can, toggle)
	}
	end := at + firstRow(t.Arg, cols, m.method)
	var layers []bloom.LayerNode
	beside := func(x int, s string) {
		layers = append(layers, bloom.Layer(ink(s)).Anchor(bloom.Start, bloom.Start).Offset(x, 0).Size(m.method.StringWidth(s), 1))
	}
	if s.more > 0 || s.rows > 1 {
		if end += 2; s.rows == 1 {
			beside(end-1, st.Arg.Render("…"))
		}
	}
	right := 0
	if copies != nil {
		right = m.copyWidth()
		layers = append(layers, bloom.Layer(copies).Anchor(bloom.Start, bloom.Start).Offset(w-right, 0).Size(right, 1))
	}
	if notes := m.notes(p, w-right-end-2); notes != "" {
		beside(end+2, notes)
	}
	return m.opens(bloom.Fixed(b-a, bloom.Overlay(text, layers...)), can, toggle)
}

// firstRow returns how wide the first row of a text is that wraps at w columns.
func firstRow(s string, w int, method ansi.Method) int {
	s, _, _ = strings.Cut(s, "\n")
	s = strings.ReplaceAll(s, "\t", strings.Repeat(" ", tabWidth))
	if n := method.StringWidth(s); n <= w {
		return n
	}
	row := fit.Clip(s, w, "", method)
	if i := strings.LastIndexByte(row, ' '); i > 0 && s[len(row)] != ' ' {
		row = row[:i]
	}
	return method.StringWidth(strings.TrimRight(row, " "))
}

// notes says how a call went, in w columns. What matters least is left out first.
func (m *Model) notes(p *part, w int) string {
	t, st := p.tool, m.laid.st
	var out []string
	if len(t.Diff) > 0 {
		added, removed := 0, 0
		for i := range t.Diff {
			a, r := t.Diff[i].Stat()
			added, removed = added+a, removed+r
		}
		if added > 0 {
			out = append(out, st.Status[Done].Style.Render("+"+strconv.Itoa(added)))
		}
		if removed > 0 {
			out = append(out, st.Status[Failed].Style.Render("−"+strconv.Itoa(removed)))
		}
	}
	if t.Note != "" {
		look := st.Note
		switch t.Status {
		case Failed:
			look = st.NoteFailed
		case Waiting:
			look = st.Status[Waiting].Style
		case Done, Queued, Running, Canceled:
		}
		out = append(out, look.Render(clean(t.Note)))
	} else if s := t.Status; s == Queued || s == Waiting || s == Canceled {
		out = append(out, st.Note.Render(s.String()))
	}
	if m.opts.Times {
		switch {
		case t.Status == Running && !t.Started.IsZero():
			if d := m.now().Sub(t.Started).Truncate(time.Second); d > 0 {
				out = append(out, st.Took.Render(lasted(d)))
			}
		case t.Status.Ended() && t.Took > 0:
			out = append(out, st.Took.Render(lasted(t.Took)))
		}
	}
	for len(out) > 0 {
		s := strings.Join(out, " ")
		if m.method.StringWidth(s) <= w {
			return s
		}
		out = out[:len(out)-1]
	}
	return ""
}

// copies returns what copying a part gives: what came back, or what changed, or else what
// was asked for.
func (p *part) copies() string {
	switch {
	case p.kind != toolPart:
		return p.text
	case len(p.tool.Diff) > 0:
		return patch(p.tool.Diff)
	case p.text != "":
		return ansi.Strip(p.text)
	}
	return p.tool.Arg
}

// groupHead returns the line of a group of calls.
func (m *Model) groupHead(u int) bloom.Child {
	x, st := &m.units[u], m.laid.st
	e := x.e
	first, n := e.group(int(x.part))
	p := e.parts[first]
	calls := e.parts[first : first+n]
	var took time.Duration
	s := Done
	for _, c := range calls {
		took += c.tool.Took
		if c.tool.Status == Failed {
			s = Failed
		}
	}
	text := m.headLook(u, true, st.Tool).Render(summary(calls))
	// What the first call was for stays there once they're unfolded, so that what's after it does.
	if arg := clean(calls[0].tool.Arg); arg != "" {
		text += " " + m.marked(arg, st.Arg, spot{})
		if n > 1 {
			text += st.Arg.Render(" +" + strconv.Itoa(n-1))
		}
	}
	notes := ""
	if took > 0 && m.opts.Times {
		notes = st.Took.Render(lasted(took))
	}
	lead := m.arrow(u, true, m.unfolded(p)) + m.statusMark(s) + " "
	return m.line(lead, bloom.Text(text).Truncate(), notes, true, func() tea.Cmd { return m.toggleGroup(u) })
}

// done says what calls of a kind did: one, or several of them.
var done = [...][2]string{
	Other: {"used a tool", "used % tools"}, Run: {"ran a command", "ran % commands"},
	Read: {"read a file", "read % files"}, List: {"listed a directory", "listed % directories"},
	Search: {"searched once", "searched % times"}, Edit: {"changed a file", "changed % files"},
	Fetch: {"fetched a page", "fetched % pages"}, Delegate: {"delegated a task", "delegated % tasks"},
}

// summary says what calls did, in the order that they started to.
func summary(calls []*part) string {
	var count [len(done)]int
	var order []Kind
	for _, c := range calls {
		k := min(c.tool.Kind, Delegate)
		count[k]++
		if count[k] == 1 {
			order = append(order, k)
		}
	}
	var b strings.Builder
	for i, k := range order {
		if i > 0 {
			b.WriteString(", ")
		}
		if n := count[k]; n == 1 {
			b.WriteString(done[k][0])
		} else {
			b.WriteString(strings.Replace(done[k][1], "%", strconv.Itoa(n), 1))
		}
	}
	s := b.String()
	return strings.ToUpper(s[:1]) + s[1:]
}

// handlers returns the bindings, if the conversation takes keys.
func (m *Model) handlers() []key.Handler { return append(m.bindings(), m.extra...) }
