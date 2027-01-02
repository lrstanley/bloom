// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/cells"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It takes the last frame that the program drew. It doesn't
// wait for one, whatever the program does.
//
// It remembers how the view is drawn, and tells the program what changed of that, such as its
// size. It doesn't change the view otherwise. The handlers do, when they run.
func (v *View) Layout(ctx bloom.Context) bloom.Child {
	st := v.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, v.Focused(), v.focus)
	v.noteFocus(focused)
	v.noteColors(ctx.Theme(), st)
	v.drawn.still = ctx.Theme().Theme().MotionLevel() != anim.Full
	if v.run != nil {
		v.frame = v.run.take()
	}
	f := v.frame
	captured := focused && v.Captured()

	frame := st.Frame
	switch {
	case captured, focused && !v.Running():
		frame = st.FrameFocused
	case focused:
		frame = st.FrameReleased
	}
	topped, footed := frame.GetBorderTopSize() > 0, frame.GetBorderBottomSize() > 0

	scr := v.screen(st, captured)
	hs := []on.Handler{
		on.Drag(v.onDrag), on.Mouse(v.onMouse),
		on.ScrollAt(func(e on.Event, _, dy int) tea.Cmd { return v.onWheel(e, dy, ctx.WheelStep()) }),
	}
	if f.state.Modes.Mouse == MouseMotion && v.Running() {
		hs = append(hs, on.Hover(func(bool) tea.Cmd { return nil })) // which is what has motion be reported
	}
	body := bloom.Drawable(scr).ID(v.id.Sub("screen")).On(hs...)
	if c := f.state.Cursor; captured && !c.Hidden && f.n > 0 {
		cur := tea.NewCursor(c.X, c.Y)
		cur.Shape, cur.Blink, cur.Color = c.Shape, c.Blink, c.Color
		body = body.Cursor(cur)
	}
	var inner bloom.Child = body
	var layers []bloom.LayerNode
	corner := func(c bloom.Child, x, y bloom.Align) { layers = append(layers, bloom.Layer(c).Anchor(x, y)) }

	if v.starting != nil && f.n == 0 && v.exit == nil {
		corner(v.starting, bloom.Center, bloom.Center)
	}
	hint := v.hint(focused)
	if scrolled := f.state.Offset; scrolled > 0 && !footed {
		corner(bloom.Text(" ↑ "+strconv.Itoa(scrolled)+" ").Style(st.Hint), bloom.End, bloom.Start)
	}
	if hint != "" && !footed && v.exit == nil {
		corner(bloom.Text(" "+hint+" ").Style(st.Hint).Truncate(), bloom.End, bloom.End)
	}
	var bar bloom.Child
	if total := f.state.History + f.h; !v.noScrollbar && f.state.History > 0 && (frame.GetBorderRightSize() > 0 || f.state.Offset > 0) {
		bars := st.Scrollbar
		if !style.HasColor(bars.ThumbStyle.GetForeground()) {
			bars.ThumbStyle = bars.ThumbStyle.Foreground(frame.GetBorderTopForeground())
		}
		bar = bloom.Scrollbar(total, f.h, f.state.History-f.state.Offset).Style(bars).HoverStyle(st.ScrollbarHover).
			OnScroll(func(row int) tea.Cmd { v.ScrollTo(row); return nil })
		if frame.GetBorderRightSize() == 0 {
			top := 1 // under how far it's scrolled
			layers = append(layers, bloom.Layer(bloom.Column(bloom.Fixed(top, nil), bloom.Fill(bar))).
				Anchor(bloom.End, bloom.Start).Size(1, full).Transparent())
			bar = nil
		}
	}
	if v.exit != nil {
		layers = append(layers, bloom.Layer(v.ending(st)).Anchor(bloom.Start, bloom.End).Size(full, 1))
	}
	if len(layers) > 0 {
		inner = bloom.Overlay(inner, layers...)
	}

	node := bloom.Box(frame, inner).ID(v.id)
	if v.focus != nil {
		node = node.Keys(v.handlers()...).Focusable()
	} else if v.focused {
		node = node.Keys(v.handlers()...)
	}
	if topped {
		node = v.head(node, st, frame)
	}
	if footed {
		if hint != "" {
			node = node.Edge(bloom.Bottom, bloom.End, bloom.Text(" "+hint+" ").Style(onto(st.Hint, frame)).Truncate())
		}
		if p := f.state.Progress; p.State != ProgressNone && v.Running() {
			node = node.Edge(bloom.Bottom, bloom.Stretch, bloom.Drawable(v.progress(p, st, frame)))
		}
	}
	if bar != nil {
		node = node.Edge(bloom.Right, bloom.Stretch, bar)
	}
	return node
}

