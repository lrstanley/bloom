// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"image"
	"maps"
	"strconv"
	"time"

	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/internal/typeahead"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// SelectionMode is how many items of a collection can be selected.
type SelectionMode uint8

const (
	// SelectNone selects nothing: the cursor moves, and items are activated.
	SelectNone SelectionMode = iota
	// SelectSingle selects one item: the item activated, or the item under
	// the cursor when space is pressed.
	SelectSingle
	// SelectMultiple marks any number of items. Space marks the item under
	// the cursor, and a click marks the item clicked. Shift with a move or a
	// click marks every item from where marking started.
	SelectMultiple
)

var selectionModeNames = [...]string{"none", "single", "multiple"}

// String returns the mode's name, such as "multiple".
func (m SelectionMode) String() string {
	if int(m) < len(selectionModeNames) {
		return selectionModeNames[m]
	}
	return "selection(" + strconv.Itoa(int(m)) + ")"
}

// Model is a collection: the items of a [Source], with a cursor over them, a
// selection, a filter, and, for a tree, which branches are expanded. It lays
// out only the rows in sight. Make one with [New].
type Model struct {
	view

	id, listID bloom.ID
	src        Source

	mode      SelectionMode
	render    func(r Row) bloom.Child
	arrowFn   func(r Row) bloom.Child
	underFn   func(r Row) bloom.Child
	inertFn   func(r Row) bloom.Child
	lineFn    func(rows []Row, width int) bloom.Child
	lineRows  []Row // scratch for lineFn
	pointer   spot  // where the pointer is over the lines of lineFn
	styles    styled.Styles[Styles]
	keys      key.Keys[KeyMap]
	matcher   Matcher
	match     MatchFunc // the query, compiled by matcher; nil without a query
	query     string
	empty     string
	keepOrder bool

	wrap, free, typeahead, skipDisabled, doubleClick, noScrollbar, drag, movable, cascade, sticky bool
	wheelStep                                                                                     int // rows per step of the wheel; 0 uses the Root's setting

	focus   *bloom.Focus
	focused bool
	extra   []key.Handler

	// cur is the row under the cursor, or -1. curKey is the key of the item
	// there, which the cursor follows when the items are replaced.
	cur    int
	curKey string
	hover  int // the row under the pointer, or -1
	glide  glide
	now    func() time.Time
	laid   laid

	// grid is how the items are in columns, and cols is how many columns the
	// frame on screen has, as of the last sync. goal is the column that up and
	// down keep to, though a line on the way is shorter, or -1 for the cursor's
	// own.
	grid Grid
	cols int
	goal int
	// frame returns the frame on screen. It is nil before the first layout.
	frame func() *bloom.Frame

	// seen is where the frame on screen showed the rows, as of the last
	// sync. It counts lines, which are rows but in a [Grid].
	//
	// off is the first row to scroll from while loose or pinned is set. It is a
	// row in a grid too, for the same items to stay in sight as the number of
	// columns changes.
	// loose is set while the rows are scrolled independently of the cursor:
	// by the wheel or scrollbar of a free collection, by a drag moving items,
	// or by a right press on a row that's cut off or kept at the top. pinned is
	// set once a filter, the scrollbar, RevealFrom or a change of [Grid] has placed
	// the rows, until the cursor next moves. The cursor is kept in sight while
	// pinned, which can scroll the rows from off once they're laid out. drawn is
	// set from then on, and unset as they're placed or the [Grid] changes.
	seen             bloom.ListView
	off              int
	loose, pinned    bool
	drawn            bool
	tail             tail
	held             dragState // a drag of the rows
	selected         map[string]struct{}
	marksIn          map[string]int      // how many items are marked inside each branch that has any
	anchor           string              // where a range of marks starts
	anchorAt         int                 // the row anchor was last found on
	base             map[string]struct{} // the marks there were before the range; nil without a range
	telling          bool                // whether OnSelect is running
	expanded         map[string]bool
	typed            typeahead.Buffer
	onMove, onActive func(Event) tea.Cmd
	onExpand         func(ExpandMsg) tea.Cmd
	onSelect         func(SelectMsg) tea.Cmd
	onDrop           func(DropMsg) tea.Cmd
}

// New returns a collection of src. It starts focused, with the cursor on the
// first item, nothing selected, and nothing expanded.
func New(src Source) *Model {
	id := bloom.NewID("collection")
	m := &Model{
		id: id, listID: id.Sub("rows"), matcher: Fuzzy, empty: "nothing here", focused: true,
		headings: true, drag: true, cascade: true, now: time.Now,
		keys: key.NewKeys(DefaultKeyMap()), cur: -1, hover: -1, goal: -1,
		selected: map[string]struct{}{}, marksIn: map[string]int{}, expanded: map[string]bool{},
	}
	m.styles = styled.New(DefaultStyles)
	return m.SetSource(src)
}

// ID returns the collection's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the collection's ID, in place of the one [New] made. Use it to
// give the collection an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.id, m.listID = id, id.Sub("rows")
	return m
}

// ListID returns the ID of the [bloom.List] that holds the rows, for use
// with [bloom.Frame.List].
func (m *Model) ListID() bloom.ID { return m.listID }

