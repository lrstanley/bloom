// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// SelectionMode is how many items of a tree can be selected.
type SelectionMode = collection.SelectionMode

const (
	// SelectNone selects nothing: the cursor moves, and items are activated.
	SelectNone = collection.SelectNone
	// SelectSingle selects one item: the item activated, or the item under
	// the cursor when space is pressed.
	SelectSingle = collection.SelectSingle
	// SelectMultiple marks any number of items, at any depth. The tree shows
	// how many are marked, and how many are inside each collapsed branch.
	SelectMultiple = collection.SelectMultiple
)

// FollowMode is the end that new items are added at, for [Model.Follow].
type FollowMode = collection.FollowMode

const (
	// FollowNone doesn't follow new items.
	FollowNone = collection.FollowNone
	// FollowEnd follows items that are added after the last one, as in a log.
	FollowEnd = collection.FollowEnd
	// FollowStart follows items that are added before the first one, as in a feed
	// with the newest first.
	FollowStart = collection.FollowStart
)

// Model is a tree: the items of a [Source] and their children, with branches
// that expand and collapse, a cursor over the rows shown, a selection, and a
// filter typed into a line above them. It lays out only the rows in sight.
// Make one with [New].
type Model struct {
	// sh handles the filter, the focus and the frame around the rows. rows
	// is the same collection as sh.Rows, for short.
	sh   *shell.Model
	rows *collection.Model
	src  Source

	styles  styled.Styles[Styles]
	guides  Guides
	look    Look
	density Density
	boxed   bool
	drawn   Styles      // the styles of the last layout, which its rows are drawn with
	method  ansi.Method // how the terminal measures text, as of the last layout
	keys    key.Keys[KeyMap]
	render  func(r Row) bloom.Child

	// reads holds the branches whose children are being read, or couldn't be
	// read, by key. spin runs while any are being read.
	reads map[string]readState
	spin  anim.Ticker

	onMove, onActivate, onLoad func(Event) tea.Cmd
	onExpand                   func(ExpandMsg) tea.Cmd
	onSelect                   func(SelectMsg) tea.Cmd
	onDrop                     func(DropMsg) tea.Cmd
}

// New returns a tree of src. It starts focused, with the cursor on the first
// item, nothing expanded, nothing selected, and a filter that / opens.
func New(src Source) *Model {
	m := &Model{keys: key.NewKeys(DefaultKeyMap()), reads: map[string]readState{}}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.guides, m.look, m.density) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.drawn = m.st()
	// The tree places the rows' scrollbar itself, on the border of its frame
	// if it has one.
	m.rows = collection.New(nil).HideScrollbar(true).
		Render(m.content).
		RenderArrow(m.arrow).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.Rows }).
		OnMove(func(e collection.Event) tea.Cmd { return m.emit(e, m.onMove, moveMsg) }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.emit(e, m.onActivate, activateMsg) }).
		OnExpand(m.expanded).
		OnSelect(m.selected).
		OnDrop(m.dropped)
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.drawn.Filter }, m.matchSuffix)
	return m.SetID(bloom.NewID("tree")).SetSource(src)
}

// ID returns the tree's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.sh.ID }

// SetID sets the tree's ID, in place of the one [New] made. Use it to give
// the tree an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.sh.SetID(id)
	return m
}

// ListID returns the ID of the [bloom.List] that holds the rows, for use
// with [bloom.Frame.List].
func (m *Model) ListID() bloom.ID { return m.rows.ListID() }

// SetSource replaces the items. Call it when a branch's children have been
// read, or when all the items are read again. A branch that was loading is
// done loading if src has its children.
//
// The cursor, the selection and the expanded branches stay with their keys.
// If the item under the cursor is gone, the cursor stays at the same row, on
// the item now there. Selected items that are gone are no longer selected.
func (m *Model) SetSource(src Source) *Model {
	m.src = src
	m.settle()
	m.rows.SetSource(nodes{src})
	m.sh.Counted()
	return m
}

// Source returns the items.
func (m *Model) Source() Source { return m.src }

// Selection sets how many items can be selected. Changing it clears the
// selection.
func (m *Model) Selection(mode SelectionMode) *Model {
	m.sh.SetSelection(mode)
	return m
}