// onto returns a style for a text on the border of a frame.
func onto(st, frame lipgloss.Style) lipgloss.Style {
	return style.Onto(st, lipgloss.NewStyle().Background(frame.GetBorderTopBackground()))
}

// head adds the title and the info to the frame.
func (v *View) head(node bloom.BoxNode, st *Styles, frame lipgloss.Style) bloom.BoxNode {
	title, info := safe.Line(v.frame.state.Title), safe.Line(v.info)
	if title == "" {
		title = safe.Line(v.title)
	}
	look := st.Title
	if time.Now().Before(v.bellUntil) {
		look = st.Bell
	}
	if title != "" {
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(onto(look, frame)).Truncate())
	}
	if n := v.frame.state.Offset; n > 0 {
		info = "↑ " + strconv.Itoa(n)
	}
	if info != "" {
		node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+info+" ").Style(onto(st.Info, frame)).NoWrap())
	}
	return node
}

// hint returns what the keys do that the user can't know of.
func (v *View) hint(focused bool) string {
	km := v.keys.Get()
	first := func(b key.Binding) string {
		if keys := b.Keys; len(keys) > 0 {
			return key.Format(keys[0])
		}
		return ""
	}
	switch {
	case v.noHints || !focused || !v.Running():
	case v.released:
		if k := first(km.Capture); k != "" {
			return k + " to type"
		}
	case v.look == Bordered:
		if k := first(km.Release); k != "" {
			return k + " to leave"
		}
	}
	return ""
}

// full is the size of a layer that's as long as what it's on, which limits it.
const full = math.MaxInt16

// ending returns the row that says how the program ended.
func (v *View) ending(st *Styles) bloom.Child {
	look, text := st.Done, v.exit.String()
	if !v.exit.OK() {
		look = st.Failed
	}
	keys := v.keys.Get().Restart.Keys
	label := " restart "
	if len(keys) > 0 {
		label = " " + key.Format(keys[0]) + " restart "
	}
	return bloom.Box(look, bloom.Row(
		bloom.Fill(bloom.Text(" "+safe.Line(text)).Style(look).Truncate()),
		bloom.Auto(bloom.Text(label).Style(st.Restart).HoverStyle(st.RestartHover).NoWrap().On(on.Click(v.Restart))),
	))
}

// noteFocus tells the program whether it has the focus, if that changed.
func (v *View) noteFocus(focused bool) {
	d := &v.drawn
	if focused {
		v.rang = v.rang && v.unfocused
	}
	if d.focused && !focused {
		v.released = v.manual // for when it has it again
	}
	d.focused = focused
	if told := focused && !v.unfocused; v.run != nil && d.told != told {
		d.told = told
		v.run.focus(told)
	}
}

// noteColors tells the program the colors, if those changed.
func (v *View) noteColors(sc style.Scope, st *Styles) {
	p := sc.Theme().Palette()
	g := p.On(sc.Layer())
	fg, bg := g.Text.Color, g.Fill.Color
	if bg == nil {
		bg = p.Page
	}
	if !style.HasColor(fg) || !style.HasColor(bg) { // only whether it's dark is known
		fg, bg = color.White, color.Black
		if !p.Dark {
			fg, bg = bg, fg
		}
	}
	c := Colors{Foreground: fg, Background: bg, ANSI: st.ANSI}
	if d := &v.drawn; d.colors != c {
		if d.colors = c; v.run != nil {
			v.run.colors(c)
		}
	}
}

// screen draws the last frame.
type screen struct {
	look

	v      *View
	n      uint64 // of the frame
	cursor Cursor // shown among the cells, for when the terminal's own isn't on it
}

// look is what all cells of a screen depend on, besides those of the frame.
type look struct {
	run            *run
	sized          bool // the view's size isn't the program's
	rows           int  // of the frame
	ended, alt     bool
	fg, bg         color.Color // where the program set none
	ansi           [16]color.Color
	mark, selected uv.Style // how the cursor looks that's shown among the cells, and what's selected
	// selection is what's selected, by rows counted from top on, which is the first one in sight.
	picked    bool
	selection selection
	top       int
}

