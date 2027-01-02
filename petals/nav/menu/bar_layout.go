// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It lays out as many titles as fit in the
// width, from the first, and a » for the rest, with the open menu over what's
// below.
func (b *MenuBar) Layout(ctx bloom.Context) bloom.Child {
	if !b.menu.IsOpen() {
		// An open menu has the bar's own items, and reads them when they're used.
		b.read()
	}
	st := b.styles.Ref(ctx)
	width := ctx.Width() - st.Bar.GetHorizontalFrameSize()
	method := ctx.WidthMethod()
	n := b.fit(st, width, method)
	at := b.place(b.at, n)

	cells := make([]bloom.Child, 0, n+3)
	add := func(i int) {
		label, _ := b.label(st, i)
		w := method.StringWidth(label) + st.Title.GetHorizontalFrameSize()
		width -= w
		// It's opaque, because on a bar in reverse video, a title is lit by not
		// being reversed.
		title := bloom.Box(lipgloss.NewStyle(), b.draw(st, i, i == at && b.Active())).Opaque()
		cells = append(cells, bloom.Fixed(w, title))
	}
	for i := range n {
		add(i)
	}
	if n < len(b.items) {
		add(more)
	}
	cells = append(cells, bloom.Space())
	if w := method.StringWidth(b.end) + st.End.GetHorizontalFrameSize(); b.end != "" && w <= width {
		cells = append(cells, bloom.Fixed(w, bloom.Text(b.end).Style(st.End).NoWrap()))
	}
	bar := bloom.Box(st.Bar, bloom.Row(cells...)).Keys(b.handlers()...).On(
		on.Click(b.Leave),
		on.ClickOutside(func() tea.Cmd {
			// The menu isn't in the bar's box, and closes by itself.
			b.on = b.on && b.menu.IsOpen()
			return nil
		}),
	)
	return b.menu.Attach(bloom.Fixed(1+st.Bar.GetVerticalFrameSize(), bar))
}

// fit returns how many titles fit in width cells, with a » after them if there
// are more.
func (b *MenuBar) fit(st *MenuBarStyles, width int, method ansi.Method) int {
	pad := st.Title.GetHorizontalFrameSize()
	fold := method.StringWidth(st.More) + pad
	n, used := 0, 0 // how many fit with the » after them
	for i := range b.items {
		label, _ := b.label(st, i)
		used += method.StringWidth(label) + pad
		if used+fold <= width {
			n = i + 1
		}
	}
	if used <= width {
		return len(b.items)
	}
	return n
}

// label returns the text of title i, and how many bytes of it come before the
// item's own label.
func (b *MenuBar) label(st *MenuBarStyles, i int) (text string, before int) {
	if i == more {
		return st.More, 0
	}
	it := &b.items[i]
	prefix := st.Marks.Mark(it.Status).Prefix
	if it.Icon != "" {
		prefix += it.Icon + " "
	}
	return prefix + it.Label, len(prefix)
}

// draw returns title i. lit is whether it's highlighted, or its menu is open.
func (b *MenuBar) draw(st *MenuBarStyles, i int, lit bool) bloom.Child {
	text, before := b.label(st, i)
	base, usable := st.Title, i == more || b.items[i].usable()
	switch {
	case !usable:
		base = st.Disabled
	case lit:
		base = st.Active
	case b.pointed == b.title(i):
		base = st.Hover
	}
	if i != more && usable && b.marks[i].r != 0 {
		k, ink := b.marks[i], base.UnsetPadding()
		k.at, k.end = k.at+before, k.end+before
		text = k.render(text, ink, style.Onto(st.Mnemonic, ink))
	}
	node := bloom.Text(text).Style(base).NoWrap().ID(b.title(i))
	if i != more {
		if tip := feedback.Tip(b.items[i].Status, b.items[i].Why); tip != "" {
			node = node.Tooltip(tip)
		}
	}
	return node.On(
		on.Click(func() tea.Cmd { return b.click(i) }),
		on.Hover(func(over bool) tea.Cmd {
			if !over {
				if b.pointed == b.title(i) {
					b.pointed = ""
				}
				return nil
			}
			b.pointed = b.title(i)
			return b.hovered(i)
		}),
	)
}
