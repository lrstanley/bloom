// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// SelectionMode is how many rows of a table can be selected.
type SelectionMode = collection.SelectionMode

const (
	// SelectNone selects nothing: the cursor moves, and rows are activated.
	SelectNone = collection.SelectNone
	// SelectSingle selects one row: the row last activated, or selected with
	// space.
	SelectSingle = collection.SelectSingle
	// SelectMultiple marks any number of rows, and the table shows how many.
	// Space or a click marks one row. Shift with a move or a click marks a
	// range, and a drag marks the rows it crosses.
	SelectMultiple = collection.SelectMultiple
)

// FollowMode is the end that new rows are added at, for [Model.Follow].
type FollowMode = collection.FollowMode

const (
	// FollowNone doesn't follow new rows.
	FollowNone = collection.FollowNone
	// FollowEnd follows rows that are added after the last one, as in a log.
	FollowEnd = collection.FollowEnd
	// FollowStart follows rows that are added before the first one, as in a feed
	// with the newest first.
	FollowStart = collection.FollowStart
)

// CursorMode is what a table's cursor is on.
type CursorMode uint8

const (
	// CursorRow puts the cursor on a row. Left and right scroll the columns
	// sideways when they don't all fit.
	CursorRow CursorMode = iota
	// CursorCell puts the cursor on a cell of a row. Left and right move it
	// between the columns, which scroll to keep it in sight. The keys that
	// sort, resize and edit act on the cursor's column.
	CursorCell
)

var cursorModeNames = [...]string{"row", "cell"}

// String returns the mode's name, such as "cell".
func (m CursorMode) String() string {
	if int(m) < len(cursorModeNames) {
		return cursorModeNames[m]
	}
	return "cursor(" + strconv.Itoa(int(m)) + ")"
}

// Model is a table of rows of type T. Its columns are declared once, each
// with its header and its cells. The rows can be sorted, filtered, selected
// and scrolled, and only the rows in sight are laid out. Make one with
// [New].
type Model[T any] struct {
	// sh holds the filter, the focus and the frame around the rows. rows is
	// sh.Rows, kept here as a shorthand.
	sh   *shell.Model
	rows *collection.Model

	cols []Column[T]
	// given is the rows the program gave. data is every row, which is given,
	// or with children, each row followed by everything inside it. nest is
	// how those nest, or nil without children.
	given    []T
	data     []T
	nest     *nesting
	children func(row T) []T
	keyFn    func(row T) string
	group    func(row T) string
	// detail draws the details of an open row. canOpen reports which rows can
	// open, or is nil when every row can.
	detail  func(row T) bloom.Child
	canOpen func(row T) bool

	styles styled.Styles[Styles]
	look   looks
	drawn  Styles      // the styles of the layout drawn last
	sizes  Sizes       // the room around the values that the columns were placed with
	laid   plan        // the columns as the layout drawn last placed them
	method ansi.Method // how the terminal measures text, as of the last layout
	// custom is set when the last layout drawn was the program's own, built
	// from [Model.Parts]. row is how that layout draws a row.
	custom bool
	row    func(r Row[T]) bloom.Child
	keys   key.Keys[KeyMap]

	// view is the rows in the order shown, including group headings. texts is
	// each row's text for the filter, read only when needed.
	view    []entry
	heads   []int // where in view each group's heading is
	texts   []string
	natural []int // each column's widest value
	sample  int   // how many rows natural is measured from, or 0 for all
	folded  map[string]bool
	open    map[string]bool // the keys of the open rows

	mode    SelectionMode
	cursor  CursorMode
	col     int         // the column under a cell cursor
	hoff    int         // the first column shown, as an index into those not pinned
	widths  map[int]int // the widths set by dragging or SetWidth, padding not counted
	sortCol int         // -1 for the order the rows were given in
	desc    bool
	footer  int8 // 1 shown, -1 hidden, 0 shown when a column has a footer
	loading bool
	// typeahead is whether typing ahead finds rows. Like a query, it needs the
	// rows' text to be read.
	typeahead bool

	edit    *editing
	foot    footCache[T]
	edges   []handle.Handle // each column's right edge
	pull    pull
	shimmer anim.Ticker

	onMove, onActivate func(Event[T]) tea.Cmd
	onSelect           func(SelectMsg) tea.Cmd
	onSort             func(SortMsg) tea.Cmd
	onEdit             func(EditMsg[T]) tea.Cmd
	onContext          func(ContextMsg[T]) tea.Cmd
	onOpen             func(OpenMsg[T]) tea.Cmd
	onExpand           func(ExpandMsg[T]) tea.Cmd
}

