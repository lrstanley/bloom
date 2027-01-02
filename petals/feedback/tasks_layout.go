// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// roomyBar is the width in cells that a bar keeps before columns are
	// dropped and names are cut. A bar with less than minBar isn't drawn.
	roomyBar = 12
	// leastName is the width in cells that names are cut to before the bar gets
	// narrower than roomyBar.
	leastName = 10
	// leastResult is the width in cells that a row keeps for why its task
	// failed. A long name is cut for it.
	leastResult = 16
)

// tasksDrawing holds what the rows of [Tasks] share while they're laid out.
type tasksDrawing struct {
	nextChange

	st      *TasksStyles
	method  ansi.Method
	level   anim.MotionLevel
	now     time.Time
	current *task // the failed task that the keys act on, if they reach it
	running bool  // whether any task runs

	markW int // the width of the widest mark or spin
	nameW int // the width of the column of names
	restW int // the width after that column and its gap
	cols  []taskColumn
	sizeW int // the width of the widest amount of a task that's done
}

// taskColumn is a column with the width it's drawn at.
type taskColumn struct {
	TaskColumn

	w int
}

// Layout implements [bloom.Child]. The tasks are as wide as they're given and as
// tall as their rows, from top to bottom:
//
//   - The title and the counts, if there's a title. In a box, these are on its
//     border instead.
//   - The titles of the columns, if [Tasks.Header] set one.
//   - A row for each task, or a line that counts those there's no room for.
//   - A rule and the row of all tasks together.
//
// Layout doesn't change any task.
func (t *Tasks) Layout(ctx bloom.Context) bloom.Child {
	st := t.styles.Ref(ctx)
	if method := ctx.WidthMethod(); method != t.method {
		t.method = method
		for _, tk := range t.tasks {
			tk.width = t.nameWidth(tk.Name, tk.Note)
		}
	}
	n := t.count()
	d := tasksDrawing{st: st, method: t.method, level: motion(st.Spinner.Motion), now: t.now(), running: n[TaskRunning] > 0}
	focused := t.onRetry != nil && drawfocus.Shown(ctx, t.Focused(), t.focus)
	if focused {
		d.current = t.current()
	}
	box := pick(focused, st.BoxFocused, st.Box)
	width, room := ctx.Width(), ctx.Height()
	if t.boxed {
		width -= box.GetHorizontalFrameSize()
		room -= box.GetVerticalFrameSize()
	}

	var above []bloom.Child
	if t.title != "" && !t.boxed {
		above = append(above, bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text(st.Title.Render(t.title)).Truncate()),
			bloom.Text(t.summary(st, n, width)).NoWrap(),
		).Gap(st.Gap)))
	}
	room -= len(above)
	if t.header != "" {
		room--
	}
	summed := t.overall != "" && len(t.tasks) > 0
	if summed {
		room--
	}
	// The rule is the first to go where there's hardly any room.
	ruled := summed && st.Rule.Top != "" && room > 1
	if ruled {
		room--
	}
	shown, rest := t.fit(room)
	t.measure(&d, shown, width)

	if t.header != "" {
		above = append(above, d.titles(t.header, n.status()))
	}
	for _, tk := range shown {
		above = append(above, t.row(&d, tk))
	}
	if rest != (tally{}) {
		text := strings.Repeat(" ", max(d.markW-1, 0)) + "…" + strings.Repeat(" ", st.Gap) + rest.String()
		above = append(above, bloom.Fixed(1, bloom.Text(st.Rest.Render(text)).Truncate()))
	}
	var sum bloom.Child
	if summed {
		sum = t.overallRow(&d, n.status())
	}
	if d.running {
		d.changesIn(time.Second - time.Duration(d.now.UnixNano())%time.Second) // the rates and the times
	}
	t.metronome().laidOut(d.lasts)

	node := t.frame(&d, box, above, sum, ruled, t.summary(st, n, width)).ID(t.id)
	if t.onRetry != nil {
		if t.focus != nil || t.focused {
			node = node.Keys(t.handlers()...)
		}
		// The focus has nothing to do here until a task fails. It stays while
		// the last of those is retried.
		if t.focus != nil && (n[TaskFailed] > 0 || t.Focused()) {
			node = node.Focusable()
		}
	}
	// An auto slot in a column keeps the node as tall as its rows, even if
	// it's given more room.
	return bloom.Column(bloom.Auto(node))
}

