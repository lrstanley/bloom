// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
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
	// leastKeys is how many cells the column of keys needs. With fewer, they go under the
	// label. With wantedKeys, there's room for the IDs too.
	leastKeys, wantedKeys = 18, 30
	// maxDefault is how many cells of the default keys show beside a binding.
	maxDefault = 16
	// typedWidth is how wide the field is that a key is typed in.
	typedWidth = 24
	// footerFrom is the height from which there's a footer, and roomyFrom the one from which
	// there's a blank line under the search.
	footerFrom, roomyFrom = 10, 18
)

// Layout implements [bloom.Child]. The editor fills the space it's given. It lays out only the
// bindings in sight.
//
// Layout doesn't change the editor. The handlers it makes do, when they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	if method := ctx.WidthMethod(); method != m.method {
		m.method = method
		m.measure()
	}
	if m.rowKeys.Sync() {
		m.applyKeys()
	}
	shown := drawfocus.Shown(ctx, m.Focused(), m.focus)
	frame := st.Frame
	switch {
	case m.boxed && shown:
		frame = ctx.Theme().Frame(style.Neutral, style.Focus)
	case m.boxed:
		frame = ctx.Theme().Frame(style.Neutral, style.Idle)
	case shown:
		frame = st.FrameFocused
	}
	edged := frame.GetBorderTopSize() > 0
	w := ctx.Width() - frame.GetHorizontalFrameSize()
	h := ctx.Height() - frame.GetVerticalFrameSize()

	parts := []bloom.Child{bloom.Fixed(1, m.toolbar(st, w, !edged))}
	if h >= roomyFrom {
		parts = append(parts, bloom.Fixed(1, nil))
	}
	var body bloom.Child = m.list
	if len(m.entries) == 0 {
		body = m.nothing(st)
	}
	parts = append(parts, bloom.Fill(body))
	if !m.noFooter && h >= footerFrom {
		parts = append(parts, bloom.Fixed(2, m.footer(st, w)))
	}

	node := bloom.Box(frame, bloom.Column(parts...)).ID(m.id)
	if edged && m.title != "" {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.title+" ").Style(style.Onto(st.Title, edge)).Truncate())
	}
	// With the model's focus, the Root routes keys to the node only while it has the focus.
	// With its own, the editor takes keys only while it's focused.
	switch {
	case m.focus != nil:
		node = node.Keys(m.handlers()...).Focusable()
	case m.focused:
		node = node.Keys(m.handlers()...)
	default:
		node = node.On(on.Down(m.Focus))
	}
	return node
}

// toolbar is the line above the bindings: the title if it isn't on the box, the search, and
// how many are rebound.
func (m *Model) toolbar(st *Styles, w int, titled bool) bloom.Child {
	var parts []bloom.Child
	if titled && m.title != "" {
		parts = append(parts, bloom.Auto(bloom.Text(m.title).Style(st.Title).NoWrap()))
	}
	if m.mode == recordMode && m.rec.id == "" {
		text := "press a key to find…"
		if p := m.rec.pressed(); p != "" {
			text = key.Format(p) + " …"
		}
		parts = append(parts, bloom.Fill(bloom.Text(text).Style(st.Text.Waiting).Truncate()).On(on.Click(func() tea.Cmd { m.cancel(); return nil })))
	} else {
		parts = append(parts, bloom.Fill(m.search).On(on.Down(m.OpenSearch)))
	}
	parts = append(parts, m.info(st, w)...)
	return bloom.Row(bloom.Fixed(1, nil), bloom.Fill(bloom.Row(parts...).Gap(2)), bloom.Fixed(1, nil))
}

