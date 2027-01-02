// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/media/minimap"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	// mapFrom is how wide the view is at least for a minimap, and mapWidth how wide
	// the minimap is.
	mapFrom, mapWidth = 60, 14
	// messageMin is how much room a message needs at least.
	messageMin = 12
)

// Layout implements [bloom.Child]. It lays out the lines in sight, however long the
// text is.
//
// It keeps what it worked out about the text, to draw the next frame faster. It
// doesn't change the view otherwise. The handlers it makes do, when they run.
func (v *View) Layout(ctx bloom.Context) bloom.Child {
	v.sync()
	st, sc := v.styles.Ref(ctx), ctx.Theme()
	focused := drawfocus.Shown(ctx, v.Focused(), v.focus)
	d := &v.drawn
	if d.sc != sc || d.st != st {
		d.st, d.sc = st, sc
		fill := sc.Fill()
		d.bg = blend.Background(&st.Text, &fill)
		d.code = st.Code
		clear(d.marks.looks)
	}
	d.view, d.method = ctx.Frame, ctx.WidthMethod()
	v.match(v.caret && focused)
	v.scope(v.caret && v.guides != NoGuides)
	v.findSame(v.caret && v.same && v.sel.Empty())

	frame := st.Frame
	if focused {
		frame = st.FrameFocused
	}
	edged := frame.GetBorderTopSize() > 0
	bars := st.Scrollbar
	if !style.HasColor(bars.ThumbStyle.GetForeground()) {
		bars.ThumbStyle = bars.ThumbStyle.Foreground(frame.GetBorderTopForeground())
	}
	bar := bloom.ScrollbarOf(v.TextID()).Style(bars).HoverStyle(st.ScrollbarHover)

	w := ctx.Width() - frame.GetHorizontalFrameSize()
	withMap := v.minimap != NoMinimap && (ctx.Width() == 0 || w >= mapFrom)
	inBorder := frame.GetBorderRightSize() > 0
	wide := mapWidth
	if withMap && !v.overlay.ShowsText() {
		wide = 1 // it's a scrollbar with marks, and goes where that would
	}
	marked := withMap && wide == 1
	v.overlay.HideBar(!v.noScrollbar)
	d.covered = 0
	if withMap && !marked && v.minimap == MinimapOver {
		d.covered = wide
	}
	text := bloom.Child(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return v.text(ctx, st, focused) }))
	if d.covered > 0 {
		text = bloom.Overlay(text, bloom.Layer(v.overlay).Anchor(bloom.End, bloom.Stretch).Size(wide, 0))
	}
	body := []bloom.Child{bloom.Fill(text)}
	if withMap && !marked && d.covered == 0 {
		body = append(body, bloom.Fixed(wide, v.overlay))
	}
	var side bloom.Child // what scrolls the text
	switch {
	case marked:
		side = v.overlay
	case !v.noScrollbar:
		side = bar
	}
	if side != nil && !inBorder {
		body = append(body, bloom.Fixed(1, side))
	}
	var inner bloom.Child = bloom.Row(body...)
	if head := v.head(st); head != nil && !edged {
		inner = bloom.Column(bloom.Fixed(1, head), bloom.Fill(inner))
	}
	below := v.below(st, frame.GetBorderBottomSize() > 0)
	if len(below) > 0 {
		inner = bloom.Column(append([]bloom.Child{bloom.Fill(inner)}, below...)...)
	}
	node := bloom.Box(frame, inner).ID(v.id)
	if v.focus != nil {
		node = node.Keys(v.handlers(ctx.Frame)...).Focusable()
	} else if v.focused {
		node = node.Keys(v.handlers(ctx.Frame)...)
	}
	if edged {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		if v.title != "" {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+safe.Line(v.title)+" ").Style(style.Onto(st.Title, edge)).Truncate())
		}
		if v.info != "" {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+safe.Line(v.info)+" ").Style(style.Onto(st.Info, edge)).NoWrap())
		}
	}
	if frame.GetBorderBottomSize() > 0 {
		for i, at := range [...]bloom.Align{bloom.Start, bloom.End} {
			if v.foot[i] != nil {
				node = node.Edge(bloom.Bottom, at, v.foot[i])
			}
		}
	}
	if side != nil && inBorder {
		node = node.Edge(bloom.Right, bloom.Stretch, side)
	}
	return node
}