// frame puts rows, and sum if it isn't nil, together, in box if the tasks are
// boxed. ruled is whether there's a rule between them.
func (t *Tasks) frame(d *tasksDrawing, box lipgloss.Style, rows []bloom.Child, sum bloom.Child, ruled bool, summary string) bloom.BoxNode {
	rule := bloom.Fixed(1, bloom.Rule(d.st.Rule).Style(d.st.RuleStyle))
	if !t.boxed {
		if ruled {
			rows = append(rows, rule)
		}
		if sum != nil {
			rows = append(rows, sum)
		}
		return bloom.Box(lipgloss.NewStyle(), bloom.Column(rows...))
	}
	// The rule runs from side to side, so the padding is around the rows
	// rather than in the box.
	pad := lipgloss.NewStyle().Padding(0, box.GetPaddingRight(), 0, box.GetPaddingLeft())
	padded := func(rows ...bloom.Child) bloom.Child { return bloom.Auto(bloom.Box(pad, bloom.Column(rows...))) }
	body := []bloom.Child{padded(rows...)}
	if ruled {
		body = append(body, rule)
	}
	if sum != nil {
		body = append(body, padded(sum))
	}
	node := bloom.Box(box.PaddingLeft(0).PaddingRight(0), bloom.Column(body...))
	if t.title != "" {
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+d.st.Title.Render(t.title)+" ").Truncate())
	}
	if summary != "" {
		node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+summary+" ").NoWrap())
	}
	if ruled {
		at := box.GetBorderTopSize() + box.GetPaddingTop() + len(rows)
		joint := func(side bloom.Direction, glyph string, c color.Color) {
			node = node.EdgeAt(side, at, bloom.Text(d.st.RuleStyle.Foreground(c).Render(glyph)))
		}
		joint(bloom.Left, d.st.Rule.MiddleLeft, box.GetBorderLeftForeground())
		joint(bloom.Right, d.st.Rule.MiddleRight, box.GetBorderRightForeground())
	}
	return node
}

// String returns how many are in each state that any is in, such as "2 done · 3
// running".
func (n tally) String() string {
	var parts []string
	for _, st := range tallyOrder {
		if n[st] > 0 {
			parts = append(parts, strconv.Itoa(n[st])+" "+st.String())
		}
	}
	return strings.Join(parts, " · ")
}

var tallyOrder = [numTaskStates]TaskState{TaskDone, TaskRunning, TaskWaiting, TaskFailed}

// summary returns the counts for beside the title: how many tasks are in each
// state, or only how many are done if that leaves too little of w for the title.
func (t *Tasks) summary(st *TasksStyles, n tally, w int) string {
	if len(t.tasks) == 0 {
		return ""
	}
	long := n.String()
	if t.method.StringWidth(long)+t.method.StringWidth(t.title)+4 > w {
		return st.Summary.Render(strconv.Itoa(n[TaskDone]) + "/" + strconv.Itoa(len(t.tasks)))
	}
	if n[TaskFailed] == 0 {
		return st.Summary.Render(long)
	}
	// Those that failed are last, and in their own color.
	bad := strconv.Itoa(n[TaskFailed]) + " " + TaskFailed.String()
	return st.Summary.Render(strings.TrimSuffix(long, bad)) +
		st.Summary.Foreground(st.Failed.Style.GetForeground()).Render(bad)
}

// fit returns the tasks to show in room rows, in their order, and how many of
// the others are in each state. If there are any others, a row is left for the
// line that counts them. See [Tasks.MaxRows] for which tasks show.
func (t *Tasks) fit(room int) (shown []*task, rest tally) {
	room = max(room, 1)
	if t.rows > 0 {
		room = min(room, t.rows)
	}
	if len(t.tasks) <= room {
		return t.tasks, rest
	}
	room--
	picked := make(map[*task]bool, room)
	if cur := t.current(); cur != nil && room > 0 {
		picked[cur] = true // the one that the keys act on
	}
	for _, st := range []TaskState{TaskFailed, TaskRunning, TaskWaiting} {
		for _, tk := range t.tasks {
			if len(picked) == room {
				break
			}
			if tk.state == st {
				picked[tk] = true
			}
		}
	}
	for _, tk := range t.latest(room - len(picked)) {
		picked[tk] = true
	}
	shown = make([]*task, 0, room)
	for _, tk := range t.tasks {
		if picked[tk] {
			shown = append(shown, tk)
		} else {
			rest[tk.state]++
		}
	}
	return shown, rest
}

