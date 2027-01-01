// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"image"
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/cells"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const (
	// hoverMix and cursorMix are how far the color of a bar is to that of [Styles] Glow.
	hoverMix  = 0.2
	cursorMix = 0.45
	// baseMix is how far the color of a baseline on a bar is to that of the bar's name.
	baseMix = 0.4
)

// painter draws the parts of a chart. It's the same for all of a frame.
type painter struct {
	dims

	m       *Model
	st      Styles
	look    Look
	method  ansi.Method
	focused bool
	day     int // today
	off     int // the first cell in sight, of those counted by [Scale.column]
	hovered int // the task under the pointer or that's dragged, or -1
	grip    part

	// These are the styles of what's in many cells.
	inkRule, inkToday, inkSpan, inkMore uv.Style
	inkBase                             uv.Style
	inkLink                             [linkLate + 1]uv.Style

	joints []joint // of the line that's drawn
	cell   uv.Cell // one for all, because it escapes
}

func (p *painter) prepare() {
	p.inkRule, p.inkToday = cells.Style(p.st.Rule), cells.Style(p.st.Today)
	p.inkSpan, p.inkMore = cells.Style(p.st.Span), cells.Style(p.st.More)
	p.inkBase = cells.Style(p.st.Baseline)
	p.inkLink = [...]uv.Style{
		linkPlain: cells.Style(p.st.Link), linkLate: cells.Style(p.st.LinkLate), linkOn: cells.Style(p.st.LinkOn),
	}
	if cap(p.joints) < p.w {
		p.joints = make([]joint, p.w)
	}
	p.joints = p.joints[:p.w]
}

// bar returns the cells of a task, from its first to the one after its last. Each has at least
// one. A milestone has the one in the middle of its day.
func (s Scale) bar(e *entry) (from, to int) { return s.cells(e.from, e.to, e.Milestone) }

func (s Scale) cells(first, end int, milestone bool) (from, to int) {
	from, to = s.column(first), s.column(end)
	if milestone {
		from = (from + max(to-1, from)) / 2
		return from, from + 1
	}
	return from, max(to, from+1)
}

// bar is [Scale.bar], counted from the first cell in sight.
func (p *painter) bar(e *entry) (from, to int) {
	from, to = p.m.scale.bar(e)
	return from - p.off, to - p.off
}

// baseline returns the cells of the days that a task was first planned for, as bar does. There
// are none if it has no baseline.
func (p *painter) baseline(e *entry) (from, to int) {
	if e.was == e.due {
		return 0, 0
	}
	from, to = p.m.scale.cells(e.was, e.due, e.Milestone)
	return from - p.off, to - p.off
}

// inside reports whether the name of a task is on its bar, as it isn't beside it.
func (p *painter) inside(e *entry) bool { return p.label == 0 || p.m.rowsOf[e.row].group }

// picked reports whether a task is the one with the cursor, of those in its row.
func (p *painter) picked(i int) bool {
	return i == p.m.sel && p.focused && len(p.m.rowsOf[p.m.tasks[i].row].tasks) > 1
}

// leastName is the least room for a name on a bar.
const leastName = 3

// room returns where the name of a task goes on its bar, from the left, and how wide it can be.
func (p *painter) room(e *entry) (x, w int) {
	from, to := p.bar(e)
	if p.look == Outlined {
		from, to = from+1, to-1
	}
	from, to = max(from, 0), min(to, p.w)
	return from + 1, to - from - 1
}

// cut reports whether the name of a task is on its bar, and doesn't fit.
func (p *painter) cut(e *entry) bool {
	_, w := p.room(e)
	return p.inside(e) && e.planned && !e.Milestone && e.wide > w
}