// below returns what goes under the text: the find bar, and without a border to put it
// on, the foot.
func (v *View) below(st *Styles, edged bool) (rows []bloom.Child) {
	if bar := v.findBar(st); bar != nil {
		rows = append(rows, bar)
	}
	if edged || v.foot[0] == nil && v.foot[1] == nil {
		return rows
	}
	row := bloom.Row(bloom.Fill(v.foot[0]), bloom.Auto(v.foot[1])).Gap(1)
	return append(rows, bloom.Fixed(1, bloom.Box(st.Foot, row)))
}

// head returns the line with the title and the info, or nil if there are none.
func (v *View) head(st *Styles) bloom.Child {
	if v.title == "" && v.info == "" {
		return nil
	}
	return bloom.Row(
		bloom.Fill(bloom.Text(safe.Line(v.title)).Style(st.Title).Truncate()),
		bloom.Auto(bloom.Text(safe.Line(v.info)).Style(st.Info).NoWrap()).Collapsible(1),
	).Gap(1)
}

// text returns the lines with what's beside them.
func (v *View) text(ctx bloom.Context, st *Styles, focused bool) bloom.Child {
	d := &v.drawn
	vp := bloom.Viewport(v.buf).ID(v.TextID()).At(v.pos).Style(st.Text).Unprintable(st.Unprintable).
		Marks(v.marks).
		LineStyle(func(line int) lipgloss.Style { return d.lineLook(v.lineOf(line)) }).
		LineEnd(v.lineEnd).
		Folds(v.closed).
		OnScroll(func(p bloom.ViewportPos) tea.Cmd { v.pos = p; return v.scrolled(p) }).
		Caret(v.sel).
		SelectionText(v.textIn)
	if v.wrap {
		vp = vp.Wrap(bloom.WrapWords)
	}
	vp = vp.OnCaret(func(sel bloom.Range) tea.Cmd {
		v.from = sel.Anchor.Line
		if v.focus == nil {
			v.focused = true
		}
		if v.onCaret != nil {
			return v.onCaret(sel)
		}
		return nil
	})
	if v.caret && focused && !v.find.typed {
		cur := st.Cursor
		if v.shaped {
			cur.Shape = v.shape
		}
		vp = vp.Cursor(&cur)
	}

	if v.onPoint != nil {
		vp = vp.On(on.Mouse(v.pointed), on.Hover(func(in bool) tea.Cmd {
			if in {
				return nil
			}
			return v.onPoint(bloom.Pos{}, false)
		}))
	}

	vp, gutter, signs := v.gutters(vp, st)
	if v.under {
		b := v.messagesBelow(ctx.Width() - gutter - d.covered - 1)
		vp = vp.Insets(b.insets, func(i int) bloom.Child { return v.showBelow(b, i, gutter) })
	}
	var over []bloom.LayerNode
	if gutter > 0 {
		// It's a layer of its own, so that a press on it does something at once. On text,
		// the root waits for a double click first.
		over = append(over, bloom.Layer(bloom.Drawable(nothing{})).ID(v.id+"/gutter").Anchor(bloom.Start, bloom.Stretch).Size(gutter, 0).Transparent().
			On(on.Drag(func(e on.Event) tea.Cmd { return v.onGutter(e, signs) }), v.wheel(ctx)))
	}
	if rows := v.stickyRows(st); len(rows) > 0 {
		over = append(over, bloom.Layer(bloom.Column(rows...)).ID(v.id+"/sticky").Anchor(bloom.Stretch, bloom.Start).Size(0, len(rows)).
			On(v.wheel(ctx)))
	}
	if len(over) == 0 {
		return vp
	}
	return bloom.Overlay(vp, over...)
}

// nothing draws nothing, so what's under it shows.
type nothing struct{}

// Draw implements [uv.Drawable].
func (nothing) Draw(uv.Screen, uv.Rectangle) {}

// Measure implements [bloom.Measurer]. A layer without a size would be left out.
func (nothing) Measure(avail bloom.Size) bloom.Size { return avail }

// onGutter folds a block whose sign is pressed, and selects the lines whose numbers are.
func (v *View) onGutter(e on.Event, signs int) tea.Cmd {
	press, first := e.Msg.(tea.MouseClickMsg)
	if first {
		v.pulling = false
	}
	line, ok := v.lineAt(e)
	switch {
	case !ok || e.Canceled:
	case first && e.X >= signs:
		v.ToggleFold(line)
	case first:
		if !press.Mod.Contains(tea.ModShift) {
			v.from = line
		}
		v.pulling, v.to = true, line
		return v.selectLines(v.from, line)
	case v.pulling && line != v.to:
		v.to = line
		return v.selectLines(v.from, line)
	}
	return nil
}

