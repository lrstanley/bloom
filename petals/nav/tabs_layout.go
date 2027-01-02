// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"image"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// tabState is the state a tab is drawn in.
type tabState struct {
	active, hovered, closeHovered, disabled, focused bool
}

// stateOf returns tab i's state. focused is whether the tabs show the
// keyboard's focus, which only the active tab does.
func (t *Tabs[T]) stateOf(i int, focused bool) tabState {
	return tabState{
		active:       i == t.active,
		hovered:      i == t.hovered || i == t.closeHovered,
		closeHovered: i == t.closeHovered,
		disabled:     t.tabs[i].Disabled,
		focused:      focused && i == t.active,
	}
}

// markW returns the width of tab i's mark, or 0 if it has none. The close
// mark and the modified mark share the same cells, so a tab with both takes
// the wider.
func (t *Tabs[T]) markW(i int, st *TabsStyles, method ansi.Method) int {
	tab := &t.tabs[i]
	switch {
	case tab.Closable && tab.Modified:
		return max(method.StringWidth(st.Close), method.StringWidth(st.Modified))
	case tab.Closable:
		return method.StringWidth(st.Close)
	case tab.Modified:
		return method.StringWidth(st.Modified)
	}
	return 0
}

// width returns the width of tab i when drawn in lk. It counts the padding,
// label, badge and mark, and the room for Before and After on either side,
// such as a folder's sides.
func (t *Tabs[T]) width(i int, st *TabsStyles, lk TabLook, method ansi.Method) int {
	tab := &t.tabs[i]
	w := lk.Box.GetPaddingLeft() + lk.Box.GetPaddingRight() + method.StringWidth(tab.name())
	if tab.Badge != "" {
		w += 1 + method.StringWidth(tab.Badge)
	}
	if mw := t.markW(i, st, method); mw > 0 {
		w += 1 + mw
	}
	return w + method.StringWidth(st.Before) + method.StringWidth(st.After)
}

// face draws tab i in state s as one row. The row has Before and After, such
// as a folder's sides, the padding, the label, the badge, and the mark. A
// click on the mark of a closable tab asks to close the tab.
func (t *Tabs[T]) face(i int, st *TabsStyles, s tabState, method ansi.Method) bloom.Child {
	tab := &t.tabs[i]
	lk := st.look(s)
	box := lk.Box.UnsetPadding()
	ink := style.Onto(lk.Label, box)
	spaces := func(n int) string { return box.Render(strings.Repeat(" ", n)) }

	// head is everything up to and including the label, end is the badge and
	// the mark, and tail is what follows them. Down a sidebar, the label
	// fills the row, which puts end at the far side.
	var head, end, tail strings.Builder
	if n := method.StringWidth(st.Before); n > 0 {
		if s.active {
			head.WriteString(lk.Ends.Render(st.Before))
		} else {
			head.WriteString(strings.Repeat(" ", n))
		}
	}
	head.WriteString(spaces(lk.Box.GetPaddingLeft()))
	head.WriteString(ink.Render(tab.name()))
	if tab.Badge != "" {
		badge := ink
		if !lk.PlainBadge {
			badge = style.Onto(st.badge(tab.Tone), box)
		}
		end.WriteString(spaces(1))
		end.WriteString(badge.Render(tab.Badge))
	}

	var mark bloom.Child
	if mw := t.markW(i, st, method); mw > 0 {
		end.WriteString(spaces(1))
		glyph, ms := st.Close, st.CloseStyle
		switch {
		case s.closeHovered:
			ms = st.CloseHover
		case tab.Modified && (!tab.Closable || !s.hovered):
			glyph, ms = st.Modified, st.ModifiedStyle
		case lk.PlainBadge:
			ms = ink
		}
		text := style.Onto(ms, box).Render(padTo(glyph, mw, method))
		if tab.Closable {
			mark = bloom.Text(text).NoWrap().On(
				on.Click(func() tea.Cmd { return t.Close(i) }),
				on.Hover(func(over bool) tea.Cmd {
					switch {
					case over:
						t.closeHovered = i
					case t.closeHovered == i:
						t.closeHovered = -1
					}
					return nil
				}),
			)
		} else {
			end.WriteString(text)
		}
	}

	tail.WriteString(spaces(lk.Box.GetPaddingRight()))
	if n := method.StringWidth(st.After); n > 0 {
		if s.active {
			tail.WriteString(lk.Ends.Render(st.After))
		} else {
			tail.WriteString(strings.Repeat(" ", n))
		}
	}
	parts := make([]bloom.Child, 0, 4)
	if st.Look == Vertical {
		// Down a sidebar, the label fills the row, so the badge and the mark
		// are at its end. Pad the label with spaces in the tab's box style,
		// because a fill in reverse video has no color to paint behind it.
		// If the sidebar is narrower than the label, cut the label short,
		// and show all of it in its tooltip.
		text := head.String()
		parts = append(parts, bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			if n := ctx.Width() - method.StringWidth(text); n > 0 {
				return bloom.Text(text + spaces(n)).NoWrap()
			}
			return bloom.Text(text).Truncate()
		})))
		if end.Len() > 0 {
			parts = append(parts, bloom.Text(end.String()).NoWrap())
		}
	} else {
		parts = append(parts, bloom.Text(head.String()+end.String()).NoWrap())
	}
	if mark != nil {
		parts = append(parts, mark)
	}
	if tail.Len() > 0 {
		parts = append(parts, bloom.Text(tail.String()).NoWrap())
	}
	return bloom.Row(parts...)
}