// latest returns the n tasks that were done last, or all of those that are done if
// there are fewer. It doesn't sort them all, because it runs for each frame, and
// most of many tasks can be done.
func (t *Tasks) latest(n int) []*task {
	var out []*task
	for _, tk := range t.tasks {
		if n <= 0 || tk.state != TaskDone {
			continue
		}
		at, _ := slices.BinarySearchFunc(out, tk.ended, func(a *task, ended time.Time) int {
			return pick(a.ended.Before(ended), 1, -1) // after those that ended with it
		})
		out = slices.Insert(out, at, tk)
		out = out[:min(len(out), n)]
	}
	return out
}

// measure sets the widths of the columns in d, for rows w cells wide that show
// the tasks in shown. If they don't all fit with a bar of a good width, the
// columns at the end are dropped until one is left. Then the names are cut,
// then the bar shrinks, and then it goes too.
func (t *Tasks) measure(d *tasksDrawing, shown []*task, w int) {
	st, method := d.st, d.method
	d.markW = max(st.Spinner.Spin.WidthBy(method), method.StringWidth(st.Spinner.Still), method.StringWidth(st.Waiting.Glyph),
		method.StringWidth(st.Done.Glyph), method.StringWidth(st.Failed.Glyph), method.StringWidth(st.Overall.Glyph))
	w = max(w-d.markW-st.Gap, 0)

	// The names of all tasks count, so that the columns don't move as other
	// tasks show.
	d.nameW = max(method.StringWidth(t.overall), method.StringWidth(t.header))
	for _, tk := range t.tasks {
		d.nameW = max(d.nameW, tk.width)
	}
	for _, tk := range shown {
		if tk.state == TaskDone {
			d.sizeW = max(d.sizeW, method.StringWidth(t.amount(tk.bar)))
		}
	}

	columns := t.columns
	if len(columns) == 0 {
		columns = st.Columns
	}
	d.cols = make([]taskColumn, 0, len(columns))
	bar, others := -1, 0
	for _, c := range columns {
		if c.kind == columnBar {
			if bar >= 0 {
				continue // one is enough
			}
			bar = len(d.cols)
			d.cols = append(d.cols, taskColumn{TaskColumn: c})
			continue
		}
		if (c.kind == columnRate || c.kind == columnETA) && !d.running {
			continue // nothing has one
		}
		cw := c.Min
		if t.header != "" {
			cw = max(cw, method.StringWidth(c.Title))
		} else if c.kind == columnETA {
			cw += len(etaLabel)
		}
		for _, tk := range shown {
			if tk.state == TaskRunning {
				cw = max(cw, method.StringWidth(t.text(c, tk)))
			}
		}
		if t.overall != "" {
			cw = max(cw, method.StringWidth(t.text(c, nil)))
		}
		d.cols = append(d.cols, taskColumn{TaskColumn: c, w: cw})
		others++
	}

	// over returns how many cells too many the row takes with a bar of barW.
	over := func(barW int) int {
		n := d.nameW - w
		for i, c := range d.cols {
			n += st.Gap + pick(i == bar, barW, c.w)
		}
		return n
	}
	roomy := pick(bar >= 0, roomyBar, 0)
	for i := len(d.cols) - 1; i >= 0 && others > 1 && over(roomy) > 0; i-- {
		if i == bar {
			continue
		}
		d.cols = slices.Delete(d.cols, i, i+1)
		others--
		if i < bar {
			bar--
		}
	}
	if n := over(roomy); n > 0 {
		d.nameW = max(d.nameW-n, min(d.nameW, leastName))
	}
	if bar >= 0 && over(minBar) > 0 {
		d.cols = slices.Delete(d.cols, bar, bar+1)
		bar = -1
	}
	if n := over(0); n > 0 {
		d.nameW = max(d.nameW-n, 1)
	}
	if bar >= 0 {
		d.cols[bar].w = max(-over(0), 0)
	}
	d.restW = max(w-d.nameW-st.Gap, 0)
}

// bar returns the bar of tk, or that of all tasks together if tk is nil.
func (t *Tasks) bar(tk *task) *Progress {
	if tk == nil {
		return t.sum
	}
	return tk.bar
}

// text returns what column c shows for tk, which is running, or for all tasks
// together if tk is nil, without styles. There's a column for the rate or the
// time left only while a task runs.
func (t *Tasks) text(c TaskColumn, tk *task) string {
	p := t.bar(tk)
	switch c.kind {
	case columnText:
		if c.Text != nil && tk != nil {
			return c.Text(t.info(tk))
		}
	case columnPercent:
		if p.Known() {
			return p.percent()
		}
		return "   –"
	case columnRate:
		if tk == nil && t.counts {
			return ""
		}
		return p.speed()
	case columnETA:
		if !p.Known() {
			return ""
		}
		return pick(t.header == "", etaLabel, "") + p.left()
	case columnSize:
		return p.count(t.method)
	case columnElapsed:
		if tk == nil {
			return formatElapsed(t.took())
		}
		return formatElapsed(t.elapsed(tk))
	case columnBar:
	}
	return ""
}