// looks holds a table's look options.
type looks struct {
	mark    Look
	density Density
	guide   collection.Guide

	zebra, ruled, borderless, boxed, joined, shimmer bool
}

// New returns a table with the columns cols and no rows. It starts focused,
// with the cursor on rows, no selection, and a filter that / opens.
func New[T any](cols ...Column[T]) *Model[T] {
	m := &Model[T]{
		keys: key.NewKeys(DefaultKeyMap()), sortCol: -1, widths: map[int]int{}, folded: map[string]bool{}, open: map[string]bool{},
		sample: measured, shimmer: anim.NewTicker(anim.FPS(20)),
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look.mark, m.look.density) }).
		Finish(m.look.finish)
	m.drawn = m.st()
	m.sizes = m.drawn.sizes(m.mode, false, false, m.method)
	// The table places the rows' scrollbar itself, on its frame's border. It
	// also draws each row's lead and check in its own gutter, so the header and
	// the footer line up with the rows.
	m.rows = collection.New(nil).HideScrollbar(true).KeepOrder(true).Matcher(collection.Contains).
		Render(m.content).
		RenderUnder(m.under).
		StylesFunc(m.rowStyles).
		OnMove(func(e collection.Event) tea.Cmd { return m.emit(e, m.onMove, moveMsg[T]) }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.emit(e, m.onActivate, activateMsg[T]) }).
		OnSelect(m.selected).
		// Marking a group's heading marks its rows, and marking a row marks its
		// children. A heading itself isn't counted as selected.
		Cascade(true).
		OnExpand(m.expanded)
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.drawn.Filter }, m.matchSuffix)
	m.sh.Empty, m.sh.NoMatch = "No rows", "No rows match"
	// Left and right are the table's own keys, and fold a group or a row with
	// children when the cursor is on it. The collection's versions are turned off.
	m.sh.AdjustKeys(func(km *collection.KeyMap) {
		km.Expand, km.Collapse = km.Expand.WithDisabled(true), km.Collapse.WithDisabled(true)
	})
	m.sh.Selected = m.SelectedLen
	return m.SetID(bloom.NewID("table")).Columns(cols...)
}

// ID returns the table's ID, which is also the ID of its node in the frame.
func (m *Model[T]) ID() bloom.ID { return m.sh.ID }

// SetID sets the table's ID, replacing the one [New] made. Use it to give
// the table an ID that the program can focus with [bloom.Focus].
func (m *Model[T]) SetID(id bloom.ID) *Model[T] {
	m.sh.SetID(id)
	return m
}

// ListID returns the ID of the [bloom.List] of the table's rows, for
// [bloom.Frame.List].
func (m *Model[T]) ListID() bloom.ID { return m.rows.ListID() }

// pull is a drag of a column's edge. was is the width set for the column before
// it, or 0 for none.
type pull struct {
	on  bool
	was int
}

// Columns replaces the table's columns. It clears the widths set by dragging
// or [Model.SetWidth]. If the table was sorted by a column index that no
// longer exists, it stops sorting.
func (m *Model[T]) Columns(cols ...Column[T]) *Model[T] {
	m.cols = cols
	if len(m.edges) != len(cols) {
		m.edges = make([]handle.Handle, len(cols))
	}
	if m.sortCol >= len(cols) {
		m.sortCol = -1
	}
	m.col = min(m.col, max(len(cols)-1, 0))
	clear(m.widths)
	m.pull = pull{}
	return m.Refresh()
}

// SetRows replaces the rows. The cursor and the selection follow the rows'
// keys (see [Model.Key]). If the cursor's row is gone, the cursor stays at
// the same position, on the row that is there now. Rows that are gone are no
// longer selected or open. To stay at the newest row as rows are added, use
// [Model.Follow].
//
// The slice isn't copied. After changing its rows in place, call
// [Model.Refresh].
//
// With [Model.Children], these are the rows at the top level.
func (m *Model[T]) SetRows(rows []T) *Model[T] {
	m.given = rows
	return m.Refresh()
}

// Rows returns the rows, in the order they were given. It doesn't include the
// rows inside them (see [Model.Children]).
func (m *Model[T]) Rows() []T { return m.given }

