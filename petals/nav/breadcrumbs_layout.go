// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// width returns the width of crumb i, with its icon, its padding and its "▾".
func (b *Breadcrumbs[T]) width(i int, st *BreadcrumbsStyles, method ansi.Method) int {
	c := &b.crumbs[i]
	w := st.Idle.GetHorizontalPadding() + textWidth(c.name(), method)
	if c.Icon != "" {
		w += textWidth(c.Icon, method) + 1
	}
	if c.Siblings != nil {
		w += st.downWidth(method)
	}
	return w
}

// foldCrumbs returns which crumbs to leave out for the rest to fit in width
// cells: those from from up to to. Crumb i is ws[i] cells wide, with sep cells
// between two, and more is the width of the "…" that takes the place of those
// left out.
//
// The crumbs after the first are left out first, and the first one after them.
// The last one always stays, whether it fits or not. If width is 0 or less, as
// when measuring, every crumb fits.
func foldCrumbs(ws []int, sep, more, width int) (from, to int) {
	fits := func(from, to int) bool {
		w, n := 0, 0
		for i, cw := range ws {
			if i < from || i >= to {
				w, n = w+cw, n+1
			}
		}
		if to > from {
			w, n = w+more, n+1
		}
		return w+sep*(n-1) <= width
	}
	last := len(ws) - 1
	if width <= 0 || last < 1 || fits(0, 0) {
		return 0, 0
	}
	for from = 1; from >= 0; from-- {
		for to = from + 1; to <= last; to++ {
			if fits(from, to) {
				return from, to
			}
		}
	}
	return 0, last
}

// Layout implements [bloom.Child]. It lays the crumbs out in a row, as wide as
// they need. It folds those that don't fit into a "…".
func (b *Breadcrumbs[T]) Layout(ctx bloom.Context) bloom.Child {
	st := b.styles.In(ctx)
	b.frame = ctx.Frame
	method := ctx.WidthMethod()

	ws := make([]int, len(b.crumbs))
	for i := range ws {
		ws[i] = b.width(i, &st, method)
	}
	sepW := method.StringWidth(st.Sep)
	moreW := st.Fold.GetHorizontalPadding() + method.StringWidth(st.More)
	from, to := foldCrumbs(ws, sepW, moreW, ctx.Width())

	at := unset
	if drawfocus.Visible(ctx, b.Focused(), b.focus) {
		at = b.focusIn(b.stops(func(i int) bool { return i < from || i >= to }))
	}

	row := make([]bloom.Child, 0, 2*len(ws)+1)
	x := 0
	add := func(w int, c bloom.Child) {
		if x > 0 {
			row = append(row, bloom.Fixed(sepW, bloom.Text(st.Sep).Style(st.SepStyle).NoWrap()))
			x += sepW
		}
		row = append(row, bloom.Fixed(w, c))
		x += w
	}
	for i, w := range ws {
		switch {
		case i == from && to > from:
			add(moreW, b.more(&st, from, to, at == folded))
		case i > from && i < to:
		default:
			if i == b.last() && ctx.Width() > 0 {
				if x > 0 {
					w = min(w, ctx.Width()-x-sepW)
				}
				w = max(min(w, ctx.Width()), 1)
			}
			add(w, b.crumb(&st, i, at == i, method))
		}
	}

	node := bloom.Auto(bloom.Row(row...)).ID(b.id)
	if b.focus != nil {
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has the
		// focus. Without it, the node would get keys wherever the focus is, so
		// it has them only while the breadcrumbs are focused.
		node = node.Focusable()
	}
	// An open menu takes every key, so help lists only the menu's.
	if (b.focus != nil || b.focused) && !b.menu.IsOpen() {
		node = node.Keys(b.handlers()...)
	}
	return bloom.Column(bloom.Auto(bloom.Row(node)))
}

// over returns the handler that keeps track of whether the pointer is on p.
func (b *Breadcrumbs[T]) over(p crumbPart) on.Handler {
	return on.Hover(func(over bool) tea.Cmd {
		if over {
			b.hover = p
		} else if b.hover == p {
			b.hover = crumbPart{i: unset}
		}
		return nil
	})
}