// Cascade sets whether marking a branch marks everything inside it, in a
// multiple selection. It's on by default. When it's off, each item is marked
// on its own.
//
// When it's on, taking a branch's mark off also takes the marks off
// everything inside it, and off the branches it's in. A branch is marked
// while everything inside it that can be marked is, and shows the Partial
// glyph of [Styles] Rows while only some of it is. If a branch is marked
// before its children are read, they are marked once they are read.
func (m *Model) Cascade(cascade bool) *Model {
	m.rows.Cascade(cascade)
	return m
}

// Title sets the tree's title. It goes on the top border of the [Styles]
// Frame if that has one, and otherwise on a line above the rows. The count
// of selected items goes beside it.
func (m *Model) Title(s string) *Model { m.sh.Title = s; return m }

// Render sets fn to draw each row's content, in place of the tree's own
// ([Model.Content]). The content goes to the right of the cursor's lead, the
// indent and guides, the arrow, and the selection's check. The tree still
// draws those and the row's fill. A row can be any number of lines tall, and
// only the rows in sight are drawn. A nil fn draws the tree's own content
// again.
func (m *Model) Render(fn func(r Row) bloom.Child) *Model { m.render = fn; return m }

// Guides sets how the indent shows which parent each row hangs from. The
// default is [Square] lines.
func (m *Model) Guides(g Guides) *Model { m.guides = g; return m.restyle() }

// Look sets how the tree marks the row under its cursor. The default is
// [Bar].
func (m *Model) Look(l Look) *Model { m.look = l; return m.restyle() }

// Density sets how much room the rows take. The default is [Compact].
func (m *Model) Density(d Density) *Model { m.density = d; return m.restyle() }

func (m *Model) restyle() *Model {
	m.styles.Reset()
	return m
}

// Boxed sets whether the tree is in a box. The box has the title and the
// count of selected items on its top border, and the scrollbar on its right
// border. Its border is brighter while the tree has the focus. The box also
// applies to styles set with [Model.Styles] and [Model.StylesFunc].
func (m *Model) Boxed(enabled bool) *Model {
	m.boxed = enabled
	m.styles.Refresh()
	return m
}

// Styles sets how the tree looks, in place of the styles of its
// [Model.Guides], [Model.Look] and [Model.Density]. The styles stay the same
// whatever the theme is.
func (m *Model) Styles(s Styles) *Model {
	m.styles.Set(s)
	return m
}

// StylesFunc sets fn to return the tree's styles, in place of those of its
// [Model.Guides], [Model.Look] and [Model.Density]. It is called each time
// the tree is drawn, with the theme and the layer it's drawn on (see
// [bloom.Context.Theme]). If the styles are slow to build, fn should keep
// them until what they're built from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

func (m *Model) st() Styles { return m.styles.Get() }

// KeyMap sets the tree's own keys, which are those of its filter and the one
// that reads a branch's children again.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys of the collection under the tree. They move
// through the rows, expand and collapse branches, and select, activate and
// move items.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.sh.RowKeyMap(km); return m }

// Rebind has the tree look its keys up in lk by their IDs. That covers its
// own keys, the rows' and the filter's. Use it to apply the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the tree's node, after the tree's
// own. An example is a key that deletes the item under the cursor. The
// bindings work while the tree has focus, and help lists them with the
// tree's own. While the filter is open, the letters they're bound to are
// typed into it instead.
func (m *Model) Keys(hs ...key.Handler) *Model { m.sh.Extra = append(m.sh.Extra, hs...); return m }

// Filterable sets whether / opens the filter. The filter is a line above the
// rows, and shows only the items whose text matches what's typed into it,
// with their ancestors. It's on by default. Turning it off clears the
// filter.
func (m *Model) Filterable(on bool) *Model { m.sh.SetFilterable(on); return m }

// Filter shows only the items whose text matches query, in the tree's order,
// with the matched letters highlighted. Their ancestors show too, expanded
// (see [collection.Model.Filter]). Clearing the filter puts back what was
// expanded. A branch whose children haven't been read matches only by its
// own text.
//
// The filter's line shows query, but isn't opened for typing.
func (m *Model) Filter(query string) *Model { m.sh.SetFilter(query); return m }

