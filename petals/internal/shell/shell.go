// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package shell is what the petals built on a [collection.Model] share
// around their rows. It handles the filter typed into a line above the rows,
// and passes the focus on to the rows and the filter. It also draws the
// frame around them, with the title, the count of selected items, the
// scrollbar, and what shows when there are no rows. Each petal keeps its own
// setters, messages and styles, and passes them on to the shell.
package shell

import (
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Keys are a petal's keys for its filter.
type Keys struct {
	// Filter opens the filter for typing. Apply closes it and keeps what it
	// shows. Clear clears it and closes it.
	Filter, Apply, Clear key.Binding
}

// Styles are the parts of a petal's own styles that its shell is drawn with.
type Styles struct {
	// Rows are the rows' styles. The shell takes the scrollbar's styles from
	// them. It also takes the width of the space before the rows' text, to
	// line up the text that shows when there are no rows.
	Rows *collection.Styles
	// Frame is the box around the petal, and FrameFocused is the box while
	// it has focus. If the box has a top border, the title and the count go
	// on it.
	Frame, FrameFocused lipgloss.Style
	Title, Count        lipgloss.Style
	// Empty is the style of the text that says there are no rows, or that
	// the filter matched none. Query is the style of the filter's query in
	// that text. Hint is the style of the line under it, which says what to
	// do about it.
	Empty, Query, Hint lipgloss.Style
}

// Model is the shell around a petal's rows. Make one with [New].
type Model struct {
	// ID is the petal's ID, which is the ID of its node. Set it with
	// [Model.SetID].
	ID bloom.ID
	// Rows are the petal's rows, and Filter is the filter's line above them.
	Rows   *collection.Model
	Filter *input.Text
	// Extra are the program's bindings, which go after the petal's own.
	Extra []key.Handler
	// Selected, if set, returns how many items are selected, for the count.
	// Without it, the count is how many keys the rows have selected.
	Selected func() int
	// FilterRows, if set, filters the rows by a query, in place of the rows' own
	// Filter. It can also only dim those that don't match.
	FilterRows func(query string)

	// Title is the petal's title. Empty is the text that shows when there
	// are no items, with EmptyHint under it. NoMatch is the text that goes
	// before the query when the filter matches nothing.
	Title, Empty, EmptyHint, NoMatch string
	// EmptyView, if set, returns what shows in place of those texts, for the
	// filter's query. If it returns nil, they show.
	EmptyView func(query string) bloom.Child
	// Info goes at the other end of the title's line, where the count goes in
	// a multiple selection.
	Info string
	// NoScrollbar leaves the scrollbar out of the layout, and NoCount how many
	// items are selected.
	NoScrollbar, NoCount bool

	// adjust changes the rows' keys before the rows get them (see
	// [Model.AdjustKeys]).
	adjust func(km *collection.KeyMap)
	// rowKeys are the rows' keys. typeahead is whether the rows take letters
	// that no key is bound to, while the filter isn't open.
	rowKeys    key.Keys[collection.KeyMap]
	mode       collection.SelectionMode
	typeahead  bool
	filterable bool
	filtering  bool
	held       bool
	focus      *bloom.Focus
	focused    bool
	suffix     func() string
}

// New returns the shell around rows. It starts focused, with a filter that /
// opens. filterStyles returns the styles of the filter's line. suffix
// returns the text at the end of that line while there's a query, which says
// how many items matched.
func New(rows *collection.Model, filterStyles func(style.Scope) input.Styles, suffix func() string) *Model {
	s := &Model{
		Rows:       rows,
		rowKeys:    key.NewKeys(collection.DefaultKeyMap()),
		Empty:      "Nothing here",
		NoMatch:    "Nothing matches",
		filterable: true,
		focused:    true,
		suffix:     suffix,
	}
	// Turn off the filter's own enter and esc. The petal handles those keys,
	// to apply and clear the filter.
	fkm := input.DefaultTextKeyMap()
	fkm.Submit = fkm.Submit.WithDisabled(true)
	fkm.Clear = fkm.Clear.WithDisabled(true)
	s.Filter = input.NewText().KeyMap(fkm).Prefix("/").Placeholder("filter").
		StylesFunc(filterStyles).
		OnChange(func(msg input.ChangeMsg) tea.Cmd {
			s.setQuery(strings.TrimSpace(msg.Value))
			return nil
		})
	s.Filter.Blur()
	return s
}

// SetID sets the petal's ID. It also sets the IDs of its rows and its
// filter, which are derived from it.
func (s *Model) SetID(id bloom.ID) {
	s.ID = id
	s.Rows.SetID(id.Sub("rows"))
	s.Filter.SetID(id.Sub("filter"))
}

// RowKeyMap sets the rows' keys.
func (s *Model) RowKeyMap(km collection.KeyMap) {
	s.rowKeys.Set(km)
	s.applyKeys()
}

// RowKeys returns the rows' keys as the petal was given them, with the user's
// keymap applied. It is for reading only.
func (s *Model) RowKeys() *collection.KeyMap { return s.rowKeys.Get() }

// Rebind has the rows and the filter look their keys up in lk by their IDs.
func (s *Model) Rebind(lk key.Lookup) {
	s.rowKeys.Use(lk)
	s.Filter.Rebind(lk)
	s.applyKeys()
}

// SetSelection sets how many items can be selected. Changing it clears the
// selection.
func (s *Model) SetSelection(mode collection.SelectionMode) {
	s.mode = mode
	s.Rows.Selection(mode)
}

// Selection returns how many items can be selected.
func (s *Model) Selection() collection.SelectionMode { return s.mode }

// SetTypeahead sets whether the rows take letters that no key is bound to,
// to move the cursor. They do so only while the filter isn't open.
func (s *Model) SetTypeahead(enabled bool) {
	s.typeahead = enabled
	s.applyKeys()
}

// Hold sets whether the rows and the filter stop taking keys. Use it while
// something in one of the rows takes what's typed, for example a cell being
// edited.
func (s *Model) Hold(held bool) {
	if held != s.held {
		s.held = held
		s.applyKeys()
	}
}

// AdjustKeys sets fn to change the rows' keys before the rows get them, for
// example to turn off keys that the petal handles itself.
func (s *Model) AdjustKeys(fn func(km *collection.KeyMap)) {
	s.adjust = fn
	s.applyKeys()
}

// applyKeys gives the rows their keys. While the filter is open, they get
// only the keys that don't type text. While they're held, they get none. The
// function set with AdjustKeys then changes the result.
func (s *Model) applyKeys() {
	km := *s.rowKeys.Get()
	switch {
	case s.held:
		km = km.Typing()
		for _, b := range []*key.Binding{&km.Up, &km.Down, &km.PageUp, &km.PageDown, &km.ExtendUp, &km.ExtendDown} {
			*b = b.WithDisabled(true)
		}
	case s.filtering:
		km = km.Typing()
	}
	if s.adjust != nil {
		s.adjust(&km)
	}
	s.Rows.KeyMap(km)
	s.Rows.Typeahead(s.typeahead && !s.filtering && !s.held)
}

// SetFilterable sets whether / opens the filter. Turning it off clears it.
func (s *Model) SetFilterable(enabled bool) {
	s.filterable = enabled
	if !enabled {
		s.ClearFilter()
	}
}

// SetFilter filters the rows by query and shows it in the filter's line,
// without opening the filter for typing.
func (s *Model) SetFilter(query string) {
	s.Filter.SetValue(query)
	s.setQuery(strings.TrimSpace(query))
}

// setQuery filters the rows by query, and updates how many match.
func (s *Model) setQuery(query string) {
	if s.FilterRows != nil {
		s.FilterRows(query)
	} else {
		s.Rows.Filter(query)
	}
	s.Counted()
}

// Counted updates how many items the filter says it matched, after the
// query. Call it when the number can have changed.
func (s *Model) Counted() {
	suffix := ""
	if s.query() != "" {
		suffix = s.suffix()
	}
	s.Filter.Suffix(suffix)
}

// query returns the filter's query.
func (s *Model) query() string {
	if s.FilterRows != nil {
		return strings.TrimSpace(s.Filter.Value())
	}
	return s.Rows.Query()
}

// Filtering reports whether the filter is open for typing.
func (s *Model) Filtering() bool { return s.filtering }

// OpenFilter opens the filter for typing, if the petal is filterable.
func (s *Model) OpenFilter() {
	if s.filterable {
		s.setFiltering(true)
	}
}

// ApplyFilter closes the filter for typing, keeping what it shows.
func (s *Model) ApplyFilter() { s.setFiltering(false) }

// ClearFilter clears the filter and closes it.
func (s *Model) ClearFilter() {
	s.setFiltering(false)
	if s.Filter.Value() != "" || s.query() != "" {
		s.SetFilter("")
	}
}

// setFiltering opens or closes the filter for typing. While it's open, it
// takes the keys that type text, and the rows take only those that don't.
func (s *Model) setFiltering(open bool) {
	if open == s.filtering {
		return
	}
	s.filtering = open
	s.focusParts()
	s.applyKeys()
}

// focusParts focuses or blurs the rows, and the filter while it's open, to
// follow the petal.
//
// If the petal uses the model's focus, they always stay focused. The petal's
// node takes the focus, and when they're laid out, that decides whether the
// focus reaches them (see [bloom.Context.Focus]). If the petal keeps its own
// focus, they are focused while it is.
func (s *Model) focusParts() {
	focused := s.focus != nil || s.focused
	if focused {
		s.Rows.Focus()
	} else {
		s.Rows.Blur()
	}
	switch {
	case focused && s.filtering:
		s.Filter.Focus()
	case s.Filter.Focused():
		s.Filter.Blur()
	}
}

// FocusFrom has the petal take focus from f, the model's focus.
func (s *Model) FocusFrom(f *bloom.Focus) {
	s.focus = f
	s.focusParts()
}

// Focus focuses the petal.
func (s *Model) Focus() {
	if s.focus != nil {
		s.focus.Set(s.ID)
	}
	s.focused = true
	s.focusParts()
}

// Blur takes the focus from the petal.
func (s *Model) Blur() {
	if s.focus != nil && s.focus.Is(s.ID) {
		s.focus.Clear()
	}
	s.focused = false
	s.focusParts()
}

// Focused reports whether the petal has focus.
func (s *Model) Focused() bool {
	if s.focus != nil {
		return s.focus.Is(s.ID)
	}
	return s.focused
}

// Handlers returns the bindings for the petal's node: the filter's, from k,
// then own, then the program's.
func (s *Model) Handlers(k *Keys, own ...key.Handler) []key.Handler {
	hs := make([]key.Handler, 0, 3+len(own)+len(s.Extra))
	hs = append(hs,
		key.Do(k.Filter, func() tea.Cmd { s.OpenFilter(); return nil }).When(func() bool {
			return s.filterable && !s.filtering && !s.held
		}),
		key.Do(k.Apply, func() tea.Cmd { s.ApplyFilter(); return nil }).When(func() bool { return s.filtering && !s.held }),
		key.Do(k.Clear, func() tea.Cmd { s.ClearFilter(); return nil }).When(func() bool {
			return (s.filtering || s.query() != "") && !s.held
		}),
	)
	hs = append(hs, own...)
	return append(hs, s.Extra...)
}

// Update handles a message, and reports whether it used it. f is the frame
// on screen. The only messages it uses are text that the terminal pastes
// into the open filter.
func (s *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if s.filtering && s.Focused() {
		return s.Filter.Update(msg, f)
	}
	return nil, false
}

// HandleKey handles key press k, and reports whether it was used. f is the
// frame on screen. It tries the rows, the filter, and then the petal's
// handlers, which hs returns. This is the order in which [bloom.Root.Update]
// would try them.
func (s *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame, hs func() []key.Handler) (tea.Cmd, bool) {
	if cmd, used := s.Rows.HandleKey(k, f); used {
		return cmd, true
	}
	if s.filtering {
		if cmd, used := s.Filter.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return key.Run(k, hs()...)
}

// Around is what a petal adds around its rows in the shell's frame. It can
// add lines above the rows, for example a table's header, and below them,
// for example its footer. Both are as wide as the rows. It can also replace
// what shows while there are no rows.
type Around struct {
	// Head goes above the rows and is HeadLines tall. Foot goes below them
	// and is FootLines tall. Each shows only when it's at least one line
	// tall.
	Head, Foot           bloom.Child
	HeadLines, FootLines int
	// Placeholder shows while there are no rows, in place of the text that
	// says so. An example is a skeleton of rows while the real ones are
	// being read.
	Placeholder bloom.Child
	// Filler goes in the space left under the rows. For example, it can
	// continue the lines between a table's columns.
	Filler bloom.Child
	// Joins, if set, joins lines drawn inside the frame to its border.
	Joins *Joins
}

// Joins are the glyphs that join lines drawn inside a frame to its border,
// and where those lines are. A glyph is drawn only if its side of the frame
// has a border, with no padding between the border and the lines.
type Joins struct {
	// Left and Right go on the left and right borders, at lines that run
	// across the frame. UnderHead is set if the last line of the head is
	// such a line, and OverFoot if the first line of the foot is.
	Left, Right         string
	UnderHead, OverFoot bool
	// Top and Bottom go on the top and bottom borders, at lines that run
	// down the frame. Columns are where those lines are, in cells from the
	// left of the rows. Top is drawn only if the head is the first thing
	// inside the frame. Bottom is drawn only if there is no foot, so that
	// the lines reach the border.
	Top, Bottom string
	Columns     []int
}

// Layout lays out the petal in its frame, in the styles st. The title and
// the count of selected items go on the frame's top border, or on a line of
// their own if it has none. Then come the filter's line while it shows, and
// the rows in sight, with around's parts around them. When there are no
// rows, text that says so goes in their place, with what to do about it. The
// scrollbar goes on the frame's right border, or beside the rows if it has
// none.
//
// hs are the petal's handlers, which go on its node. k gives the key that
// clears the filter, to tell the user when nothing matches.
func (s *Model) Layout(ctx bloom.Context, st *Styles, k *Keys, hs []key.Handler, around Around) bloom.BoxNode {
	s.Sync()
	frame := st.Frame
	if s.ShownFocused(ctx) {
		frame = st.FrameFocused
	}
	edged := frame.GetBorderTop()
	title, count := s.Title, s.Count()

	parts := make([]bloom.Child, 0, 5)
	lead := 0 // how many lines are above the head
	if !edged && (title != "" || count != "" || s.mode == collection.SelectMultiple && !s.NoCount) {
		parts = append(parts, bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text(title).Style(st.Title).Truncate()),
			bloom.Auto(bloom.Text(count).Style(st.Count)),
		).Gap(1)))
		lead++
	}
	if line := s.FilterLine(); line != nil {
		parts = append(parts, bloom.Fixed(1, line))
		lead++
	}
	// The scrollbar goes on the frame's right border. If it has none, the
	// scrollbar goes in a column beside the rows.
	bar := !s.NoScrollbar && s.Rows.Len() > 0
	edgeBar := bar && frame.GetBorderRightSize() > 0
	var body bloom.Child = s.Rows
	if around.Filler != nil && s.Rows.Len() > 0 {
		body = s.filled(st, around.Filler)
	}
	switch {
	case s.Rows.Len() == 0 && around.Placeholder != nil:
		body = around.Placeholder
	case s.Rows.Len() == 0:
		body = s.emptyView(st, &k.Clear, ctx.WidthMethod())
	case bar && !edgeBar:
		body = bloom.Row(bloom.Fill(body), bloom.Fixed(1, s.scrollbar(ctx, st.Rows.Scrollbar, nil)))
	}
	// The head and the foot are as wide as the rows, so they leave out the
	// column of a scrollbar beside the rows.
	beside := func(c bloom.Child) bloom.Child {
		if bar && !edgeBar {
			return bloom.Row(bloom.Fill(c), bloom.Fixed(1, nil))
		}
		return c
	}
	if around.HeadLines > 0 {
		parts = append(parts, bloom.Fixed(around.HeadLines, beside(around.Head)))
	}
	parts = append(parts, bloom.Fill(body))
	if around.FootLines > 0 {
		parts = append(parts, bloom.Fixed(around.FootLines, beside(around.Foot)))
	}

	node := s.Node(frame, bloom.Column(parts...), hs)
	if edged {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		if title != "" {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(style.Onto(st.Title, edge)).Truncate())
		}
		if count != "" {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+count+" ").Style(style.Onto(st.Count, edge)).NoWrap())
		}
	}
	if edgeBar {
		node = s.edgeBar(ctx, st, node, frame, &around, lead)
	}
	if around.Joins != nil {
		labels := [2]int{}
		if edged && title != "" {
			labels[0] = ctx.WidthMethod().StringWidth(" " + title + " ")
		}
		if edged && count != "" {
			labels[1] = ctx.WidthMethod().StringWidth(" " + count + " ")
		}
		node = s.join(node, frame, &around, lead, ctx.Width(), labels)
	}
	return node
}

