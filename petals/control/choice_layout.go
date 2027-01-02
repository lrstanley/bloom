// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"math"
	"strings"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// optionState holds what decides an option's look when it's drawn. off is
// set for an option that is disabled only because the whole choice is.
type optionState struct {
	chosen, disabled, off, focused, hovered bool
}

// stateOf returns option i's state. If focused is set, the keyboard's focus
// is on the option at cursor.
func (c *Choice[T]) stateOf(i, cursor int, focused bool) optionState {
	o := c.opts[i]
	return optionState{
		chosen:   i == c.chosen,
		disabled: c.disabled || o.Disabled,
		off:      c.disabled && !o.Disabled,
		focused:  focused && i == cursor,
		hovered:  i == c.hovered,
	}
}

// Layout implements [bloom.Child]. It lays the options out as the
// [ChoiceLook] of the styles says, down or across. They keep their own size
// however much room they're given, except that the details of radios and
// cards laid out down wrap to the room.
//
// Layout doesn't change the choice. The handlers it makes do, when they run.
func (c *Choice[T]) Layout(ctx bloom.Context) bloom.Child {
	c.method = ctx.WidthMethod()
	st := c.styles.In(ctx)
	// With none chosen, the focus is drawn on the first option that can
	// be chosen.
	focused := drawfocus.Visible(ctx, c.Focused(), c.focus)
	cursor := c.chosen
	if cursor < 0 {
		cursor = c.step(-1, 1)
	}

	var body bloom.Child
	switch st.Look {
	case Segments:
		body = c.bar(&st, cursor, focused)
	case Cycle:
		body = c.cycle(&st, focused)
	case Radios, Cards:
		body = c.list(&st, cursor, focused)
	}
	node := bloom.Auto(body).ID(c.id)
	switch {
	case c.disabled:
	case c.focus != nil:
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has
		// the focus.
		node = node.Keys(c.handlers(&st)...).Focusable()
	case c.focused:
		// Without the model's focus, the node can't take focus, so it would
		// get keys wherever the focus is. It's given keys only while the
		// choice is focused.
		node = node.Keys(c.handlers(&st)...)
	}
	// Rows and columns stretch their children across, so a row inside a
	// column keeps the options at their own size both ways. The error goes
	// under them.
	rows := []bloom.Child{bloom.Auto(bloom.Row(node))}
	if c.ShowsErr() {
		msg := c.Err().Error()
		if st.ErrorMark != "" {
			msg = st.ErrorMark + " " + msg
		}
		rows = append(rows, bloom.Auto(bloom.Text(msg).Style(st.Error)))
	}
	return bloom.Column(rows...)
}