// Query returns the filter's query.
func (m *Model) Query() string { return m.rows.Query() }

// Matches returns how many items the filter matched, or 0 without a query.
// It doesn't count the ancestors shown above the matches.
func (m *Model) Matches() int { return m.rows.Matches() }

// Filtering reports whether the filter is open for typing.
func (m *Model) Filtering() bool { return m.sh.Filtering() }

// OpenFilter opens the filter for typing, as / does.
func (m *Model) OpenFilter() *Model { m.sh.OpenFilter(); return m }

// ApplyFilter closes the filter for typing and keeps what it shows, as enter
// does while typing. The keys then move through the rows again.
func (m *Model) ApplyFilter() *Model { m.sh.ApplyFilter(); return m }

// ClearFilter clears the filter and closes it, as esc does.
func (m *Model) ClearFilter() *Model { m.sh.ClearFilter(); return m }

// Matcher sets how the filter matches text. Use [collection.Fuzzy], the
// default, [collection.Contains], or a matcher of the program's own.
func (m *Model) Matcher(fn collection.Matcher) *Model {
	m.rows.Matcher(fn)
	m.sh.Counted()
	return m
}

// Wrap sets whether moving one row past either end goes around to the other
// end.
func (m *Model) Wrap(on bool) *Model { m.rows.Wrap(on); return m }

// Free sets whether the wheel and the scrollbar scroll the rows without
// moving the cursor. The cursor then stays where it is until it next moves.
// By default, they take the cursor along.
func (m *Model) Free(on bool) *Model { m.rows.Free(on); return m }

// Sticky sets whether the branches that the top row is in stay above it while
// what's inside them scrolls, each below the one it's in. What comes after a
// branch pushes it off. It's off by default.
//
// A click on a branch at the top does what it does in its usual place, which
// is to collapse it. The cursor is never left beneath the branches. They take
// no more than half of the rows in sight, and any further ones, from the
// innermost, are left out.
func (m *Model) Sticky(on bool) *Model { m.rows.Sticky(on); return m }

// Follow keeps the newest item in sight as [Model.SetSource] adds items, for as long
// as it's in sight, as tail -f does. mode says which end items are added at:
// [FollowEnd] or [FollowStart]. The default is [FollowNone]. Turning it on moves
// the cursor to the newest item.
//
// Scrolling away from the newest item stops it, and the items in sight then stay
// where they are, also when items are added or removed above them. Coming back to
// the newest item starts it again. A cursor on the newest item moves along to each
// new one, without running OnMove. On any other item, it stays there.
//
// With [FollowEnd], that is the last item shown, so it follows what is added at the
// end of the last branch while that's expanded. With [FollowStart], it follows what
// is added at the start of the first. Each item needs a key of its own
// that stays the same as items come and go. [Model.PauseFollow] pauses it.
//
// See [collection.Model.Follow] for more.
func (m *Model) Follow(mode FollowMode) *Model { m.rows.Follow(mode); return m }

// PauseFollow sets whether [Model.Follow] is paused, for while the program sorts
// the items by something else than their age, so that new ones land anywhere. Call
// it before giving the items in their new order.
func (m *Model) PauseFollow(paused bool) *Model { m.rows.PauseFollow(paused); return m }

// Following reports whether [Model.Follow] is keeping the newest item in sight.
func (m *Model) Following() bool { return m.rows.Following() }

// Added returns how many items were added since [Model.Follow] stopped following,
// such as for a label that says "12 new". It's 0 while it follows or is paused.
// Items inside a collapsed branch or hidden by a filter don't count.
func (m *Model) Added() int { return m.rows.Added() }

// Newest moves the cursor to the newest item and has [Model.Follow] follow from
// there.
func (m *Model) Newest() tea.Cmd { return m.rows.Newest() }

// Drag sets whether dragging across the rows takes the cursor along. In a
// multiple selection, it also marks the rows dragged over. It's on by
// default. It has no effect while items can be moved, because a drag then
// moves items (see [Model.Movable]).
func (m *Model) Drag(on bool) *Model { m.rows.Drag(on); return m }