// info is what's at the end of the line above the bindings.
func (m *Model) info(st *Styles, w int) []bloom.Child {
	show := func(node bloom.TextNode, s string) bloom.Child {
		return bloom.Fixed(min(m.method.StringWidth(s), max(w/2, 1)), node.Truncate())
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
		if b := m.keys.Get().Retry; b.Enabled() {
			if more := s + " · " + b.Glyph() + " retry"; m.method.StringWidth(more) <= w/2 {
				s = more // or only the error, which a click retries too
			}
		}
		return []bloom.Child{show(bloom.Text(s).Style(tone(style.Danger)).Tooltip(m.why.Error()).On(on.Click(m.Retry)), s)}
	case m.busy && m.now().Sub(m.since) >= savingAfter:
		return []bloom.Child{show(bloom.Text("saving…").Style(st.Info), "saving…")}
	case m.now().Before(m.note.until):
		s := m.note.text
		if m.note.tone == style.Success {
			s = "✓ " + s
		}
		return []bloom.Child{show(bloom.Text(s).Style(tone(m.note.tone)), s)}
	}

	var out []bloom.Child
	if m.clashes > 0 {
		s := st.Clash + " " + plural.Of(m.clashes, "conflict")
		if w < 64 {
			s = st.Clash + " " + strconv.Itoa(m.clashes)
		}
		out = append(out, show(bloom.Text(s).Style(st.Clashes).HoverStyle(style.Onto(st.InfoHover, st.Clashes)).
			Tooltip("Go to the next key that more than one binding has").On(on.Click(m.nextClash)), s))
	}
	set := countSet(m.rows)
	if set == 0 && !m.onlyBound {
		if s := plural.Of(len(m.rows), "binding"); m.clashes == 0 && w >= 48 {
			out = append(out, show(bloom.Text(s).Style(st.Info), s))
		}
		return out
	}
	s := st.Modified + " " + strconv.Itoa(set)
	if w >= 48 {
		s += " modified"
	}
	sty, tip := st.Info, "Show only what's modified"
	if m.onlyBound {
		s += " ×"
		sty, tip = st.InfoOn, "Show every binding"
	}
	return append(out, show(bloom.Text(s).Style(sty).HoverStyle(style.Onto(st.InfoHover, sty)).Tooltip(tip).
		On(on.Click(func() tea.Cmd { m.OnlyModified(!m.onlyBound); return nil })), s))
}

// nothing says that there are no bindings to show.
func (m *Model) nothing(st *Styles) bloom.Child {
	if m.empty != nil {
		return m.empty(m.query)
	}
	s := "No key bindings"
	again := m.keys.Get().ClearSearch.Glyph()
	switch {
	case m.query != "":
		s = "Nothing matches " + m.query
		if !strings.HasPrefix(m.query, `"`) {
			s = "Nothing matches “" + m.query + "”"
		}
	case m.onlyBound:
		s = "Nothing is modified"
	default:
		again = ""
	}
	lines := []bloom.Child{bloom.Auto(bloom.Text(s).Style(st.Empty))}
	if again != "" {
		lines = append(lines, bloom.Auto(bloom.Text(again+" shows every binding").Style(st.FooterID)))
	}
	return bloom.Row(bloom.Fixed(gutter, nil), bloom.Fill(bloom.Column(lines...)))
}

// footer has what's known about what's under the cursor.
func (m *Model) footer(st *Styles, w int) bloom.Child {
	rule := bloom.Fixed(1, bloom.Rule(lipgloss.Border{Top: "─"}).Style(st.FooterRule))
	e := m.at()
	if e == nil {
		return bloom.Column(rule)
	}
	title, id, side := e.g.title, "", plural.Of(len(e.g.rows), "binding")
	if r := e.row; r != nil {
		title, id, side = r.b.Label, r.b.ID, "default "+m.written(r.b.Keys, st)
	}
	// Where there's no room for it all, the ID goes first.
	side = fit.Clip(side, max(w/2, 1), "…", m.method)
	room := w - 2 - m.method.StringWidth(title) - m.method.StringWidth(side) - 2
	head := []bloom.Child{bloom.Auto(bloom.Text(title).Style(st.FooterTitle).Truncate())}
	if id != "" && m.method.StringWidth(id) < room {
		head = append(head, bloom.Auto(bloom.Text(id).Style(st.FooterID).NoWrap()))
	}
	head = append(head, bloom.Fill(nil))
	if room >= 0 {
		head = append(head, bloom.Auto(bloom.Text(side).Style(st.FooterText).NoWrap()))
	}
	return bloom.Column(rule, bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), bloom.Fill(bloom.Row(head...).Gap(1)), bloom.Fixed(1, nil))))
}