// screen returns what draws the last frame. focused is whether the terminal's cursor is on it.
func (v *View) screen(st *Styles, focused bool) *screen {
	f := v.frame
	s := &screen{v: v, n: f.n, cursor: f.state.Cursor}
	s.run, s.sized, s.rows, s.ended, s.alt = v.run, v.cols != 0, f.h, v.exit != nil, f.state.Alt
	s.ansi, s.mark = st.ANSI, cells.Style(st.Cursor)
	s.fg, s.bg = v.defaults()
	s.cursor.Hidden = s.cursor.Hidden || focused || s.ended || f.n == 0
	if v.selection != 0 {
		s.picked, s.selection, s.top = true, v.selected, f.state.History-f.state.Offset
		if s.selected = cells.Style(st.Selection); !style.HasColor(st.Selection.GetBackground()) {
			s.selected = uv.Style{}
		}
	}
	return s
}

// Changed implements [bloom.Incremental].
func (s *screen) Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle {
	p, ok := prev.(*screen)
	if !ok || p.look != s.look || s.ended && p.n != s.n {
		return area
	}
	from, to := area.Dy(), 0
	add := func(y int) { from, to = min(from, y), max(to, y+1) }
	if p.n != s.n {
		for y, n := range s.v.frame.rows {
			if n > p.n {
				add(y)
			}
		}
	}
	if p.cursor != s.cursor {
		for _, c := range [2]*Cursor{&p.cursor, &s.cursor} {
			if !c.Hidden {
				add(c.Y)
			}
		}
	}
	if from >= to {
		s.drawn() // as it would be
		return uv.Rectangle{}
	}
	return image.Rect(area.Min.X, area.Min.Y+from, area.Max.X, area.Min.Y+to).Intersect(area)
}

// drawn tells the program that it's in sight.
func (s *screen) drawn() {
	if s.run != nil {
		s.run.drawn()
	}
}

// Draw implements [uv.Drawable].
func (s *screen) Draw(scr uv.Screen, area uv.Rectangle) {
	v, f := s.v, s.v.frame
	if s.run != nil && !s.sized {
		s.run.resize(area.Dx(), area.Dy())
	}
	s.drawn()
	st := &f.state
	shift := 0
	if s.ended && !s.alt { // the last row is covered by the one that says so
		shift = max(st.Cursor.Y+2-area.Dy(), 0)
	}
	v.drawn.shift = shift

	plain := s.fg == nil && s.bg == nil && s.ansi == [16]color.Color{}
	var c uv.Cell
	vis := area
	if part, ok := scr.(interface{ Visible() image.Rectangle }); ok { // the rest is scrolled away, or didn't change
		vis = part.Visible().Intersect(area)
	}
	vis = vis.Sub(area.Min)
	for y := vis.Min.Y; y < min(f.h-shift, vis.Max.Y); y++ {
		row := f.row(y + shift)
		from, to, selected := 0, 0, false
		if s.picked {
			from, to, selected = s.selection.columns(y + shift + s.top)
		}
		// A cell before the first can be a wide one that reaches into it.
		for x := max(vis.Min.X-1, 0); x < min(len(row), vis.Max.X); x++ {
			in := &row[x]
			if in.Width == 0 {
				continue // it's of the one before
			}
			picked := selected && x >= from && x <= to
			if plain && !picked {
				if in.Content != " " || in.Style != (uv.Style{}) {
					put(scr, area.Min.X+x, area.Min.Y+y, in)
				}
				continue
			}
			c = *in
			s.recolor(&c.Style)
			if picked {
				s.pick(&c.Style)
			}
			put(scr, area.Min.X+x, area.Min.Y+y, &c)
		}
	}
	if cur := &s.cursor; !cur.Hidden {
		if in := f.CellAt(cur.X, cur.Y); in != nil && cur.X < area.Dx() && cur.Y < area.Dy() {
			c = *in
			s.recolor(&c.Style)
			patch(&c.Style, s.mark)
			put(scr, area.Min.X+cur.X, area.Min.Y+cur.Y, &c)
		}
	}
}

// put sets a cell of the program's. It takes as many cells as it does to the program, or what's
// after it would move. The terminal can measure a character made of several in another way than
// the emulator does. Then it's drawn with a space after it, or only as much of it as fits.
func put(scr uv.Screen, x, y int, c *uv.Cell) {
	if _, n := utf8.DecodeRuneInString(c.Content); n == len(c.Content) {
		scr.SetCell(x, y, c)
		return
	}
	method, s := scr.WidthMethod(), c.Content
	w := method.StringWidth(s)
	if w == c.Width {
		scr.SetCell(x, y, c)
		return
	}
	for w > c.Width {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
		w = method.StringWidth(s)
	}
	part := *c
	if w > 0 {
		part.Content, part.Width = strings.TrimRight(s, "\u200d"), w // without what joins it to the rest
		scr.SetCell(x, y, &part)
	}
	part.Content, part.Width = " ", 1
	for ; w < c.Width; w++ {
		scr.SetCell(x+w, y, &part)
	}
}