// tip returns tab i's tooltip: Why if the tab is disabled, and
// Tip otherwise.
func (t *Tabs[T]) tip(i int) string {
	if t.tabs[i].Disabled {
		return t.tabs[i].Why
	}
	return t.tabs[i].Tip
}

// events returns the handlers of tab i's node. A click switches to the tab,
// a middle click asks to close it, and the pointer over it is tracked for
// its hover style.
func (t *Tabs[T]) events(i int) []on.Handler {
	return []on.Handler{
		on.Click(func() tea.Cmd { return t.Switch(i) }),
		on.MiddleClick(func() tea.Cmd { return t.Close(i) }),
		on.Hover(func(over bool) tea.Cmd {
			switch {
			case over:
				t.hovered = i
			case t.hovered == i:
				t.hovered = -1
			}
			return nil
		}),
	}
}

// Layout implements [bloom.Child]. It lays the tabs out across or down, as
// the [TabsLook] of their styles says. It shows as many tabs as fit around
// the active one, with a marker on each side that has more. It doesn't
// change the tabs, but the handlers it makes do when they run.
func (t *Tabs[T]) Layout(ctx bloom.Context) bloom.Child {
	st := t.styles.In(ctx)
	focused := drawfocus.Visible(ctx, t.Focused(), t.focus)

	var body bloom.Child
	if st.Look == Vertical {
		body = t.down(ctx, &st, focused)
	} else {
		body = t.across(ctx, &st, focused)
	}
	node := bloom.Auto(body).ID(t.id).On(on.Scroll(t.wheel))
	if t.focus != nil || t.focused {
		node = node.Keys(t.focusedKeys(st.Look == Vertical)...)
	}
	if t.focus != nil {
		// With the model's focus, a click focuses the tabs. The Root moves
		// the focus when the button goes down, and gives the tabs keys while
		// they have it.
		node = node.Focusable()
	}
	// Bind the keys that work wherever the focus is on a node around the
	// tabs that can't take focus.
	switch st.Look {
	case Pill, CompactPill, OnBorder:
		// Keep the tabs at their own size, however much room they're given.
		return bloom.Column(bloom.Auto(bloom.Row(node))).Keys(t.anywhereKeys()...)
	case Vertical:
		return bloom.Row(bloom.Fill(node)).Keys(t.anywhereKeys()...)
	case Underline, Folder, Powerline:
	}
	// Fill the width the tabs are given.
	return bloom.Column(node).Keys(t.anywhereKeys()...)
}

// wheel switches to the tab before or after when the wheel turns over the
// tabs. Past either end, it leaves the wheel to the nodes around the tabs.
func (t *Tabs[T]) wheel(dx, dy int) tea.Cmd {
	d := dy
	if d == 0 {
		d = dx
	}
	switch {
	case d < 0:
		return t.move(-1)
	case d > 0:
		return t.move(1)
	}
	return nil
}

// glides reports whether the indicator is on a layer of its own that glides
// to the tab that becomes active, rather than drawn under that tab.
func glides(st *TabsStyles) bool { return st.Glide.Enabled() && st.Glide.Move }

// piece is one part of tabs laid out across: a tab, a gap, or a marker of
// hidden tabs.
type piece struct {
	node bloom.Child // one row
	w, x int
	tab  int // the tab's index, or -1
}

// fit returns the first and last tabs to show, which are as many as fit in
// width cells around tab active. Tab i is ws[i] cells wide, and tabs are gap
// cells apart. lead and trail are the cells before and after all the tabs.
// markL and markR are the cells a marker takes on each side that has more,
// including the gap beside it. If width is 0 or less, as when measuring,
// every tab fits.
func fit(ws []int, active, width, gap, lead, trail, markL, markR int) (first, last int) {
	n := len(ws)
	cost := func(a, b int) int {
		w := lead + trail + gap*(b-a)
		for i := a; i <= b; i++ {
			w += ws[i]
		}
		if a > 0 {
			w += markL
		}
		if b < n-1 {
			w += markR
		}
		return w
	}
	if width <= 0 || cost(0, n-1) <= width {
		return 0, n - 1
	}
	// Go out from the active tab, adding a tab on each side in turn while
	// they fit. The active tab shows whether it fits or not.
	first, last = max(active, 0), max(active, 0)
	for grew := true; grew; {
		grew = false
		if last+1 < n && cost(first, last+1) <= width {
			last, grew = last+1, true
		}
		if first > 0 && cost(first-1, last) <= width {
			first, grew = first-1, true
		}
	}
	return first, last
}