// Refresh reads the rows again after they changed in place. It updates their
// values, the columns' widths, the sort, the groups and the rows' children.
func (m *Model[T]) Refresh() *Model[T] {
	m.gather()
	for c := range m.cols {
		if fn := m.cols[c].prepare; fn != nil {
			fn(m.given, m.children)
		}
	}
	m.measure()
	m.closeGone()
	m.arrange()
	return m
}

// Key sets fn to return each row's key. A key must be unique in the table,
// and the same each time the rows are given. The cursor and the selection
// then stay on their rows as the rows are replaced, sorted and filtered.
// Without Key, a row's key is its index in the rows given (see [Event] Index).
func (m *Model[T]) Key(fn func(row T) string) *Model[T] {
	m.keyFn = fn
	return m.Refresh()
}

// keyOf returns the key of row i of the rows given.
func (m *Model[T]) keyOf(i int) string {
	if m.keyFn != nil {
		return m.keyFn(m.data[i])
	}
	return strconv.Itoa(i)
}

// GroupBy sets fn to return the group of each row. Each group's rows go
// together under a heading, sorted within the group. The groups are in the
// order they first appear in the rows given. Nil, the default, shows no
// groups.
//
// The cursor stops on headings. There, enter, z, left and right, or a click
// fold the group (see [Model.Fold]). With [SelectMultiple], space marks all
// the group's rows.
func (m *Model[T]) GroupBy(fn func(row T) string) *Model[T] {
	m.group = fn
	m.arrange()
	return m
}

// Selection sets how many rows can be selected. Changing it clears the
// selection.
func (m *Model[T]) Selection(mode SelectionMode) *Model[T] {
	m.mode = mode
	m.sh.SetSelection(mode)
	return m
}

// Cursor sets whether the cursor is on rows, the default, or on cells.
func (m *Model[T]) Cursor(mode CursorMode) *Model[T] {
	m.cursor = mode
	// With a cell cursor, a click moves the cursor to the cell clicked, and a
	// double click activates the row.
	m.rows.ActivateOnDoubleClick(mode == CursorCell)
	return m
}

// Title sets the table's title. It goes on the top border of the [Styles]
// Frame, if the frame has one, or otherwise on a line above the header. The
// number of selected rows goes on the same line.
func (m *Model[T]) Title(s string) *Model[T] { m.sh.Title = s; return m }

// Footer sets whether a line under the rows shows how many rows there are
// and each column's [Column.Footer]. Until Footer is called, the line shows
// only when a column has a footer.
func (m *Model[T]) Footer(on bool) *Model[T] {
	m.footer = -1
	if on {
		m.footer = 1
	}
	return m
}

// Loading sets whether the rows are being read. While loading with no rows
// yet, the table draws a skeleton of rows in their place.
//
// It returns a command that animates the skeleton when shimmer is on (see
// [Model.Shimmer]), or nil. Return the command from the program's update,
// and pass every message to [Model.Update] to keep the shimmer moving.
func (m *Model[T]) Loading(on bool) tea.Cmd {
	m.loading = on
	if on && m.st().Shimmer > 0 {
		return m.shimmer.Start()
	}
	m.shimmer.Stop()
	return nil
}

// Measure sets how many rows, from the first given, are measured to find a
// column's natural width. The default is 2000, so a table of a million rows
// is measured as fast as one of a few thousand. A wider value further down
// is cut with "…", and its tooltip shows it whole.
//
// Zero or less measures every row, each time the rows are given. To fix a
// column's width instead, use [Column.Width].
func (m *Model[T]) Measure(rows int) *Model[T] {
	m.sample = max(rows, 0)
	m.measure()
	return m
}

// IsLoading reports whether the table is loading, as set by [Model.Loading].
func (m *Model[T]) IsLoading() bool { return m.loading }

// Look sets how the table marks the row under its cursor. The default is
// [Bar].
func (m *Model[T]) Look(l Look) *Model[T] { m.look.mark = l; return m.restyle() }

// Density sets how much room the rows take. The default is [Compact].
func (m *Model[T]) Density(d Density) *Model[T] {
	m.look.density = d
	return m.restyle()
}

// Zebra sets whether every other row is shaded, one step off the layer the
// table is on. Rows aren't shaded where shades don't show, which is with 16
// colors or none.
func (m *Model[T]) Zebra(enabled bool) *Model[T] { m.look.zebra = enabled; return m.refresh() }