// Movable sets whether items can be moved, by a drag or with alt and an
// arrow. Each move sends a [DropMsg] that says where the items go. The
// program moves them in its source, and gives it back with
// [Model.SetSource].
//
// Items dropped on a branch's arrow, or anywhere right of it, go into the
// branch, before its other children. Dropped elsewhere on a row, or on a
// disabled branch, they go before that row's item. In a multiple selection,
// dragging a marked item moves every marked item, and a marked branch moves
// with what's inside it. See [collection.Model.Movable] for the rest.
func (m *Model) Movable(on bool) *Model { m.rows.Movable(on); return m }

// SkipDisabled sets whether the cursor passes over disabled items. By
// default it can rest on them, so that their reasons can be read.
func (m *Model) SkipDisabled(on bool) *Model { m.rows.SkipDisabled(on); return m }

// ActivateOnDoubleClick sets whether activating an item with the mouse takes
// a double click. A single click then only moves the cursor, and in a single
// selection it also selects the item. In a multiple selection it changes
// nothing: a click marks an item, and a double click activates it.
func (m *Model) ActivateOnDoubleClick(on bool) *Model { m.rows.ActivateOnDoubleClick(on); return m }

// WheelStep sets how many rows a step of the mouse wheel goes. Zero or
// less, the default, uses the Root's [bloom.WithWheelStep].
func (m *Model) WheelStep(rows int) *Model { m.rows.WheelStep(rows); return m }

// HideScrollbar sets whether the scrollbar is left out of the tree's layout.
// Use it to place [Model.Scrollbar] somewhere else. By default, the
// scrollbar is on the right border of the tree's frame if it has one (see
// [Styles] Frame), and otherwise in a column beside the rows.
func (m *Model) HideScrollbar(hide bool) *Model { m.sh.NoScrollbar = hide; return m }

// HideCount sets whether the count of selected items is left out, for a
// program that shows it somewhere else. Without a title or a border to go on,
// the count otherwise takes a line above the rows.
func (m *Model) HideCount(hide bool) *Model { m.sh.NoCount = hide; return m }

// Empty sets the text that shows when there are no items. hint shows under
// it, and says what to do about it, for example "a adds one". An empty hint
// shows nothing.
func (m *Model) Empty(text, hint string) *Model { m.sh.Empty, m.sh.EmptyHint = text, hint; return m }

// NoMatch sets the text that shows when the filter matches nothing, for
// example "No files match". The query goes after it. Under it, the tree says
// how to clear the filter.
func (m *Model) NoMatch(text string) *Model { m.sh.NoMatch = text; return m }

// EmptyView sets fn to return what shows in place of the rows while there are
// none, such as a [bloomfx.dev/petals/feedback/blank.Slate] with a button.
// query is what the filter has, or "" without a filter. If fn returns nil, the
// text of [Model.Empty] or [Model.NoMatch] shows. fn runs each time the tree is
// drawn without rows.
//
// With [Model.FocusFrom], the keys of the view work only while the tree has the
// focus. Don't give the view a focus of its own, or the focus is lost with it
// once there are items.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model {
	m.sh.EmptyView = fn
	return m
}

