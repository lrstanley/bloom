// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// drawing holds what the rows of a checklist share while it's laid out.
type drawing struct {
	nextChange

	st      ChecklistStyles
	method  ansi.Method
	level   anim.MotionLevel
	now     time.Time
	markW   int // the width of the widest mark or spin
	indentW int
	focused bool
	cur     int // the step the cursor is drawn on, or -1
	keyed   int // the step whose summary, body and detail take keys, or -1
}

// nextChange keeps how long it takes until something of what's drawn changes.
// lasts is 0 if nothing changes on its own.
type nextChange struct{ lasts time.Duration }

// changesIn notes that some of what's drawn changes after lasts. The
// shortest time noted is kept, and 0 is ignored.
func (n *nextChange) changesIn(lasts time.Duration) {
	if lasts > 0 && (n.lasts == 0 || lasts < n.lasts) {
		n.lasts = lasts
	}
}

// Layout implements [bloom.Child]. The checklist is as wide as it's given
// and as tall as its rows, from top to bottom:
//
//   - The title and the state of the whole checklist, if it has a title.
//     With styles that have a box, these are on the box's border instead.
//   - A row for each step that shows.
//   - Under each step, what it printed, then its sub-steps.
//
// Each step and each line of output takes one row, cut with "…" if it
// doesn't fit, with its full text in a tooltip. An expanded step's output
// wraps instead. Layout doesn't change any step. Only the handlers it makes
// do, when they run.
func (c *Checklist) Layout(ctx bloom.Context) bloom.Child {
	st, method := c.styles.In(ctx), ctx.WidthMethod()
	d := drawing{
		st:      st,
		method:  method,
		level:   motion(st.Spinner.Motion),
		now:     c.now(),
		indentW: method.StringWidth(st.Indent),
		focused: drawfocus.Shown(ctx, c.Focused(), c.focus),
		cur:     -1,
		keyed:   -1,
	}
	d.markW = max(st.Spinner.Spin.WidthBy(method), method.StringWidth(st.Spinner.Still), method.StringWidth(st.Pending.Glyph),
		method.StringWidth(st.Done.Glyph), method.StringWidth(st.Warned.Glyph), method.StringWidth(st.Failed.Glyph),
		method.StringWidth(st.Skipped.Glyph))
	if d.focused {
		d.cur = c.cur()
	}
	if c.focus != nil || c.focused {
		d.keyed = c.cursorAt()
	}
	// The page keys scroll a step's output from its position in this frame.
	c.frame = ctx.Frame

	rows := make([]bloom.Child, 0, len(c.steps)+2)
	if c.title != "" && !st.boxed() {
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text(st.Title.Render(c.title)).Truncate()),
			bloom.Auto(c.overall(&st)),
		).Gap(st.Gap)))
	}
	for i := 0; i < len(c.steps); {
		rows = append(rows, c.row(&d, i))
		if !c.opened(i) {
			i = c.steps[i].end
			continue
		}
		rows = c.output(&d, i, rows)
		i++
	}
	c.metronome().laidOut(d.lasts)

	var body bloom.Child = bloom.Column(rows...)
	if st.boxed() {
		box := pick(d.focused, st.BoxFocused, st.Box)
		b := bloom.Box(box, body)
		if c.title != "" {
			b = b.Edge(bloom.Top, bloom.Start, bloom.Text(" "+st.Title.Render(c.title)+" ").Truncate())
		}
		body = b.Edge(bloom.Top, bloom.End, bloom.Row(bloom.Text(" "), c.overall(&st), bloom.Text(" ")))
	}
	node := bloom.Box(lipgloss.NewStyle(), body).ID(c.id)
	if c.focus != nil || c.focused {
		node = node.Keys(c.handlers()...)
	}
	if c.focus != nil {
		node = node.Focusable()
	}
	// An auto slot in a column keeps the node as tall as its rows, even if
	// it's given more room.
	return bloom.Column(bloom.Auto(node))
}

// overall returns the state of the whole checklist as text, such as
// "running".
func (c *Checklist) overall(st *ChecklistStyles) bloom.TextNode {
	s := c.Status()
	return bloom.Text(st.status(s).Render(s.String())).NoWrap()
}

