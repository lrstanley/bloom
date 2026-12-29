// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/blend"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// labelGap is how many cells go between the labels and the fields. The last one
// is the rail's.
const labelGap = 2

// labelMax is how wide the column of labels gets, in cells. A longer label wraps.
const labelMax = 28

// minBody is how many rows of fields are kept in sight before the steps and the
// buttons are dropped, in a space too short for all.
const minBody = 3

// tightBelow is how many rows a framed form needs to keep the blank rows of its
// padding, if its fields don't all fit.
const tightBelow = 16

// part is something stacked in the form's column, with its height in rows and the
// gap above it.
type part struct {
	child   bloom.Child
	h, gap  int
	row     *Row
	heading bool // of the part after it
}

// grid is how wide the columns of a page are, in cells.
type grid struct {
	width   int // of all of it
	stacked bool
	label   int // the column of labels
	mark    int // the required mark after a label
	field   int
}

// gridOf returns the columns in w cells. The labels of all fields count, also of
// those on other pages and those not shown, so that the fields stay where they are
// when a page or a field comes in.
func (m *Form) gridOf(st *Styles, w int) grid {
	g := grid{width: w}
	for _, r := range m.rows {
		g.label = max(g.label, lipgloss.Width(r.label))
		if r.label != "" && r.needsIt() {
			g.mark = ansi.StringWidth(st.Required)
		}
	}
	g.label = min(g.label, labelMax)
	beside := g.label + g.mark + labelGap
	if g.label == 0 {
		beside = labelGap
	}
	g.stacked = m.labels == Above || m.labels == Auto && w-beside < st.StackBelow
	if g.stacked {
		beside = labelGap
	}
	g.field = max(w-beside, 1)
	if st.FieldMax > 0 {
		g.field = min(g.field, st.FieldMax)
	}
	return g
}

// widest returns how wide the form gets, or zero for no limit.
func (m *Form) widest(st *Styles) int {
	if st.FieldMax <= 0 {
		return 0
	}
	g := m.gridOf(st, 1<<16)
	w := labelGap + st.FieldMax
	if !g.stacked {
		w += g.label + g.mark
	}
	if m.framed {
		w += st.Frame.GetHorizontalFrameSize()
	}
	return w
}

// measure returns the size c takes at w cells wide, drawn on sc. The styles for sc
// can have more padding than those of the default theme, for example.
func measure(sc style.Scope, c bloom.Child, w int) bloom.Size {
	return bloom.Measure(w, 0, bloom.Box(lipgloss.NewStyle(), c).Theme(sc))
}

func height(sc style.Scope, c bloom.Child, w int) int { return measure(sc, c, w).H }

// stack appends parts to dst, with the gaps between them.
func stack(dst []bloom.Child, parts []part) []bloom.Child {
	for i, p := range parts {
		if i > 0 && p.gap > 0 {
			dst = append(dst, bloom.Fixed(p.gap, nil))
		}
		dst = append(dst, bloom.Fixed(p.h, p.child))
	}
	return dst
}

func totalOf(parts []part) int {
	h := 0
	for i, p := range parts {
		if i > 0 {
			h += p.gap
		}
		h += p.h
	}
	return h
}

// parts returns what's on the page, from top to bottom.
func (m *Form) parts(sc style.Scope, st *Styles, g grid) []part {
	var out []part
	rowGap := st.RowGap
	if g.stacked {
		rowGap = max(rowGap, 1)
	}
	add := func(p part) {
		p.h, p.gap = height(sc, p.child, g.width), rowGap
		if n := len(out); n > 0 && out[n-1].heading {
			p.gap = 0
			if p.heading { // a section that starts with another
				p.gap = 1
			}
		} else if p.heading {
			p.gap = max(rowGap, 1)
		}
		out = append(out, p)
	}
	var walk func(items []Item)
	walk = func(items []Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *Row:
				if it.visible() {
					add(part{child: m.row(sc, st, g, it), row: it})
				}
			case *Group:
				if !holds(it.when) {
					continue
				}
				if it != m.page.group { // the page's own title is in the steps
					add(part{child: heading(st, g, it), heading: true})
				}
				walk(it.items)
			case *block:
				if it.child != nil {
					add(part{child: it.child})
				} else {
					add(part{child: bloom.Text(it.note).Style(st.Note)})
				}
			}
		}
	}
	if s := m.page.group; s != nil && s.help != "" && holds(s.when) {
		add(part{child: bloom.Text(s.help).Style(st.Help)})
	}
	walk(m.page.items)
	return out
}