// Ruled sets whether a line is drawn between columns, crossing the rule
// under the header.
func (m *Model[T]) Ruled(enabled bool) *Model[T] { m.look.ruled = enabled; return m.refresh() }

// Borderless sets whether the table has no lines at all: none under the
// header, over the footer, or between columns.
func (m *Model[T]) Borderless(enabled bool) *Model[T] {
	m.look.borderless = enabled
	return m.refresh()
}

// Boxed sets whether the table is in a box. The box's line is brighter while
// the table has focus. The title and the number of selected rows go on the
// top border, and the scrollbar on the right border.
func (m *Model[T]) Boxed(enabled bool) *Model[T] { m.look.boxed = enabled; return m.refresh() }

// Joined sets whether the rules and the lines between columns are joined to
// the border of a [Model.Boxed] table. A rule meets the sides with ├ and ┤,
// and a line between columns meets the top and the bottom with ┬ and ┴. The
// joins match the weight of the border.
func (m *Model[T]) Joined(enabled bool) *Model[T] { m.look.joined = enabled; return m.refresh() }

// Shimmer sets whether a shine sweeps across the skeleton that
// [Model.Loading] draws while the rows are read.
func (m *Model[T]) Shimmer(enabled bool) *Model[T] { m.look.shimmer = enabled; return m.refresh() }

func (m *Model[T]) restyle() *Model[T] { m.styles.Reset(); return m }

// refresh is like restyle, but keeps the program's styles. It's for the
// options that also change those styles.
func (m *Model[T]) refresh() *Model[T] { m.styles.Refresh(); return m }

// Styles sets how the table looks, whatever the theme. It replaces the
// styles made from [Model.Look] and [Model.Density]. Options that only add
// to a look, for example [Model.Zebra] and [Model.Boxed], still apply on
// top.
func (m *Model[T]) Styles(s Styles) *Model[T] {
	m.styles.Set(s)
	return m
}

// StylesFunc sets fn to return the table's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]). They replace the styles
// made from [Model.Look] and [Model.Density].
//
// fn runs each time the table is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Model[T]) StylesFunc(fn func(sc style.Scope) Styles) *Model[T] {
	m.styles.Func(fn)
	return m
}

func (m *Model[T]) st() Styles { return m.styles.Get() }

// KeyMap sets the table's own keys, for its columns, its cells and its
// filter.
func (m *Model[T]) KeyMap(km KeyMap) *Model[T] { m.keys.Set(km); return m }

// RowKeyMap sets the keys that move through the rows, select them and
// activate them. The collection under the table handles these keys.
func (m *Model[T]) RowKeyMap(km collection.KeyMap) *Model[T] { m.sh.RowKeyMap(km); return m }

