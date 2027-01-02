// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

import (
	"cmp"
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/flex"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minDetails is the fewest rows of longer details that show before the slate
// leaves something else out for them.
const minDetails = 4

// Layout implements [bloom.Child]. A [Centered] slate is in the middle of the
// space it's given, so it's usually placed where it fills a pane. In a column
// that gives it no height of its own, it's as tall as it needs.
func (s *Slate) Layout(ctx bloom.Context) bloom.Child {
	st := s.styles.Ref(ctx)
	s.drawn = st
	s.frame = ctx.Frame
	return bloom.Column(bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		if st.Look == Compact {
			return s.compact(ctx, st)
		}
		return s.centered(ctx, st)
	}))).ID(s.id).Keys(s.handlers()...)
}

// part is a part of a slate, and the size it takes. A width of zero is for as
// wide as it needs.
type part struct {
	child bloom.Child
	size  bloom.Size
}

// compact lays the slate out in one row, or in two if the title and the buttons
// don't fit in one, with the details under it.
func (s *Slate) compact(ctx bloom.Context, st *Styles) bloom.Child {
	sc, method := ctx.Theme(), ctx.WidthMethod()
	line, under := s.line(st, method), bloom.Child(nil)
	if ends := s.ends(sc, st, method); len(ends) > 0 {
		_, lead := s.lead(st, method)
		end := bloom.Row(ends...)
		if ctx.Height() > 1 && lead+method.StringWidth(s.title)+method.StringWidth(st.Sep)+fit.Size(sc, 0, 1, end).W > ctx.Width() {
			under = bloom.Row(bloom.Fixed(lead, nil), bloom.Fill(end))
		} else {
			line.End = append([]bloom.Child{fit.Sep(st.Sep, st.SepStyle, method)}, ends...)
		}
	}
	rows := []bloom.Child{bloom.Fixed(1, line)}
	if under != nil {
		rows = append(rows, bloom.Fixed(1, under))
	}
	if room := ctx.Height() - len(rows); s.IsOpen() && room > st.Details.GetVerticalFrameSize() {
		d := s.box(st, ctx.Width(), room, method)
		rows = append(rows, bloom.Fixed(min(d.size.H, room), bloom.Row(bloom.Fixed(d.size.W, d.child))))
	}
	return bloom.Column(rows...)
}

// centered lays the slate out in the middle, with as much of it as fits.
func (s *Slate) centered(ctx bloom.Context, st *Styles) bloom.Child {
	sc, w, h, method := ctx.Theme(), ctx.Width(), ctx.Height(), ctx.WidthMethod()
	var details []part
	if s.IsOpen() {
		details = []part{s.box(st, w, h, method)}
	}
	// try returns the groups under each other and then the details, with gap
	// blank rows between them. It returns nil if they don't fit with at least
	// the given rows of the details.
	try := func(gap, least int, groups ...[]part) bloom.Child {
		rows, taken := stack(append(groups, details), gap)
		if over := taken - h; over > 0 {
			if len(details) == 0 || details[0].size.H-over < least+st.Details.GetVerticalFrameSize() {
				return nil
			}
			rows[len(rows)-1] = bloom.Fixed(details[0].size.H-over, middle(details[0]))
		}
		return bloom.Column(rows...).Justify(flex.Center)
	}

	said, buttons := s.said(sc, st, w, method), s.buttonRows(sc, w)
	if c := try(st.Gap, minDetails, s.picture(sc, st, w, method), said, buttons); c != nil {
		return c
	}
	if c := try(st.Gap, minDetails, said, buttons); c != nil {
		return c
	}
	if c := try(0, minDetails, said, buttons); c != nil {
		return c
	}
	line := s.line(st, method)
	title := oneRow(sc, w, line)
	if c := try(0, 1, title, buttons); c != nil {
		return c
	}

	// The buttons are cut from here, and then so is the title.
	ends := s.ends(sc, st, method)
	if h > 1 {
		if len(ends) > 0 {
			end := bloom.Row(ends...)
			buttons = []part{{end, fit.Size(sc, w, 1, end)}}
		}
		if c := try(0, 1, title, buttons); c != nil {
			return c
		}
		details = nil
		return try(0, 0, title, buttons)
	}
	if len(ends) > 0 {
		line.End = append([]bloom.Child{bloom.Fixed(1, nil)}, ends...)
	}
	rows, _ := stack([][]part{oneRow(sc, w, line)}, 0)
	return bloom.Column(rows...).Justify(flex.Center)
}

// stack returns the parts of groups under each other, with gap blank rows
// between the groups, and how many rows they take.
func stack(groups [][]part, gap int) (rows []bloom.Child, taken int) {
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		if len(rows) > 0 && gap > 0 {
			rows = append(rows, bloom.Fixed(gap, nil))
			taken += gap
		}
		for _, p := range g {
			rows = append(rows, bloom.Fixed(p.size.H, middle(p)))
			taken += p.size.H
		}
	}
	return rows, taken
}

// middle returns a row with p in the middle.
func middle(p part) bloom.Child {
	slot := bloom.Auto(p.child)
	if p.size.W > 0 {
		slot = bloom.Fixed(p.size.W, p.child)
	}
	return bloom.Row(slot).Justify(flex.Center)
}

// atMost returns w, or limit if there's one and it's less.
func atMost(w, limit int) int {
	if limit > 0 {
		return min(w, limit)
	}
	return w
}

