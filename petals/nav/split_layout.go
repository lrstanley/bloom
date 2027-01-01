// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/drawfocus"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. The panes and the divider fill the space they're given.
// Without a limit on it, for example in a [bloom.Scroll], they share as much as both need
// together.
func (s *Split) Layout(ctx bloom.Context) bloom.Child {
	s.frame = ctx.Frame
	div := s.divider(ctx, s.styles.Ref(ctx))
	space := ctx.Width
	if s.stacked {
		space = ctx.Height
	}
	total := space()
	var slots []bloom.Child
	switch room := total - 1; {
	case total <= 0 || total >= noLimit:
		slots = s.natural(div)
	case !s.divides(room):
		slots = []bloom.Child{bloom.Fill(s.kept())}
	default:
		n := s.drawn(room)
		slots = []bloom.Child{s.pane(0, n, room), div, s.pane(1, room-n, room)}
	}
	if s.stacked {
		return bloom.Column(slots...).ID(s.area())
	}
	return bloom.Row(slots...).ID(s.area())
}

// natural returns the panes at their own sizes, around div.
func (s *Split) natural(div bloom.Child) []bloom.Child {
	slots := []bloom.Child{bloom.Auto(s.panes[0]), div, bloom.Auto(s.panes[1])}
	switch s.at.collapsed {
	case SplitFirst:
		return slots[1:]
	case SplitSecond:
		return slots[:2]
	case SplitNone:
	}
	return slots
}

// kept returns the pane that shows where there's no room for both.
func (s *Split) kept() bloom.Child {
	if s.keep == SplitSecond {
		return s.panes[1]
	}
	return s.panes[0]
}

// pane returns pane i in n of room cells. While it collapses or comes back, it's cut
// rather than laid out smaller than it can get.
func (s *Split) pane(i, n, room int) bloom.Child {
	c := s.panes[i]
	if n <= 0 {
		c = nil // don't lay out what doesn't show
	}
	if least := min(s.least[i], room); n > 0 && n < least {
		cut := bloom.Fixed(least, c)
		if s.stacked {
			c = bloom.Column(cut)
		} else {
			c = bloom.Row(cut)
		}
	}
	return bloom.Fixed(n, c)
}

// divider returns the line between the panes, with its handlers.
func (s *Split) divider(ctx bloom.Context, st *SplitStyles) bloom.Child {
	glyphs := &st.Beside
	if s.stacked {
		glyphs = &st.Stacked
	}
	look, line := &st.Idle, glyphs.Line
	switch {
	case s.handle.Held(), drawfocus.Visible(ctx, s.Focused(), s.focus):
		look, line = &st.Active, glyphs.Held
	case s.handle.Hovered():
		look = &st.Hover
	}
	grip, gripLen := glyphs.Grip, st.GripLen
	switch s.at.collapsed {
	case SplitFirst:
		grip, gripLen = glyphs.First, 1
	case SplitSecond:
		grip, gripLen = glyphs.Second, 1
	case SplitNone:
	}

	rule := bloom.Rule(lipgloss.Border{Top: line, Left: line}).Style(look.Line)
	if !s.stacked {
		rule = rule.Vertical()
	}
	node := bloom.Fixed(1, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		length := ctx.Height
		if s.stacked {
			length = ctx.Width
		}
		if gripLen <= 0 || length() < gripLen+2 {
			return rule
		}
		return rule.Place(bloom.Center, bloom.Text(strings.Repeat(grip, gripLen)).Style(look.Grip).NoWrap())
	})).ID(s.id).On(s.handle.Mouse(s.edge())...)
	if s.at.collapsed != SplitNone {
		node = node.On(on.Click(s.Expand))
	}
	if s.focus != nil {
		node = node.Focusable()
	}
	if s.focus != nil || s.focused {
		node = node.Keys(s.handlers()...)
	}
	return node
}