// Sync updates the rows' keys when the user's keymap has changed. Call it
// when the petal is laid out, before its rows are.
func (s *Model) Sync() {
	if s.rowKeys.Sync() {
		s.applyKeys()
	}
}

// Node returns the petal's node: a box in st around child, with the petal's
// ID and its handlers hs. With the model's focus, a click focuses the node.
// The Root moves the focus as the button goes down.
func (s *Model) Node(st lipgloss.Style, child bloom.Child, hs []key.Handler) bloom.BoxNode {
	node := bloom.Box(st, child).ID(s.ID)
	if s.focus != nil {
		return node.Keys(hs...).Focusable()
	}
	if s.focused {
		// A petal that keeps its own focus takes no keys while it's blurred.
		node = node.Keys(hs...)
	}
	return node
}

// FilterLine returns the filter's line, which opens for typing when it's
// pressed. It returns nil while the line doesn't show, which is when the
// filter is closed and has no query, or is turned off.
func (s *Model) FilterLine() bloom.Child {
	if !s.filterable || (!s.filtering && s.query() == "") {
		return nil
	}
	return bloom.Auto(s.Filter).On(on.Down(func() tea.Cmd { s.OpenFilter(); return nil }))
}

// ShownFocused reports whether the petal is drawn focused in ctx, which is
// while the focus reaches the rows and the filter inside its node.
func (s *Model) ShownFocused(ctx bloom.Context) bool {
	return drawfocus.Shown(ctx, s.Focused(), s.focus)
}