// SetSource replaces the items. The cursor, the selection and the expanded
// branches stay with their keys. If the item under the cursor is gone, the
// cursor stays at the same row, on the item now there. Selected items that
// are gone are no longer selected. To stay at the newest row as rows are added,
// use [Model.Follow].
func (m *Model) SetSource(src Source) *Model { return m.SetSourceExpanded(src) }

// SetSourceExpanded does what [Model.SetSource] does, and expands the branches with
// keys ks too. In two steps, the cursor would leave an item that is now inside a
// branch that's new.
func (m *Model) SetSourceExpanded(src Source, ks ...string) *Model {
	was := m.beforeRows()
	m.src = src
	for _, k := range ks {
		if k != "" {
			m.expanded[k] = true
		}
	}
	m.prune()
	m.rebuild()
	m.afterRows(was)
	m.settle()
	return m
}

// Source returns the items.
func (m *Model) Source() Source { return m.src }

// Selection sets how many items can be selected. Changing it clears the
// selection.
func (m *Model) Selection(mode SelectionMode) *Model {
	if mode != m.mode {
		m.mode = mode
		clear(m.selected)
		clear(m.marksIn)
		m.anchor, m.base = "", nil
	}
	return m
}

// Render sets fn to draw each row's content, which goes to the right of the
// cursor's lead, the selection's check and a tree's indent. Without it, a
// row shows the item's text, with the letters a filter matched in [RowText]
// Match, and the reason if the item is disabled.
func (m *Model) Render(fn func(r Row) bloom.Child) *Model { m.render = fn; return m }

// RenderUnder sets fn to draw something under a row, for example the details
// of a row that has been opened. It takes the height it asks for. Return nil
// to draw nothing under a row.
//
// What fn draws isn't part of the row. The row's fill isn't drawn behind it,
// and a click on it only moves the cursor to the row, without activating or
// marking the item. While the cursor is on the row, both are kept in sight
// as far as they fit.
func (m *Model) RenderUnder(fn func(r Row) bloom.Child) *Model { m.underFn = fn; return m }

// RenderArrow sets fn to draw the arrow of a tree's branch, in place of
// [Styles] Expanded and Collapsed. For example, it can draw a spinner while
// the branch's children are read. When fn returns nil, the usual arrow is
// drawn. A click on what fn draws still expands or collapses the branch. It
// gets the same width as the usual arrows.
func (m *Model) RenderArrow(fn func(r Row) bloom.Child) *Model { m.arrowFn = fn; return m }

// RenderInert sets fn to draw the inert rows, which are headings and
// separators (see [Item.Inert]), in place of the collection's own. What fn draws
// covers the whole row, with no space left for the cursor's lead or [Styles]
// Pad, and is as tall as it asks to be. When fn returns nil, the row is drawn as
// usual.
func (m *Model) RenderInert(fn func(r Row) bloom.Child) *Model { m.inertFn = fn; return m }

// Styles sets how the collection looks, in place of [DefaultStyles]. The
// styles stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the collection's styles, in place of
// [DefaultStyles]. It is called each time the collection is drawn, with the
// theme and the layer it's drawn on (see [bloom.Context.Theme]). If the
// styles are slow to build, fn should keep them until what they're built
// from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the collection handles.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind has the collection look its keys up in lk by their IDs. Use it to
// apply the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// Keys adds the program's own bindings to the collection's node, after the
// collection's own. An example is a key that deletes the item under the
// cursor. The bindings work while the collection has focus, and help lists
// them with the collection's own.
func (m *Model) Keys(hs ...key.Handler) *Model { m.extra = append(m.extra, hs...); return m }

// Wrap sets whether moving one row past either end goes around to the other
// end.
func (m *Model) Wrap(on bool) *Model { m.wrap = on; return m }

// Free sets whether the wheel and the scrollbar scroll the rows without
// moving the cursor. The cursor then stays where it is until it next moves.
// By default, they take the cursor along.
func (m *Model) Free(on bool) *Model { m.free = on; return m }

// Sticky sets whether the heading of the group at the top of the rows stays
// there while its rows scroll. The next group pushes it off. A heading is an
// inert row with text (see [Item.Inert]), and its group goes up to the next
// inert row. In a tree, the branch that the top row is in stays too, below the
// branches that one is in. It's off by default.
//
// A click on a heading at the top does what it does in its usual place, for
// example collapse the branch. The cursor is never left beneath the headings.
// They take up to half of the rows in sight, and any further ones, from the
// innermost, are left out.
//
// [Row] Stuck tells [Model.Render], [Model.RenderInert] and [Model.RenderUnder]
// that a row is drawn at the top. For example, what's under a branch can be
// left out there.
func (m *Model) Sticky(on bool) *Model { m.sticky = on; return m }

// Typeahead sets whether typing a letter that no key is bound to moves the
// cursor to an item by its text. The cursor goes to the next item whose text
// starts with the letters typed in quick succession, less than a second
// apart, ignoring case. Typing one letter repeatedly steps through the items
// that start with it.
//
// The default keys bind j and k. To use those letters for typing ahead, take
// them off their bindings with [key.Binding.WithKeys].
func (m *Model) Typeahead(on bool) *Model { m.typeahead = on; return m }

