// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/flex"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// noLimit is the size from which on there's no limit, as when a [bloom.Scroll]
// measures what's in it. No screen is that large.
const noLimit = 1 << 15

// minStepLine is how short the line between two steps of [StepperNumbers] gets,
// and how close their labels do.
const minStepLine = 2

// stepDraw holds what the steps share while they're laid out.
type stepDraw struct {
	st      *StepperStyles
	focused bool
	shown   int  // the step that shows where there's no room for others
	glyphW  int  // how wide the widest mark is that isn't a number
	numbers bool // some marks are the steps' numbers
	method  ansi.Method
}

// Layout implements [bloom.Child]. It lays the steps out across or down, as the
// [StepperLook] of their styles says. Where there's little room, it leaves out
// labels and details, and then steps, but always shows the current step.
//
// Layout doesn't change the stepper. The handlers it makes do, when they run.
func (s *Stepper) Layout(ctx bloom.Context) bloom.Child {
	st := s.styles.In(ctx)
	n := len(s.steps)
	d := &stepDraw{
		st: &st, shown: min(s.at, n-1),
		focused: drawfocus.Visible(ctx, s.Focused(), s.focus),
		method:  ctx.WidthMethod(),
	}
	for _, l := range []*StepLook{&st.Current, &st.CurrentInvalid, &st.Upcoming, &st.Done, &st.Skipped, &st.Invalid} {
		d.glyphW = max(d.glyphW, d.method.StringWidth(l.Mark))
		d.numbers = d.numbers || l.Mark == ""
	}

	var body bloom.Child
	switch {
	case n == 0:
	case st.Look == StepperDots:
		body = s.dots(d, ctx.Width())
	case st.Look == StepperInline:
		body = s.inline(d, ctx.Width())
	case st.Look == StepperVertical:
		body = s.down(d, ctx.Width(), ctx.Height())
	default:
		body = s.numbers(d, ctx.Width())
	}
	node := bloom.Auto(body).ID(s.id)
	if s.focus != nil || s.focused {
		node = node.Keys(s.handlers(st.Look == StepperVertical)...)
	}
	if s.focus != nil {
		node = node.Focusable()
	}
	if st.Look == StepperVertical {
		return bloom.Column(node)
	}
	// Keep the steps at their own size, however much room they're given.
	return bloom.Column(bloom.Auto(bloom.Row(node)))
}

// innerW returns the width of step i's mark without what's on either side of it.
// It's the same in every state, so that no step moves.
func (d *stepDraw) innerW(i int) int {
	if !d.numbers {
		return d.glyphW
	}
	return max(d.glyphW, len(strconv.Itoa(i+1)))
}

// mark returns the mark of step i, such as "(3)".
func (s *Stepper) mark(d *stepDraw, i int) string {
	l := d.st.look(s.StateOf(i), i == s.at)
	mark := l.Mark
	if mark == "" {
		mark = strconv.Itoa(i + 1)
	}
	mark = strings.Repeat(" ", max(d.innerW(i)-d.method.StringWidth(mark), 0)) + mark
	ms := l.MarkStyle
	if d.st.Look == StepperDots { // which has no labels to show these
		if i == s.hovered && s.reach(i) {
			ms = d.st.Hover
		}
		if d.focused && i == d.shown {
			ms = style.Focused(ms)
		}
	}
	return ms.Render(l.Open + mark + l.Close)
}

func (s *Stepper) markW(d *stepDraw, i int) int {
	l := d.st.look(s.StateOf(i), i == s.at)
	return d.method.StringWidth(l.Open) + d.innerW(i) + d.method.StringWidth(l.Close)
}

// label returns the label of step i, with what marks an optional one after it.
func (s *Stepper) label(d *stepDraw, i int) string {
	ls := d.st.look(s.StateOf(i), i == s.at).Label
	switch {
	case i == s.hovered && s.reach(i):
		ls = d.st.Hover
	case d.focused && i == d.shown:
		ls = style.Focused(ls)
	}
	text := ls.Render(strings.ReplaceAll(s.steps[i].Label, "\n", " "))
	if s.steps[i].Optional && d.st.Optional != "" {
		text += d.st.OptionalStyle.Render(d.st.Optional)
	}
	return text
}