// edgeBar puts the rows' scrollbar on the right border of node, which is
// drawn in frame. The scrollbar runs beside the rows only, and not beside
// what's above and below them. lead is how many lines are above the head.
func (s *Model) edgeBar(ctx bloom.Context, st *Styles, node bloom.BoxNode, frame lipgloss.Style, around *Around, lead int) bloom.BoxNode {
	above := lead + max(around.HeadLines, 0)
	rows := ctx.Height() - frame.GetVerticalFrameSize() - above - max(around.FootLines, 0)
	if rows <= 0 {
		return node
	}
	// at is the position of the rows' first line along the side, where the
	// corner is 0.
	at := frame.GetBorderTopSize() + frame.GetPaddingTop() + above
	bar := s.scrollbar(ctx, st.Rows.Scrollbar, &frame)
	return node.EdgeAt(bloom.Right, at, bloom.Column(bloom.Fixed(rows, bar)))
}

// filled returns the rows with filler in the space left under them.
func (s *Model) filled(st *Styles, filler bloom.Child) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		// Each row is at least one line tall, so if the rows and gaps fill
		// the height at that size, there's no space left for the filler.
		n, gap := s.Rows.Len(), max(st.Rows.Gap, 0)
		if n+gap*max(n-1, 0) >= ctx.Height() {
			return s.Rows
		}
		return bloom.Column(bloom.Auto(s.Rows), bloom.Fill(filler))
	})
}