// OnMove sets fn to run when the cursor moves onto another item. Without
// it, the tree sends a [MoveMsg].
func (m *Model) OnMove(fn func(e Event) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when a leaf is activated, by enter or a click.
// Without it, the tree sends an [ActivateMsg]. Activating a branch doesn't
// run fn, and expands or collapses the branch instead.
func (m *Model) OnActivate(fn func(e Event) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnExpand sets fn to run when a branch is expanded or collapsed. Without
// it, the tree sends an [ExpandMsg].
func (m *Model) OnExpand(fn func(msg ExpandMsg) tea.Cmd) *Model { m.onExpand = fn; return m }

// OnLoad sets fn to read the children of a branch with [Item] Lazy set, for
// example with a command that reads a directory. It runs when the branch is
// expanded and its children haven't been read yet, or when reading them is
// tried again after a failure. The branch shows that they're loading until
// [Model.Loaded] says they were read, or why they couldn't be. Without fn,
// the tree sends a [LoadMsg].
func (m *Model) OnLoad(fn func(e Event) tea.Cmd) *Model { m.onLoad = fn; return m }

// OnSelect sets fn to run when the selection changes. Without it, the tree
// sends a [SelectMsg].
func (m *Model) OnSelect(fn func(msg SelectMsg) tea.Cmd) *Model { m.onSelect = fn; return m }

// OnDrop sets fn to run when items are moved (see [Model.Movable]). Without
// it, the tree sends a [DropMsg].
func (m *Model) OnDrop(fn func(msg DropMsg) tea.Cmd) *Model { m.onDrop = fn; return m }

// FocusFrom has the tree take its focus from f, the model's focus. The tree
// is focused while f has its ID. This also makes its node focusable, so
// [bloom.Root] routes keys to it only while it's focused, and a click
// focuses it if the Root has [bloom.WithFocus].
//
// Without it, the tree keeps its own focus, which only [Model.Focus] and
// [Model.Blur] change. It is then drawn focused only while the focus reaches
// it as well. That means the nearest node around it that can take the focus
// has it, or there is no such node (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.sh.FocusFrom(f); return m }

// Focus focuses the tree.
func (m *Model) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the tree.
func (m *Model) Blur() { m.sh.Blur() }

// Focused reports whether the tree has focus.
func (m *Model) Focused() bool { return m.sh.Focused() }

// Len returns how many rows are shown. Those are the top-level items and the
// children of expanded branches, or with a filter, the rows it shows.
func (m *Model) Len() int { return m.rows.Len() }

// Cursor returns the item under the cursor, its key, and whether there is
// one.
func (m *Model) Cursor() (Item, string, bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return Item{}, "", false
	}
	return item(r.Source, r.Index), r.Key, true
}

// SetCursor moves the cursor to the item with key k, and reports whether
// that item is shown. If it isn't, the cursor stays. For an item inside a
// collapsed branch, use [Model.Reveal]. It doesn't run OnMove.
func (m *Model) SetCursor(k string) bool { return m.rows.SetCursor(k) }

// Reveal expands the ancestors of the item with key k, and moves the cursor
// to it. It reports whether the item is there. It doesn't run OnMove or
// OnExpand.
func (m *Model) Reveal(k string) bool {
	above, ok := path(m.src, k, nil)
	if !ok {
		return false
	}
	for _, a := range above {
		m.rows.SetExpanded(a, true)
	}
	return m.rows.SetCursor(k)
}

// Expanded reports whether the branch with key k shows its children.
func (m *Model) Expanded(k string) bool { return m.rows.Expanded(k) }

// SetExpanded expands or collapses the branch with key k. If the cursor is
// inside a branch being collapsed, it moves onto the branch. It doesn't run
// OnExpand or OnLoad.
func (m *Model) SetExpanded(k string, expanded bool) *Model {
	m.rows.SetExpanded(k, expanded)
	return m
}

// Selected returns the keys of the selected items, in the order of the
// source. It includes items that are inside collapsed branches or that the
// filter hides.
func (m *Model) Selected() []string { return m.rows.Selected() }

// IsSelected reports whether the item with key k is selected.
func (m *Model) IsSelected(k string) bool { return m.rows.IsSelected(k) }

// SetSelected selects the items with keys ks, and no others. A single
// selection takes only the first key. It doesn't run OnSelect.
func (m *Model) SetSelected(ks ...string) *Model {
	m.rows.SetSelected(ks...)
	return m
}

// Collection returns the collection under the tree. Use it for what the tree
// has no method for, for example to move the cursor with
// [collection.Model.Step]. Set the collection's keys, styles, source,
// rendering and hooks through the tree instead.
func (m *Model) Collection() *collection.Model { return m.rows }

// Update handles a message, and reports whether it used it. f is the frame
// on screen. The messages it uses are the spinner's frames while branches
// load, and text that the terminal pastes into the open filter, so pass it
// every message. It ignores key presses, which reach the tree's node through
// [bloom.Root.Update], or [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if cmd := m.spin.Update(msg); cmd != nil {
		return cmd, true
	}
	return m.sh.Update(msg, f)
}

