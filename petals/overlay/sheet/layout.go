// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"image"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// roomy is the fewest rows of a sheet that has blank ones.
const roomy = 9

// roomyStacked is the same for a sheet at the top or the bottom, which has a blank row less
// above and below its content.
const roomyStacked = 6

// hintWidth is how wide a sheet has to be to show the key that closes it. In a narrower
// one, the title needs the room.
const hintWidth = 24

// leastTitle is the fewest cells that show of the title of a sheet below.
const leastTitle = 5

// bodyID returns the ID of the scroll that the content is in, with [Sheet.Scroll].
func (s *Sheet) bodyID() bloom.ID { return s.id.Sub("body") }

// Attach returns page with the sheet over it while the sheet is open, showing content. Wrap
// the app's whole layout, so that the sheet is at the edge of the screen. Around one pane,
// it's at the edge of that.
//
// Always attach the sheet, open or not. It adds nothing to page while it's closed, and
// doesn't lay out content.
func (s *Sheet) Attach(page, content bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		s.frame = ctx.Frame
		var layers []bloom.LayerNode
		if s.open {
			layers = append(layers, s.layer(ctx, content))
		}
		return bloom.Overlay(page, layers...).ID(s.area())
	})
}

func (s *Sheet) layer(ctx bloom.Context, content bloom.Child) bloom.LayerNode {
	st := s.styles.Ref(ctx)
	s.drawn = st
	space := image.Pt(max(ctx.Width()-2*st.Margin, 1), max(ctx.Height()-2*st.Margin, 1))
	total := s.along(space.X, space.Y)
	if s.chosen(total) == 0 {
		panel := s.panel(ctx, st, content, true)
		if s.stacked() {
			s.natural = fit.Size(ctx.Theme(), space.X, space.Y, panel).H
		} else {
			s.natural = fit.Size(ctx.Theme(), 0, space.Y, panel).W
		}
	}

	at := s.place(space, s.drawnSize(total))
	panel := s.panel(ctx, st, content, at.Dx() >= hintWidth)
	l := bloom.Layer(bloom.Auto(panel).ID(s.inside()).Scope()).
		ID(s.id).
		Margin(st.Margin).
		Place(at).
		Keys(s.handlers()...)
	if s.modal() {
		l = l.Modal().Backdrop(st.Backdrop...).
			On(on.ClickOutside(func() tea.Cmd { return s.dismiss(overlay.ClickOutside) }))
	}
	if st.Open.Enabled() {
		l = l.Enter(st.Open.Options(), s.motion(st.Open))
	}
	if st.Hide.Enabled() {
		l = l.Exit(st.Hide.Options(), s.motion(st.Hide))
	}
	if s.decorate != nil {
		l = s.decorate(l)
	}
	return l
}

// motion returns the effect of a sheet that appears or goes with tr.
func (s *Sheet) motion(tr style.Transition) fx.Effect {
	if tr.Move {
		return fx.Slide{From: s.side}
	}
	return fx.Fade{}
}

// panel returns the sheet: the edge that faces the page, and the box beside it. With hint
// set, it shows the key that closes it.
func (s *Sheet) panel(ctx bloom.Context, st *Styles, content bloom.Child, hint bool) bloom.Child {
	sc := ctx.Theme().On(style.Raised)
	box, b := st.Box.UnsetMargins(), st.Box.GetBorderStyle()
	var corners [2]string
	switch s.side { //nolint:exhaustive // It's never a corner.
	case bloom.Left:
		box, corners = box.BorderRight(false), [2]string{b.TopRight, b.BottomRight}
	case bloom.Top:
		box, corners = box.BorderBottom(false), [2]string{b.BottomLeft, b.BottomRight}
	case bloom.Bottom:
		box, corners = box.BorderTop(false), [2]string{b.TopLeft, b.TopRight}
	default:
		box, corners = box.BorderLeft(false), [2]string{b.TopLeft, b.BottomLeft}
	}
	if st.Box.GetHorizontalBorderSize()+st.Box.GetVerticalBorderSize() == 0 {
		corners = [2]string{}
	}

	// The title goes on the line at the top, if there's one.
	titled := box.GetBorderTopSize() > 0
	tail := s.tail(st, hint)
	rows := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return s.rows(ctx, st, content, tail, !titled && s.side != bloom.Bottom)
	})
	body := bloom.Box(box.PaddingTop(0).PaddingRight(0).PaddingBottom(0), rows).Theme(sc)
	if s.scrolls {
		body = body.On(on.Scroll(func(_, dy int) tea.Cmd { return s.scroll.By(dy * ctx.WheelStep()) }))
	}
	if titled {
		body = body.Edge(bloom.Top, bloom.End, tail).Edge(bloom.Top, bloom.Start, s.onLine(st, 1, ctx.WidthMethod()))
	}
	edge := s.line(sc, st, corners, tail, ctx.WidthMethod())
	switch s.side { //nolint:exhaustive // It's never a corner.
	case bloom.Left:
		return bloom.Row(bloom.Fill(body), edge)
	case bloom.Top:
		return bloom.Column(bloom.Fill(body), edge)
	case bloom.Bottom:
		return bloom.Column(edge, bloom.Fill(body))
	default:
		return bloom.Row(edge, bloom.Fill(body))
	}
}