// picture returns the art, or none if it's wider than w cells.
func (s *Slate) picture(sc style.Scope, st *Styles, w int, method ansi.Method) []part {
	art := cmp.Or(s.art, st.Art)
	if art == "" {
		return nil
	}
	size := textSize(sc, art, st.ArtStyle, 0, method)
	if size.W > w {
		return nil
	}
	return []part{{bloom.Text(art).Style(st.ArtStyle).NoWrap(), size}}
}

// said returns the title and the text, wrapped.
func (s *Slate) said(sc style.Scope, st *Styles, w int, method ansi.Method) []part {
	var parts []part
	add := func(text string, ink lipgloss.Style) {
		if text != "" {
			size := textSize(sc, text, ink, atMost(w, st.Width), method)
			parts = append(parts, part{bloom.Text(text).Style(ink.Align(lipgloss.Center)), size})
		}
	}
	add(s.title, st.Title)
	add(s.text, st.Text)
	return parts
}

// textSize returns the size of text in ink, wrapped at words to w cells. A w of
// zero is for no limit.
func textSize(sc style.Scope, text string, ink lipgloss.Style, w int, method ansi.Method) bloom.Size {
	if method == ansi.GraphemeWidth { // which is what Size measures with
		return fit.Size(sc, w, 0, bloom.Text(text).Style(ink))
	}
	text = strings.ReplaceAll(text, "\t", "    ") // as ink does
	tw, th := canvas.Measure(text, method)
	frameW, frameH := ink.GetFrameSize()
	if w > 0 && tw+frameW > w {
		var buf bloom.Buffer
		buf.SetContent(text)
		tw = max(w-frameW, 1)
		th = countRows(&buf, tw, math.MaxInt, method)
	}
	return bloom.Size{W: tw + frameW, H: th + frameH}
}

// countRows returns how many rows the lines of buf take, wrapped at words to w
// cells. It stops counting at most.
func countRows(buf *bloom.Buffer, w, most int, method ansi.Method) int {
	if buf.Widest(method) <= w {
		return min(buf.Len(), most)
	}
	n := 0
	for i := 0; i < buf.Len() && n < most; i++ {
		n += buf.RowsOf(i, w, bloom.WrapWords, method)
	}
	return min(n, most)
}

// buttonRows returns the buttons beside each other, on as many rows as they need
// in w cells.
func (s *Slate) buttonRows(sc style.Scope, w int) []part {
	const gap = 1
	var rows []part
	var row []bloom.Child
	used := 0
	end := func() {
		if len(row) > 0 {
			rows = append(rows, part{bloom.Row(row...).Gap(gap), bloom.Size{W: used, H: 1}})
		}
		row, used = nil, 0
	}
	tall := 1
	for _, b := range s.buttons() {
		size := fit.Size(sc, 0, 0, b)
		tall = max(tall, size.H)
		if len(row) > 0 && used+gap+size.W > w {
			end()
		}
		if len(row) > 0 {
			used += gap
		}
		row, used = append(row, bloom.Fixed(size.W, b)), min(used+size.W, w)
	}
	end()
	for i := range rows {
		rows[i].size.H = tall
	}
	return rows
}

// box returns the details in their box, which is as wide as they need, up to w
// cells. At most h rows of them count.
func (s *Slate) box(st *Styles, w, h int, method ansi.Method) part {
	// The scrollbar is at the end of the right padding.
	padR := max(st.Details.GetPaddingRight(), 1)
	frame := st.Details.PaddingRight(0)
	view := bloom.Viewport(s.buf).ID(s.detailsID()).At(s.pos).Style(st.DetailsText).Wrap(bloom.WrapWords).Selectable().OnScroll(s.scrollTo)
	bar := bloom.ScrollbarOf(s.detailsID()).Style(st.Scrollbar).HoverStyle(st.ScrollbarHover)
	frameW, frameH := frame.GetHorizontalFrameSize()+padR, frame.GetVerticalFrameSize()
	textW := min(s.buf.Widest(method), max(atMost(w, st.DetailsWidth)-frameW, 1))
	return part{
		bloom.Box(frame, bloom.Row(bloom.Fill(view), bloom.Fixed(padR-1, nil), bloom.Fixed(1, bar))),
		bloom.Size{W: min(textW+frameW, w), H: countRows(s.buf, max(textW, 1), h, method) + frameH},
	}
}

// line returns the glyph, the title and the text in one row.
func (s *Slate) line(st *Styles, method ansi.Method) fit.Line {
	lead, _ := s.lead(st, method)
	return fit.Line{
		Lead: lead, Title: s.title, Text: s.text, Sep: st.Sep,
		TitleStyle: st.Title, TextStyle: st.Text, SepStyle: st.SepStyle,
	}
}

// lead returns the glyph and the space before the title, and their width.
func (s *Slate) lead(st *Styles, method ansi.Method) (parts []bloom.Child, width int) {
	return fit.Lead(cmp.Or(s.glyph, st.Glyph), st.Mark, method)
}

// oneRow returns l as a part, in w cells.
func oneRow(sc style.Scope, w int, l fit.Line) []part {
	return []part{{l, bloom.Size{H: fit.Size(sc, w, 1, l).H}}}
}

// ends returns the buttons for one row. Those of a [Compact] slate have a
// separator between them.
func (s *Slate) ends(sc style.Scope, st *Styles, method ansi.Method) []bloom.Child {
	var ends []bloom.Child
	for i, b := range s.buttons() {
		if i > 0 {
			sep := bloom.Fixed(1, nil)
			if st.Look == Compact {
				sep = fit.Sep(st.Sep, st.SepStyle, method)
			}
			ends = append(ends, sep)
		}
		ends = append(ends, bloom.Fixed(fit.Size(sc, 0, 1, b).W, b))
	}
	return ends
}