// written returns keys as text.
func (m *Model) written(keys []string, st *Styles) string {
	if len(keys) == 0 {
		return st.Off
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = key.Format(k)
	}
	return strings.Join(out, ", ")
}

// labels writes the labels of bindings, with their IDs if full is set.
func (m *Model) labels(ids []string, full bool) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = m.byID[id].b.Label
		if full {
			out[i] += " (" + id + ")"
		}
	}
	if n := len(out); n > 1 {
		return strings.Join(out[:n-1], ", ") + " and " + out[n-1]
	}
	return strings.Join(out, "")
}

// render draws a row of the list.
func (m *Model) render(r collection.Row) bloom.Child {
	if r.Index >= len(m.entries) {
		return nil
	}
	i := r.Index
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		d := drawing{
			m: m, st: m.styles.Ref(ctx), e: &m.entries[i], w: ctx.Width(),
			cursor: r.Cursor, focused: r.Focused, hovered: r.Hovered,
		}
		d.paint()
		var node bloom.Child
		if d.e.row != nil {
			node = d.binding()
		} else {
			node = d.header()
			if i > 0 && d.st.GroupGap > 0 {
				node = bloom.Column(bloom.Fixed(d.st.GroupGap, nil), bloom.Auto(node))
			}
		}
		// With a width of its own, the list doesn't measure the row in a narrower space too.
		return bloom.Row(bloom.Fixed(ctx.Width(), node))
	})
}

// drawing draws a row of the list.
type drawing struct {
	m                        *Model
	st                       *Styles
	e                        *entry
	w                        int
	cursor, focused, hovered bool

	fill lipgloss.Style
	text *Text
}