// color returns what a program's color is shown as.
func (l *look) color(c color.Color) color.Color {
	n := 16
	switch c := c.(type) {
	case ansi.BasicColor:
		n = int(c)
	case ansi.IndexedColor:
		n = int(c)
	}
	if n < 16 && l.ansi[n] != nil {
		return l.ansi[n]
	}
	return c
}

// recolor has a cell be in the colors that are shown.
func (l *look) recolor(c *uv.Style) {
	c.Fg, c.Bg = or(l.color(c.Fg), l.fg), or(l.color(c.Bg), l.bg)
	if c.UnderlineColor != nil {
		c.UnderlineColor = l.color(c.UnderlineColor)
	}
}

// pick has a cell look selected.
func (l *look) pick(c *uv.Style) {
	if l.selected == (uv.Style{}) {
		c.Attrs ^= uv.AttrReverse
		return
	}
	patch(c, l.selected)
}

// defaults returns the colors of the cells that have none, as far as the program set them.
func (v *View) defaults() (fg, bg color.Color) {
	st := &v.frame.state
	if st.Reversed {
		return or(st.Background, v.drawn.colors.Background), or(st.Foreground, v.drawn.colors.Foreground)
	}
	return st.Foreground, st.Background
}

func or(c, other color.Color) color.Color {
	if c == nil {
		return other
	}
	return c
}

// patch has a style be like another one, as far as that says something.
func patch(st *uv.Style, with uv.Style) {
	st.Fg, st.Bg = or(with.Fg, st.Fg), or(with.Bg, st.Bg)
	st.Attrs |= with.Attrs
	if with.Underline != 0 {
		st.Underline = with.Underline
	}
}

// bar draws the progress over the bottom border.
type bar struct {
	style    uv.Style
	char     string
	from, to float64 // the part of it that's drawn, from 0 to 1
}

// Changed implements [bloom.Incremental].
func (b bar) Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle {
	if prev == uv.Drawable(b) {
		return uv.Rectangle{}
	}
	return area
}

// Draw implements [uv.Drawable].
func (b bar) Draw(scr uv.Screen, area uv.Rectangle) {
	c := uv.Cell{Content: b.char, Width: 1, Style: b.style}
	w := float64(area.Dx())
	for x := int(b.from * w); x < area.Dx() && float64(x) < b.to*w; x++ {
		scr.SetCell(area.Min.X+x, area.Min.Y, &c)
	}
}

// busyFor is how long a progress of unknown length takes to cross the border, and busyWide how
// much of that it covers.
const busyFor, busyWide = 1600 * time.Millisecond, 0.25

// progress returns what draws p.
func (v *View) progress(p Progress, st *Styles, frame lipgloss.Style) uv.Drawable {
	look := st.Progress
	switch p.State {
	case ProgressError:
		look = st.ProgressError
	case ProgressWarning:
		look = st.ProgressWarning
	case ProgressNone, ProgressNormal, ProgressBusy:
	}
	b := bar{style: cells.Style(onto(look, frame)), char: st.ProgressRune, to: float64(p.Percent) / 100}
	switch {
	case p.State == ProgressBusy && v.drawn.still:
		b.to = 1
	case p.State == ProgressBusy:
		at := float64(time.Now().UnixMilli()%busyFor.Milliseconds()) / float64(busyFor.Milliseconds())
		b.from = at*(1+busyWide) - busyWide
		b.to, b.from = b.from+busyWide, max(b.from, 0)
	case p.Percent == 0 && p.State != ProgressNormal:
		b.to = 1 // the whole work failed, or waits
	}
	return b
}

// busy returns a command that moves the progress, if it's one that does.
func (v *View) busy() tea.Cmd {
	if v.drawn.busy || v.look != Bordered || !v.Running() || v.frame.state.Progress.State != ProgressBusy || v.drawn.still {
		return nil
	}
	v.drawn.busy = true
	return tea.Tick(busyEvery, func(time.Time) tea.Msg { return busyMsg{v.id} })
}