// Rebind has the table look up its keys in lk by their IDs, for example in
// the user's keymap. This covers the table's own keys, the rows' keys and
// the filter's keys.
func (m *Model[T]) Rebind(lk key.Lookup) *Model[T] {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the table's node, after the
// table's own. For example, a key can delete the row under the cursor. The
// bindings work while the table has focus, and help lists them with the
// table's own. While the filter is open or a cell is edited, letters are
// typed instead of running these bindings.
func (m *Model[T]) Keys(hs ...key.Handler) *Model[T] {
	m.sh.Extra = append(m.sh.Extra, hs...)
	return m
}

// Filterable sets whether / opens the filter, a line above the rows. The
// filter shows only the rows with a value that matches what's typed into it.
// It's on by default. Turning it off clears the filter.
func (m *Model[T]) Filterable(on bool) *Model[T] { m.sh.SetFilterable(on); return m }

// Filter shows only the rows with a value that matches query, in the table's
// order, and highlights the letters that matched. The filter's line shows
// the query, but isn't opened for typing.
func (m *Model[T]) Filter(query string) *Model[T] { m.sh.SetFilter(query); return m }

// Query returns the filter's query.
func (m *Model[T]) Query() string { return m.rows.Query() }

// Filtering reports whether the filter is open for typing.
func (m *Model[T]) Filtering() bool { return m.sh.Filtering() }

// OpenFilter opens the filter for typing, as / does.
func (m *Model[T]) OpenFilter() *Model[T] { m.sh.OpenFilter(); return m }

// ApplyFilter closes the filter for typing and keeps its query, as enter
// does in the filter. The keys then move through the rows again.
func (m *Model[T]) ApplyFilter() *Model[T] { m.sh.ApplyFilter(); return m }

// ClearFilter clears the filter and closes it, as esc does.
func (m *Model[T]) ClearFilter() *Model[T] { m.sh.ClearFilter(); return m }

// Matcher sets how the filter matches values. It can be
// [collection.Contains], the default, [collection.Fuzzy], or the program's
// own.
func (m *Model[T]) Matcher(fn collection.Matcher) *Model[T] {
	m.rows.Matcher(fn)
	m.foot = footCache[T]{} // the same query may now show other rows
	m.sh.Counted()
	return m
}

// Wrap sets whether moving one row past either end goes around to the other
// end.
func (m *Model[T]) Wrap(on bool) *Model[T] { m.rows.Wrap(on); return m }

// Free sets whether the wheel and the scrollbar scroll the rows without
// moving the cursor. The cursor then stays where it is until it next moves.
// When Free is off, the default, the cursor moves along with the scroll.
func (m *Model[T]) Free(on bool) *Model[T] { m.rows.Free(on); return m }

// Sticky sets whether the heading of the group at the top of the rows stays
// there, under the column titles, while the group's rows scroll. The next
// group pushes it off. With [Model.Children], the row that the top row is
// inside stays too, below the rows that one is inside, without its details.
// It's off by default.
//
// A click on a heading at the top does what it does in its usual place, which
// is to fold the group. The cursor is never left beneath the headings, and they
// take no more than half of the rows in sight.
func (m *Model[T]) Sticky(on bool) *Model[T] { m.rows.Sticky(on); return m }

// Follow keeps the newest row in sight as [Model.SetRows] adds rows, for as long
// as it's in sight, as tail -f does. mode says which end rows are added at:
// [FollowEnd] or [FollowStart]. The default is [FollowNone]. Turning it on moves
// the cursor to the newest row.
//
// Scrolling away from the newest row stops it, and the rows in sight then stay
// where they are, also when rows are added or removed above them. Coming back to
// the newest row starts it again. A cursor on the newest row moves along to each
// new one, without running OnMove. On any other row, it stays there. By default,
// the wheel moves the cursor, so it scrolls away only once the cursor is at the
// edge. With [Model.Free], it scrolls away at once, which suits a log.
//
// It needs [Model.Key], because a row's index changes as rows come and go. While
// the table is sorted, new rows land anywhere, so following pauses until the rows
// are in the order they were given in again. With [Model.GroupBy], it follows the
// rows at the end of the last group, or with [FollowStart], at the start of the
// first.
//
// See [collection.Model.Follow] for more.
func (m *Model[T]) Follow(mode FollowMode) *Model[T] { m.rows.Follow(mode); return m }

// Following reports whether [Model.Follow] is keeping the newest row in sight.
func (m *Model[T]) Following() bool { return m.rows.Following() }

// Added returns how many rows were added since [Model.Follow] stopped following,
// such as for a label that says "12 new". It's 0 while it follows or is paused.
// Rows hidden by the filter or in a folded group don't count. The heading of a new
// group does.
func (m *Model[T]) Added() int { return m.rows.Added() }

// Newest moves the cursor to the newest row and has [Model.Follow] follow from
// there.
func (m *Model[T]) Newest() tea.Cmd { return m.rows.Newest() }

// Drag sets whether dragging across the rows moves the cursor along. With
// [SelectMultiple], a drag also marks the rows it crosses. It's on by
// default.
func (m *Model[T]) Drag(on bool) *Model[T] { m.rows.Drag(on); return m }

// Typeahead sets whether typing a letter that isn't bound to a key moves the
// cursor. It moves to the next row whose first value starts with the letters
// typed in the last second. It has no effect while the filter is open.
func (m *Model[T]) Typeahead(on bool) *Model[T] {
	m.typeahead = on
	m.sh.SetTypeahead(on)
	return m
}

// WheelStep sets how many rows one step of the mouse wheel moves. Zero or
// less, the default, uses the Root's [bloom.WithWheelStep].
func (m *Model[T]) WheelStep(rows int) *Model[T] { m.rows.WheelStep(rows); return m }

// HideScrollbar sets whether the scrollbar is left out of the table's
// layout. Hide it to place [Model.Scrollbar] elsewhere, or to draw the
// program's own from [Model.Scrolled].
//
// When shown, the scrollbar is on the right border of the table's frame,
// beside the rows, if the frame has one (see [Styles] Frame and
// [Model.Boxed]). Otherwise it's in a column beside the rows.
func (m *Model[T]) HideScrollbar(hide bool) *Model[T] { m.sh.NoScrollbar = hide; return m }

// Scrollbar returns the table's scrollbar, to place somewhere other than
// where the table puts it. Use it with [Model.HideScrollbar]. ctx is the
// context of the layout it's placed in.
//
// It's as tall as the room it's given, so give it the height of the rows to
// line it up with them. Dragging it moves the cursor along.
func (m *Model[T]) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	return m.sh.Scrollbar(ctx, m.styles.Beside(ctx).Rows.Scrollbar)
}