// paint finds the row's fill and the styles of what's on it.
func (d *drawing) paint() {
	st := d.st
	d.fill, d.text = lipgloss.NewStyle(), &st.Text
	if d.e.row == nil {
		d.fill = st.Header
	}
	switch {
	case d.cursor && d.focused:
		d.fill, d.text = st.Cursor, &st.CursorText
		if d.hovered {
			d.fill = st.CursorHover
		}
	case d.cursor:
		d.fill = st.CursorBlurred
	case d.hovered:
		d.fill = st.Hover
	}
	if d.cursor || d.hovered || d.e.row == nil {
		onto := d.text.onto(d.fill)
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
	return bloom.Fixed(n, bloom.Box(lipgloss.NewStyle(), bloom.Text(d.st.Lead).Style(sty).NoWrap()).Opaque())
}

// header draws the row of a widget.
func (d *drawing) header() bloom.Child {
	m, st, g := d.m, d.st, d.e.g
	arrow := st.Folded
	if !g.closed || m.filtered() {
		arrow = st.Unfolded
	}
	cells := []bloom.Child{
		d.lead(),
		bloom.Auto(bloom.Text(arrow + " ").Style(style.Onto(st.FoldStyle, d.fill)).NoWrap()),
		bloom.Auto(bloom.Text(g.title).Style(style.Onto(st.HeaderText, d.fill)).Truncate()),
	}
	count, sty := "", style.Onto(st.Count, d.fill)
	n := g.set()
	switch {
	case m.query != "":
		count, sty = strconv.Itoa(g.hits)+" found", d.text.Help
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
		cells = append(cells, bloom.Auto(d.button(st.Reset+" reset all", "Reset all of "+g.title,
			func() tea.Cmd { return m.reset(g.rows, g.title) })), bloom.Fixed(1, nil))
	}
	k := d.e.key()
	return bloom.Box(d.fill, bloom.Row(cells...)).On(on.Click(func() tea.Cmd {
		m.pressed(k)
		return m.fold(g, !g.closed)
	}))
}

// pressed moves the cursor to the row with the given key, and the keys to the rows.
func (m *Model) pressed(k string) {
	m.cancel()
	if m.mode != rowsMode {
		m.setMode(rowsMode)
	}
	if r, ok := m.list.Cursor(); !ok || r.Key != k {
		m.list.SetCursor(k)
		m.moved()
	}
}

// button is a glyph or a text that does something when clicked.
func (d *drawing) button(text, tip string, fn func() tea.Cmd) bloom.TextNode {
	return bloom.Text(text).Style(d.text.Button).HoverStyle(d.text.ButtonHover).NoWrap().Tooltip(tip).On(on.Click(fn))
}

// binding draws a binding with its keys, and under it what's asked about them.
func (d *drawing) binding() bloom.Child {
	m, r := d.m, d.e.row
	room := d.w - gutter - 1 // for all but the gutter and a space at the end
	labelW := min(m.sizes.label, max(room*2/5, room-2-wantedKeys))
	beside := room - labelW - 2
	label := bloom.Text(match.Highlight(r.b.Label, d.e.label, d.text.Label, d.text.Match)).Truncate()
	head := []bloom.Child{d.lead(), bloom.Fixed(1, d.mark()), bloom.Fixed(1, nil)}

	var rows []bloom.Child
	if beside >= leastKeys {
		head = append(head, bloom.Fixed(labelW, label), bloom.Fixed(2, nil))
		if left := beside - m.sizes.id - 2; !m.hideIDs && left >= wantedKeys+maxDefault {
			id := bloom.Text(match.Highlight(r.b.ID, d.e.id, d.text.ID, d.text.Match)).Truncate()
			head = append(head, bloom.Fixed(m.sizes.id, id), bloom.Fixed(2, nil))
			beside = left
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(append(head, d.keys(beside)...)...)))
	} else {
		rows = append(rows,
			bloom.Fixed(1, bloom.Row(append(head, bloom.Fill(label), bloom.Fixed(1, nil))...)),
			bloom.Fixed(1, bloom.Row(append([]bloom.Child{d.lead(), bloom.Fixed(gutter-1, nil)}, d.keys(room)...)...)))
	}
	for _, line := range d.under(room) {
		rows = append(rows, bloom.Fixed(1, bloom.Row(d.lead(), bloom.Fixed(gutter-1, nil), bloom.Fill(line), bloom.Fixed(1, nil))))
	}
	return bloom.Box(d.fill, bloom.Column(rows...)).ID(m.id.Sub(r.b.ID))
}

// mark is what's before the label.
func (d *drawing) mark() bloom.Child {
	m, st, r := d.m, d.st, d.e.row
	if !r.set {
		return nil
	}
	glyph, tip := st.Modified, "Modified. Click to reset to "+m.written(r.b.Keys, st)+"."
	if !r.differs() {
		glyph, tip = st.Same, "Set to its default. Click to unset."
	}
	return bloom.Text(glyph).Style(d.text.Modified).NoWrap().HoverStyle(d.text.ButtonHover).Tooltip(tip).
		On(on.Click(func() tea.Cmd { return m.resetRow(r) }))
}

func (m *Model) resetRow(r *row) tea.Cmd {
	m.pressed(r.b.ID)
	return m.reset([]*row{r}, "")
}

// part is a piece of the column of keys.
type part struct {
	node bloom.Child
	w    int
	// spare is set if the part can be left out without saying so.
	spare bool
}

func (d *drawing) textPart(s string, node func(n bloom.TextNode) bloom.Child) part {
	n := bloom.Text(s).NoWrap()
	p := part{node: n, w: d.m.method.StringWidth(s)}
	if node != nil {
		p.node = node(n)
	}
	return p
}

