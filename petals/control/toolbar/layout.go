// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"cmp"
	"sort"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/nav/menu"
	"charm.land/lipgloss/v2"
)

// toggles reports whether the item can be on.
func (it *Item) toggles() bool { return it.Kind != menu.Action && !it.opens() }

// column is a column of the toolbar's cells: the button at the stop at, or a
// line or space between two. top and bottom are its cells of the box of the
// [Outline] look. With seam set, it's the seam between the buttons at prev and
// at.
type column struct {
	text        string
	w           int
	top, bottom string
	prev, at    stop
	button      bool
	seam        bool
}

// Layout implements [bloom.Child]. It lays out as many items as fit in the
// width, from the first, and a » for the rest. The toolbar takes no more room
// than its items need.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	// The styles are large, so everything the layout makes points at the same
	// ones.
	st := m.styles.Ref(ctx)
	m.frame, m.method = ctx.Frame, ctx.WidthMethod()

	cols := m.fit(st, ctx.Width())
	at := none
	if drawfocus.Visible(ctx, m.Focused(), m.focus) {
		var stops []stop
		for i := range cols {
			if cols[i].button {
				stops = append(stops, cols[i].at)
			}
		}
		at = m.focusIn(stops)
	}

	row := make([]bloom.Child, len(cols))
	for i := range cols {
		row[i] = m.column(st, &cols[i], at)
	}
	node := bloom.Auto(bloom.Row(row...)).ID(m.id)
	if m.focus != nil {
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has the
		// focus. Without it, the node would get keys wherever the focus is, so
		// it has them only while the toolbar is focused.
		node = node.Focusable()
	}
	// An open menu takes every key, so help lists only the menu's.
	if (m.focus != nil || m.focused) && !m.menu.IsOpen() {
		node = node.Keys(m.focusKeys()...)
	}
	// The items' own keys work wherever the focus is, so they go on a node
	// around the one that can take it.
	return bloom.Column(bloom.Auto(bloom.Row(node))).Keys(m.itemKeys()...)
}

// fit returns the columns of the items that fit in width cells, with a » for
// the rest. If width is 0 or less, every item fits.
func (m *Model) fit(st *Styles, width int) []column {
	fits := func(cols []column) bool {
		w := 0
		for i := range cols {
			w += cols[i].w
		}
		return width <= 0 || w <= width
	}
	n := len(m.tools)
	cols := m.columns(st, n)
	if fits(cols) {
		return cols
	}
	n = sort.Search(n, func(i int) bool { return !fits(m.columns(st, i)) })
	return m.columns(st, max(n-1, 0))
}

// columns returns the columns of the first n items, with a » after them if
// there are more.
func (m *Model) columns(st *Styles, n int) []column {
	cols := make([]column, 0, 2*n+4)
	b := &st.Border
	outline := st.Look == Outline
	line := func(s, top, bottom string) {
		if w := m.method.StringWidth(s); w > 0 {
			cols = append(cols, column{text: s, w: w, top: top, bottom: bottom})
		}
	}
	var prev stop
	join := func(s stop) {
		switch {
		case outline:
			line(b.Left, b.MiddleTop, b.MiddleBottom)
		case st.Sep != "":
			cols = append(cols, column{seam: true, prev: prev, at: s, w: m.method.StringWidth(st.Sep)})
		}
	}
	open := func() {
		if outline {
			line(b.Left, b.TopLeft, b.BottomLeft)
		}
	}
	shut := func() {
		if outline {
			line(b.Right, b.TopRight, b.BottomRight)
		}
	}

	began, apart := false, false // an item came before, and a separator since
	add := func(s stop) {
		switch {
		case !began:
			open()
		case apart && st.Look == Icons:
			line(st.Sep, "", "")
		case apart:
			shut()
			if st.Gap > 0 {
				cols = append(cols, column{w: st.Gap})
			}
			open()
		case st.Look == Icons, s.menu && st.JoinArrow:
		default:
			join(s)
		}
		began, apart, prev = true, false, s
		cols = append(cols, column{w: m.width(st, s), at: s, button: true})
	}
	for i, t := range m.tools[:n] {
		if t.item.separator {
			apart = began
			continue
		}
		add(stop{i: i})
		if t.item.splits() {
			add(stop{i: i, menu: true})
		}
	}
	if n < len(m.tools) {
		apart = began && st.Look == Icons
		add(more)
	}
	if began {
		shut()
	}
	return cols
}

// buttonStyles returns the styles of the button at s.
func (m *Model) buttonStyles(st *Styles, s stop) *control.ButtonStyles {
	switch {
	case s == more:
		return &st.Tool
	case s.menu:
		return &st.Arrow
	}
	return st.button(&m.tools[s.i].item)
}