// SkipDisabled sets whether the cursor passes over disabled items, as it
// does inert rows. By default it can rest on them, so that their reasons can
// be read.
func (m *Model) SkipDisabled(on bool) *Model {
	m.skipDisabled = on
	if m.cur >= 0 && m.cur < m.count() && m.skip(m.cur) {
		m.place(m.cur, 1)
	}
	return m
}

// ActivateOnDoubleClick sets whether activating an item with the mouse takes
// a double click. A single click then only moves the cursor, and in a single
// selection it also selects the item. Use it where moving the cursor does
// something of its own, for example showing a preview, that a click should
// show before the user commits to the item.
//
// In a multiple selection it changes nothing: a click marks an item, and a
// double click activates it.
func (m *Model) ActivateOnDoubleClick(on bool) *Model { m.doubleClick = on; return m }

// Drag sets whether dragging across the rows takes the cursor along, row by
// row. Past the top or the bottom, the rows scroll one at a time as the
// pointer moves. In a multiple selection, the drag marks every row from the
// one it started on, as shift and a click do. It's on by default.
func (m *Model) Drag(on bool) *Model {
	m.drag = on
	if !on {
		m.held = dragState{} // a drag in progress gets no event when it ends
	}
	return m
}

// WheelStep sets how many rows a step of the mouse wheel goes. The cursor
// moves that many rows, or in a [Model.Free] collection, the rows scroll by
// that many. Zero or less, the default, uses the Root's
// [bloom.WithWheelStep], which is 3 unless set. In a [Model.Grid], it counts
// lines, and the default is 1.
func (m *Model) WheelStep(rows int) *Model { m.wheelStep = max(rows, 0); return m }

// HideScrollbar sets whether the scrollbar is left out of the collection's
// layout. Use it to place [Model.Scrollbar] elsewhere, for example on the
// edge of a box around the collection.
func (m *Model) HideScrollbar(hide bool) *Model { m.noScrollbar = hide; return m }

// Empty sets what shows when there are no rows, or none match the filter.
func (m *Model) Empty(text string) *Model { m.empty = text; return m }