// guideParts returns the guide lines in the indent of the step at i. There's
// a part for each level of its depth, each as wide as the indent. The last
// part is the step's own: an elbow if it's the last of its siblings, or a
// tee. Each part before it belongs to a step above this one, and is a pipe
// if that step has siblings after it, or blank.
//
// If under is set, it returns the lines for the rows under the step's own
// row instead. The last part is then a pipe if the step has siblings after
// it, or blank.
func (c *Checklist) guideParts(d *drawing, i int, under bool) []string {
	s := &c.steps[i]
	if s.depth == 0 {
		return nil
	}
	parts := make([]string, s.depth)
	g := d.st.Guide
	own := pick(s.last, g.Elbow, g.Tee)
	if under {
		own = pick(s.last, "", g.Pipe)
	}
	parts[s.depth-1] = own
	for p, k := s.parent, s.depth-2; p >= 0 && k >= 0; p, k = c.steps[p].parent, k-1 {
		parts[k] = pick(c.steps[p].last, "", g.Pipe)
	}
	for k, part := range parts {
		var sb strings.Builder
		sb.WriteString(part)
		padRight(&sb, d.indentW-d.method.StringWidth(part))
		parts[k] = sb.String()
	}
	return parts
}

// underParts returns what goes before each line under the label of the
// step at i. That's the parts of [Checklist.guideParts] for the rows under
// the step, then one more part as wide as its mark and the gap after it.
// The extra part holds the start of the line down to its sub-steps, if it
// has any.
func (c *Checklist) underParts(d *drawing, i int) []string {
	parts := c.guideParts(d, i, true)
	var sb strings.Builder
	if c.steps[i].group(i) {
		sb.WriteString(d.st.Guide.Pipe)
	}
	padRight(&sb, d.markW+d.st.Gap-d.method.StringWidth(sb.String()))
	return append(parts, sb.String())
}

// fill returns the fill of the row of the step at i. It's the cursor's fill
// if the cursor is on the step and the checklist has focus, the hover fill
// if the pointer is over it, or none.
func (c *Checklist) fill(d *drawing, i int) lipgloss.Style {
	switch i {
	case d.cur:
		return pick(i == c.hovered, d.st.CursorHover, d.st.Cursor)
	case c.hovered:
		return d.st.Hover
	}
	return lipgloss.NewStyle()
}

// row lays out the row of the step at i: its guides, mark, label, summary and
// time. The summary gets what the others leave (see [Checklist.Summary]).
//
// Each cell of the row, blanks included, is drawn with the fill itself,
// instead of drawing the fill under the text. With 16 colors or none, the
// fill can be an underline, which wouldn't show in the blank cells.
func (c *Checklist) row(d *drawing, i int) bloom.Child {
	s := &c.steps[i]
	st := &d.st
	state := c.stateOf(i)
	fill := c.fill(d, i)
	onFill := func(ls lipgloss.Style) lipgloss.Style { return style.Onto(ls, fill) }
	blank := func(n int) string { return onFill(lipgloss.NewStyle()).Render(strings.Repeat(" ", max(n, 0))) }

	label := st.label(state)
	if i == d.cur {
		label = st.CursorText.Bold(label.GetBold())
	}
	lead := c.mark(d, state, onFill) + blank(st.Gap)
	if g := strings.Join(c.guideParts(d, i, false), ""); g != "" {
		lead = onFill(st.GuideStyle).Render(g) + lead
	}
	text, w := onFill(label).Render(s.label), d.method.StringWidth(s.label)
	var sum bloom.Child
	if c.summary != nil {
		sum = c.summary(c.info(i, i == d.cur))
	}
	parts := make([]bloom.Child, 0, 3)
	parts = append(parts,
		bloom.Text(lead).NoWrap(),
		bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			n := ctx.Width() - w
			sc := ctx.Theme()
			if i == d.cur {
				sc = sc.Theme().On(style.SelectedRow)
			}
			if sum != nil && summaryFits(ctx, sc, sum, n-st.Gap) {
				return bloom.Row(bloom.Fixed(w+st.Gap, bloom.Text(text+blank(st.Gap)).NoWrap()),
					bloom.Fill(onRow(sc, sum, fill, i == d.keyed)))
			}
			if n > 0 {
				return bloom.Text(text + blank(n)).NoWrap()
			}
			return bloom.Text(text).Truncate()
		})),
	)
	if el, ok := c.elapsed(i); ok {
		at := stepTime(el, state == StepRunning)
		parts = append(parts, bloom.Auto(bloom.Text(blank(st.Gap)+onFill(st.Time).Render(at)).NoWrap()).Min(len(at)+st.Gap))
		if state == StepRunning {
			d.changesIn(time.Second - el%time.Second)
		}
	}
	return bloom.Fixed(1, bloom.Row(parts...).ID(c.id.Sub(i)).On(c.events(i)...))
}