// Scrolled reports where the rows are scrolled to: the first row shown, how
// many are shown, and how many there are. f is the frame on screen. Use it
// with [Model.HideScrollbar] to draw the program's own scrollbar. Group
// headings count as rows. It returns false before the rows are first drawn.
func (m *Model[T]) Scrolled(f *bloom.Frame) (bloom.ListView, bool) { return m.rows.Scrolled(f) }

// ScrollTo scrolls the rows so that row first is at the top. f is the frame
// on screen. Call it when the program's own scrollbar is dragged. The cursor
// moves along to stay in sight, unless [Model.Free] is on.
func (m *Model[T]) ScrollTo(first int, f *bloom.Frame) tea.Cmd { return m.rows.ScrollTo(first, f) }

// Empty sets the text shown when there are no rows, and under it a hint that
// says what to do about it. An empty hint isn't shown.
func (m *Model[T]) Empty(text, hint string) *Model[T] {
	m.sh.Empty, m.sh.EmptyHint = text, hint
	return m
}

// NoMatch sets the text shown before the query when the filter matches no
// rows.
func (m *Model[T]) NoMatch(text string) *Model[T] { m.sh.NoMatch = text; return m }

// EmptyView sets fn to return what shows in place of the rows while there are
// none, such as a [bloomfx.dev/petals/feedback/blank.Slate] with a button.
// query is what the filter has, or "" without a filter. If fn returns nil, the
// text of [Model.Empty] or [Model.NoMatch] shows. fn runs each time the table
// is drawn without rows.
//
// With [Model.FocusFrom], the keys of the view work only while the table has the
// focus. Don't give the view a focus of its own, or the focus is lost with it
// once there are rows.
func (m *Model[T]) EmptyView(fn func(query string) bloom.Child) *Model[T] {
	m.sh.EmptyView = fn
	return m
}

// OnMove sets fn to run when the cursor moves to another row, or with a cell
// cursor, to another cell. Without it, the table sends a [MoveMsg].
func (m *Model[T]) OnMove(fn func(e Event[T]) tea.Cmd) *Model[T] { m.onMove = fn; return m }

// OnActivate sets fn to run when a row is activated. Enter activates the row
// under the cursor, and a click activates the row clicked. With a cell
// cursor or [SelectMultiple], it takes a double click. Without OnActivate,
// the table sends an [ActivateMsg]. A row with children isn't activated, but
// expands or collapses instead (see [Model.Children]).
func (m *Model[T]) OnActivate(fn func(e Event[T]) tea.Cmd) *Model[T] { m.onActivate = fn; return m }

// OnSelect sets fn to run when the selection changes. Without it, the table
// sends a [SelectMsg].
func (m *Model[T]) OnSelect(fn func(msg SelectMsg) tea.Cmd) *Model[T] { m.onSelect = fn; return m }

// OnSort sets fn to run when a click or a key sorts the table. Without it,
// the table sends a [SortMsg].
func (m *Model[T]) OnSort(fn func(msg SortMsg) tea.Cmd) *Model[T] { m.onSort = fn; return m }

// OnEdit sets fn to run when an edit of a cell is committed. The program
// changes the row, then calls [Model.SetRows] or [Model.Refresh]. Without
// OnEdit, the table sends an [EditMsg].
func (m *Model[T]) OnEdit(fn func(msg EditMsg[T]) tea.Cmd) *Model[T] { m.onEdit = fn; return m }

// FocusFrom has the table take its focus from f, the model's focus. The
// table is focused while f holds its ID. FocusFrom also makes the table's
// node focusable, so [bloom.Root] routes keys to it only while it has focus.
// With [bloom.WithFocus], a click focuses it.
//
// Without FocusFrom, the table keeps its own focus, which only [Model.Focus]
// and [Model.Blur] change.
func (m *Model[T]) FocusFrom(f *bloom.Focus) *Model[T] { m.sh.FocusFrom(f); return m }