func (s *Stepper) labelW(d *stepDraw, i int) int {
	w := textWidth(s.steps[i].Label, d.method)
	if s.steps[i].Optional {
		w += d.method.StringWidth(d.st.Optional)
	}
	return w
}

// step returns c, which shows step i, with its events and tooltip. The tooltip
// has what c doesn't show: the detail, and the label unless labeled is set.
func (s *Stepper) step(i int, labeled bool, c bloom.Child) bloom.SlotNode {
	tip := s.steps[i].Detail
	if !labeled {
		tip = strings.TrimSuffix(s.steps[i].Label+"\n"+tip, "\n")
	}
	return s.events(i, bloom.Auto(c)).Tooltip(tip)
}

func (s *Stepper) events(i int, slot bloom.SlotNode) bloom.SlotNode {
	hs := []on.Handler{on.Hover(func(over bool) tea.Cmd {
		switch {
		case over:
			s.hovered = i
		case s.hovered == i:
			s.hovered = -1
		}
		return nil
	})}
	if s.reach(i) {
		hs = append(hs, on.Click(func() tea.Cmd { return s.pick(i) }))
	}
	return slot.ID(s.id.Sub(i)).On(hs...)
}

// fill returns how many of the lines between the steps are filled now. It's
// a fraction while one of them fills.
func (s *Stepper) fill(tr style.Transition) float64 {
	return s.filled + (float64(s.at)-s.filled)*redraw.Progress(tr, s.moved, s.now())
}

// line returns the n cells of the line between step i and the one before it. It
// fills from its start, or empties from its end. Without movement it changes
// color as a whole.
func (s *Stepper) line(st *StepperStyles, i, n int) []string {
	share := func(filled float64) float64 { return min(max(filled-float64(i-1), 0), 1) }
	done := share(s.fill(st.Fill))
	if !st.Fill.Move {
		was, is := share(s.filled), share(float64(s.at))
		done = was + (is-was)*redraw.Progress(st.Fill, s.moved, s.now())
	}
	from, to := st.LineStyle.GetForeground(), st.LineDoneStyle.GetForeground()
	mixed := blend.Mixable(from, to)

	cells := make([]string, max(n, 0))
	empty, full := st.LineStyle.Render(st.Line), st.LineDoneStyle.Render(st.LineDone)
	for x := range cells {
		t := done
		if st.Fill.Move {
			t = min(max(done*float64(n)-float64(x), 0), 1)
		}
		switch {
		case t >= 1, !mixed && t >= 0.5:
			cells[x] = full
		case t <= 0, !mixed:
			cells[x] = empty
		case t < 0.5:
			cells[x] = st.LineStyle.Foreground(blend.Mix(from, to, t)).Render(st.Line)
		default:
			cells[x] = st.LineDoneStyle.Foreground(blend.Mix(from, to, t)).Render(st.LineDone)
		}
	}
	return cells
}

func cellsText(cells []string) bloom.Child { return bloom.Text(strings.Join(cells, "")).NoWrap() }

func sum(ws []int) int {
	total := 0
	for _, w := range ws {
		total += w
	}
	return total
}