// keys returns the cells of a binding's keys and what goes after them, in w cells.
func (d *drawing) keys(w int) []bloom.Child {
	m, st, r := d.m, d.st, d.e.row
	lit := d.cursor && d.focused
	busy := m.busyWith() == r.b.ID && m.mode != askMode
	keys := r.keys
	if m.mode == askMode && m.ask.id == r.b.ID {
		keys = m.ask.keys // as they'd be
	}

	parts := make([]part, 0, len(keys)+2)
	at := 0 // the part that has to be in sight
	for i, k := range keys {
		kbd, tip := &d.text.Keys, "Change "+key.Format(k)
		if others := r.clash[normal(k)]; len(others) > 0 {
			kbd, tip = &d.text.Taken, key.Format(k)+" is also "+m.labels(others, true)
		}
		switch {
		case busy && i == m.rec.slot:
			at = len(parts)
			parts = append(parts, d.taking(w))
			continue
		case m.mode == askMode && m.ask.id == r.b.ID && normal(k) == normal(m.ask.key):
			at, kbd = len(parts), &d.text.Pressed
		case lit && i == m.pick && m.mode == rowsMode:
			at, kbd = len(parts), &d.text.Picked
		}
		parts = append(parts, d.textPart(kbd.Render(k), func(n bloom.TextNode) bloom.Child {
			return n.Tooltip(tip).On(on.Click(func() tea.Cmd {
				m.pressed(r.b.ID)
				m.pick = i
				return m.Change()
			}))
		}))
	}
	switch {
	case busy && m.rec.slot >= len(keys):
		at = len(parts)
		parts = append(parts, d.taking(w))
	case len(keys) == 0:
		parts = append(parts, d.textPart(d.text.ID.Render(st.Off), nil))
	}
	add := " " + st.Add + " "
	switch {
	case busy:
	case m.mode == askMode || !lit && !d.hovered:
		// Its space stays, for what's after it not to move from under the pointer.
		parts = append(parts, part{w: m.method.StringWidth(add), spare: true})
	default:
		sty := d.text.Button
		if lit && m.pick >= len(keys) && m.mode == rowsMode {
			at, sty = len(parts), d.text.ButtonOn
		}
		p := d.textPart(add, func(n bloom.TextNode) bloom.Child {
			return n.Style(sty).HoverStyle(d.text.ButtonHover).Tooltip("Add a key").On(on.Click(func() tea.Cmd {
				m.pressed(r.b.ID)
				return m.Add()
			}))
		})
		p.spare = true
		parts = append(parts, p)
	}

	tail, tailW := d.tail(w)
	cells := d.fitted(parts, at, w-tailW)
	used := 0
	for _, p := range cells {
		used += p.w
	}
	out := make([]bloom.Child, 0, len(cells)+4)
	for _, p := range cells {
		out = append(out, bloom.Fixed(p.w, p.node))
	}
	other := d.clash(w - tailW - used - 2)
	if other == nil {
		other = d.slow(w - tailW - used - 2)
	}
	if other != nil {
		out = append(out, bloom.Fixed(1, nil), bloom.Auto(other))
	}
	out = append(out, bloom.Fill(nil))
	if tail != nil {
		out = append(out, bloom.Fixed(tailW, tail))
	}
	return append(out, bloom.Fixed(1, nil))
}

// fitted returns those of parts that fit in w cells with a space between them, among them the
// one at index at.
func (d *drawing) fitted(parts []part, at, w int) []part {
	more := part{node: bloom.Text("…").Style(d.text.Help).NoWrap().Tooltip(d.m.written(d.e.row.keys, d.st)), w: 1}
	from := 0
	for sum := width(parts[:min(at+1, len(parts))]); from < at && sum > w-4; from++ {
		sum -= parts[from].w + 1
	}
	var out []part
	used := 0
	add := func(p part) {
		if len(out) > 0 {
			out = append(out, part{w: 1})
			used++
		}
		out = append(out, p)
		used += p.w
	}
	if from > 0 {
		add(more)
	}
	for i, p := range parts[from:] {
		need := used + 1 + p.w
		if next := from + i + 1; next < len(parts) && !parts[next].spare {
			need += 2 // for what says that there are more
		}
		if need > w+1 && i > 0 {
			if !p.spare {
				add(more)
			}
			break
		}
		p.w = min(p.w, max(w-used-1, 1))
		add(p)
	}
	return out
}

func width(parts []part) int {
	n := 0
	for _, p := range parts {
		n += p.w + 1
	}
	return n
}