// heading returns a section's title with the rule after it, and its help.
func heading(st *Styles, g grid, s *Group) bloom.Child {
	title := bloom.Auto(bloom.Text(s.title).Style(st.Section).Truncate())
	line := bloom.Child(title)
	if st.RuleChar != "" {
		n := max(g.width-ansi.StringWidth(s.title)-1, 0) / max(ansi.StringWidth(st.RuleChar), 1)
		line = bloom.Row(title, bloom.Fill(bloom.Text(strings.Repeat(st.RuleChar, n)).Style(st.Rule).NoWrap())).Gap(1)
	}
	if s.help == "" {
		return line
	}
	return bloom.Column(bloom.Fixed(1, line), bloom.Auto(bloom.Text(s.help).Style(st.Help)))
}

// row returns a field with its label, its rail, and the help or the error under
// it.
func (m *Form) row(sc style.Scope, st *Styles, g grid, r *Row) bloom.Child {
	invalid, focused := r.invalid(m.focus), r.focused()
	ctl := bloom.Child(bloom.Row(bloom.Fill(r.child).Max(g.field)))
	label := m.label(st, g, r, invalid, focused)

	rail, railStyle := "", st.RailStyle
	switch {
	case r.boxed:
	case invalid:
		rail, railStyle = st.RailInvalid, st.RailInvalidStyle
	case focused:
		rail = st.Rail
	}
	var bar bloom.Child
	if rail != "" {
		h := height(sc, r.child, g.field)
		if g.stacked && r.label != "" {
			h += height(sc, label, g.width-labelGap)
		}
		bar = bloom.Text(strings.TrimSuffix(strings.Repeat(rail+"\n", max(h, 1)), "\n")).Style(railStyle)
	}

	col := []bloom.Child{bloom.Auto(ctl)}
	if below := m.below(st, r); below != nil {
		col = append(col, bloom.Auto(bloom.Row(bloom.Fill(below).Max(g.field))))
	}
	if g.stacked {
		if r.label != "" {
			col = append([]bloom.Child{bloom.Auto(label)}, col...)
		}
		return bloom.Row(bloom.Fixed(1, bar), bloom.Fixed(labelGap-1, nil), bloom.Fill(bloom.Column(col...)))
	}
	if r.boxed && r.label != "" {
		label = bloom.Column(bloom.Fixed(1, nil), bloom.Auto(label)) // beside the value, under the box's line
	}
	side := make([]bloom.Child, 0, 4)
	if g.label > 0 {
		side = append(side, bloom.Fixed(g.label+g.mark, label))
	}
	side = append(side, bloom.Fixed(labelGap-1, nil), bloom.Fixed(1, bar), bloom.Fill(bloom.Column(col...)))
	return bloom.Row(side...)
}

// label returns the label of r, with the mark of a required field after it.
func (m *Form) label(st *Styles, g grid, r *Row, invalid, focused bool) bloom.Child {
	s := st.Label
	switch {
	case invalid:
		s = st.LabelInvalid
	case r.disabled():
		s = st.LabelDisabled
	case focused:
		s = st.LabelFocused
	}
	if r.label == "" {
		return nil
	}
	parts := make([]bloom.Child, 0, 3)
	if !g.stacked && !st.LabelsLeft {
		parts = append(parts, bloom.Fill(nil))
	}
	parts = append(parts, bloom.Auto(bloom.Text(r.label).Style(s)))
	if !g.stacked && st.LabelsLeft {
		parts = append(parts, bloom.Fill(nil))
	}
	switch {
	case r.needsIt() && st.Required != "":
		parts = append(parts, bloom.Fixed(ansi.StringWidth(st.Required), bloom.Text(st.Required).Style(st.RequiredStyle)))
	case !g.stacked && g.mark > 0:
		parts = append(parts, bloom.Fixed(g.mark, nil)) // the labels end in one line, with or without the mark
	}
	return bloom.Row(parts...)
}

// below returns what goes under the control: the error, or else the help. Both
// wrap, because they're sentences.
func (m *Form) below(st *Styles, r *Row) bloom.Child {
	if err := r.drawsErr(m.focus); err != nil {
		return bloom.Text(st.ErrorMark + err.Error()).Style(st.Error)
	}
	if r.help != "" && !r.invalid(m.focus) {
		return bloom.Text(r.help).Style(st.Help)
	}
	return nil
}