// events returns the mouse handlers of option i's node: choosing it on a
// click, and tracking the pointer over it.
func (c *Choice[T]) events(i int) []on.Handler {
	if c.disabled {
		return nil
	}
	return []on.Handler{
		on.Click(func() tea.Cmd { return c.choose(i) }),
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

// why returns option i's tooltip, which says why it can't be chosen. It also
// reports whether the tooltip is held open, after a click on the option or a
// press of its key.
func (c *Choice[T]) why(i int) (string, bool) {
	if c.disabled || !c.opts[i].Disabled {
		return "", false
	}
	return c.opts[i].Why, c.pinnedAt(i)
}

// labelParts returns option i's label, split around its key's letter. The
// letter is drawn in the Mnemonic style.
func (c *Choice[T]) labelParts(i int, st *ChoiceStyles) []part {
	o := c.opts[i]
	m := mnemonicIn(o.Label, o.Key)
	if !m.ok {
		return []part{{s: o.Label}}
	}
	return []part{{s: o.Label[:m.at]}, {s: o.Label[m.at:m.end], over: &st.Mnemonic}, {s: o.Label[m.end:]}}
}

// label draws option i's label in lk, with its key's letter marked.
func (c *Choice[T]) label(i int, st *ChoiceStyles, lk OptionLook) string {
	var sb strings.Builder
	for _, p := range c.labelParts(i, st) {
		if p.s != "" {
			render(&sb, p, lk.Label)
		}
	}
	return sb.String()
}

// list lays out radios or cards, down or across.
func (c *Choice[T]) list(st *ChoiceStyles, cursor int, focused bool) bloom.Child {
	markW := max(c.method.StringWidth(st.On), c.method.StringWidth(st.Off))
	indent := 0
	if markW > 0 {
		indent = markW + 1
	}

	// Laid out across, every card is made as wide as the widest. Laid out
	// down, the column stretches them to it.
	across := c.isAcross(st)
	cardW := 0
	if st.Look == Cards && across {
		frame := st.Idle.Box.GetHorizontalFrameSize()
		for _, o := range c.opts {
			w := max(indent+c.method.StringWidth(o.Label), indent+widest(o.Detail, c.method))
			cardW = max(cardW, w+frame)
		}
	}

	items := make([]bloom.Child, 0, len(c.opts))
	for i, o := range c.opts {
		s := c.stateOf(i, cursor, focused)
		lk := st.look(s)

		head := make([]bloom.Child, 0, 2)
		if markW > 0 {
			mark := st.Off
			if s.chosen {
				mark = st.On
			}
			head = append(head, bloom.Auto(bloom.Text(lk.Mark.Render(padTo(mark, markW, c.method))+" ").NoWrap()))
		}
		head = append(head, bloom.Fill(bloom.Text(c.label(i, st, lk)).Truncate()))
		rows := []bloom.Child{bloom.Row(head...)}
		if o.Detail != "" {
			detail := bloom.Text(o.Detail).Style(lk.Detail)
			if indent > 0 {
				rows = append(rows, bloom.Row(bloom.Fixed(indent, bloom.Space()), bloom.Fill(detail)))
			} else {
				rows = append(rows, detail)
			}
		}

		var item bloom.Child
		tip, open := c.why(i)
		if st.Look == Cards {
			item = bloom.Box(lk.Box, bloom.Column(rows...)).On(c.events(i)...).Tooltip(tip).TooltipOpen(open)
		} else {
			item = bloom.Column(rows...).On(c.events(i)...).Tooltip(tip).TooltipOpen(open)
		}
		if cardW > 0 {
			item = bloom.Row(bloom.Fixed(cardW, item))
		}
		items = append(items, item)
	}
	if across {
		// Wrap moves the items onto more rows when there are too many for
		// the room.
		return bloom.Wrap(items...).Gap(st.Gap, 0)
	}
	return bloom.Column(items...)
}

// widest returns the width of the widest line of s.
func widest(s string, method ansi.Method) int {
	w := 0
	for line := range strings.SplitSeq(s, "\n") {
		w = max(w, method.StringWidth(line))
	}
	return w
}

// bar lays out segments as one bar between its two ends. The thumb is
// drawn over the cells it's on, which can be parts of two segments while
// it slides.
func (c *Choice[T]) bar(st *ChoiceStyles, cursor int, focused bool) bloom.FlexNode {
	xs, _ := c.segments(st)
	// The thumb covers cells [t0, t1).
	t0, t1 := -1, -1
	var thumb lipgloss.Style
	if x, w, ok := c.thumb(st); ok {
		t0, t1 = int(math.Round(x)), int(math.Round(x+w))
		thumbLook := st.look(c.stateOf(c.chosen, cursor, focused))
		thumb = style.Onto(thumbLook.Label, thumbLook.Box.UnsetPadding())
	}
	ink := func(lk OptionLook) lipgloss.Style { return style.Onto(lk.Label, lk.Box.UnsetPadding()) }

	parts := make([]bloom.Child, 0, 2*len(c.opts)+2)
	if st.Open != "" {
		parts = append(parts, bloom.Text(st.Bracket.Render(st.Open)).NoWrap())
	}
	for i := range c.opts {
		if i > 0 && st.Gap > 0 {
			var sb strings.Builder
			paint(&sb, part{s: strings.Repeat(" ", st.Gap), pad: true}, xs[i]-st.Gap, t0, t1, thumb, ink(st.Idle), c.method)
			parts = append(parts, bloom.Text(sb.String()).NoWrap())
		}
		// Draw the chosen option as any other here. paint draws the thumb's
		// style over the cells the thumb covers, which may not be this
		// option's while it slides.
		s := c.stateOf(i, cursor, focused)
		s.chosen = false
		lk := st.look(s)
		out := ink(lk)

		runs := make([]part, 0, 5)
		if n := lk.Box.GetPaddingLeft(); n > 0 {
			runs = append(runs, part{s: strings.Repeat(" ", n), pad: true})
		}
		runs = append(runs, c.labelParts(i, st)...)
		if n := lk.Box.GetPaddingRight(); n > 0 {
			runs = append(runs, part{s: strings.Repeat(" ", n), pad: true})
		}

		var sb strings.Builder
		x := xs[i]
		for _, p := range runs {
			if p.s == "" {
				continue
			}
			paint(&sb, p, x, t0, t1, thumb, out, c.method)
			x += c.method.StringWidth(p.s)
		}
		tip, open := c.why(i)
		parts = append(parts, bloom.Text(sb.String()).NoWrap().On(c.events(i)...).Tooltip(tip).TooltipOpen(open))
	}
	if st.Close != "" {
		parts = append(parts, bloom.Text(st.Bracket.Render(st.Close)).NoWrap())
	}
	return bloom.Row(parts...)
}

// cycle lays out the chosen option alone, between arrows that step to the
// option before or after it. It's as wide as the widest option, with the
// label centered, so that the arrows don't move.
func (c *Choice[T]) cycle(st *ChoiceStyles, focused bool) bloom.Child {
	w := 0
	for _, o := range c.opts {
		w = max(w, c.method.StringWidth(o.Label))
	}
	var lk OptionLook
	label, tip, open := "", "", false
	if c.chosen >= 0 {
		lk = st.look(c.stateOf(c.chosen, c.chosen, focused))
		label = c.label(c.chosen, st, lk)
		tip, open = c.why(c.chosen)
	} else {
		lk = st.look(optionState{disabled: c.disabled, focused: focused})
	}
	label = center(label, w, c.method)

	arrow := func(s string, dir int) bloom.Child {
		if s == "" {
			return nil
		}
		n := bloom.Text(lk.Mark.Render(s)).NoWrap()
		if c.disabled {
			return n
		}
		return n.On(on.Click(func() tea.Cmd { return c.move(dir) }))
	}
	parts := make([]bloom.Child, 0, 3)
	if a := arrow(st.Open, -1); a != nil {
		parts = append(parts, a)
	}
	parts = append(parts, bloom.Text(label).NoWrap().Tooltip(tip).TooltipOpen(open))
	if a := arrow(st.Close, 1); a != nil {
		parts = append(parts, a)
	}
	return bloom.Row(parts...).Gap(st.Gap)
}

// paint draws p, whose first cell is x cells from the start of the bar.
// The parts of p in cells [t0, t1) are drawn in the style in, and the rest
// in out.
func paint(sb *strings.Builder, p part, x, t0, t1 int, in, out lipgloss.Style, method ansi.Method) {
	w := method.StringWidth(p.s)
	// cuts holds where to split p, relative to its start: its two ends, and
	// any edge of the thumb between them.
	cuts := []int{0}
	for _, t := range []int{t0, t1} {
		if t > x && t < x+w {
			cuts = append(cuts, t-x)
		}
	}
	cuts = append(cuts, w)
	for k := 1; k < len(cuts); k++ {
		a, b := cuts[k-1], cuts[k]
		if a == b {
			continue
		}
		base := out
		if x+a >= t0 && x+a < t1 {
			base = in
		}
		render(sb, part{s: cut(p.s, a, b, method), over: p.over, pad: p.pad}, base)
	}
}