// numbers lays out [StepperNumbers] in width cells: the marks on a line, which
// takes up the width, and the labels below. If the labels don't all fit, only
// that of the current step shows. If not even the marks fit, only that step does.
func (s *Stepper) numbers(d *stepDraw, width int) bloom.Child {
	n := len(s.steps)
	limited := width > 0 && width < noLimit

	// ws holds the width of each step and the line after it, with and without
	// room for the labels. The last step has no line.
	labeled, bare := make([]int, n), make([]int, n)
	for i := range n {
		labeled[i], bare[i] = max(s.markW(d, i), s.labelW(d, i)), s.markW(d, i)
		if i < n-1 {
			labeled[i] += minStepLine
			bare[i] += minStepLine
		}
	}
	ws, labels := labeled, true
	switch {
	case !limited:
		pitch := 0
		for i := range n - 1 {
			pitch = max(pitch, ws[i], s.markW(d, i)+d.st.LineLen)
		}
		width = pitch*(n-1) + ws[n-1]
	case sum(labeled) > width && sum(bare) <= width:
		ws, labels = bare, false
	case sum(labeled) > width:
		return s.alone(d)
	}
	// The lines take up the width, so that the steps are equally far apart if
	// there's enough room.
	tracks := make([]flex.Track, n-1)
	for i := range tracks {
		tracks[i] = flex.Track{Min: ws[i], Grow: 1}
	}
	flex.Split(ws[:n-1], width-ws[n-1], 0, tracks, flex.ShrinkByBasis)

	row := make([]bloom.Child, 0, 2*n)
	x := 0 // of the step that shows its label
	for i := range n {
		mw := s.markW(d, i)
		var line []string
		if i < n-1 {
			line = s.line(d.st, i+1, ws[i]-mw)
		}
		own := 0 // how much of the line is over the label
		mark := bloom.Fixed(mw, bloom.Text(s.mark(d, i)).NoWrap())
		step := bloom.Child(bloom.Row(mark))
		if labels {
			own = min(max(s.labelW(d, i)-mw, 0), len(line))
			step = bloom.Column(
				bloom.Fixed(1, bloom.Row(mark, bloom.Fixed(own, cellsText(line[:own])))),
				bloom.Fixed(1, bloom.Text(s.label(d, i)).NoWrap()),
			)
		}
		row = append(row, s.step(i, labels, step), bloom.Fixed(len(line)-own, cellsText(line[own:])))
		if i < d.shown {
			x += ws[i]
		}
	}
	if labels {
		return bloom.Row(row...)
	}
	// Put the label under its mark, or as far before that as it needs to fit.
	lw := min(s.labelW(d, d.shown), width)
	return bloom.Column(
		bloom.Fixed(1, bloom.Row(row...)),
		bloom.Fixed(1, bloom.Row(
			bloom.Fixed(min(x, width-lw), nil),
			bloom.Fixed(lw, bloom.Text(s.label(d, d.shown)).Truncate()),
		)),
	)
}

// alone returns only the current step, in one row, where there's no room for the
// others.
func (s *Stepper) alone(d *stepDraw) bloom.Child {
	i := d.shown
	return bloom.Row(s.step(i, true, s.beside(d, i, true)))
}

// beside returns the mark of step i, with the label after it if labeled is set.
func (s *Stepper) beside(d *stepDraw, i int, labeled bool) bloom.Child {
	mark := bloom.Fixed(s.markW(d, i), bloom.Text(s.mark(d, i)).NoWrap())
	if !labeled || s.labelW(d, i) == 0 {
		return bloom.Row(mark)
	}
	return bloom.Row(mark, bloom.Auto(bloom.Text(s.label(d, i)).Truncate())).Gap(1)
}

// inline lays out [StepperInline] in width cells. If the labels don't all fit,
// only that of the current step shows. If not even the marks fit, only that step
// does.
func (s *Stepper) inline(d *stepDraw, width int) bloom.Child {
	n := len(s.steps)
	bare := (n - 1) * (d.st.LineLen + 2)
	full := bare
	for i := range n {
		w := s.markW(d, i)
		bare, full = bare+w, full+w+1+s.labelW(d, i)
	}
	bare += 1 + s.labelW(d, d.shown)
	if width > 0 && bare > width {
		return s.alone(d)
	}
	labels := width <= 0 || full <= width

	row := make([]bloom.Child, 0, 2*n)
	for i := range n {
		if i > 0 {
			row = append(row, bloom.Fixed(d.st.LineLen, cellsText(s.line(d.st, i, d.st.LineLen))))
		}
		labeled := labels || i == d.shown
		row = append(row, s.step(i, labeled, s.beside(d, i, labeled)))
	}
	return bloom.Row(row...).Gap(1)
}

// dots lays out [StepperDots] in width cells. If they don't fit, the lines between
// them get shorter, and then the count goes. If not even that is enough, only the
// count shows.
func (s *Stepper) dots(d *stepDraw, width int) bloom.Child {
	n := len(s.steps)
	var count bloom.Child
	countW := 0
	if s.count != nil {
		if text := s.count(d.shown+1, n); text != "" {
			count, countW = bloom.Text(text).Style(d.st.Count).Truncate(), textWidth(text, d.method)+2
		}
	}
	marks := 0
	for i := range n {
		marks += s.markW(d, i)
	}
	lineLen := d.st.LineLen
	if width > 0 && marks+(n-1)*lineLen+countW > width && n > 1 {
		lineLen = (width - marks - countW) / (n - 1)
		if lineLen < 1 && countW > 0 {
			countW, lineLen = 0, min((width-marks)/(n-1), d.st.LineLen)
		}
		if lineLen < 1 {
			if count == nil {
				return s.alone(d)
			}
			return bloom.Row(bloom.Auto(count))
		}
	}

	row := make([]bloom.Child, 0, 2*n+2)
	for i := range n {
		if i > 0 {
			row = append(row, bloom.Fixed(lineLen, cellsText(s.line(d.st, i, lineLen))))
		}
		row = append(row, s.step(i, false, bloom.Text(s.mark(d, i)).NoWrap()))
	}
	if countW > 0 {
		row = append(row, bloom.Fixed(2, nil), bloom.Auto(count))
	}
	return bloom.Row(row...)
}