// HandleKey handles key press k with the tree's keys, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program
// that routes keys itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.sh.HandleKey(k, f, m.handlers)
}

// matchSuffix returns the text at the end of the filter's line, which is how
// many items matched.
func (m *Model) matchSuffix() string {
	n := m.Matches()
	if n == 1 {
		return "1 match"
	}
	return strconv.Itoa(n) + " matches"
}

// Event identifies an item of a tree that something happened to.
type Event struct {
	// ID is the tree's ID.
	ID bloom.ID
	// Key is the item's key, and Item the item.
	Key  string
	Item Item
	// Index is the item's position among its siblings, in the tree's source
	// or its parent's Children.
	Index int
}

// MoveMsg is sent when the cursor moves onto another item, unless
// [Model.OnMove] is set.
type MoveMsg struct{ Event }

// ActivateMsg is sent when a leaf is activated, unless [Model.OnActivate] is
// set.
type ActivateMsg struct{ Event }

// ExpandMsg is sent when a branch is expanded or collapsed, unless
// [Model.OnExpand] is set.
type ExpandMsg struct {
	Event

	Expanded bool
}

// LoadMsg asks the program for the children of a branch, unless
// [Model.OnLoad] is set. The program should read them, give them with
// [Model.SetSource], and then call [Model.Loaded]. If they can't be read, it
// calls [Model.Loaded] with the error.
type LoadMsg struct{ Event }

// SelectMsg is sent when the selection changes, unless [Model.OnSelect] is
// set.
type SelectMsg struct {
	ID bloom.ID
	// Keys are the selected items' keys, in the order of the source.
	Keys []string
}

// DropMsg is sent when a drag or the keys move items to a new place, unless
// [Model.OnDrop] is set. The tree doesn't move the items itself. The program
// moves them in its source, and gives it back with [Model.SetSource]. The
// cursor and the selection follow the items' keys.
type DropMsg struct {
	ID bloom.ID
	// Keys are the keys of the items moved, in the order of the source.
	// Usually that is one item: the item dragged, or with the keys, the item
	// under the cursor. When an item in a multiple selection is dragged, it
	// is every selected item. Items inside a selected branch are left out,
	// because they move with the branch.
	Keys []string
	// Parent is the key of the branch the items go into, or empty for the
	// top level. Before is the key of the child of Parent that they go
	// before, or empty if they go after the last child.
	Parent, Before string
	// Index is the position the items go to among Parent's children, counted
	// before the move. It is the index of the item Before names, or the
	// number of children if Before is empty.
	Index int
}

func moveMsg(e Event) tea.Msg     { return MoveMsg{e} }
func activateMsg(e Event) tea.Msg { return ActivateMsg{e} }
func loadMsg(e Event) tea.Msg     { return LoadMsg{e} }

// event turns the collection's event e into the tree's.
func (m *Model) event(e collection.Event) Event {
	return Event{ID: m.sh.ID, Key: e.Key, Item: item(e.Source, e.Index), Index: e.Index}
}

// emit turns the collection's event e into the tree's, and runs fn with it.
// If fn is nil, it sends the message that msg makes from the event.
func (m *Model) emit(e collection.Event, fn func(Event) tea.Cmd, msg func(Event) tea.Msg) tea.Cmd {
	return m.emitEvent(m.event(e), fn, msg)
}

// selected runs OnSelect with msg, or sends it, with the tree's ID in place
// of the collection's.
func (m *Model) selected(msg collection.SelectMsg) tea.Cmd {
	out := SelectMsg{ID: m.sh.ID, Keys: msg.Keys}
	if m.onSelect != nil {
		return m.onSelect(out)
	}
	return func() tea.Msg { return out }
}

// dropped runs OnDrop with msg, or sends it, with the tree's ID in place of
// the collection's.
func (m *Model) dropped(msg collection.DropMsg) tea.Cmd {
	out := DropMsg{ID: m.sh.ID, Keys: msg.Keys, Parent: msg.Parent, Before: msg.Before, Index: msg.Index}
	if m.onDrop != nil {
		return m.onDrop(out)
	}
	return func() tea.Msg { return out }
}