// Layout implements [bloom.Child]. It draws the title and a wizard's steps, then
// the fields, scrolled to the one with focus if they don't all fit, and the
// buttons.
//
// Layout doesn't change the form. The handlers it makes do, when they run.
func (m *Form) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.In(ctx)
	node := bloom.Box(lipgloss.NewStyle(), bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return m.inside(ctx, &st, ctx.Width(), ctx.Height())
	}))
	if m.framed {
		node = m.frame(ctx, &st)
	}
	node = node.ID(m.id).Keys(m.handlers(ctx.Frame)...)
	w := m.widest(&st)
	if w == 0 {
		return bloom.Row(bloom.Fill(node))
	}
	// A fixed width, so that a form that's sized to its content keeps its width as
	// a page or an error comes in.
	return bloom.Row(bloom.Fixed(min(w, ctx.Width()), node))
}

// frame returns the form in its box, with the title, the scrollbar and the keys
// on its border.
func (m *Form) frame(ctx bloom.Context, st *Styles) bloom.BoxNode {
	w := ctx.Width()
	if most := m.widest(st); most > 0 {
		w = min(w, most)
	}
	box := st.Frame
	if w < st.StackBelow*2 && box.GetPaddingLeft() > 1 {
		box = box.PaddingLeft(1).PaddingRight(1)
	}
	content := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return m.inside(ctx, st, ctx.Width(), ctx.Height())
	})
	if h := ctx.Height(); h < tightBelow &&
		(m.atLeast() > h || height(ctx.Theme(), content, w-box.GetHorizontalFrameSize())+box.GetVerticalFrameSize() > h) {
		box = box.PaddingTop(0).PaddingBottom(0)
	}
	node := bloom.Box(box, content)
	if box.GetBorderTopSize() > 0 {
		if title := m.titleText(st); title != nil {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Row(bloom.Fixed(1, bloom.Text(" ")), bloom.Auto(title), bloom.Fixed(1, bloom.Text(" "))))
		}
		if s := m.progress(); s != "" && w >= ansi.StringWidth(s)+ansi.StringWidth(m.title)+10 {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+s+" ").Style(st.Progress))
		}
	}
	if box.GetBorderBottomSize() > 0 {
		if hint, n := m.hint(st); n+6 <= w {
			node = node.Edge(bloom.Bottom, bloom.End, hint)
		}
	}
	if box.GetBorderRightSize() > 0 {
		node = node.Edge(bloom.Right, bloom.Stretch, m.scrollbar(st))
	}
	return node
}

// titleText returns the title with the mark of a form that has changes, or nil
// if it has none.
func (m *Form) titleText(st *Styles) bloom.Child {
	if m.title == "" {
		return nil
	}
	title := bloom.Text(m.title).Style(st.Title).Truncate()
	if !m.Dirty() || st.Dirty == "" {
		return title
	}
	n := ansi.StringWidth(st.Dirty)
	return bloom.Row(bloom.Auto(title), bloom.Fixed(1+n, bloom.Text(" "+st.Dirty).Style(st.DirtyStyle).NoWrap()))
}

// progress returns the text that says which page of a wizard is shown.
func (m *Form) progress() string {
	if pages := m.shownPages(); m.wizard && len(pages) > 1 {
		return m.words.Progress(m.Page()+1, len(pages))
	}
	return ""
}

// hint returns the keys that move between the fields, and its width.
func (m *Form) hint(st *Styles) (node bloom.Child, w int) {
	km := m.moves.Get()
	var sb strings.Builder
	for _, b := range []key.Binding{km.Next, km.Prev} {
		if !b.Enabled() {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString(st.HintText.Render(" · "))
		}
		sb.WriteString(st.Hint.Binding(b) + st.HintText.Render(" "+b.Label))
	}
	if sb.Len() == 0 {
		return nil, 0
	}
	s := " " + sb.String() + " "
	return bloom.Text(s).NoWrap(), ansi.StringWidth(s)
}

func (m *Form) scrollbar(st *Styles) bloom.ScrollbarNode {
	return bloom.ScrollbarOf(m.page.id).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover).OnScroll(func(top int) tea.Cmd {
		m.top, m.follow = top, false
		return nil
	})
}

// atLeast returns how many rows the fields of the page take at the least. In a long
// form, that alone tells that they don't fit, without measuring them.
func (m *Form) atLeast() int {
	n := 0
	for _, r := range m.page.rows {
		if r.visible() {
			n++
		}
	}
	return n
}