// join joins the lines inside node to its border, as around's Joins
// describe. node is drawn in frame and is w cells wide. lead is how many
// lines are above the head. labels are the widths of the title and the count
// on the top border, or 0 for one that isn't there.
func (s *Model) join(node bloom.BoxNode, frame lipgloss.Style, around *Around, lead, w int, labels [2]int) bloom.BoxNode {
	j := around.Joins
	glyph := func(g string) bloom.Child { return bloom.Text(g).Style(borderStyle(frame)) }
	top := frame.GetBorderTopSize() + frame.GetPaddingTop()
	bottom := frame.GetBorderBottomSize() + frame.GetPaddingBottom()
	across := func(y int) {
		if j.Left != "" && frame.GetBorderLeftSize() > 0 && frame.GetPaddingLeft() == 0 {
			node = node.EdgeAt(bloom.Left, y, glyph(j.Left))
		}
		if j.Right != "" && frame.GetBorderRightSize() > 0 && frame.GetPaddingRight() == 0 {
			node = node.EdgeAt(bloom.Right, y, glyph(j.Right))
		}
	}
	if j.UnderHead && around.HeadLines > 0 {
		across(top + lead + around.HeadLines - 1)
	}
	if j.OverFoot && around.FootLines > 0 {
		across(-(bottom + around.FootLines))
	}
	left := frame.GetBorderLeftSize() + frame.GetPaddingLeft()
	down := func(side bloom.Direction, g string, open func(x int) bool) {
		for _, x := range j.Columns {
			if open(left + x) {
				node = node.EdgeAt(side, left+x, glyph(g))
			}
		}
	}
	if j.Top != "" && lead == 0 && around.HeadLines > 0 && frame.GetBorderTopSize() > 0 && frame.GetPaddingTop() == 0 {
		// The title and the count are on the top border, one cell in from
		// its corners. Leave out joins that would touch them, so that a cell
		// of border stays on each side.
		down(bloom.Top, j.Top, func(x int) bool {
			return (labels[0] == 0 || x > 2+labels[0]) && (labels[1] == 0 || x < w-3-labels[1])
		})
	}
	shown := s.Rows.Len() > 0 || around.Placeholder != nil
	if j.Bottom != "" && around.FootLines <= 0 && shown && frame.GetBorderBottomSize() > 0 && frame.GetPaddingBottom() == 0 {
		down(bloom.Bottom, j.Bottom, func(int) bool { return true })
	}
	return node
}