// wheel scrolls the text for something that's drawn over it.
func (v *View) wheel(ctx bloom.Context) on.Handler {
	return on.Scroll(func(dx, dy int) tea.Cmd {
		vp, ok := v.Viewport(ctx.Frame())
		if !ok {
			return on.Pass
		}
		was := vp.Pos
		vp.Pos = vp.Down(dy * ctx.WheelStep())
		if !v.wrap {
			vp.Pos = vp.Right(dx * ctx.WheelStep())
		}
		if vp.Pos == was {
			return on.Pass
		}
		v.pos = vp.Pos
		return v.scrolled(v.pos)
	})
}

// stickyRows returns the lines that stay in sight above the text.
func (v *View) stickyRows(st *Styles) (rows []bloom.Child) {
	for _, line := range v.stuck(v.pos) {
		vp := bloom.Viewport(v.buf).ID(v.id + "/sticky/" + bloom.ID(strconv.Itoa(line))).
			At(bloom.ViewportPos{Line: line, X: v.pos.X}).Style(st.Text).Unprintable(st.Unprintable).Marks(v.marks).
			LineStyle(func(int) lipgloss.Style { return st.Sticky }).Folds(v.closed)
		vp, _, _ = v.gutters(vp, st)
		rows = append(rows, bloom.Fixed(1, bloom.Box(lipgloss.NewStyle(), vp).On(on.Down(func() tea.Cmd {
			v.pos = bloom.ViewportPos{Line: line, X: v.pos.X}
			return v.scrolled(v.pos)
		}))))
	}
	return rows
}

// gutters puts what goes beside the lines in vp, and returns how wide it is together. The
// signs of the folds start at the column signs of it.
func (v *View) gutters(vp bloom.ViewportNode, st *Styles) (_ bloom.ViewportNode, gutter, signs int) {
	d := &v.drawn
	add := func(w int, fn func(row bloom.GutterRow) string) {
		gutter += w
		vp = vp.Gutter(w, func(row bloom.GutterRow) string {
			if row.Line < 0 {
				return ""
			}
			return fn(row)
		})
	}
	// beside draws a gutter in look, on what the row's line is drawn on.
	beside := func(s string, w, line int, look lipgloss.Style) string {
		if l := v.lineOf(line); l >= toneLine {
			look = style.Onto(look, d.lineLook(l))
		}
		return look.Render(s + strings.Repeat(" ", max(w-d.method.StringWidth(s), 0)))
	}
	if len(v.problems) > 0 {
		add(2, func(row bloom.GutterRow) string {
			s, look := "", lipgloss.NewStyle()
			if p := v.worstAt(row.Line); p != nil && !row.Continued {
				s, look = at(st.Signs, int(p.Tone)), at(st.SignStyles, int(p.Tone))
			}
			return beside(s, 2, row.Line, look)
		})
	}
	if v.numbers != NoNumbers {
		digits := max(len(strconv.Itoa(v.first+v.buf.Len()-1)), 2)
		add(digits+1, func(row bloom.GutterRow) string {
			look, s := st.Number, ""
			current := v.caret && row.Line == v.sel.Head.Line
			if current {
				look = st.NumberCurrent
			}
			if !row.Continued {
				n := v.first + row.Line
				if v.numbers == Relative && v.caret && !current {
					n = max(row.Line-v.sel.Head.Line, v.sel.Head.Line-row.Line)
				}
				s = strconv.Itoa(n)
				s = strings.Repeat(" ", digits-min(len(s), digits)) + s
			}
			return beside(s, digits+1, row.Line, look)
		})
	}
	for _, fn := range v.bars {
		add(1, func(row bloom.GutterRow) string {
			b := int(fn(row.Line))
			return beside(at(st.Bars, b), 1, row.Line, at(st.BarStyles, b))
		})
	}
	signs = gutter
	switch {
	case v.folding:
		add(2, func(row bloom.GutterRow) string {
			if row.Continued {
				return beside("", 2, row.Line, st.Fold)
			}
			s, closed := v.foldSign(row.Line)
			look := st.Fold
			if closed {
				look = st.Folded
			}
			return beside(s, 2, row.Line, look)
		})
	case len(v.bars) > 0:
		add(1, func(row bloom.GutterRow) string { return beside("", 1, row.Line, lipgloss.NewStyle()) })
		signs = gutter
	}
	return vp, gutter, signs
}