// inside lays out the form in w×h cells, inside its frame if it has one.
func (m *Form) inside(ctx bloom.Context, st *Styles, w, h int) bloom.Child {
	g := m.gridOf(st, w)
	sc := ctx.Theme()
	head, foot := m.head(st, w), m.foot(sc, st, w)
	headH, footH := totalOf(head), totalOf(foot)
	// With too little room, the fields matter most, then what submits them.
	if len(head) > 0 && h-headH-1-footH-1 < minBody {
		head, headH = nil, 0
	}
	if len(foot) > 0 && !m.asking && h-footH <= 1 {
		foot, footH = nil, 0
	}
	chrome := headH + footH
	if len(head) > 0 {
		chrome++
	}
	if len(foot) > 0 {
		chrome++
	}

	canBar := !m.framed && w > st.StackBelow
	bar := canBar && m.atLeast() > h-chrome
	var parts []part
	if !bar {
		parts = m.parts(sc, st, g)
		bar = canBar && totalOf(parts) > h-chrome
	}
	if bar { // the scrollbar and a gap take room from the fields
		parts = m.parts(sc, st, m.gridOf(st, w-2))
	}
	total := totalOf(parts)
	view := max(min(total, h-chrome), 1)
	top := m.shown(parts, view)

	rows := stack(make([]bloom.Child, 0, 2*len(parts)), parts)
	end := max(total-view, 0)
	body := bloom.Child(bloom.Fill(m.arriving(st, bloom.Scroll(bloom.Column(rows...).ID(m.page.id), top))).
		ID(m.id.Sub("view")).
		On(on.Scroll(func(_, dy int) tea.Cmd {
			at := top
			if !m.follow { // a step before this one may not have been drawn yet
				at = min(m.top, end)
			}
			next := min(max(at+dy*ctx.WheelStep(), 0), end)
			if next == at {
				return on.Pass // at its end, what it's in scrolls
			}
			m.top, m.follow = next, false
			return nil
		})))
	if bar {
		body = bloom.Row(body, bloom.Fixed(1, m.scrollbar(st))).Gap(1)
	} else {
		body = bloom.Row(body)
	}

	out := make([]bloom.Child, 0, len(head)+len(foot)+4)
	if len(head) > 0 {
		out = append(stack(out, head), bloom.Fixed(1, nil))
	}
	out = append(out, bloom.Fixed(view, body))
	if len(foot) > 0 {
		if m.framed { // the buttons stay at the bottom of the box
			out = append(out, bloom.Space())
		}
		out = stack(append(out, bloom.Fixed(1, nil)), foot)
	}
	return bloom.Column(out...)
}

// sinceTurn returns how far along tr is, from 0 to 1, if it started when the page
// was turned.
func (m *Form) sinceTurn(tr style.Transition) float64 {
	past := m.now().Sub(m.turned)
	if m.turned.IsZero() || past >= tr.Duration {
		return 1
	}
	t := float64(max(past, 0)) / float64(tr.Duration)
	if tr.Ease != nil {
		t = tr.Ease(t)
	}
	return t
}

// fill returns how many of the lines between the steps are filled now, where page
// at is shown. It's a fraction while one of them fills.
func (m *Form) fill(st *Styles, at int) float64 {
	return m.filled + (float64(at)-m.filled)*m.sinceTurn(st.StepFill)
}

// stepLine returns the line before step i, where page at is shown. The line fills
// from its start, or empties from its end. Without movement it changes color as
// a whole.
func (m *Form) stepLine(st *Styles, i, at int) string {
	share := func(filled float64) float64 { return min(max(filled-float64(i-1), 0), 1) }
	done := share(m.fill(st, at))
	if !st.StepFill.Move {
		was, is := share(m.filled), share(float64(at))
		done = was + (is-was)*m.sinceTurn(st.StepFill)
	}
	from, to := st.StepLineStyle.GetForeground(), st.StepLineDone.GetForeground()
	mixed := blend.Mixable(from, to)

	var sb strings.Builder
	n := ansi.StringWidth(st.StepLine)
	for x := range n {
		t := done
		if st.StepFill.Move {
			t = min(max(done*float64(n)-float64(x), 0), 1)
		}
		look := st.StepLineDone
		switch {
		case t >= 1:
		case t <= 0, !mixed && t < 0.5:
			look = st.StepLineStyle
		case mixed:
			look = look.Foreground(blend.Mix(from, to, t))
		}
		sb.WriteString(look.Render(ansi.Cut(st.StepLine, x, x+1)))
	}
	return sb.String()
}