// put draws a cell that's width wide, if it's in an area.
func (p *painter) put(scr uv.Screen, in uv.Rectangle, x, y int, glyph string, width int, st uv.Style) {
	if x < 0 || in.Min.X+x+width > in.Max.X || y < 0 || in.Min.Y+y >= in.Max.Y {
		return
	}
	p.cell = uv.Cell{Content: glyph, Width: width, Style: st}
	scr.SetCell(in.Min.X+x, in.Min.Y+y, &p.cell)
}

// text draws s in at most w cells.
func (p *painter) text(scr uv.Screen, in uv.Rectangle, x, y, w int, s string, st uv.Style) {
	if w <= 0 {
		return
	}
	if p.method.StringWidth(s) > w {
		s = p.method.Truncate(s, w, "…")
	}
	at := 0
	for s != "" {
		glyph, width := ansi.FirstGraphemeCluster(s, p.method)
		s = s[len(glyph):]
		if width > 0 {
			p.put(scr, in, x+at, y, glyph, width, st)
			at += width
		}
	}
}

// axis draws the labels of the time.
type axis struct{ p *painter }

// Measure implements [bloom.Measurer].
func (a axis) Measure(bloom.Size) bloom.Size { return bloom.Size{W: a.p.w, H: a.p.head} }

// Draw implements [uv.Drawable].
func (a axis) Draw(scr uv.Screen, in uv.Rectangle) {
	p := a.p
	if p.head > 1 {
		st := cells.Style(p.st.Period)
		for i, t := range p.m.scale.periods(p.off, p.w) {
			if i > 0 && t.x+ansi.StringWidth(t.label) > p.w {
				break
			}
			p.text(scr, in, t.x, 0, p.w-t.x, t.label, st)
		}
	}
	usual, today := cells.Style(p.st.Tick), cells.Style(p.st.TickToday)
	ticks := p.m.scale.ticks(p.off, p.w, p.m.weekStart)
	for i, t := range ticks {
		if t.x < 0 || t.x+len(t.label) > p.w {
			continue
		}
		st := usual
		if p.day >= t.day && (i+1 == len(ticks) && p.m.scale.column(p.day)-p.off < p.w || i+1 < len(ticks) && p.day < ticks[i+1].day) {
			st = today
		}
		p.text(scr, in, t.x, p.head-1, p.w-t.x, t.label, st)
	}
}

// ruler draws the line under the axis.
type ruler struct{ p *painter }

// Measure implements [bloom.Measurer].
func (r ruler) Measure(avail bloom.Size) bloom.Size { return bloom.Size{W: avail.W, H: 1} }

// Draw implements [uv.Drawable].
func (r ruler) Draw(scr uv.Screen, in uv.Rectangle) {
	p := r.p
	from := p.lead + p.side()
	for x := p.lead; x < min(from+p.w, in.Dx()); x++ {
		glyph, st := "─", p.inkRule
		switch {
		case p.label > 0 && x == from-1:
			glyph = "┬"
		case x >= from && x == from+p.todayAt():
			glyph, st = "▾", p.inkToday
		}
		p.put(scr, in, x, 0, glyph, 1, st)
	}
}

// todayAt returns the cell of the line of today.
func (p *painter) todayAt() int {
	x, _ := p.m.scale.cells(p.day, p.day+1, true)
	return x - p.off
}

// wall draws the line between the names and the bars.
type wall struct {
	p    *painter
	fill uv.Style
}

// Measure implements [bloom.Measurer].
func (l wall) Measure(avail bloom.Size) bloom.Size { return bloom.Size{W: 1, H: min(avail.H, 1)} }

// Draw implements [uv.Drawable].
func (l wall) Draw(scr uv.Screen, in uv.Rectangle) {
	for y := range in.Dy() {
		l.p.put(scr, in, 0, y, "│", 1, onto(l.p.inkRule, l.fill))
	}
}

// onto returns st on the fill of a row.
func onto(st, fill uv.Style) uv.Style {
	if fill.Attrs&uv.AttrReverse != 0 {
		// What's reversed is drawn in the color of its background.
		st.Bg, st.Fg = st.Fg, nil
		st.Attrs |= uv.AttrReverse
		return st
	}
	if st.Bg == nil {
		st.Bg = fill.Bg
	}
	return st
}