// OnMove sets fn to run when the cursor moves onto another item. Without
// it, the collection sends a [MoveMsg].
func (m *Model) OnMove(fn func(e Event) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when an item is activated, by enter or a click.
// Without it, the collection sends an [ActivateMsg]. Activating a branch of
// a tree doesn't run fn, and expands or collapses the branch instead.
func (m *Model) OnActivate(fn func(e Event) tea.Cmd) *Model { m.onActive = fn; return m }

// OnExpand sets fn to run when a branch is expanded or collapsed. Without
// it, the collection sends an [ExpandMsg].
func (m *Model) OnExpand(fn func(msg ExpandMsg) tea.Cmd) *Model { m.onExpand = fn; return m }

// OnSelect sets fn to run when the selection changes. Without it, the
// collection sends a [SelectMsg].
func (m *Model) OnSelect(fn func(msg SelectMsg) tea.Cmd) *Model { m.onSelect = fn; return m }

// FocusFrom has the collection take its focus from f, the model's focus. The
// collection is focused while f has its ID. This also makes its node
// focusable, so [bloom.Root] routes keys to it only while it's focused, and
// a click focuses it if the Root has [bloom.WithFocus]. Use FocusFrom once
// anything else on screen can take the focus.
//
// Without it, the collection keeps its own focus, which only [Model.Focus]
// and [Model.Blur] change. It is then drawn focused only while the focus
// reaches it as well. That means the nearest node around it that can take
// the focus has it, or there is no such node (see [bloom.Context.Focus]).
// The rows of a list, for example, are drawn focused as part of the list.
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the collection.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the collection.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the collection has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Len returns how many rows are shown, including inert rows. A filter and
// collapsed branches leave fewer of them.
func (m *Model) Len() int { return m.count() }

// Row returns row j of the rows shown, for j from 0 to [Model.Len]-1.
func (m *Model) Row(j int) Row {
	r := m.rowAt(j)
	it := r.src.Item(r.i)
	return m.describe(j, &r, it)
}

// describe returns the [Row] for row j, given its row r and item it, with
// states such as Cursor and Selected set.
func (m *Model) describe(j int, r *row, it Item) Row {
	k := it.key()
	out := Row{
		Item: it, Key: k, Index: r.i, Source: r.src, At: j, Depth: r.depth,
		Branch: r.has(rowBranch), Expanded: r.has(rowExpanded),
		Cursor: j == m.cur, Hovered: j == m.hover, Focused: m.Focused(),
		Matches:  m.pos[r.pos : r.pos+r.npos : r.pos+r.npos],
		Ancestor: r.has(rowAncestor),
		lines:    r.lines,
	}
	if m.mode != SelectNone {
		_, out.Selected = m.selected[k]
		out.Inside = m.marksIn[k]
		out.Partial = m.cascading() && !out.Selected && out.Inside > 0
	}
	return out
}

// Cursor returns the row under the cursor, and whether there is one.
func (m *Model) Cursor() (Row, bool) {
	if m.cur < 0 || m.cur >= m.count() {
		return Row{}, false
	}
	return m.Row(m.cur), true
}

// Hovered returns the row that the pointer is over, and whether there is one.
func (m *Model) Hovered() (Row, bool) {
	if f := m.onScreen(); f != nil && m.pointer.on {
		m.follow(f, m.columnsIn(f))
	}
	if m.hover < 0 || m.hover >= m.count() {
		return Row{}, false
	}
	return m.Row(m.hover), true
}

// CursorRect returns where the cursor's row is on screen, as f, the frame on
// screen, shows it. Use it to place something beside the row, such as a menu:
//
//	m.menu.KeyRect(m.files.CursorRect)
//
// It returns false if the row isn't in f, for example because the rows of a
// [Model.Free] collection were scrolled away from it.
func (m *Model) CursorRect(f *bloom.Frame) (image.Rectangle, bool) {
	if f == nil || m.cur < 0 {
		return image.Rectangle{}, false
	}
	return m.rowRect(f, m.cur)
}

// SetCursor moves the cursor to the item with key k, and reports whether
// that item is shown. If it isn't, the cursor stays. It doesn't run OnMove.
func (m *Model) SetCursor(k string) bool {
	j := m.find(k)
	if j < 0 {
		return false
	}
	m.cur, m.curKey, m.loose, m.pinned, m.goal = j, k, false, m.follows() && !m.drawn, -1
	m.cursorMoved()
	return true
}

// Expanded reports whether the branch with key k shows its children.
func (m *Model) Expanded(k string) bool { return m.expanded[k] }

// SetExpanded expands or collapses the branch with key k. If the cursor is
// inside a branch being collapsed, it moves onto the branch. It doesn't run
// OnExpand.
func (m *Model) SetExpanded(k string, expanded bool) *Model {
	if expanded != m.expanded[k] {
		m.setExpanded(k, m.find(k), expanded)
	}
	return m
}

// SetExpandedKeys expands or collapses all the branches with keys ks. It
// works out the rows shown once for all of them, where [Model.SetExpanded]
// would do so for each one. If the cursor is inside a branch being
// collapsed, it stays at the same row, on the item now there. It doesn't run
// OnExpand.
func (m *Model) SetExpandedKeys(expanded bool, ks ...string) *Model {
	changed := false
	for _, k := range ks {
		switch {
		case k == "" || expanded == m.expanded[k]:
		case expanded:
			m.expanded[k], changed = true, true
		default:
			delete(m.expanded, k)
			changed = true
		}
	}
	if changed {
		m.rebuild()
		m.unfolded()
	}
	return m
}

// Filter shows only the items that match query, as the [Matcher] decides. A
// new query moves the cursor to the first match, or to the first row when
// it's empty. A collection that is following new rows (see [Model.Follow]) goes
// to the newest match instead.
//
// The best matches go first, unless [Model.KeepOrder] is set. A tree always
// keeps its order. It also shows the ancestors of each match, and all the
// children of a branch that matches and is expanded.
//
// A heading stays above the items that match under it, and they are sorted
// best first within that group. [Model.FilterHeadings] turns that off. Other
// inert rows show only without a query.
func (m *Model) Filter(query string) *Model {
	if query != m.query {
		m.filter(query)
	}
	return m
}

// filter shows only the items matching query, with the cursor on the first
// match.
func (m *Model) filter(query string) {
	following, paused := m.willFollow(), !m.follows()
	m.query = query
	m.match = nil
	m.jump()
	if query != "" {
		m.match = m.matcher(query)
	}
	m.build(m.src, m.match, m.expanded, !m.keepOrder)
	m.cur = -1
	if !m.direct && m.query != "" {
		// In a tree, go to the first match rather than its ancestors.
		for j := range m.rows {
			if m.rows[j].has(rowMatched) && !m.skip(j) {
				m.cur = j
				break
			}
		}
	}
	if m.cur < 0 {
		m.home()
	}
	m.keepCurKey()
	m.seen.First, m.off, m.loose, m.pinned, m.drawn = 0, 0, false, true, false
	m.refollow(following, paused)
}

// Query returns the filter's query.
func (m *Model) Query() string { return m.query }

// Matches returns how many items the filter's query matched, or 0 without a
// query. In a tree, it doesn't count the ancestors shown above the matches.
func (m *Model) Matches() int { return m.matched }

// Matcher sets how a filter matches items. Use [Fuzzy], the default,
// [Contains], or a matcher of the program's own.
func (m *Model) Matcher(fn Matcher) *Model {
	m.matcher = fn
	if m.query != "" {
		m.filter(m.query)
	}
	return m
}

// KeepOrder sets whether the items a filter matches keep the order of the
// source. By default, the best matches go first.
func (m *Model) KeepOrder(on bool) *Model {
	if m.keepOrder != on {
		following, paused := m.willFollow(), !m.follows()
		m.keepOrder = on
		if m.query != "" {
			m.rebuild()
			m.refollow(following, paused)
		}
	}
	return m
}

// FilterHeadings sets whether a filter keeps headings, so that matches stay
// in their groups. A heading is an inert row with text. It stays above the
// items that match after it, up to the next inert row. It's on by default.
// When it's off, a filter shows no inert rows, and sorts the matches across
// the groups.
func (m *Model) FilterHeadings(on bool) *Model {
	if m.headings != on {
		m.headings = on
		if m.query != "" {
			m.rebuild()
		}
	}
	return m
}

// rebuild works out the rows again, and puts the cursor back on the item it
// was on.
func (m *Model) rebuild() {
	m.jump()
	m.build(m.src, m.match, m.expanded, !m.keepOrder)
	n := m.count()
	j := m.cur
	if j < 0 || j >= n || m.keyAt(j) != m.curKey {
		j = m.findNear(m.curKey, m.cur)
	}
	switch {
	case n == 0:
		m.cur = -1
	case j >= 0 && !m.skip(j):
		m.cur = j
	case j >= 0:
		m.place(j, 1) // it's still shown, but the cursor can't rest on it now
	case m.cur >= 0:
		m.place(min(m.cur, n-1), 1)
	default:
		m.home()
	}
	m.keepCurKey()
}

// keepCurKey stores the key of the item under the cursor.
func (m *Model) keepCurKey() {
	m.curKey = ""
	if m.cur >= 0 && m.cur < m.count() {
		m.curKey = m.keyAt(m.cur)
	}
}

// keyAt is the key of row j.
func (m *Model) keyAt(j int) string {
	var it Item
	if m.direct {
		it = m.src.Item(j)
	} else {
		r := &m.rows[j]
		it = r.src.Item(r.i)
	}
	return it.key()
}

// find returns the row of the item with key k, or -1.
func (m *Model) find(k string) int { return m.findNear(k, 0) }

// findNear is find, but looks at the rows nearest to row near first. An item
// that has moved is most often not far from where it was.
func (m *Model) findNear(k string, near int) int {
	if k == "" {
		return -1
	}
	return m.search(near, func(other string) bool { return other == k })
}

// search returns the row nearest to row near whose key want reports true for, or
// -1. It's quick for a row that is near, however many there are.
func (m *Model) search(near int, want func(k string) bool) int {
	n := m.count()
	near = min(max(near, 0), n-1)
	for d := range n {
		if j := near - d; j >= 0 && want(m.keyAt(j)) {
			return j
		}
		if j := near + d; j < n && want(m.keyAt(j)) {
			return j
		}
	}
	return -1
}

// prune removes items that are no longer in the source from the selection,
// the expanded branches and the range of marks.
func (m *Model) prune() {
	if m.src == nil {
		clear(m.selected)
		clear(m.expanded)
		m.anchor, m.base = "", nil
		return
	}
	// gone starts as every key to look for: the selected, the expanded and
	// the anchor. The walk removes each key it finds, and stops once none
	// are left. Any keys still in gone after it aren't in the source.
	gone := maps.Clone(m.selected)
	for k := range m.expanded {
		gone[k] = struct{}{}
	}
	if m.anchor != "" {
		gone[m.anchor] = struct{}{}
	}
	if len(gone) > 0 {
		walkKeys(m.src, func(k string) bool {
			delete(gone, k)
			return len(gone) > 0
		})
	}
	for k := range gone {
		delete(m.selected, k)
		delete(m.expanded, k)
		if k == m.anchor {
			m.anchor, m.base = "", nil
		}
	}
	// base holds marks that are part of the selection, so an item that's
	// gone from the selection is gone from base too.
	maps.DeleteFunc(m.base, func(k string, _ struct{}) bool {
		_, ok := m.selected[k]
		return !ok
	})
}

// walkKeys calls fn with the key of every item of src and their children,
// depth first. It stops when fn returns false, and returns false if it
// stopped.
func walkKeys(src Source, fn func(k string) bool) bool {
	for i := range src.Len() {
		it := src.Item(i)
		if !fn(it.key()) {
			return false
		}
		if it.Children != nil && !walkKeys(it.Children, fn) {
			return false
		}
	}
	return true
}

// Event identifies an item of a collection that something happened to.
type Event struct {
	// ID is the collection's ID.
	ID bloom.ID
	// Key is the item's key, and Item the item.
	Key  string
	Item Item
	// Index is the item's position in Source. Source is the collection's
	// source, or for a child in a tree, its parent's Children.
	Index  int
	Source Source
}

// MoveMsg is sent when the cursor moves onto another item, unless
// [Model.OnMove] is set.
type MoveMsg struct{ Event }

// ActivateMsg is sent when an item is activated, unless [Model.OnActivate]
// is set.
type ActivateMsg struct{ Event }

// ExpandMsg is sent when a branch of a tree is expanded or collapsed, unless
// [Model.OnExpand] is set. A branch whose children aren't known yet
// ([Item.Branch]) sends it too when expanded. The program should then read
// the children and give them with [Model.SetSource].
type ExpandMsg struct {
	Event

	Expanded bool
}

// SelectMsg is sent when the selection changes, unless [Model.OnSelect] is
// set.
type SelectMsg struct {
	ID bloom.ID
	// Keys are the selected items' keys, in the order of the source.
	Keys []string
}

// eventAt returns an event for the item of row j.
func (m *Model) eventAt(j int) Event {
	r := m.rowAt(j)
	it := r.src.Item(r.i)
	return Event{ID: m.id, Key: it.key(), Item: it, Index: r.i, Source: r.src}
}

func send(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

func (m *Model) moved() tea.Cmd {
	if m.cur < 0 {
		return nil
	}
	e := m.eventAt(m.cur)
	if m.onMove != nil {
		return m.onMove(e)
	}
	return send(MoveMsg{e})
}

// skip reports whether the cursor passes over row j.
func (m *Model) skip(j int) bool {
	r := m.rowAt(j)
	return r.has(rowInert) || (m.skipDisabled && r.has(rowDisabled))
}

// nearest returns the row nearest to j that the cursor can rest on. It looks
// from j toward dir first, and then the other way. A dir of 0 means down.
func (m *Model) nearest(j, dir int) (int, bool) {
	if dir == 0 {
		dir = 1
	}
	for _, d := range [2]int{dir, -dir} {
		if i, ok := m.nearestFrom(j, d); ok {
			return i, true
		}
	}
	return 0, false
}

// place puts the cursor on row j, or on the nearest row it can rest on,
// looking toward dir first. It reports whether the cursor moved onto another
// item.
func (m *Model) place(j, dir int) bool {
	n := m.count()
	if n == 0 {
		m.cur = -1
		return false
	}
	to, ok := m.nearest(min(max(j, 0), n-1), dir)
	if !ok {
		m.cur = -1
		return false
	}
	// Rows that were just put in place scroll from there.
	m.loose, m.pinned = false, m.follows() && !m.drawn
	if to == m.cur {
		return false
	}
	m.cur, m.goal = to, -1
	m.keepCurKey()
	return true
}

// MoveTo moves the cursor to row j. If the cursor can't rest there, it goes
// to the nearest row where it can, looking toward dir first: 1 for down, or
// -1 for up. It returns the command for what the move sends, and for the
// frames of [Styles.Glide].
func (m *Model) MoveTo(j, dir int) tea.Cmd {
	from := m.cur
	if !m.place(j, dir) {
		return nil
	}
	m.cursorMoved()
	// Start the glide first, because OnMove can change the rows.
	frames := m.startGlide(from)
	if frames == nil {
		return m.moved()
	}
	return tea.Batch(m.moved(), frames)
}

// Step moves the cursor n rows down, or up when n is negative. It passes
// over rows the cursor can't rest on.
func (m *Model) Step(n int) tea.Cmd {
	c := m.count()
	if c == 0 || n == 0 {
		return nil
	}
	m.goal = -1 // up and down keep to the column it goes to
	dir := 1
	if n < 0 {
		dir = -1
	}
	to := m.cur + n
	if m.cur < 0 {
		to = 0
		if n < 0 {
			to = c - 1
		}
	}
	if n == 1 || n == -1 {
		// A step of one row goes to the next row the cursor can rest on.
		// Past an end, it goes around to the other end if wrap is set, and
		// otherwise the cursor stays.
		j, ok := m.nearestFrom(to, dir)
		if !ok && m.wrap {
			from := 0
			if dir < 0 {
				from = c - 1
			}
			j, ok = m.nearestFrom(from, dir)
		}
		if !ok {
			return nil
		}
		return m.MoveTo(j, dir)
	}
	return m.MoveTo(to, dir)
}

// nearestFrom returns the first row from j toward dir that the cursor can
// rest on.
func (m *Model) nearestFrom(j, dir int) (int, bool) {
	for i := j; i >= 0 && i < m.count(); i += dir {
		if !m.skip(i) {
			return i, true
		}
	}
	return 0, false
}

// Home moves the cursor to the first row.
func (m *Model) Home() tea.Cmd { return m.MoveTo(0, 1) }

// End moves the cursor to the last row.
func (m *Model) End() tea.Cmd { return m.MoveTo(m.count()-1, -1) }

func (m *Model) home() { m.place(0, 1) }

// Page returns how many rows a page key moves. It is one less than the rows
// in sight, so that the last row stays in sight. Rows beneath the headings of
// [Model.Sticky] don't count. Before the rows are first drawn, it is 10. In a
// [Model.Grid], it counts lines.
func (m *Model) Page() int {
	if v, _ := m.listView(); v.Visible > 0 {
		return max(v.Visible-v.Covered-1, 1)
	}
	return 10
}

// Reveal scrolls the rows back to the cursor. Use it after the wheel or the
// scrollbar of a [Model.Free] collection has scrolled away from the cursor.
func (m *Model) Reveal() { m.loose = false }

// RevealFrom scrolls the rows back to the cursor, as [Model.Reveal] does, with row j at
// the top, such as the heading that the cursor's row is under. If the cursor isn't in
// sight then, the rows scroll on until it is.
func (m *Model) RevealFrom(j int) {
	m.off, m.pinned, m.drawn, m.loose = max(j, 0), true, false, false
	m.tail.on, m.tail.first = false, m.off
}

// LineOf returns the line that row j is on, with as many columns as f, the frame on
// screen, has (see [Model.Grid]). Without a grid, that's j. Compare it with what
// [Model.Scrolled] returns.
func (m *Model) LineOf(j int, f *bloom.Frame) int {
	m.sync(f)
	return m.lineOf(j, m.columnsNow())
}

// Scrolled reports where the rows are scrolled to, as f, the frame on
// screen, shows them: the first row shown, how many are shown, and how many
// there are. Use it for a scrollbar of the program's own, or a count such as
// "12-20 of 300". It returns false before the rows are first drawn. In a
// [Model.Grid], it counts lines.
func (m *Model) Scrolled(f *bloom.Frame) (bloom.ListView, bool) {
	m.sync(f)
	return m.listView()
}

// ScrollTo scrolls the rows so that row first is at the top, as dragging the
// scrollbar does. f is the frame on screen. The cursor comes along to stay
// in sight, unless the collection is [Model.Free]. In a [Model.Grid], first is a
// line.
func (m *Model) ScrollTo(first int, f *bloom.Frame) tea.Cmd {
	m.sync(f)
	return m.scrollTo(first)
}

// listView returns where the frame on screen shows the rows, and false
// before they're first drawn.
func (m *Model) listView() (bloom.ListView, bool) {
	return m.seen, m.seen.Count > 0
}

// sync stores where f shows the rows.
func (m *Model) sync(f *bloom.Frame) {
	if f == nil {
		return
	}
	m.track(f)
	if v, ok := f.List(m.listID); ok {
		m.seen = v
		if cols := m.columnsIn(f); cols != m.cols {
			m.cols, m.goal = cols, -1 // the cursor is in another column now
		}
		// The rows can be scrolled further than they can go now, for example
		// because the collection grew taller. Limit off to the furthest they
		// can go, once f shows them as they are.
		if m.drawn {
			m.off = min(m.off, m.firstOf(max(v.Count-v.Visible, 0), m.cols))
		}
	}
}

// offset returns the first line to scroll from. This is where the rows were
// scrolled to, or where the frame on screen shows them, so that a cursor
// move scrolls as little as it can.
func (m *Model) offset() int {
	if m.loose || m.pinned && !m.drawn {
		return m.lineOf(m.off, m.columnsNow())
	}
	v, _ := m.listView()
	return v.First
}

// wheel handles the mouse wheel, with step lines for each step of it. It
// scrolls the rows of a free collection, and otherwise moves the cursor.
// When it can go no further, it passes the event on to what the collection
// is in.
func (m *Model) wheel(dy, step int) tea.Cmd {
	if m.free {
		if m.scroll(m.offset() + dy*step) {
			return nil
		}
		return passCmd
	}
	was := m.cur
	if cmd := m.StepLines(dy * step); cmd != nil || m.cur != was {
		return cmd
	}
	return passCmd // at an end, so what the collection is in scrolls instead
}

// scroll scrolls the rows so that line top is first, without moving the
// cursor. It reports whether they moved.
func (m *Model) scroll(top int) bool {
	was := m.offset()
	v, _ := m.listView()
	cols := m.columnsNow()
	most := max(m.lineCount(cols)-v.Visible, 0)
	top = min(max(top, 0), most)
	m.off, m.loose = m.firstOf(top, cols), true
	m.scrolled(top, most)
	return top != was
}

// scrollTo scrolls to line top for the scrollbar. It takes the cursor along
// to the edge it scrolls toward, except in a free collection, where the
// cursor stays.
func (m *Model) scrollTo(top int) tea.Cmd {
	if m.free {
		m.scroll(top)
		return nil
	}
	v, ok := m.listView()
	cols := m.columnsNow()
	n := m.lineCount(cols)
	if !ok || n == 0 {
		return nil
	}
	top = min(max(top, 0), n-1)
	from := m.offset()
	if top == from {
		return nil
	}
	// The rows go where the scrollbar puts them, and the cursor must stay in
	// sight.
	//
	// Scrolling down, the rows from top to the cursor were already in sight,
	// so they still fit. The cursor stays unless it's above top, or beneath
	// the headings there.
	//
	// Scrolling up, which rows will fit isn't known until they're drawn.
	// Only top is sure to be in sight, so the cursor goes there. If top is
	// beneath headings, the rows scroll a little further, to show it below
	// them.
	//
	// At the newest row, the cursor goes there, to follow the next.
	line := max(m.lineOf(m.cur, cols), m.clearOf(top))
	if top < from {
		line = top
	}
	most := max(n-v.Visible, 0)
	var cmd tea.Cmd
	if m.tail.mode == FollowEnd && m.follows() && top >= most {
		cmd = m.MoveTo(m.newest(), -1)
	} else if line != m.lineOf(m.cur, cols) {
		cmd = m.toLine(line, cols, m.column(cols), 1)
	}
	m.RevealFrom(m.firstOf(top, cols))
	m.scrolled(top, most)
	return cmd
}

// clearOf returns the first line below the headings that stay at the top when
// the rows are scrolled to line top. It takes each to be as tall as a heading,
// because the others aren't known until they're drawn.
func (m *Model) clearOf(top int) int {
	if !m.sticky {
		return top
	}
	cols := m.columnsNow()
	lines := m.lineCount(cols)
	most := (m.seen.Visible + 1) / 2 // no more than half of the rows are covered
	for n := 0; n < most && top+n < lines; n++ {
		depth := 0
		from, _ := m.rowsOf(top+n, cols)
		for p := m.above(from); p >= 0; p = m.above(p) {
			depth++
		}
		if depth <= n {
			return top + n
		}
	}
	return min(top+most, lines-1)
}

// Activate activates the item under the cursor, unless it's disabled or
// inert. A branch expands or collapses instead. In a single selection, the
// item is also selected.
func (m *Model) Activate() tea.Cmd {
	if m.cur < 0 || m.cur >= m.count() {
		return nil
	}
	r := m.rowAt(m.cur)
	if r.has(rowDisabled) || r.has(rowInert) {
		return nil
	}
	if r.has(rowBranch) {
		return m.toggleExpand(m.cur)
	}
	// Make the event first, because selecting runs OnSelect, which can
	// change the rows.
	e := m.eventAt(m.cur)
	var cmds []tea.Cmd
	if m.mode == SelectSingle {
		cmds = append(cmds, m.choose(m.cur))
	}
	if m.onActive != nil {
		cmds = append(cmds, m.onActive(e))
	} else {
		cmds = append(cmds, send(ActivateMsg{e}))
	}
	return tea.Batch(cmds...)
}

// choose selects the item of row j and no other, for a single selection.
func (m *Model) choose(j int) tea.Cmd {
	k := m.keyAt(j)
	if _, ok := m.selected[k]; ok && len(m.selected) == 1 {
		return nil
	}
	clear(m.selected)
	m.selected[k] = struct{}{}
	return m.selectionChanged()
}

// setExpanded stores whether the branch with key k is expanded. j is its
// row, or -1 when it isn't shown. It reports whether the branch is shown
// expanded afterwards, because a filter keeps a branch open while there are
// matches under it. If the cursor is inside a branch being collapsed, it
// moves onto the branch.
func (m *Model) setExpanded(k string, j int, open bool) (shown bool) {
	inside := !open && j >= 0 && m.cur > j && m.inside(m.cur, j)
	if open {
		m.expanded[k] = true
	} else {
		delete(m.expanded, k)
	}
	m.rebuild() // rows up to j stay as they are
	m.unfolded()
	shown = j >= 0 && j < m.count() && m.rowAt(j).has(rowExpanded)
	if inside && !shown && !m.skip(j) {
		m.cur, m.curKey = j, k
	}
	return shown
}

// toggleExpand expands or collapses the branch on row j.
func (m *Model) toggleExpand(j int) tea.Cmd {
	return m.expand(j, !m.rowAt(j).has(rowExpanded))
}

// expand expands or collapses the branch on row j. If the cursor is inside a
// branch being collapsed, it moves onto the branch.
func (m *Model) expand(j int, open bool) tea.Cmd {
	r := m.rowAt(j)
	if !r.has(rowBranch) || r.has(rowExpanded) == open {
		return nil
	}
	e := m.eventAt(j)
	// A branch that a filter opened to show the matches under it stays open.
	if open == m.expanded[e.Key] || m.setExpanded(e.Key, j, open) != open {
		return nil
	}
	msg := ExpandMsg{Event: e, Expanded: open}
	if m.onExpand != nil {
		return m.onExpand(msg)
	}
	return send(msg)
}

// inside reports whether row j is a descendant of row p.
func (m *Model) inside(j, p int) bool {
	for j >= 0 {
		j = m.rowAt(j).parent
		if j == p {
			return true
		}
	}
	return false
}

// Expand expands the branch under the cursor. If the branch is already
// expanded, the cursor moves to the first of its children that it can rest
// on.
func (m *Model) Expand() tea.Cmd {
	if m.cur < 0 {
		return nil
	}
	r := m.rowAt(m.cur)
	switch {
	case !r.has(rowBranch):
		return nil
	case !r.has(rowExpanded):
		return m.expand(m.cur, true)
	}
	// Go to the first direct child the cursor can rest on. A child it can't
	// rest on may have rows of its own, which are passed over too.
	for j := m.cur + 1; j < m.count() && m.rowAt(j).depth > r.depth; j++ {
		if m.rowAt(j).parent == m.cur && !m.skip(j) {
			return m.MoveTo(j, 1)
		}
	}
	return nil
}

// Collapse collapses the branch under the cursor. If there's nothing to
// collapse there, the cursor moves to the item's parent.
func (m *Model) Collapse() tea.Cmd {
	if m.cur < 0 {
		return nil
	}
	r := m.rowAt(m.cur)
	// Only a branch that was expanded itself is collapsed. One that a filter
	// opened to show the matches under it stays open.
	if r.has(rowExpanded) && m.expanded[m.keyAt(m.cur)] {
		return m.expand(m.cur, false)
	}
	if r.parent >= 0 {
		return m.MoveTo(r.parent, -1)
	}
	return nil
}

// typeAhead adds s to what's been typed, and moves the cursor to the next
// item that starts with it. It reports whether it used s, which is always
// true.
func (m *Model) typeAhead(s string) (tea.Cmd, bool) {
	prefix, next := m.typed.Type(m.now(), s)
	from := m.cur
	if next {
		from++
	}
	j := typeahead.Find(m.count(), from, prefix, func(j int) (string, bool) {
		if m.skip(j) {
			return "", false
		}
		r := m.rowAt(j)
		return r.src.Item(r.i).Text, true
	})
	if j < 0 {
		return nil, true
	}
	return m.MoveTo(j, 1), true
}