// line returns the edge that faces the page, with the title on it at the top of a sheet at
// the bottom.
func (s *Sheet) line(sc style.Scope, st *Styles, corners [2]string, tail bloom.Child, method ansi.Method) bloom.Child {
	glyphs := &st.Edge.Beside
	if s.stacked() {
		glyphs = &st.Edge.Stacked
	}
	look, glyph, grip := &st.Edge.Idle, glyphs.Line, st.Edge.GripLen
	switch {
	case s.fixed:
		grip = 0
	case s.handle.Held():
		look, glyph = &st.Edge.Active, glyphs.Held
	case s.handle.Hovered():
		look = &st.Edge.Hover
	}
	line := handle.Line{
		Down: s.stacked(), Line: glyph, Grip: glyphs.Grip, GripLen: grip, Corners: corners,
		LineStyle: look.Line, GripStyle: look.Grip,
	}
	if s.side == bloom.Bottom {
		line.Start, line.End = s.onLine(st, 1, method), tail
		// Without a line to be on, they line up with the content.
		if strings.TrimSpace(glyphs.Line) == "" {
			line.Start = s.onLine(st, max(st.Box.GetPaddingLeft()-1, 0), method)
			if tail != nil {
				line.End = bloom.Row(bloom.Auto(tail), bloom.Fixed(max(st.Box.GetPaddingRight()-2, 0), nil))
			}
		}
	}
	var fill lipgloss.Style
	if bg := st.Box.GetBackground(); style.HasColor(bg) {
		fill = fill.Background(bg)
	}
	node := bloom.Fixed(1, bloom.Box(fill, line).Theme(sc)).ID(s.id.Sub("edge"))
	if !s.fixed {
		node = node.On(s.handle.Mouse(s.edge())...)
	}
	return node
}

// onLine returns the title with spaces around it that keep a line off it, of which before
// go before it. It's nil without a title.
func (s *Sheet) onLine(st *Styles, before int, method ansi.Method) bloom.Child {
	title := s.heading(st, method)
	if title == nil {
		return nil
	}
	space := func(n int) bloom.Child { return bloom.Fixed(n, bloom.Text(strings.Repeat(" ", n))) }
	return bloom.Row(space(before), bloom.Auto(title), space(1))
}

// heading returns the title, after those of the sheets below. Without room for all of them,
// those below are cut, and then left out from the lowest up.
func (s *Sheet) heading(st *Styles, method ansi.Method) bloom.Child {
	var below []*Sheet
	for o := s.below; o != nil && o.open; o = o.below {
		if o.title != "" {
			below = append(below, o)
		}
	}
	if s.title == "" && len(below) == 0 {
		return nil
	}
	var parts []bloom.Child
	then := fit.Sep(" "+st.Then+" ", st.ThenStyle, method)
	for i, o := range slices.Backward(below) {
		name := bloom.Text(o.title).Style(st.Under).HoverStyle(st.UnderHover).Truncate().
			ID(s.id.Sub("under").Sub(i)).
			On(on.Click(func() tea.Cmd { cmd, _ := o.uncover(overlay.CloseButton); return cmd }))
		least := min(method.StringWidth(o.title), leastTitle) + method.StringWidth(st.Then) + 2
		parts = append(parts, bloom.Auto(bloom.Row(bloom.Auto(name), then)).Min(least).Collapsible(len(below)-i))
	}
	title := bloom.Auto(bloom.Text(s.title).Style(st.Title).Truncate())
	if len(parts) > 0 {
		title = title.Min(method.StringWidth(s.title))
	}
	return bloom.Row(append(parts, title)...)
}

// tail returns the end of the header: the actions, and the button that closes the sheet,
// with its key if hint is set. It's nil if there are none.
func (s *Sheet) tail(st *Styles, hint bool) bloom.Child {
	var parts []bloom.Child
	for _, c := range s.actions {
		parts = append(parts, bloom.Fixed(1, bloom.Text(" ")), bloom.Auto(c))
	}
	if st.CloseGlyph != "" {
		if b := s.km().Close; hint && b.Enabled() {
			parts = append(parts, bloom.Auto(bloom.Text(" "+st.Hint.Binding(b)).NoWrap()))
		}
		parts = append(parts, bloom.Auto(s.closer.Label(st.CloseGlyph)))
	}
	if len(parts) == 0 {
		return nil
	}
	return bloom.Row(parts...)
}

// rows returns what's in the sheet's box, below a header of its own if header is set.
func (s *Sheet) rows(ctx bloom.Context, st *Styles, content, tail bloom.Child, header bool) bloom.Child {
	// The rows add the padding on the right themselves, so that the header's button and the
	// scrollbar can use it.
	padR := st.Box.GetPaddingRight()
	fixed := 0 // the rows that the content doesn't have
	blank := func(n int) bloom.Child {
		least := roomy
		if s.stacked() {
			n, least = max(n-1, 0), roomyStacked
			if s.natural > 0 { // one that's as tall as its content needs was measured with them
				least = min(least, s.natural-2) // the edge, and the border across from it
			}
		}
		if ctx.Height() < least {
			n = 0
		}
		fixed += n
		return bloom.Fixed(n, nil)
	}
	rows, bottom := []bloom.Child{blank(st.Box.GetPaddingTop())}, blank(st.Box.GetPaddingBottom())
	if header {
		if title := s.heading(st, ctx.WidthMethod()); title != nil || tail != nil {
			rows = append(rows,
				bloom.Fixed(1, bloom.Row(bloom.Fill(title), bloom.Auto(tail), bloom.Fixed(max(padR-1, 0), nil))),
				blank(1))
			fixed++
		}
	}
	main := bloom.Fill(bloom.Row(bloom.Fill(content), bloom.Fixed(padR, nil)))
	if s.scrolls {
		padR = max(padR, 1)
		w := max(ctx.Width()-padR, 1)
		h := fit.Size(ctx.Theme(), w, 0, content).H
		main = s.scroll.Layout(s.bodyID(), content, h, ctx.Height()-fixed, padR, st.Scrollbar, st.ScrollbarHover)
	}
	return bloom.Column(append(rows, main.ID(s.main()).Scope(), bottom)...)
}