// cells returns the columns of the row of tk, or of all tasks together if tk is
// nil, with its bar in bst.
func (t *Tasks) cells(d *tasksDrawing, tk *task, bst *ProgressStyles) string {
	p := t.bar(tk)
	var sb strings.Builder
	for i, c := range d.cols {
		if i > 0 {
			padRight(&sb, d.st.Gap)
		}
		if c.kind == columnBar {
			// Bars follow the clock, as the spinners do, so that light sweeps
			// across all of them together.
			el, level := time.Duration(d.now.UnixNano()), motion(bst.Motion)
			if d.running {
				d.changesIn(p.lasts(bst, level, el, c.w))
			} else {
				// No task runs, so there are no beats to move the bar.
				still := *bst
				still.Glint = 0
				bst, level = &still, anim.Off
			}
			sb.WriteString(p.draw(bst, level, el, c.w, "", d.method))
			continue
		}
		ink := bst.Detail
		switch c.kind {
		case columnPercent:
			ink = bst.Percent
		case columnSize:
			ink = d.st.Size
		case columnText, columnBar, columnRate, columnETA, columnElapsed:
		}
		text := t.text(c.TaskColumn, tk)
		sb.WriteString(ink.Render(text))
		padRight(&sb, c.w-d.method.StringWidth(text))
	}
	return sb.String()
}

// titles returns the row of the titles of the columns. name is that of the
// column of names, which is the only one there is before the tasks start and once
// they're done. state is that of all of them.
func (d *tasksDrawing) titles(name string, state TaskState) bloom.Child {
	var sb strings.Builder
	padRight(&sb, d.markW+d.st.Gap)
	title := func(s string, w int) {
		s = fit.Clip(s, w, "…", d.method)
		sb.WriteString(s)
		padRight(&sb, w-d.method.StringWidth(s))
	}
	title(name, d.nameW)
	if state == TaskRunning || state == TaskFailed {
		for _, c := range d.cols {
			padRight(&sb, d.st.Gap)
			title(c.Title, c.w)
		}
	}
	return bloom.Fixed(1, bloom.Text(d.st.Header.Render(sb.String())).NoWrap())
}

// lead returns the start of a row: glyph, padded to the width of the widest mark,
// and the gap after it.
func (d *tasksDrawing) lead(glyph string) bloom.SlotNode {
	var sb strings.Builder
	sb.WriteString(glyph)
	padRight(&sb, d.markW-d.method.StringWidth(glyph)+d.st.Gap)
	return bloom.Fixed(d.markW+d.st.Gap, bloom.Text(sb.String()).NoWrap())
}

// row lays out the row of tk: its mark, its name, and its columns while it runs.
// Otherwise, how it went is in place of the columns.
func (t *Tasks) row(d *tasksDrawing, tk *task) bloom.Child {
	st := d.st
	name := st.name(tk.state).Render(tk.Name)
	if tk.Note != "" {
		name += strings.Repeat(" ", nameGap) + st.Note.Render(tk.Note)
	}
	var glyph string
	if tk.state == TaskRunning {
		var lasts time.Duration
		glyph, lasts = spinAt(&st.Spinner, d.level, d.now, d.method)
		d.changesIn(lasts)
	} else {
		mark := st.mark(tk.state)
		glyph = mark.Style.Render(mark.Glyph)
	}
	took := ""
	if tk.state == TaskDone && !tk.started.IsZero() {
		took = "in " + stepTime(t.elapsed(tk), false)
	}

	// How a task went has no columns to line up with. If there's too little
	// room for it, it takes the part of the column of names that this name
	// doesn't need, and then some of the name.
	nameW, restW, need := d.nameW, d.restW, 0
	switch tk.state {
	case TaskWaiting:
		need = d.method.StringWidth(tk.state.String())
	case TaskDone:
		need = d.method.StringWidth(took)
	case TaskFailed:
		need = min(d.method.StringWidth(tk.err), leastResult)
	case TaskRunning:
	}
	if restW < need {
		total := nameW + restW
		nameW = max(min(tk.width, total-need), min(tk.width, total/2))
		restW = max(total-nameW, 0)
	}

	parts := make([]bloom.Child, 0, 6)
	parts = append(parts, d.lead(glyph), bloom.Fixed(nameW, bloom.Text(name).Truncate()), bloom.Fixed(st.Gap, nil))
	switch tk.state {
	case TaskRunning:
		parts = append(parts, bloom.Fill(bloom.Text(t.cells(d, tk, &st.Bar)).NoWrap()))
	case TaskWaiting:
		parts = append(parts, bloom.Fill(bloom.Text(st.Idle.Render(tk.state.String())).Truncate()))
	case TaskDone:
		parts = append(parts, bloom.Fill(d.result(t.amount(tk.bar), d.sizeW, took, restW)))
	case TaskFailed:
		parts = append(parts, t.failure(d, tk, restW)...)
	}
	return bloom.Fixed(1, bloom.Row(parts...))
}