// taking is what's in the place of a key while that's pressed or typed.
func (d *drawing) taking(w int) part {
	m := d.m
	if m.mode == typeMode {
		return part{node: m.typed, w: max(min(typedWidth, w-6), 4)}
	}
	if p := m.rec.pressed(); p != "" {
		return d.textPart(d.text.Pressed.Render(p)+d.text.Waiting.Render(" …"), nil)
	}
	return d.textPart(d.text.Waiting.Render("press a key…"), nil)
}

// clash says which other bindings have a key of this one, in w cells.
func (d *drawing) clash(w int) bloom.Child {
	m, r := d.m, d.e.row
	if len(r.clash) == 0 || m.busyWith() == r.b.ID {
		return nil
	}
	var others []string
	for _, k := range r.keys {
		for _, id := range r.clash[normal(k)] {
			if !slices.Contains(others, id) {
				others = append(others, id)
			}
		}
	}
	s := d.st.Clash + " also " + m.labels(others, false)
	if w < m.method.StringWidth(s) {
		if s = d.st.Clash; w < m.method.StringWidth(s) {
			return nil
		}
	}
	return d.button(s, "Go to "+others[0], func() tea.Cmd { return m.show(others[0]) }).Style(d.text.Failed)
}

// slow says which sequence a key of this binding waits for, in w cells.
func (d *drawing) slow(w int) bloom.Child {
	m, r := d.m, d.e.row
	if len(r.waits) == 0 || m.busyWith() == r.b.ID {
		return nil
	}
	var seqs []string
	for _, x := range r.waits {
		if s := key.Format(x.seq); !slices.Contains(seqs, s) {
			seqs = append(seqs, s)
		}
	}
	s := d.st.Slow + " waits for " + strings.Join(seqs, ", ")
	if w < m.method.StringWidth(s) {
		if s = d.st.Slow; w < m.method.StringWidth(s) {
			return nil
		}
	}
	return d.button(s, d.waiting(r.waits[0]), func() tea.Cmd { return m.show(r.waits[0].long.b.ID) }).Style(d.text.Slow)
}

// waiting says what x waits for.
func (d *drawing) waiting(x wait) string {
	return key.Format(x.key) + " (" + x.short.b.Label + ") waits a moment, in case it's " + key.Format(x.seq) + " (" + x.long.b.Label + ")"
}

// tail is the button that resets the binding, at the end of its w cells of keys.
func (d *drawing) tail(w int) (button bloom.Child, width int) {
	m, r := d.m, d.e.row
	if !r.set || m.busyWith() == r.b.ID {
		return nil, 0
	}
	def := m.written(r.b.Keys, d.st)
	text := d.st.Reset
	if w >= wantedKeys {
		text += " " + fit.Clip(def, maxDefault, "…", m.method)
	}
	return d.button(text, "Reset to "+def, func() tea.Cmd { return m.resetRow(r) }), m.method.StringWidth(text)
}