// Focus focuses the table.
func (m *Model[T]) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the table and cancels the edit of a cell being
// edited.
func (m *Model[T]) Blur() {
	m.CancelEdit()
	m.sh.Blur()
}

// Focused reports whether the table has focus.
func (m *Model[T]) Focused() bool { return m.sh.Focused() }

// Len returns how many rows are shown, including group headings.
func (m *Model[T]) Len() int { return m.rows.Len() }

// Matched returns how many rows the filter matches and how many there are in
// all, not counting group headings. Rows inside other rows count (see
// [Model.Children]).
func (m *Model[T]) Matched() (shown, total int) {
	if m.Query() == "" {
		return len(m.data), len(m.data)
	}
	return m.rows.Matches(), len(m.data)
}

// CursorRow returns the row under the cursor and its key. ok is false when
// the cursor isn't on a row, for example on a group's heading.
func (m *Model[T]) CursorRow() (row T, k string, ok bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return row, "", false
	}
	e, ok := m.entryOf(r.Source, r.Index)
	if !ok || e.row < 0 {
		return row, "", false
	}
	return m.data[e.row], r.Key, true
}

// CursorColumn returns the column under a cell cursor, as an index into the
// columns given.
func (m *Model[T]) CursorColumn() int { return m.col }

// SetCursor moves the cursor to the row with key k, if that row is shown,
// and reports whether it is. It doesn't run OnMove.
func (m *Model[T]) SetCursor(k string) bool { return m.rows.SetCursor(k) }

// SetCursorColumn moves a cell cursor to column c, an index into the
// columns given. It doesn't run OnMove.
func (m *Model[T]) SetCursorColumn(c int) *Model[T] {
	if c >= 0 && c < len(m.cols) {
		m.col = c
	}
	return m
}

// Selected returns the keys of the selected rows in the order shown,
// including rows hidden by the filter.
func (m *Model[T]) Selected() []string { return rowKeys(m.rows.Selected()) }

// SelectedLen returns how many rows are selected, including rows hidden by
// the filter. It's faster than counting the keys from [Model.Selected].
func (m *Model[T]) SelectedLen() int {
	n := m.rows.SelectedLen() // includes marked group headings
	for _, h := range m.heads {
		if m.rows.IsSelected(groupKey(m.view[h].group)) {
			n--
		}
	}
	return n
}

// skeletal reports whether a skeleton is drawn in place of the rows, which
// is while the table is loading and has no rows yet.
func (m *Model[T]) skeletal() bool { return m.loading && len(m.data) == 0 }

// SelectedRows returns the selected rows in the order shown, including rows
// hidden by the filter.
func (m *Model[T]) SelectedRows() []T {
	if m.rows.SelectedLen() == 0 {
		return nil
	}
	out := make([]T, 0, m.rows.SelectedLen())
	for _, e := range m.view {
		if e.row >= 0 && m.rows.IsSelected(m.keyOf(e.row)) {
			out = append(out, m.data[e.row])
		}
	}
	return out
}

// IsSelected reports whether the row with key k is selected.
func (m *Model[T]) IsSelected(k string) bool { return m.rows.IsSelected(k) }

// SetSelected selects the rows with keys ks and no others. In a single
// selection, it selects only the first of them. It doesn't run OnSelect.
func (m *Model[T]) SetSelected(ks ...string) *Model[T] {
	m.rows.SetSelected(ks...)
	return m
}

// Collection returns the collection under the table. Use it for what the
// table has no method for, for example moving the cursor with
// [collection.Model.Step]. Set the collection's keys, styles, rows and hooks
// through the table instead.
func (m *Model[T]) Collection() *collection.Model { return m.rows }

// Update handles a message, and reports whether it used it. f is the frame
// on screen. Pass it every message.
//
// It handles the frames of the skeleton's shimmer, and text the terminal
// pastes into the open filter or the cell being edited. It ignores key
// presses, which reach the table's node through [bloom.Root.Update] or
// [Model.HandleKey].
func (m *Model[T]) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.skeletal() {
		m.shimmer.Stop() // the skeleton's gone
	}
	if cmd := m.shimmer.Update(msg); cmd != nil {
		return cmd, true
	}
	if m.edit != nil {
		if cmd, used := m.edit.in.Update(msg, f); used {
			return cmd, true
		}
	}
	return m.sh.Update(msg, f)
}