// amount returns how much p did, or "" if that says nothing: if it never said,
// or if it's only a fraction.
func (t *Tasks) amount(p *Progress) string {
	if p.value <= 0 || p.total == 1 && t.unit == nil {
		return ""
	}
	return p.unit(p.value)
}

// result returns what a row shows once it's done: size, padded to sizeW, and
// took, such as "in 3s". Only took shows if both don't fit in w.
func (d *tasksDrawing) result(size string, sizeW int, took string, w int) bloom.Child {
	text := pick(took == "", size, took)
	if took != "" && sizeW > 0 {
		both := size + strings.Repeat(" ", max(sizeW-d.method.StringWidth(size), 0)+nameGap) + took
		text = pick(d.method.StringWidth(both) <= w, both, took)
	}
	return bloom.Text(d.st.Result.Render(text)).Truncate()
}

// failure returns the parts of a row for why tk failed, and to retry it, in w
// cells. The reason is cut first. If that leaves too little of it, the key goes,
// and then "retry" does.
func (t *Tasks) failure(d *tasksDrawing, tk *task, w int) []bloom.Child {
	st := d.st
	why := bloom.Text(st.Error.Render(tk.err)).Truncate()
	whyW := d.method.StringWidth(tk.err)
	if t.onRetry == nil {
		return []bloom.Child{bloom.Fill(why)}
	}
	b := t.keys.Get().Retry
	retry := pick(t.hovered == tk.Key, st.RetryHover, st.Retry).Render(b.Label)
	most := w - nameGap - min(whyW, leastResult/2) // the width there is for retry
	if tk == d.current {
		if k := st.Kbd.Binding(b); k != "" && d.method.StringWidth(k+" "+retry) <= most {
			retry = k + " " + retry
		}
	}
	retryW := d.method.StringWidth(retry)
	if retryW > most {
		return []bloom.Child{bloom.Fill(why)}
	}
	whyW = min(whyW, w-retryW-nameGap)
	return []bloom.Child{
		bloom.Fixed(whyW, why),
		bloom.Fixed(nameGap, nil),
		bloom.Fixed(retryW, bloom.Text(retry).NoWrap()).On(
			on.Click(func() tea.Cmd {
				t.cursor = tk.Key
				return t.retry(tk)
			}),
			on.Hover(func(over bool) tea.Cmd {
				switch {
				case over:
					t.hovered = tk.Key
				case t.hovered == tk.Key:
					t.hovered = ""
				}
				return nil
			}),
		),
	}
}

// overallRow lays out the last row, which shows how all tasks together are
// going. state is that of all of them.
func (t *Tasks) overallRow(d *tasksDrawing, state TaskState) bloom.Child {
	st := d.st
	mark := st.Overall
	if state.Finished() {
		mark = st.mark(state)
	}
	var rest bloom.Child
	switch state {
	case TaskWaiting:
		rest = bloom.Text(st.Idle.Render(state.String())).Truncate()
	case TaskDone:
		size := pick(t.counts, "", t.amount(t.sum))
		rest = d.result(size, pick(size == "", 0, max(d.sizeW, d.method.StringWidth(size))), "in "+stepTime(t.took(), false), d.restW)
	case TaskRunning, TaskFailed:
		rest = bloom.Text(t.cells(d, nil, &st.OverallBar)).NoWrap()
	}
	return bloom.Fixed(1, bloom.Row(
		d.lead(mark.Style.Render(mark.Glyph)),
		bloom.Fixed(d.nameW, bloom.Text(st.NameOverall.Render(t.overall)).Truncate()),
		bloom.Fixed(st.Gap, nil),
		bloom.Fill(rest),
	))
}