// under returns the lines under the keys while one is taken, in w cells.
func (d *drawing) under(w int) []bloom.Child {
	m, st := d.m, d.st
	if m.busyWith() != d.e.row.b.ID || !d.cursor {
		return nil
	}
	km := m.keys.Get()
	cancel := func() tea.Cmd { m.cancel(); return nil }
	// Each is a key and what it does, which a click does too.
	type hint struct {
		b  key.Binding
		fn func() tea.Cmd
	}
	hints := func(hs ...hint) []part {
		var out []part
		for _, h := range hs {
			if h.b.Enabled() {
				out = append(out, d.buttonPart(h.b.Glyph()+" "+h.b.Label, "", h.fn))
			}
		}
		return out
	}
	switch m.mode {
	case recordMode:
		if len(m.rec.strokes) == 0 {
			slot := m.rec.slot
			parts := append(hints(hint{km.Cancel, cancel}),
				d.buttonPart("type it", "Type the key's name instead", func() tea.Cmd { return m.begin(typeMode, slot) }))
			if slot < len(d.e.row.keys) {
				parts = append(parts, d.buttonPart("remove", "Take this key away", func() tea.Cmd { m.cancel(); m.pick = slot; return m.Remove() }))
			}
			return d.flow(parts, 3, w)
		}
		var lines []bloom.Child
		if len(m.rec.taken) > 0 {
			lines = d.failed(st.Clash+" also ", m.rec.taken, w)
		}
		for i, x := range m.rec.waits {
			if i == 2 {
				break // that's enough to know
			}
			lines = append(lines, d.wrapped(st.Slow+" "+d.waiting(x), d.text.Slow, w)...)
		}
		return append(lines, d.flow(hints(hint{km.Keep, m.recorded}, hint{km.Back, m.back}, hint{km.Cancel, cancel}), 3, w)...)
	case typeMode:
		lines := d.wrapped("such as ctrl+s, esc or g g", d.text.Help, w)
		if m.rec.err != nil {
			lines = d.wrapped(st.Invalid+" "+m.rec.err.Error(), d.text.Failed, w)
		}
		return append(lines, d.flow(hints(hint{km.Keep, m.typedKey}, hint{km.Cancel, cancel}), 3, w)...)
	case askMode:
		return append(d.failed(st.Clash+" "+key.Format(m.ask.key)+" is also ", m.ask.others, w), d.flow(d.answers(), 1, w)...)
	case rowsMode, searchMode:
	}
	return nil
}

// failed says something about bindings, with their IDs if those fit in w cells.
func (d *drawing) failed(what string, ids []string, w int) []bloom.Child {
	s := what + d.m.labels(ids, true)
	if d.m.method.StringWidth(s) > w {
		s = what + d.m.labels(ids, false)
	}
	return d.wrapped(s, d.text.Failed, w)
}

// wrapped returns s on as many lines of w cells as it takes.
func (d *drawing) wrapped(s string, sty lipgloss.Style, w int) []bloom.Child {
	var lines []bloom.Child
	for line := range strings.SplitSeq(d.m.method.Wrap(s, max(w, 1), ""), "\n") {
		lines = append(lines, bloom.Text(line).Style(sty).Truncate())
	}
	return lines
}

// flow returns parts with gap cells between them, on as many lines of w cells as they take.
func (d *drawing) flow(parts []part, gap, w int) []bloom.Child {
	var lines, line []bloom.Child
	used := 0
	for _, p := range parts {
		if used > 0 && used+gap+p.w > w {
			lines, line, used = append(lines, bloom.Row(line...).Gap(gap)), nil, 0
		}
		if used > 0 {
			used += gap
		}
		used += p.w
		line = append(line, bloom.Fixed(p.w, p.node))
	}
	return append(lines, bloom.Row(line...).Gap(gap))
}

func (d *drawing) buttonPart(text, tip string, fn func() tea.Cmd) part {
	return part{node: d.button(text, tip, fn), w: d.m.method.StringWidth(text)}
}

// answers returns what the question can be answered with.
func (d *drawing) answers() []part {
	m, st, q := d.m, d.st, &d.m.ask
	other := m.byID[q.others[0]].b.Label
	var parts []part
	for i, a := range q.answers {
		label, tip := "Cancel", "Leave the keys as they were"
		switch a {
		case swap:
			label, tip = "Swap", "Give "+other+" "+key.Format(q.old)+" instead"
		case unbind:
			label, tip = "Unbind the other", "Take "+key.Format(q.key)+" from "+m.labels(q.others, false)
			if len(q.others) > 1 {
				label = "Unbind the others"
			}
		case both:
			label, tip = "Keep both", "Have the key do whichever gets it first"
			if len(q.others) > 1 {
				label = "Keep all"
			}
		case never:
		}
		sty := st.Answer
		if i == q.at {
			sty = st.AnswerOn
		}
		parts = append(parts, part{
			w: m.method.StringWidth(label) + sty.GetHorizontalFrameSize(),
			node: bloom.Text(label).Style(sty).HoverStyle(style.Onto(st.AnswerHover, sty)).NoWrap().
				Tooltip(tip).On(on.Click(func() tea.Cmd { return m.reply(a) })),
		})
	}
	return parts
}