// across lays the tabs out in a row, for every look but [Vertical].
func (t *Tabs[T]) across(ctx bloom.Context, st *TabsStyles, focused bool) bloom.Child {
	n, method := len(t.tabs), ctx.WidthMethod()
	if n == 0 {
		return t.decorate(st, nil)
	}
	// Measure every tab at rest. The active tab can have more padding than
	// that, as in a compact pill, so extra reserves room for the difference.
	// The tabs after the active one move over by it, and the row is equally
	// wide whichever tab is active.
	extra := max(st.Active.Box.GetHorizontalPadding()-st.Idle.Box.GetHorizontalPadding(), 0)
	lead := 0
	if st.Look == Folder {
		lead = 1
	}
	ws := make([]int, n)
	for i := range t.tabs {
		ws[i] = t.width(i, st, st.Idle, method)
	}
	markGap := max(st.Gap, 1)
	prevW, nextW := method.StringWidth(st.Prev), method.StringWidth(st.Next)
	first, last := fit(ws, t.active, ctx.Width(), st.Gap, lead, extra, prevW+markGap, nextW+markGap)

	pieces := make([]piece, 0, 2*(last-first)+6)
	x := 0
	add := func(p piece) {
		p.x = x
		x += p.w
		pieces = append(pieces, p)
	}
	// spacer adds a gap of n cells. sep draws the separator in the middle of
	// it, for a gap between two tabs.
	spacer := func(n int, sep bool) {
		if n > 0 {
			add(piece{node: bloom.Text(t.gap(st, n, sep, method)).NoWrap(), w: n, tab: -1})
		}
	}
	spacer(lead, false)
	if first > 0 {
		add(piece{node: t.marker(st, st.Prev, first-1, -1), w: prevW, tab: -1})
		spacer(markGap, false)
	}
	for i := first; i <= last; i++ {
		if i > first {
			spacer(st.Gap, true)
		}
		s := t.stateOf(i, focused)
		add(piece{node: t.face(i, st, s, method), w: t.width(i, st, st.look(s), method), tab: i})
	}
	if last < n-1 {
		spacer(markGap, false)
		add(piece{node: t.marker(st, st.Next, last+1, 1), w: nextW, tab: -1})
	}
	return t.decorate(st, pieces)
}

// gap returns n cells of space. If sep is set, it has the separator in the
// middle, unless the separator is wider than n.
func (t *Tabs[T]) gap(st *TabsStyles, n int, sep bool, method ansi.Method) string {
	sw := method.StringWidth(st.Separator)
	if !sep || sw == 0 || sw > n {
		return strings.Repeat(" ", n)
	}
	l := (n - sw) / 2
	return strings.Repeat(" ", l) + st.SeparatorStyle.Render(st.Separator) + strings.Repeat(" ", n-sw-l)
}

// marker returns the marker s for the tabs that don't fit on one side. They
// run from tab from in direction dir. A click on the marker switches to the
// nearest of them that isn't disabled, and its tooltip lists them.
func (t *Tabs[T]) marker(st *TabsStyles, s string, from, dir int) bloom.Child {
	var names []string
	for i := from; i >= 0 && i < len(t.tabs); i += dir {
		names = append(names, t.tabs[i].name())
	}
	if dir < 0 {
		slices.Reverse(names)
	}
	return bloom.Text(s).Style(st.More).HoverStyle(st.MoreHover).NoWrap().
		Tooltip(strings.Join(names, ", ")).
		On(on.Click(func() tea.Cmd {
			if i := t.step(from-dir, dir); i >= 0 {
				return t.Switch(i)
			}
			return nil
		}))
}