// arriving moves in a page that a wizard just turned to.
func (m *Form) arriving(st *Styles, c bloom.Child) bloom.Child {
	t := m.sinceTurn(st.Page)
	if t >= 1 {
		return c
	}
	if !st.Page.Move {
		return bloom.Transition(t, c, fx.Fade{})
	}
	return bloom.Transition(t, c, fx.Slide{From: m.from, Cells: 6}, fx.Fade{})
}

// shown returns the first of parts' rows that's in sight, in a view h rows high.
// While the form follows the focus, it moves as little as it can from where it was
// to show all of the field with focus, and the heading above it if there's room.
func (m *Form) shown(parts []part, h int) int {
	top := m.top
	y := 0
	for i, p := range parts {
		if i > 0 {
			y += p.gap
		}
		if !m.follow || p.row == nil || !p.row.focused() {
			y += p.h
			continue
		}
		start, end := y, y+p.h
		if i > 0 && parts[i-1].heading && end-(start-p.gap-parts[i-1].h) <= h {
			start -= p.gap + parts[i-1].h
		}
		switch {
		case i == 0 || start < top:
			top = start
		case end > top+h:
			top = min(end-h, start) // its first rows, if it's taller than the view
		}
		break
	}
	return min(max(top, 0), max(totalOf(parts)-h, 0))
}

// settle keeps where the page was scrolled to in frame f, so that following the
// focus from there moves it as little as possible.
func (m *Form) settle(f *bloom.Frame) {
	view, ok := f.Rect(m.id.Sub("view"))
	page, shown := f.Rect(m.page.id)
	if ok && shown {
		m.top = max(view.Min.Y-page.Min.Y, 0)
	}
}

// head returns what's above the fields: the title, unless it's on the border, and
// a wizard's steps.
func (m *Form) head(st *Styles, w int) []part {
	var out []part
	if title := m.titleText(st); title != nil && (!m.framed || st.Frame.GetBorderTopSize() == 0) {
		row := bloom.Row(bloom.Fill(bloom.Row(bloom.Auto(title))))
		if s := m.progress(); s != "" && w >= ansi.StringWidth(s)+ansi.StringWidth(m.title)+4 {
			row = bloom.Row(bloom.Fill(bloom.Row(bloom.Auto(title))), bloom.Auto(bloom.Text(s).Style(st.Progress).NoWrap())).Gap(1)
		}
		out = append(out, part{child: row, h: 1})
	}
	if m.wizard && len(m.shownPages()) > 1 {
		out = append(out, part{child: m.steps(st, w), h: 1, gap: 1})
	}
	return out
}

// steps returns the header of a wizard. Where the titles of all steps don't fit,
// only that of the page that's shown is left.
func (m *Form) steps(st *Styles, w int) bloom.Child {
	pages, at := m.shownPages(), m.Page()
	lineW := ansi.StringWidth(st.StepLine)
	full := (len(pages) - 1) * (lineW + 2)
	short := full
	for i, p := range pages {
		full += 2 + ansi.StringWidth(p.title())
		short++
		if i == at {
			short += 1 + ansi.StringWidth(p.title())
		}
	}
	var row []bloom.Child
	for i, p := range pages {
		if short > w && i != at {
			continue // not even the marks fit
		}
		look, reachable := st.StepTodo, i != at && !m.busy
		switch {
		case i == at:
			look = st.StepCurrent
		case p.tried && p.invalid():
			look = st.StepInvalid
		case p.tried || i < at && !p.invalid():
			look = st.StepDone
		}
		if len(row) > 0 {
			row = append(row, bloom.Fixed(lineW+2, bloom.Text(" "+m.stepLine(st, i, at)+" ").NoWrap()))
		}
		title := ""
		if full <= w || i == at {
			title = p.title()
		}
		mark, name := bloom.Text(look.Mark).Style(look.MarkStyle), bloom.Text(title).Style(look.Title).Truncate()
		if reachable {
			name = name.HoverStyle(st.StepHover)
		}
		step := bloom.Row(bloom.Fixed(ansi.StringWidth(look.Mark), mark))
		if title != "" {
			step = bloom.Row(bloom.Fixed(ansi.StringWidth(look.Mark), mark), bloom.Auto(name)).Gap(1)
		}
		if reachable {
			step = step.On(on.Click(func() tea.Cmd { return m.goTo(i) }))
		}
		row = append(row, bloom.Auto(step))
	}
	return bloom.Row(append(row, bloom.Space())...)
}