// worstAt returns the diagnostic that matters most on line, or in what's folded there.
func (v *View) worstAt(line int) *Diagnostic {
	p := worst(v.on(line))
	if f, ok := v.FoldedAt(line); ok && f.From == line {
		for i := range v.problems {
			q := &v.problems[i]
			if q.From.Line > line && q.From.Line <= f.To && (p == nil || severity(q.Tone) > severity(p.Tone)) {
				p = q
			}
		}
	}
	return p
}

// lineEnd returns what goes after the end of a line: the guides of a blank one, the
// sign for the line's end, and the message of the diagnostic that matters most.
func (v *View) lineEnd(line, width int) string {
	d := &v.drawn
	st, under := d.st, d.lineLook(v.lineOf(line))
	draw := func(s string, look lipgloss.Style) string {
		return style.Onto(look, under).Render(s)
	}
	var out strings.Builder
	width -= d.covered
	if v.guides != NoGuides && v.buf.Text(line) == "" {
		if n := min(v.blankIndent(line), width); n > 0 {
			for col := range n {
				switch {
				case d.block.guide(line, col):
					out.WriteString(draw(st.Rule, st.GuideCurrent))
				case v.guides == AllGuides && col%v.indent == 0:
					out.WriteString(draw(st.Rule, st.Guide))
				default:
					out.WriteString(draw(" ", lipgloss.NewStyle()))
				}
			}
			width -= n
		}
	}
	for _, r := range v.selectedOn(line) {
		if _, _, past, ok := onLine(r, line, len(v.buf.Text(line))); ok && past && v.space != AllWhitespace {
			out.WriteString(draw(" ", st.Selection)) // the end of the line is selected too
			width--
			break
		}
	}
	if v.space == AllWhitespace {
		out.WriteString(draw(st.LineEnd, st.Whitespace))
		width -= d.method.StringWidth(st.LineEnd)
	}
	if s := v.foldText(line); s != "" {
		s = fit.Clip(s, max(width, 0), "…", d.method)
		out.WriteString(draw(s, st.Folded))
		width -= d.method.StringWidth(s)
	}
	width-- // so that it doesn't touch what's at the end
	if s := v.message(line, width, &under); s != "" {
		out.WriteString(s)
		width -= d.method.StringWidth(s)
	}
	if v.blame == nil || v.blameAt == CaretBlame && line != v.sel.Head.Line {
		return out.String()
	}
	const gap = 3
	if s := safe.Line(v.blame(line)); s != "" && width >= gap+messageMin {
		s = fit.Clip(s, width-gap, "…", d.method)
		out.WriteString(draw(strings.Repeat(" ", width-d.method.StringWidth(s)), lipgloss.NewStyle()) + draw(s, st.Blame))
	}
	return out.String()
}

// message returns the message of the diagnostic on line that matters most, in up to width
// columns, to draw on under.
func (v *View) message(line, width int, under *lipgloss.Style) string {
	d := &v.drawn
	st := d.st
	if v.under || v.messages == NoMessages || v.messages == CaretMessages && line != v.sel.Head.Line || width < messageMin {
		return ""
	}
	ds := v.on(line)
	p := worst(ds)
	if p == nil || p.Message == "" {
		return ""
	}
	msg, _, _ := strings.Cut(p.Message, "\n")
	msg = st.MessageSign + safe.Line(msg)
	if len(ds) > 1 {
		msg += " +" + strconv.Itoa(len(ds)-1)
	}
	look := at(st.Messages, int(p.Tone))
	if fg := look.GetForeground(); style.HasColor(fg) {
		bg := blend.Background(under)
		if bg == nil {
			bg = d.bg
		}
		look = look.Foreground(style.Readable(fg, bg, syntax.Contrast))
	}
	return style.Onto(lipgloss.NewStyle(), *under).Render("  ") + style.Onto(look, *under).Render(fit.Clip(msg, width-2, "…", d.method))
}

// mapMarks gives the minimap the lines with matches and diagnostics.
func (v *View) mapMarks() {
	var groups []minimap.Marks
	if len(v.search.found) > 0 {
		m := minimap.Marks{Name: "matches", Tone: style.Primary}
		for _, f := range v.search.found {
			m.Lines = append(m.Lines, f.Line)
		}
		groups = append(groups, m)
	}
	for _, t := range []style.Tone{style.Info, style.Warning, style.Danger} {
		m := minimap.Marks{Name: t.String(), Tone: t}
		for i := range v.problems {
			if v.problems[i].Tone == t {
				m.Lines = append(m.Lines, v.problems[i].From.Line)
			}
		}
		if len(m.Lines) > 0 {
			groups = append(groups, m)
		}
	}
	v.overlay.SetMarks(slices.Clip(groups)...)
}