// minSummary is the fewest cells of a step's summary that show, unless all of
// it takes less.
const minSummary = 8

// summaryFits reports whether sum shows in room cells, drawn on sc.
func summaryFits(ctx bloom.Context, sc style.Scope, sum bloom.Child, room int) bool {
	return room >= minSummary || room > 0 && fit.SizeOn(ctx, sc, minSummary, 1, sum).W <= room
}

// onRow draws sum, a step's summary, on sc over the fill of the step's row. It
// takes keys only if keyed is set.
func onRow(sc style.Scope, sum bloom.Child, fill lipgloss.Style, keyed bool) bloom.Child {
	box := bloom.Box(fill, sum).Theme(sc).MuteKeys(!keyed)
	// The nodes are the same with any fill. Otherwise, a button in sum would lose a
	// click when the fill changes while it's pressed.
	var effects []fx.Effect
	if fill.GetUnderline() {
		effects = append(effects, underlined{})
	}
	return bloom.Transition(1, box, effects...)
}

// underlined is an effect that underlines cells without a background of their
// own. With 16 colors or none, the fill of a row under the pointer is an
// underline, which a box doesn't draw.
type underlined struct{}

// Apply implements [fx.Effect].
func (underlined) Apply(s *canvas.Surface, _ float64) {
	for _, c := range s.Cells() {
		if c.Style.Bg == nil && c.Style.Underline == uv.UnderlineNone {
			c.Style.Underline = uv.UnderlineSingle
		}
	}
}

// Rowwise implements [fx.RowwiseEffect].
func (underlined) Rowwise() bool { return true }

// mark draws the mark of a step in state, padded to the width of the widest
// mark. A running step's mark is a spinner. onFill adds the row's fill to
// each style.
func (c *Checklist) mark(d *drawing, state StepState, onFill func(lipgloss.Style) lipgloss.Style) string {
	st := &d.st
	pad := func(g string) string {
		if n := d.markW - d.method.StringWidth(g); n > 0 {
			return g + onFill(lipgloss.NewStyle()).Render(strings.Repeat(" ", n))
		}
		return g
	}
	if state != StepRunning {
		m := st.mark(state)
		return pad(onFill(m.Style).Render(m.Glyph))
	}
	sp := st.Spinner
	sp.Glyph, sp.Dim = onFill(sp.Glyph), onFill(sp.Dim)
	g, lasts := spinAt(&sp, d.level, d.now, d.method)
	d.changesIn(lasts)
	return pad(g)
}

// spinAt draws the mark of something that's running at now, a spinner without a
// label, and returns how long until it changes, or 0 if it holds still.
//
// The frame is chosen from the clock, not from when the work started. The
// spinners of everything in a list therefore turn together.
func spinAt(st *SpinnerStyles, level anim.MotionLevel, now time.Time, method ansi.Method) (glyph string, lasts time.Duration) {
	el := time.Duration(now.UnixNano())
	if p := spinPace(st, level, method); p > 0 {
		into := el % p
		el -= into
		lasts = p - into
	}
	return spinGlyph(st, Running, true, level, el, st.Spin.WidthBy(method), nil, method), lasts
}

// stepTime formats el, how long a step took. A finished step that took under
// ten seconds is shown to a tenth of a second, such as "0.6s". Any other
// time is formatted by [formatElapsed], such as "14s" or "1m04s". A running
// step therefore counts in whole seconds, and changes once a second.
func stepTime(el time.Duration, running bool) string {
	if running || el >= 10*time.Second {
		return formatElapsed(el)
	}
	tenths := int((el + 50*time.Millisecond) / (100 * time.Millisecond))
	return strconv.Itoa(tenths/10) + "." + strconv.Itoa(tenths%10) + "s"
}