// fill returns the style of the button at s at rest.
func (m *Model) fill(st *Styles, s stop) lipgloss.Style {
	bs := m.buttonStyles(st, s)
	if s != more && !s.menu && !m.tools[s.i].item.Status.Runs() {
		return bs.Disabled.Face
	}
	return bs.Idle.Face
}

// text returns the label and icon to draw on the button at s, and the
// attributes to draw them with.
func (m *Model) text(st *Styles, s stop) (label, icon string, attr style.Attr) {
	switch {
	case s == more:
		return st.More, "", 0
	case s.menu:
		return st.Down, "", 0
	}
	it := &m.tools[s.i].item
	label = it.Label
	if st.Look == Icons && it.Icon != "" {
		label = ""
	}
	if it.opens() {
		label = strings.TrimLeft(label+" "+st.Down, " ")
	}
	return label, it.Icon, it.Attr
}

// width returns how many cells wide the button at s is. It's what measuring
// the button gives, without the cost of drawing it once more.
func (m *Model) width(st *Styles, s stop) int {
	bs := m.buttonStyles(st, s)
	label, icon, _ := m.text(st, s)
	w := m.method.StringWidth(bs.Open) + m.method.StringWidth(bs.Close) + m.method.StringWidth(icon) + m.method.StringWidth(label) +
		bs.Idle.Face.GetHorizontalPadding()
	if icon != "" && label != "" {
		w++
	}
	if s != more && !s.menu {
		w += m.method.StringWidth(bs.Marks.Mark(m.tools[s.i].item.Status).Prefix)
	}
	if st.Look != Outline { // whose lines take the place of the box
		w += bs.Idle.Box.GetHorizontalFrameSize()
	}
	return w
}

// face is how a part is drawn in one layout.
type face struct {
	at            stop
	st            *Styles
	focused, open bool
}

// draw returns the button at f.at. What the button shows, and how it looks,
// are set right before it's laid out, because one layout can be made while
// another that differs, such as in what has the focus, is still used.
func (m *Model) draw(f face) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		label, icon, attr := m.text(f.st, f.at)
		text := label
		if icon != "" && label != "" {
			text = icon + " " + label
		}
		p := m.part(f.at).Label(label).Glyph(icon).
			Tooltip(m.tip(f.st, f.at)).TooltipOpen(f.focused && !m.menu.IsOpen())
		// Kept in m, because a copy this large would be made on the heap for each
		// button.
		st := &m.scratch
		*st = *m.buttonStyles(f.st, f.at)
		if attr != 0 {
			with(st, attr, text)
		}
		switch {
		case f.open:
			st.Idle, st.Hover = st.Pressed, st.Pressed
		case f.focused:
			st.Idle, st.Hover, st.Disabled = st.Focused, st.FocusedHover, st.DisabledFocused
		}
		if f.st.Look == Outline {
			lid := f.st.lid()
			each(st, func(lk *control.ButtonLook) { lk.Box = lid })
		}
		return p.Styles(*st).Layout(ctx)
	})
}

// column lays out c. The button at focus is drawn focused.
func (m *Model) column(st *Styles, c *column, focus stop) bloom.Child {
	switch {
	case c.button:
		body := m.draw(face{at: c.at, st: st, focused: c.at == focus, open: m.menu.IsOpen() && m.menuAt == c.at})
		if c.at == m.menuAt {
			body = m.menu.Attach(body)
		}
		return bloom.Fixed(c.w, body)
	case c.seam:
		text, sep := st.seam(m.fill(st, c.prev), m.fill(st, c.at))
		return bloom.Fixed(c.w, bloom.Text(text).Style(sep).NoWrap())
	case st.Look != Outline:
		return bloom.Fixed(c.w, bloom.Text(c.text).Style(st.SepStyle).NoWrap())
	}
	row := func(s string) bloom.Child { return bloom.Fixed(1, bloom.Text(s).Style(st.SepStyle).NoWrap()) }
	return bloom.Fixed(c.w, bloom.Column(row(c.top), row(c.text), row(c.bottom)))
}

// plainKeys writes keys with the program's glyphs but without styles, which a
// tooltip can't show.
var plainKeys = key.Kbd{Then: " ", Or: "/"}

// tip returns the tooltip of the button at s, which ends in the key of its
// item. An item that shows its label needs one only for its key.
func (m *Model) tip(st *Styles, s stop) string {
	if s == more || s.menu {
		return ""
	}
	it := &m.tools[s.i].item
	if why := feedback.Tip(it.Status, it.Why); why != "" {
		return it.name() + ": " + why
	}
	k := ""
	if b := m.tools[s.i].key.Get(); b.Enabled() {
		k = plainKeys.Binding(*b)
	}
	if it.Tip == "" && k == "" && (st.Look != Icons || it.Icon == "" || it.Label == "") {
		return ""
	}
	return strings.TrimRight(cmp.Or(it.Tip, it.name())+"  "+k, " ")
}