// HandleKey handles the table's keys the way [key.Run] does, and reports
// whether it used the key press. f is the frame on screen. Use it only in a
// program that routes keys itself instead of with [bloom.Root.Update].
func (m *Model[T]) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if m.edit != nil {
		if cmd, used := m.edit.in.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return m.sh.HandleKey(k, f, func() []key.Handler { return m.handlers(func() *bloom.Frame { return f }) })
}

// matchSuffix returns the text at the end of the filter's line: how many
// rows the filter matched, out of how many there are.
func (m *Model[T]) matchSuffix() string {
	shown, total := m.Matched()
	return strconv.Itoa(shown) + " of " + strconv.Itoa(total)
}

// Event describes a row of a table that something happened to.
type Event[T any] struct {
	// ID is the table's ID.
	ID bloom.ID
	// Key is the row's key, and Row the row itself.
	Key string
	Row T
	// Index is the row's index in the rows given. With [Model.Children], it
	// counts every row, each followed by the rows inside it.
	Index int
	// Group is the row's group, with [Model.GroupBy]. For a group's heading,
	// it's the group's name, Key and Row are empty, and Index is -1.
	Group string
	// Column is the column under a cell cursor, an index into the columns
	// given, or -1 with a row cursor.
	Column int
}

// MoveMsg reports that the cursor moved to a row or a cell. It's sent when
// [Model.OnMove] isn't set.
type MoveMsg[T any] struct{ Event[T] }

// ActivateMsg reports that a row was activated. It's sent when
// [Model.OnActivate] isn't set.
type ActivateMsg[T any] struct{ Event[T] }

// SelectMsg reports that the selection changed. It's sent when
// [Model.OnSelect] isn't set.
type SelectMsg struct {
	ID bloom.ID
	// Keys are the selected rows' keys, in the order shown.
	Keys []string
}

// SortMsg reports that a click or a key sorted the table. It's sent when
// [Model.OnSort] isn't set.
type SortMsg struct {
	ID bloom.ID
	// Column is the column the rows are sorted by, as an index into the columns
	// given, or -1 for the order the rows were given in. Desc is whether the
	// order is reversed.
	Column int
	Desc   bool
}

// EditMsg reports that an edit of a cell was committed. It's sent when
// [Model.OnEdit] isn't set. The program changes the row to hold Value, then
// calls [Model.SetRows] or [Model.Refresh].
type EditMsg[T any] struct {
	Event[T]

	// Value is what was typed into the cell. The cell's column is Event.Column.
	Value string
}

func moveMsg[T any](e Event[T]) tea.Msg     { return MoveMsg[T]{e} }
func activateMsg[T any](e Event[T]) tea.Msg { return ActivateMsg[T]{e} }

// event returns the table's event for entry e. With a cell cursor, the
// event's column is the cursor's column.
func (m *Model[T]) event(e entry) Event[T] {
	ev := Event[T]{ID: m.sh.ID, Index: -1, Column: -1, Group: e.group}
	if e.row >= 0 {
		ev.Key, ev.Row, ev.Index = m.keyOf(e.row), m.data[e.row], e.row
		if m.cursor == CursorCell {
			ev.Column = m.col
		}
	}
	return ev
}

// emit runs fn with the table's event for e. Without fn, it sends msg of the
// event.
func (m *Model[T]) emit(e collection.Event, fn func(Event[T]) tea.Cmd, msg func(Event[T]) tea.Msg) tea.Cmd {
	en, ok := m.entryOf(e.Source, e.Index)
	if !ok {
		return nil
	}
	ev := m.event(en)
	if fn != nil {
		return fn(ev)
	}
	return func() tea.Msg { return msg(ev) }
}

// moved runs OnMove for the row under the cursor. It's for moves the
// collection doesn't report itself, for example a cell cursor moving along
// its row.
func (m *Model[T]) moved() tea.Cmd {
	r, ok := m.rows.Cursor()
	if !ok {
		return nil
	}
	return m.emit(collection.Event{Index: r.Index, Source: r.Source}, m.onMove, moveMsg[T])
}

// selected runs OnSelect with the table's ID and without the keys of group
// headings.
func (m *Model[T]) selected(msg collection.SelectMsg) tea.Cmd {
	out := SelectMsg{ID: m.sh.ID, Keys: rowKeys(msg.Keys)}
	if m.onSelect != nil {
		return m.onSelect(out)
	}
	return func() tea.Msg { return out }
}
