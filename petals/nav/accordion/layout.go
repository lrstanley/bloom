// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/unfold"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. The accordion fills the width it's given, and is as
// tall as its headers and the sections that are open.
func (a *Accordion) Layout(ctx bloom.Context) bloom.Child {
	st := a.styles.Ref(ctx)
	a.frame = ctx.Frame
	var focused *Section
	if s := a.current(); s != nil && drawfocus.Visible(ctx, true, a.focus) {
		focused = s
	}
	rows := make([]bloom.Child, len(a.sections))
	for i, s := range a.sections {
		box := st.box(a.boxes, i == 0, i == len(a.sections)-1)
		rows[i] = a.section(st, s, box, s == focused)
	}
	return bloom.Column(rows...).ID(a.id)
}

// section returns s in box, which is its part of the accordion's.
func (a *Accordion) section(st *Styles, s *Section, box lipgloss.Style, focused bool) bloom.Child {
	header := a.header(st, s, focused)
	var rows []bloom.Child
	if !st.onLine() {
		rows = append(rows, header)
	}
	if p := s.fold.At(st.Motion, a.now()); s.body != nil && p.Visible() {
		body := bloom.Box(st.Body, s.body).ID(s.bodyID()).Keys(a.bodyKeys(s)...)
		rows = append(rows, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			return unfold.Layout(ctx, p, st.Motion, body)
		}))
	}
	if !st.onLine() {
		return bloom.Box(box, bloom.Column(rows...))
	}
	// The line is a row of its own, and the header isn't on the edge of the box, as
	// the tab key goes to what is on an edge after what is in the box.
	return bloom.Column(
		bloom.Fixed(1, line(box).Place(bloom.Stretch, header)),
		bloom.Auto(bloom.Box(box.BorderTop(false), bloom.Column(rows...))),
	)
}

// line returns the top line of box, with its corners.
func line(box lipgloss.Style) bloom.RuleNode {
	b, ink := box.GetBorderStyle(), lipgloss.NewStyle().
		Foreground(box.GetBorderTopForeground()).Background(box.GetBorderTopBackground())
	if box.GetBorderLeftSize() == 0 {
		b.TopLeft = ""
	}
	if box.GetBorderRightSize() == 0 {
		b.TopRight = ""
	}
	return bloom.Rule(b).Ends(b.TopLeft, b.TopRight).Style(ink)
}

// minTitle is the fewest cells a title is cut to for what's at the end of the header.
// What still doesn't fit isn't shown.
const minTitle = 8

// header returns the header of s, which is one row.
func (a *Accordion) header(st *Styles, s *Section, focused bool) bloom.Child {
	lk := st.header(s.disabled, focused, s.hovered)
	row := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		name, least := s.name(st, lk, ctx.WidthMethod())
		pad := lk.Row.GetHorizontalFrameSize()
		if !st.onLine() {
			end := s.fit(ctx, least+pad)
			return bloom.Box(lk.Row, bloom.Row(append(append(name, bloom.Space()), end...)...))
		}
		end := s.fit(ctx, least+pad+1) // with a space after them
		if len(end) > 0 {
			end = append(end, space())
		}
		return bloom.Row(append([]bloom.Child{
			bloom.Auto(bloom.Box(lk.Row, bloom.Row(name...))),
			bloom.Space(),
		}, end...)...)
	})

	node := bloom.Fixed(1, row).ID(s.id).On(a.events(s)...)
	switch {
	case s.disabled:
		return node.Tooltip(s.why)
	case a.focus != nil:
		return node.Focusable().Keys(a.headerKeys(s)...)
	case a.current() == s:
		return node.Keys(a.headerKeys(s)...)
	}
	return node
}

// name returns the mark and the title of s, and the fewest cells they take.
func (s *Section) name(st *Styles, lk *HeaderLook, method ansi.Method) (parts []bloom.Child, least int) {
	mark := st.Closed
	if s.IsOpen() {
		mark = st.Opened
	}
	w := max(method.StringWidth(st.Opened), method.StringWidth(st.Closed))
	if w > 0 {
		parts = append(parts, bloom.Fixed(w, bloom.Text(mark).Style(lk.Mark).NoWrap()), bloom.Fixed(1, nil))
		w++
	}
	parts = append(parts, bloom.Auto(bloom.Text(s.title).Style(lk.Title).Truncate()))
	return parts, w + min(method.StringWidth(s.title), minTitle)
}

// fit returns what's at the end of the header of s, each with a space before it, but
// for the last ones that don't fit in ctx beside taken cells.
func (s *Section) fit(ctx bloom.Context, taken int) []bloom.Child {
	all := s.end
	if s.badge != nil {
		all = append([]bloom.Child{s.badge}, all...)
	}
	var end []bloom.Child
	for _, c := range all {
		w := fit.Size(ctx.Theme(), 0, 1, c).W
		if taken += w + 1; ctx.Width() > 0 && taken > ctx.Width() {
			break
		}
		end = append(end, space(), bloom.Fixed(w, c))
	}
	return end
}

// space returns a space that's drawn, so that a line doesn't show through it.
func space() bloom.Child { return bloom.Fixed(1, bloom.Text(" ").NoWrap()) }

// events returns the mouse handlers of the header of s.
func (a *Accordion) events(s *Section) []on.Handler {
	return []on.Handler{
		on.Click(func() tea.Cmd {
			if a.focus == nil && a.focused && !s.disabled {
				a.at = s
			}
			return s.Toggle()
		}),
		on.Hover(func(over bool) tea.Cmd { s.hovered = over; return nil }),
	}
}