// attach returns c with the menu under it, if crumb i opened it last.
func (b *Breadcrumbs[T]) attach(i int, c bloom.Child) bloom.Child {
	if i == b.menuAt {
		c = b.menu.Attach(c)
	}
	return bloom.Box(lipgloss.NewStyle(), c).ID(b.slot(i))
}

// more returns the "…" in place of the crumbs from from up to to. Its tooltip
// names them.
func (b *Breadcrumbs[T]) more(st *BreadcrumbsStyles, from, to int, focused bool) bloom.Child {
	open := b.menu.IsOpen() && b.menuAt == folded
	lk := st.Fold
	switch {
	case open:
		lk = st.Open
	case focused:
		lk = st.Focused
	case b.hover.i == folded:
		lk = st.Hover
	}
	node := bloom.Row(padded(lk, bloom.Text(st.More).Style(lk.UnsetPadding()).NoWrap())...).
		On(on.Click(func() tea.Cmd { return b.toggle(folded) }), b.over(crumbPart{i: folded}))
	if !open {
		names := make([]string, 0, to-from)
		for i := from; i < to; i++ {
			names = append(names, b.crumbs[i].name())
		}
		node = node.Tooltip(strings.Join(names, " "+st.Sep+" "))
	}
	return b.attach(folded, node)
}

// crumb returns crumb i, with its "▾" if it has siblings. If the crumb can't be
// gone to, as the current place can't, a click anywhere on it lists them.
func (b *Breadcrumbs[T]) crumb(st *BreadcrumbsStyles, i int, focused bool, method ansi.Method) bloom.Child {
	c := &b.crumbs[i]
	links, menu := b.links(i), c.Siblings != nil
	open := b.menu.IsOpen() && b.menuAt == i
	// Where a click does the same all over the crumb, all of it lights up.
	over := b.hover.i == i && (!links || !b.hover.down)

	lk := st.look(crumbState{
		current: i == b.last(), disabled: c.Disabled, open: open, focused: focused,
		hovered: over && (links || menu),
	})
	text := lk.UnsetPadding()
	label := make([]bloom.Child, 0, 2)
	if c.Icon != "" {
		label = append(label, bloom.Text(c.Icon+" ").Style(text.UnsetUnderline()).NoWrap())
	}
	label = append(label, bloom.Fill(bloom.Text(c.name()).Style(text).Truncate()))
	name := bloom.Fill(bloom.Row(padded(lk, label...)...)).
		On(on.Click(func() tea.Cmd { return b.press(i) }), b.over(crumbPart{i: i}))
	if c.Disabled && c.Why != "" {
		name = name.Tooltip(c.Why)
	}
	if !menu {
		return b.attach(i, bloom.Row(name))
	}

	arrow := style.Onto(st.DownStyle, text.UnsetUnderline())
	switch {
	case open:
		arrow = text.UnsetUnderline()
	case b.hover.i == i && (!links || b.hover.down):
		arrow = style.Onto(st.DownHover, text.UnsetUnderline())
	}
	down := bloom.Fixed(st.downWidth(method), bloom.Text(st.Down+strings.Repeat(" ", lk.GetPaddingRight())).Style(arrow).NoWrap()).
		On(on.Click(func() tea.Cmd { return b.toggle(i) }), b.over(crumbPart{i: i, down: true}))
	return b.attach(i, bloom.Row(name, down))
}

// padded returns the parts of a crumb between its padding, which has the fill
// of st but not its underline.
func padded(st lipgloss.Style, parts ...bloom.Child) []bloom.Child {
	space := func(n int) bloom.Child {
		return bloom.Fixed(n, bloom.Text(strings.Repeat(" ", n)).Style(st.UnsetPadding().UnsetUnderline()).NoWrap())
	}
	out := make([]bloom.Child, 0, len(parts)+2)
	out = append(out, space(st.GetPaddingLeft()))
	out = append(out, parts...)
	return append(out, space(st.GetPaddingRight()))
}