// decorate lays out pieces for the look of st: on a rule, as folders, on a
// bar, or as they are. It gives each tab its events and its tooltip.
func (t *Tabs[T]) decorate(st *TabsStyles, pieces []piece) bloom.Child {
	rule := bloom.Rule(lipgloss.Border{Top: st.RuleChar}).Style(st.Rule)
	glide := glides(st) && st.Look == Underline
	var at *piece // the active tab's piece, if it's laid out

	cols := make([]bloom.Child, 0, len(pieces)+1)
	for k := range pieces {
		p := &pieces[k]
		active := p.tab >= 0 && p.tab == t.active
		if active {
			at = p
		}
		var col bloom.Child
		switch st.Look {
		case Underline:
			under := bloom.Child(rule)
			if active && !glide {
				under = indicator(st, p.w)
			}
			col = bloom.Column(bloom.Fixed(1, p.node), bloom.Fixed(1, under))
		case Folder:
			top, bottom := bloom.Child(nil), bloom.Child(rule)
			if active {
				b := st.Border
				top = bloom.Rule(b).Ends(b.TopLeft, b.TopRight).Style(st.Frame)
				bottom = bloom.Text(st.Frame.Render(b.BottomRight) + strings.Repeat(" ", max(p.w-2, 0)) + st.Frame.Render(b.BottomLeft)).NoWrap()
			}
			col = bloom.Column(bloom.Fixed(1, top), bloom.Fixed(1, p.node), bloom.Fixed(1, bottom))
		case Pill, CompactPill, Powerline, OnBorder, Vertical:
			col = p.node
		}
		slot := bloom.Fixed(p.w, col)
		if p.tab >= 0 {
			slot = slot.ID(t.id.Sub(p.tab)).On(t.events(p.tab)...).Tooltip(t.tip(p.tab))
		}
		cols = append(cols, slot)
	}

	var row bloom.Child
	switch st.Look {
	case Underline:
		cols = append(cols, bloom.Fill(bloom.Column(bloom.Fixed(1, nil), bloom.Fixed(1, rule))))
		row = bloom.Row(cols...)
	case Folder:
		cols = append(cols, bloom.Fill(bloom.Column(bloom.Fixed(2, nil), bloom.Fixed(1, rule))))
		row = bloom.Row(cols...)
	case Powerline:
		row = bloom.Box(st.Bar, bloom.Row(append(cols, bloom.Fill(nil))...))
	case Pill, CompactPill, OnBorder, Vertical:
		row = bloom.Row(cols...)
	}
	if !glide || at == nil {
		return row
	}
	// Float the indicator over the part of the rule under the active tab, so
	// it can glide along the rule to the next one.
	return bloom.Overlay(row, bloom.Layer(indicator(st, at.w)).
		ID(t.id.Sub("indicator")).
		Place(image.Rect(at.x, 1, at.x+at.w, 2)).
		Animate(st.Glide.Options()...))
}

// indicator returns the indicator, w characters wide.
func indicator(st *TabsStyles, w int) bloom.Child {
	return bloom.Text(st.Indicator.Render(strings.Repeat(st.IndicatorChar, w))).NoWrap()
}

// down lays the tabs out in a column with a row each, for [Vertical]. The
// active tab is on its fill, with the indicator before it. It shows as many
// tabs as fit in the height around the active one. Each side that has more
// gets a row that says how many.
func (t *Tabs[T]) down(ctx bloom.Context, st *TabsStyles, focused bool) bloom.Child {
	n, method := len(t.tabs), ctx.WidthMethod()
	if n == 0 {
		return nil
	}
	ones := make([]int, n)
	for i := range ones {
		ones[i] = 1
	}
	first, last := fit(ones, t.active, ctx.Height(), 0, 0, 0, 1, 1)
	glide := glides(st)
	iw := method.StringWidth(st.IndicatorChar)

	rows := make([]bloom.Child, 0, last-first+3)
	more := func(s string, count, from, dir int) {
		label := s + " " + strconv.Itoa(count)
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Fixed(iw, nil),
			bloom.Fill(t.marker(st, " "+label, from, dir)),
		)))
	}
	if first > 0 {
		more(st.Prev, first, first-1, -1)
	}
	at := -1
	for i := first; i <= last; i++ {
		s := t.stateOf(i, focused)
		lk := st.look(s)
		mark := bloom.Child(nil)
		if s.active {
			at = len(rows)
			if !glide {
				mark = indicator(st, iw)
			}
		}
		row := bloom.Row(
			bloom.Fixed(iw, mark),
			bloom.Fill(bloom.Box(lk.Box.UnsetPadding(), t.face(i, st, s, method))),
		)
		rows = append(rows, bloom.Fixed(1, row).ID(t.id.Sub(i)).On(t.events(i)...).Tooltip(t.tip(i)))
	}
	if last < n-1 {
		more(st.Next, n-1-last, last+1, 1)
	}
	col := bloom.Column(rows...)
	if !glide || at < 0 {
		return col
	}
	return bloom.Overlay(col, bloom.Layer(indicator(st, iw)).
		ID(t.id.Sub("indicator")).
		Place(image.Rect(0, at, iw, at+1)).
		Animate(st.Glide.Options()...))
}

// padTo returns s with spaces added after it, up to a width of w cells.
func padTo(s string, w int, method ansi.Method) string {
	if n := w - method.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