// invalid reports whether a field of p has an error.
func (p *page) invalid() bool {
	for _, r := range p.rows {
		if r.visible() && !r.disabled() && r.Err() != nil {
			return true
		}
	}
	return false
}

// foot returns what's under the fields: the form's own error, and the buttons, or
// the question whether to discard the changes.
func (m *Form) foot(sc style.Scope, st *Styles, w int) []part {
	var out []part
	if m.err != nil {
		c := bloom.Text(st.ErrorMark + m.err.Error()).Style(st.Error)
		out = append(out, part{child: c, h: height(sc, c, w)})
	}
	b := &m.buttons
	if m.asking {
		ask := bloom.Text(m.words.Unsaved).Style(st.Unsaved)
		row, bw := buttonRow(sc, w, b.keep, b.discard)
		if ansi.StringWidth(m.words.Unsaved)+2+bw > w {
			return append(out, part{child: ask, h: height(sc, ask, w), gap: 1}, row)
		}
		row.child = bloom.Row(bloom.Auto(ask), bloom.Fill(row.child)).Gap(2)
		return append(out, row)
	}
	var btns []*control.Button
	if !m.noCancel {
		btns = append(btns, b.cancel)
	}
	if m.wizard && m.Page() > 0 {
		btns = append(btns, b.back)
	}
	switch {
	case !m.isLast():
		btns = append(btns, b.next)
	case !m.noSubmit:
		btns = append(btns, b.submit)
	}
	if len(btns) == 0 {
		return out
	}
	row, _ := buttonRow(sc, w, btns...)
	return append(out, row)
}

// buttonRow returns buttons at the right end of a row w cells wide, and how wide
// they are. The first ones are left out where they don't fit, because the last is
// the one that matters, and the keys of the others still work.
func buttonRow(sc style.Scope, w int, btns ...*control.Button) (p part, total int) {
	p = part{h: 1, gap: 1}
	from := len(btns)
	for i, b := range slices.Backward(btns) {
		size := measure(sc, b, w)
		if i < len(btns)-1 && total+1+size.W > w {
			break
		}
		if total > 0 {
			total++
		}
		total += size.W
		p.h = max(p.h, size.H)
		from = i
	}
	row := []bloom.Child{bloom.Space()}
	for _, b := range btns[from:] {
		row = append(row, bloom.Auto(b))
	}
	p.child = bloom.Row(row...).Gap(1)
	return p, total
}

// handlers returns the form's keys, for its node. They come after those of the
// control with focus. frame returns the frame on screen.
func (m *Form) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	m.moves.Sync()
	// Keys reach a node that can't be focused wherever the focus is, so make sure
	// that it's in the form, or nowhere.
	when := func(fn func() bool) func() bool {
		return func() bool {
			return (m.focus.Current() == "" || m.Focused() || m.focus.Within(frame(), m.id)) && holds(fn)
		}
	}
	idle := func() bool { return !m.busy && !m.asking }
	prev := m.moves.Get().Prev.WithHidden()
	return []key.Handler{
		key.Do(km.Discard, m.discard).When(when(func() bool { return m.asking })),
		key.Do(km.Advance, m.advance).When(when(func() bool { return idle() && m.current() != nil })),
		key.Do(km.Submit, m.forward).When(when(idle)),
		key.Do(km.NextPage, m.Next).When(when(func() bool { return idle() && !m.isLast() })),
		key.Do(km.PrevPage, m.Back).When(when(func() bool { return idle() && m.Page() > 0 })),
		// Before the first field of a page is the last one of the page before.
		key.Do(prev, m.backToLast).When(when(func() bool { return idle() && m.Page() > 0 && m.atFirst() })),
		key.Do(km.Cancel, m.Cancel).When(when(func() bool { return !m.busy })),
	}
}

func (m *Form) atFirst() bool {
	for _, r := range m.page.rows {
		if r.focusable() {
			return r.focused()
		}
	}
	return false
}

// backToLast goes to the last field of the page before this one.
func (m *Form) backToLast() tea.Cmd {
	cmd := m.Back()
	for _, r := range slices.Backward(m.page.rows) {
		if r.focusable() {
			return tea.Batch(cmd, m.focusRow(r))
		}
	}
	return cmd
}