// borderStyle returns the style that frame draws its border in, for drawing
// on the border.
func borderStyle(frame lipgloss.Style) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(frame.GetBorderTopForeground()).Background(frame.GetBorderTopBackground())
}

// Scrollbar returns the rows' scrollbar, drawn in bars, for placing
// somewhere other than where the shell puts it. ctx is the context of the
// layout it's placed in.
func (s *Model) Scrollbar(ctx bloom.Context, bars bloom.ScrollbarStyle) bloom.ScrollbarNode {
	return s.scrollbar(ctx, bars, nil)
}

// scrollbar returns the rows' scrollbar, drawn in bars and laid out in ctx.
// If it goes on frame's right border, frame isn't nil. A thumb with no color
// of its own then takes the border's color, so that it looks like part of
// the border.
func (s *Model) scrollbar(ctx bloom.Context, bars bloom.ScrollbarStyle, frame *lipgloss.Style) bloom.ScrollbarNode {
	if _, unset := bars.ThumbStyle.GetForeground().(lipgloss.NoColor); unset && frame != nil {
		bars.ThumbStyle = bars.ThumbStyle.Foreground(frame.GetBorderRightForeground())
	}
	return s.Rows.Scrollbar(ctx).Style(bars)
}

// Count returns the text that says how many items are selected. It is empty
// when none are. Outside a multiple selection, or with NoCount, it is the
// shell's Info.
func (s *Model) Count() string {
	if s.NoCount || s.mode != collection.SelectMultiple {
		return s.Info
	}
	n := s.Rows.SelectedLen()
	if s.Selected != nil {
		n = s.Selected()
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n) + " selected"
}

// emptyView returns what shows when there are no rows, which is the
// program's own view if it has one. Otherwise it's text, and what to do about
// it. If the filter matched nothing, that says that clearKey clears the
// filter.
func (s *Model) emptyView(st *Styles, clearKey *key.Binding, method ansi.Method) bloom.Child {
	if s.EmptyView != nil {
		if view := s.EmptyView(s.query()); view != nil {
			return view
		}
	}
	text, hint := bloom.Text(s.Empty).Style(st.Empty), s.EmptyHint
	if q := s.query(); q != "" {
		text = bloom.Text(st.Empty.Render(s.NoMatch+" ") + st.Query.Render(q))
		hint = ""
		if clearKey.Enabled() {
			hint = clearKey.HelpKey() + " clears the filter"
		}
	}
	pad := st.Rows.Pad + method.StringWidth(st.Rows.Lead)
	lines := []bloom.Child{bloom.Fixed(1, text.Truncate())}
	if hint != "" {
		lines = append(lines, bloom.Auto(bloom.Text(hint).Style(st.Hint)))
	}
	return bloom.Row(bloom.Fixed(pad, nil), bloom.Fill(bloom.Column(lines...)))
}