// rowsOf returns how many rows text takes in st, wrapped to w cells, or not wrapped if w is 0.
func rowsOf(text string, st lipgloss.Style, w int, method ansi.Method) int {
	text = strings.ReplaceAll(text, "\t", "    ") // as Lip Gloss draws them
	frame := st.GetVerticalFrameSize()
	if w > 0 {
		w = max(w-st.GetHorizontalFrameSize(), 1)
	}
	if w <= 0 || len(text) <= w { // a cell takes at least a byte
		return strings.Count(text, "\n") + 1 + frame
	}
	var buf bloom.Buffer
	buf.SetLines(strings.Split(text, "\n")...)
	rows := frame
	for i := range buf.Len() {
		rows += buf.RowsOf(i, w, bloom.WrapWords, method)
	}
	return rows
}

// down lays out [StepperVertical] in width×height cells. If the steps don't fit,
// only the current one keeps its detail. If that's still too tall, each step takes
// a row, and as many show as fit around the current one, with how many more there
// are on either side.
func (s *Stepper) down(d *stepDraw, width, height int) bloom.Child {
	n := len(s.steps)
	mw := 0
	for i := range n {
		mw = max(mw, s.markW(d, i))
	}
	room := width - mw - 1
	if width <= 0 {
		room = 0 // no limit
	}
	// under is how many rows go under each label: the detail, or a row for the
	// line to the next step.
	under := make([]int, n)
	detail := func(i int) bloom.TextNode {
		return bloom.Text(s.steps[i].Detail).Style(d.st.look(s.StateOf(i), i == s.at).Detail)
	}
	for i := range n {
		if s.steps[i].Detail != "" {
			under[i] = rowsOf(s.steps[i].Detail, d.st.look(s.StateOf(i), i == s.at).Detail, max(room, min(width, 1)), d.method)
		}
		if i < n-1 {
			under[i] = max(under[i], 1)
		}
	}
	first, last, moreH := 0, n-1, 0
	if height > 0 && height < noLimit && n+sum(under) > height {
		for i := range under {
			if i != d.shown || n+under[i] > height || s.steps[i].Detail == "" {
				under[i] = 0
			}
		}
		if n > height {
			ones := make([]int, n)
			for i := range ones {
				ones[i] = 1
			}
			if height > 2 { // so that there's always room for the current step
				moreH = 1
			}
			first, last = fit(ones, d.shown, height, 0, 0, 0, moreH, moreH)
		}
	}

	rows := make([]bloom.Child, 0, last-first+3)
	more := func(arrow string, count int) {
		if count > 0 && moreH > 0 {
			rows = append(rows, bloom.Fixed(1, bloom.Text(arrow+" "+strconv.Itoa(count)).Style(d.st.More).NoWrap()))
		}
	}
	more("↑", first)
	for i := first; i <= last; i++ {
		side := []string{s.mark(d, i)}
		if i < n-1 {
			side = append(side, s.line(d.st, i+1, under[i])...)
		}
		text := []bloom.Child{bloom.Fixed(1, bloom.Text(s.label(d, i)).Truncate())}
		hidden := s.steps[i].Detail
		if under[i] > 0 && hidden != "" {
			text, hidden = append(text, bloom.Fixed(under[i], detail(i))), ""
		}
		step := bloom.Row(
			bloom.Fixed(mw, bloom.Text(strings.Join(side, "\n")).NoWrap()),
			bloom.Fill(bloom.Column(text...)),
		).Gap(1)
		rows = append(rows, s.events(i, bloom.Fixed(1+under[i], step)).Tooltip(hidden))
	}
	more("↓", n-1-last)
	return bloom.Column(rows...)
}