// strip draws the bars of a row, with the lines that go through it.
type strip struct {
	p    *painter
	row  int
	fill uv.Style
}

// Measure implements [bloom.Measurer].
func (s strip) Measure(bloom.Size) bloom.Size {
	return bloom.Size{W: s.p.w, H: s.p.m.rowsOf[s.row].lines}
}

// Draw implements [uv.Drawable].
func (s strip) Draw(scr uv.Screen, in uv.Rectangle) {
	p := s.p
	r := &p.m.rowsOf[s.row]
	// Only the lines in sight are drawn, of which a row can have many more.
	seen := in.Intersect(scr.Bounds())
	if v, ok := scr.(interface{ Visible() image.Rectangle }); ok {
		seen = seen.Intersect(v.Visible())
	}
	s.baselines(scr, in, r, r.top+seen.Min.Y-in.Min.Y, r.top+seen.Max.Y-in.Min.Y)
	today := p.todayAt()
	for y := seen.Min.Y - in.Min.Y; y < min(seen.Max.Y-in.Min.Y, r.lines); y++ {
		p.put(scr, in, today, y, "┆", 1, onto(p.inkToday, s.fill))
		clear(p.joints)
		p.trace(r.top + y)
		for x := range p.joints {
			j := &p.joints[x]
			glyph := j.arrow
			if glyph == "" {
				if j.ways == 0 {
					continue
				}
				glyph = lineGlyphs[j.ways]
			}
			p.put(scr, in, x, y, glyph, 1, onto(p.inkLink[j.rank], s.fill))
		}
	}
	if r.heading {
		s.group(scr, in, r)
		return
	}
	before, after := p.m.hidden(s.row)
	top, bottom := r.top+seen.Min.Y-in.Min.Y-1, r.top+seen.Max.Y-in.Min.Y+1
	for n, i := range r.tasks {
		e := &p.m.tasks[i]
		if !e.planned || e.line < top || e.line > bottom {
			continue
		}
		if x, to := p.baseline(e); e.Milestone && x < to {
			p.put(scr, in, x, e.line-r.top, "◇", 1, onto(p.inkBase, s.fill)) // over the lines
		}
		if from, to := p.bar(e); to <= 0 || from >= p.w {
			continue
		}
		if e.Milestone {
			s.milestone(scr, in, i, r.tasks[n+1:])
		} else {
			s.bar(scr, in, i)
		}
	}
	if before >= 0 {
		p.put(scr, in, 0, p.m.tasks[before].line-r.top, "‹", 1, onto(p.inkMore, s.fill))
	}
	if after >= 0 {
		p.put(scr, in, p.w-1, p.m.tasks[after].line-r.top, "›", 1, onto(p.inkMore, s.fill))
	}
}

// baselineGlyph is a cell of a baseline, which is along the bottom of the bar.
const baselineGlyph = "▁"

// baselines draws when the tasks of a row were first planned, if they're on lines from top up to
// bottom. The bars and lines go over them. Those of milestones are drawn with them.
func (s strip) baselines(scr uv.Screen, in uv.Rectangle, r *row, top, bottom int) {
	p := s.p
	if r.heading {
		return
	}
	st := onto(p.inkBase, s.fill)
	for _, i := range r.tasks {
		e := &p.m.tasks[i]
		if e.Milestone || e.line < top || e.line >= bottom {
			continue
		}
		from, to := p.baseline(e)
		for x := max(from, 0); x < min(to, p.w); x++ {
			p.put(scr, in, x, e.line-r.top, baselineGlyph, 1, st)
		}
	}
}