// output appends to rows what goes under the label of the step at i, with
// the gutter before each line, and returns rows.
//
// A step with a [Step.Body] shows that. Otherwise, an expanded step shows
// everything it printed in a viewport, or what [Checklist.Detail] returns in
// place of the viewport. Any other step shows its last lines, as many as its
// state allows. After any of these comes why the step failed or what it warned
// of.
func (c *Checklist) output(d *drawing, i int, rows []bloom.Child) []bloom.Child {
	s := &c.steps[i]
	st := &d.st
	state := c.stateOf(i)
	failed := state == StepFailed
	pre := st.GuideStyle.Render(strings.Join(c.underParts(d, i), ""))
	gutter := pick(failed, st.ErrorGutter, st.GutterStyle).Render(st.Gutter)
	text := pick(failed, st.Error, st.Output)

	if s.open == openShown || s.body != nil {
		if v := c.expanded(d, i, pre+gutter, text); v != nil {
			rows = append(rows, bloom.Auto(v))
		}
	} else {
		n := 0
		switch state {
		case StepFailed:
			n = st.FailTail
		case StepRunning:
			n = st.Tail
		case StepPending, StepDone, StepWarned, StepSkipped:
		}
		for _, line := range s.tail(max(n, 0)) {
			rows = append(rows, bloom.Fixed(1, bloom.Text(pre+gutter+text.Render(line)).Truncate()))
		}
	}

	note, noteGutter, noteStyle := s.err, st.ErrorGutter, st.Error
	if !failed {
		note, noteGutter, noteStyle = s.warning, st.WarnGutter, st.Warning
	}
	if note != "" {
		rows = append(rows, bloom.Fixed(1, bloom.Text(pre+noteGutter.Render(st.Gutter)+noteStyle.Render(note)).
			Truncate()))
	}
	return rows
}

// outID returns the ID of the viewport of what the step at i printed.
func (c *Checklist) outID(i int) bloom.ID { return c.id.Sub(i).Sub("out") }

// expanded returns what shows under the step at i when it's expanded, or nil
// for nothing. The step's [Step.Body], or else what [Checklist.Detail] returns
// for it, shows beside the guides. Without either, it's a viewport of what the
// step printed, drawn in text, with lead before each line. lead is the guides
// and the gutter.
func (c *Checklist) expanded(d *drawing, i int, lead string, text lipgloss.Style) bloom.Child {
	s := &c.steps[i]
	st := &d.st
	if v := c.own(i, i == d.cur); v != nil {
		v = bloom.Box(lipgloss.NewStyle(), v).MuteKeys(i != d.keyed)
		for _, part := range slices.Backward(c.underParts(d, i)) {
			v = besideGuide(part, st.GuideStyle, v, d.method)
		}
		return v
	}
	if s.out.Len() == 0 {
		return nil
	}
	id, k := c.outID(i), s.key
	v := bloom.Viewport(s.out).ID(id).At(s.at).Follow().Wrap(bloom.WrapChars).Selectable().Style(text).
		Gutter(d.method.StringWidth(lead), func(bloom.GutterRow) string { return lead }).
		OnScroll(func(p bloom.ViewportPos) tea.Cmd {
			if j, ok := c.lookup(k); ok {
				c.steps[j].at = p
			}
			return nil
		})
	// The viewport is as tall as its wrapped lines, up to Open rows. Its
	// scrollbar is drawn only while some lines are out of sight.
	slot := bloom.Auto(bloom.Row(bloom.Fill(v),
		bloom.Fixed(1, bloom.ScrollbarOf(id).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover))))
	if n := cmp.Or(c.outRows, st.Open); n > 0 {
		slot = slot.Max(n)
	}
	return bloom.Column(slot)
}

// besideGuide draws part, one level of the guides, at the left of child,
// down its whole height. If part holds a single line character, the
// character is drawn as the left border of a box, in guide's foreground,
// with the blanks on either side of it kept. Otherwise, child is only
// indented by the width of part.
func besideGuide(part string, guide lipgloss.Style, child bloom.Child, method ansi.Method) bloom.Child {
	w := method.StringWidth(part)
	line := strings.TrimLeft(part, " ")
	before := w - method.StringWidth(line)
	r, size := utf8.DecodeRuneInString(line)
	if line == "" || strings.TrimSpace(line[size:]) != "" {
		return bloom.Box(lipgloss.NewStyle().PaddingLeft(w), child)
	}
	edge := lipgloss.NewStyle().MarginLeft(before).PaddingLeft(w-before-method.StringWidth(string(r))).
		Border(lipgloss.Border{Left: string(r)}, false, false, false, true).
		BorderForeground(guide.GetForeground())
	return bloom.Box(edge, child)
}

// events returns the handlers of the row of the step at i. A click puts the
// cursor on the step, and shows or hides what's under it. Hovering tracks
// the step under the pointer.
func (c *Checklist) events(i int) []on.Handler {
	return []on.Handler{
		on.Click(func() tea.Cmd {
			c.cursor = i
			c.toggle(i)
			return nil
		}),
		on.Hover(func(over bool) tea.Cmd {
			switch {
			case over:
				c.hovered = i
			case c.hovered == i:
				c.hovered = -1
			}
			return nil
		}),
	}
}