// group draws how long the tasks of a group take.
func (s strip) group(scr uv.Screen, in uv.Rectangle, r *row) {
	p := s.p
	if r.from == r.to {
		return
	}
	from, to := p.m.scale.column(r.from)-p.off, p.m.scale.column(r.to)-p.off
	to = max(to, from+1)
	for x := max(from, 0); x < min(to, p.w); x++ {
		if p.joints[x].arrow != "" {
			continue // it goes to the bar below or above
		}
		glyph := "━"
		switch {
		case to-from == 1:
			glyph = "╻"
		case x == from:
			glyph = "┏"
		case x == to-1:
			glyph = "┓"
		}
		p.put(scr, in, x, 0, glyph, 1, p.inkSpan)
	}
}

// tint returns what the bar of a task is drawn with.
func (p *painter) tint(i int) Bar {
	b := p.st.bar(p.m.tasks[i].Tone)
	switch {
	case p.picked(i):
		return b.lit(p.st.Glow, cursorMix)
	case i == p.hovered:
		return b.lit(p.st.Glow, hoverMix)
	}
	return b
}

func (s strip) milestone(scr uv.Screen, in uv.Rectangle, i int, rest []int) {
	p := s.p
	e := &p.m.tasks[i]
	x, _ := p.bar(e)
	y := e.line - p.m.rowsOf[s.row].top
	b := p.tint(i)
	p.put(scr, in, x, y, "◆", 1, onto(uv.Style{Fg: b.Color, Attrs: uv.AttrBold}, s.fill))
	if p.picked(i) && !b.mixes() {
		p.brackets(scr, in, x-1, x+1, y)
	}
	if !p.inside(e) {
		return
	}
	// The name is beside it, up to the next bar.
	end := p.w
	for _, n := range rest {
		if o := &p.m.tasks[n]; o.planned && o.line == e.line {
			from, _ := o.reach()
			end = min(end, p.m.scale.column(from)-p.off-1)
			break
		}
	}
	if w := end - x - 2; w >= min(e.wide, leastName) {
		st := onto(cells.Style(p.st.Detail), s.fill)
		if i == p.m.sel {
			st = onto(cells.Style(p.st.Name), s.fill)
		}
		p.text(scr, in, x+2, y, w, e.label, st)
	}
}

// brackets draws the marks around the bar with the cursor.
func (p *painter) brackets(scr uv.Screen, in uv.Rectangle, x, end, y int) {
	st := cells.Style(p.st.Handle)
	p.put(scr, in, x, y, "[", 1, st)
	p.put(scr, in, end, y, "]", 1, st)
}

// bar draws the bar of a task.
func (s strip) bar(scr uv.Screen, in uv.Rectangle, i int) {
	p := s.p
	e, b := &p.m.tasks[i], p.tint(i)
	from, to := p.bar(e)
	y := e.line - p.m.rowsOf[s.row].top
	boxed := p.look == Outlined && to-from > 1
	if boxed {
		s.frame(scr, in, from, to, y, b)
		from, to = from+1, to-1
	}

	// The name is on the bar, where it's in sight.
	name, at := "", 0
	if p.inside(e) {
		var width int
		if at, width = p.room(e); width >= min(e.wide, leastName) {
			name = e.label
			if p.method.StringWidth(name) > width {
				name = p.method.Truncate(name, width, "…")
			}
		}
	}
	written := p.method.StringWidth(name)

	done := eighths(e.Progress, to-from)
	over, rest := cells.Style(b.Over), cells.Style(b.OverRest)
	if boxed {
		rest = onto(uv.Style{Fg: cells.Style(p.st.Detail).Fg}, s.fill)
	} else {
		rest = onto(rest, s.fill)
	}
	if i == p.m.sel {
		over.Attrs |= uv.AttrBold
		rest.Attrs |= uv.AttrBold
	}
	was, due := p.baseline(e)
	var onDone, onRest color.Color
	if was < due && !boxed && b.mixes() {
		onDone, onRest = blend.Mix(b.Color, over.Fg, baseMix), blend.Mix(b.Rest, rest.Fg, baseMix)
	}
	for x := max(from, 0); x < min(to, p.w); x++ {
		if name != "" && x >= at && x < at+written {
			continue
		}
		part := min(done-(x-from)*8, 8)
		glyph, st := s.block(b, part, boxed)
		if glyph == " " && x >= was && x < due {
			// The bar is the background here, so the baseline can be on it.
			glyph = baselineGlyph
			switch {
			case boxed:
				st = onto(p.inkBase, s.fill)
			case part > 0:
				st.Fg = onDone
			default:
				st.Fg = onRest
			}
		}
		p.put(scr, in, x, y, glyph, 1, st)
	}
	for x := at; name != ""; {
		glyph, w := ansi.FirstGraphemeCluster(name, p.method)
		name = name[len(glyph):]
		if w == 0 {
			continue
		}
		st := rest
		if done-(x-from)*8 >= 4 {
			st = over
		}
		p.put(scr, in, x, y, glyph, w, st)
		x += w
	}

	if boxed {
		from, to = from-1, to+1
	}
	if p.picked(i) && !b.mixes() && to-from > 1 {
		p.brackets(scr, in, from, to-1, y)
	}
	s.handle(scr, in, i, from, to, y)
}

// handle draws the end of a bar that a drag would move.
func (s strip) handle(scr uv.Screen, in uv.Rectangle, i, from, to, y int) {
	p := s.p
	if i != p.hovered || p.grip == body {
		return
	}
	x := from
	if p.grip == end {
		x = to - 1
	}
	fill := s.fill
	if to-from < wide {
		// It's beside the bar.
		if x = from - 1; p.grip == end {
			x = to
		}
	} else if b := p.tint(i); b.mixes() && p.look != Outlined {
		fill = uv.Style{Bg: b.Rest}
		if eighths(p.m.tasks[i].Progress, to-from) > (x-from)*8 {
			fill.Bg = b.Color
		}
	}
	p.put(scr, in, x, y, "┃", 1, onto(cells.Style(p.st.Handle), fill))
}

// block returns a cell of a bar, of which some eighths are done.
func (s strip) block(b Bar, done int, boxed bool) (glyph string, st uv.Style) {
	full, partial := feedback.BlockBar.Full, feedback.BlockBar.Partial
	ink := onto(uv.Style{Fg: b.Color}, s.fill)
	switch {
	case boxed:
		if done <= 0 {
			return " ", s.fill
		}
		if done < 8 {
			return partial[done-1], ink
		}
		return full, ink
	case !b.mixes():
		if done >= 4 {
			return full, ink
		}
		return "░", ink
	case done <= 0:
		return " ", uv.Style{Bg: b.Rest}
	case done < 8:
		return partial[done-1], uv.Style{Fg: b.Color, Bg: b.Rest}
	}
	return " ", uv.Style{Bg: b.Color}
}

// frame draws the line around a bar whose middle is on line y.
func (s strip) frame(scr uv.Screen, in uv.Rectangle, from, to, y int, b Bar) {
	p := s.p
	st := uv.Style{}
	if style.HasColor(b.Color) {
		st.Fg = b.Color
	}
	st = onto(st, s.fill)
	for x := max(from, 0); x < min(to, p.w); x++ {
		top, middle, bottom := "─", "", "─"
		switch x {
		case from:
			top, middle, bottom = "╭", "│", "╰"
		case to - 1:
			top, middle, bottom = "╮", "│", "╯"
		}
		p.put(scr, in, x, y-1, top, 1, st)
		p.put(scr, in, x, y+1, bottom, 1, st)
		if middle != "" {
			p.put(scr, in, x, y, middle, 1, st)
		}
	}
}

// eighths returns how many eighths of w cells are done. Something that's done shows, and so does
// something that isn't.
func eighths(done float64, w int) int {
	n := int(math.Round(done * float64(w*8)))
	switch {
	case done > 0 && n == 0:
		return 1
	case done < 1 && n == w*8:
		return n - 1
	}
	return n
}
