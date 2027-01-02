// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// SelectionMode is how many items of a list can be selected.
type SelectionMode = collection.SelectionMode

const (
	// SelectNone selects nothing: the cursor moves, and items are activated.
	SelectNone = collection.SelectNone
	// SelectSingle selects one item: the item activated, or the item under
	// the cursor when space is pressed.
	SelectSingle = collection.SelectSingle
	// SelectMultiple marks any number of items, with space, a click, shift
	// with a move or a click, or a drag. The list shows how many are marked.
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

// Model is a list: the items of a [Source], with a cursor over them, a
// selection, and a filter typed into a line above them. It lays out only the
// rows in sight. Make one with [New].
type Model struct {
	// sh handles the filter, the focus and the frame around the rows. rows
	// is the same collection as sh.Rows, for short.
	sh   *shell.Model
	rows *collection.Model
	src  Source

	styles  styled.Styles[Styles]
	look    Look
	density Density
	boxed   bool
	drawn   Styles      // the styles of the last layout, which its rows are drawn with
	method  ansi.Method // how the terminal measures text, as of the last layout
	keys    key.Keys[KeyMap]

	detailLines int
	render      func(r Row) bloom.Child

	// total is how many items there are, without headings and separators. It
	// is -1 until it's needed, because counting reads every item.
	total int

	onMove, onActivate func(Event) tea.Cmd
	onSelect           func(SelectMsg) tea.Cmd
}

// New returns a list of src. It starts focused, with the cursor on the first
// item, nothing selected, and a filter that / opens.
func New(src Source) *Model {
	m := &Model{keys: key.NewKeys(DefaultKeyMap())}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.density) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.drawn = m.st()
	// The list places the rows' scrollbar itself, on the border of its frame
	// if it has one.
	m.rows = collection.New(nil).HideScrollbar(true).
		Render(m.content).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.Rows }).
		OnMove(func(e collection.Event) tea.Cmd { return m.emit(e, m.onMove, moveMsg) }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.emit(e, m.onActivate, activateMsg) }).
		OnSelect(m.selected)
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.drawn.Filter }, m.matchSuffix)
	return m.SetID(bloom.NewID("list")).SetSource(src)
}

// ID returns the list's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.sh.ID }

// SetID sets the list's ID, in place of the one [New] made. Use it to give
// the list an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.sh.SetID(id)
	return m
}

// ListID returns the ID of the [bloom.List] that holds the rows, for use
// with [bloom.Frame.List].
func (m *Model) ListID() bloom.ID { return m.rows.ListID() }

// SetSource replaces the items. The cursor and the selection stay with their
// keys. If the item under the cursor is gone, the cursor stays at the same
// row, on the item now there. Selected items that are gone are no longer
// selected.
func (m *Model) SetSource(src Source) *Model {
	m.src = src
	m.rows.SetSource(rows{src})
	m.total = -1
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

// Title sets the list's title. It goes on the top border of the [Styles]
// Frame if that has one, and otherwise on a line above the rows. The count
// of selected items goes beside it.
func (m *Model) Title(s string) *Model { m.sh.Title = s; return m }

// Info sets the text at the other end of the title's line, for example how many
// items there are. In a multiple selection, the count of selected items goes
// there instead, unless [Model.HideCount] is set.
func (m *Model) Info(s string) *Model { m.sh.Info = s; return m }

// HideCount sets whether the count of selected items is left out, for a
// program that shows it somewhere else, for example in [Model.Info]. Without a
// title or a border to go on, the count otherwise takes a line above the rows.
func (m *Model) HideCount(hide bool) *Model { m.sh.NoCount = hide; return m }

// DetailLines sets where each item's detail goes, or the reason if the item
// is disabled. With zero, the default, it goes beside the title, and is cut
// with "…" when it runs out of room.
//
// With n lines, it goes under the title, wrapped at words to at most n
// lines. If it needs more, the last line is cut with "…", and the whole
// detail shows as its tooltip. A row with no detail is always one line tall.
func (m *Model) DetailLines(n int) *Model { m.detailLines = max(n, 0); return m }

// Render sets fn to draw each row's content, in place of the list's own
// ([Model.Content]). The content goes to the right of the cursor's lead and
// the selection's check. The list still draws those and the row's fill. A
// row can be any number of lines tall, and only the rows in sight are drawn.
// A nil fn draws the list's own content again.
func (m *Model) Render(fn func(r Row) bloom.Child) *Model { m.render = fn; return m }

// Look sets how the list marks the row under its cursor. The default is
// [Bar].
func (m *Model) Look(l Look) *Model { m.look = l; return m.restyle() }

// Density sets how much room the rows take. The default is [Compact].
func (m *Model) Density(d Density) *Model { m.density = d; return m.restyle() }

func (m *Model) restyle() *Model {
	m.styles.Reset()
	return m
}

// Boxed sets whether the list is in a box. The box has the title and the
// count of selected items on its top border, and the scrollbar on its right
// border. Its border is brighter while the list has the focus. The box also
// applies to styles set with [Model.Styles] and [Model.StylesFunc].
func (m *Model) Boxed(enabled bool) *Model {
	m.boxed = enabled
	m.styles.Refresh()
	return m
}

// Styles sets how the list looks, in place of the styles of its [Model.Look]
// and [Model.Density]. The styles stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model {
	m.styles.Set(s)
	return m
}

// StylesFunc sets fn to return the list's styles, in place of those of its
// [Model.Look] and [Model.Density]. It is called each time the list is
// drawn, with the theme and the layer it's drawn on (see
// [bloom.Context.Theme]). If the styles are slow to build, fn should keep
// them until what they're built from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

func (m *Model) st() Styles { return m.styles.Get() }

// KeyMap sets the list's own keys, which are those of its filter.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys of the collection under the list. They move
// through the rows, and select and activate items.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.sh.RowKeyMap(km); return m }

// Rebind has the list look its keys up in lk by their IDs. That covers its
// own keys, the rows' and the filter's. Use it to apply the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the list's node, after the list's
// own. An example is a key that deletes the item under the cursor. The
// bindings work while the list has focus, and help lists them with the
// list's own. While the filter is open, the letters they're bound to are
// typed into it instead.
func (m *Model) Keys(hs ...key.Handler) *Model { m.sh.Extra = append(m.sh.Extra, hs...); return m }

// Filterable sets whether / opens the filter. The filter is a line above the
// rows, and shows only the items whose titles match what's typed into it.
// It's on by default. Turning it off clears the filter.
func (m *Model) Filterable(on bool) *Model { m.sh.SetFilterable(on); return m }

// Filter shows only the items whose titles match query, best first, with the
// matched letters highlighted. The headings of their groups stay above them
// (see [collection.Model.Filter]). The filter's line shows query, but isn't
// opened for typing.
func (m *Model) Filter(query string) *Model { m.sh.SetFilter(query); return m }

// Query returns the filter's query.
func (m *Model) Query() string { return m.rows.Query() }

// Filtering reports whether the filter is open for typing.
func (m *Model) Filtering() bool { return m.sh.Filtering() }

// OpenFilter opens the filter for typing, as / does.
func (m *Model) OpenFilter() *Model { m.sh.OpenFilter(); return m }

// ApplyFilter closes the filter for typing and keeps what it shows, as enter
// does while typing. The keys then move through the rows again.
func (m *Model) ApplyFilter() *Model { m.sh.ApplyFilter(); return m }

// ClearFilter clears the filter and closes it, as esc does.
func (m *Model) ClearFilter() *Model { m.sh.ClearFilter(); return m }

// Matcher sets how the filter matches titles. Use [collection.Fuzzy], the
// default, [collection.Contains], or a matcher of the program's own.
func (m *Model) Matcher(fn collection.Matcher) *Model {
	m.rows.Matcher(fn)
	m.sh.Counted()
	return m
}

// KeepOrder sets whether the items the filter matches keep the order of the
// source. By default, the best matches go first.
func (m *Model) KeepOrder(on bool) *Model { m.rows.KeepOrder(on); return m }

// FilterHeadings sets whether the filter keeps each heading above the items
// that match in its group, sorted best first within the group. It's on by
// default. When it's off, the filter shows no headings, and sorts the
// matches across the groups.
func (m *Model) FilterHeadings(on bool) *Model { m.rows.FilterHeadings(on); return m }

// Wrap sets whether moving one row past either end goes around to the other
// end.
func (m *Model) Wrap(on bool) *Model { m.rows.Wrap(on); return m }

// Free sets whether the wheel and the scrollbar scroll the rows without
// moving the cursor. The cursor then stays where it is until it next moves.
// By default, they take the cursor along.
func (m *Model) Free(on bool) *Model { m.rows.Free(on); return m }

// Sticky sets whether the [Heading] of the group at the top of the list stays
// there while the group's items scroll. The next heading or [Separator] pushes
// it off. The cursor is never left beneath it. It's off by default.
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
// Each item needs a key of its own that stays the same as items come and go.
// Following pauses while a filter puts the best matches first (see
// [Model.KeepOrder]), and with [Model.PauseFollow].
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
// Headings and separators don't count, nor do items that a filter hides.
func (m *Model) Added() int { return m.rows.Added() }

// Newest moves the cursor to the newest item and has [Model.Follow] follow from
// there.
func (m *Model) Newest() tea.Cmd { return m.rows.Newest() }

// Drag sets whether dragging across the rows takes the cursor along. In a
// multiple selection, it also marks the rows dragged over. It's on by
// default.
func (m *Model) Drag(on bool) *Model { m.rows.Drag(on); return m }

// Typeahead sets whether typing a letter that none of the rows' keys use
// moves the cursor to an item by its title. The cursor goes to the next item
// whose title starts with the letters typed in quick succession, less than a
// second apart. It does nothing while the filter is open.
//
// The rows take letters before the bindings of [Model.Keys] and before the
// filter's /. Turn [Model.Filterable] off when using it.
func (m *Model) Typeahead(on bool) *Model { m.sh.SetTypeahead(on); return m }

// SkipDisabled sets whether the cursor passes over disabled items, as it
// does headings. By default it can rest on them, so that their reasons can
// be read.
func (m *Model) SkipDisabled(on bool) *Model { m.rows.SkipDisabled(on); return m }

// ActivateOnDoubleClick sets whether activating an item with the mouse takes
// a double click. A single click then only moves the cursor, and in a single
// selection it also selects the item. In a multiple selection it changes
// nothing: a click marks an item, and a double click activates it.
func (m *Model) ActivateOnDoubleClick(on bool) *Model { m.rows.ActivateOnDoubleClick(on); return m }

// WheelStep sets how many rows a step of the mouse wheel goes. Zero or
// less, the default, uses the Root's [bloom.WithWheelStep].
func (m *Model) WheelStep(rows int) *Model { m.rows.WheelStep(rows); return m }

// HideScrollbar sets whether the scrollbar is left out of the list's layout.
// Use it to place [Model.Scrollbar] somewhere else. By default, the
// scrollbar is on the right border of the list's frame if it has one (see
// [Styles] Frame), and otherwise in a column beside the rows.
func (m *Model) HideScrollbar(hide bool) *Model { m.sh.NoScrollbar = hide; return m }

// Scrollbar returns the list's scrollbar, for placing somewhere other than
// where the list puts it. For example, it can go on the edge of a box that
// the program draws around the list. Use it with [Model.HideScrollbar]. ctx
// is the context of the layout the scrollbar is placed in.
//
// Dragging the scrollbar takes the cursor along, unless the list is
// [Model.Free].
func (m *Model) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	return m.sh.Scrollbar(ctx, m.styles.Beside(ctx).Rows.Scrollbar)
}

// Empty sets the text that shows when there are no items. hint shows under
// it, and says what to do about it, for example "a adds one". An empty hint
// shows nothing.
func (m *Model) Empty(text, hint string) *Model { m.sh.Empty, m.sh.EmptyHint = text, hint; return m }

// NoMatch sets the text that shows when the filter matches nothing, for
// example "No services match". The query goes after it. Under it, the list
// says how to clear the filter.
func (m *Model) NoMatch(text string) *Model { m.sh.NoMatch = text; return m }

// EmptyView sets fn to return what shows in place of the rows while there are
// none, such as a [bloomfx.dev/petals/feedback/blank.Slate] with a button.
// query is what the filter has, or "" without a filter. If fn returns nil, the
// text of [Model.Empty] or [Model.NoMatch] shows. fn runs each time the list is
// drawn without rows.
//
// With [Model.FocusFrom], the keys of the view work only while the list has the
// focus. Don't give the view a focus of its own, or the focus is lost with it
// once there are items.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model {
	m.sh.EmptyView = fn
	return m
}

// OnMove sets fn to run when the cursor moves onto another item. Without
// it, the list sends a [MoveMsg].
func (m *Model) OnMove(fn func(e Event) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when an item is activated, by enter or a click.
// Without it, the list sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(e Event) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnSelect sets fn to run when the selection changes. Without it, the list
// sends a [SelectMsg].
func (m *Model) OnSelect(fn func(msg SelectMsg) tea.Cmd) *Model { m.onSelect = fn; return m }

// FocusFrom has the list take its focus from f, the model's focus. The list
// is focused while f has its ID. This also makes its node focusable, so
// [bloom.Root] routes keys to it only while it's focused, and a click
// focuses it if the Root has [bloom.WithFocus].
//
// Without it, the list keeps its own focus, which only [Model.Focus] and
// [Model.Blur] change. It is then drawn focused only while the focus reaches
// it as well. That means the nearest node around it that can take the focus
// has it, or there is no such node (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.sh.FocusFrom(f); return m }

// Focus focuses the list.
func (m *Model) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the list.
func (m *Model) Blur() { m.sh.Blur() }

// Focused reports whether the list has focus.
func (m *Model) Focused() bool { return m.sh.Focused() }

// Len returns how many rows are shown, including headings and separators.
func (m *Model) Len() int { return m.rows.Len() }

// Matched returns how many items the filter shows, and how many there are.
// Headings and separators aren't counted.
func (m *Model) Matched() (shown, total int) {
	if m.Query() == "" {
		n := m.items()
		return n, n
	}
	return m.rows.Matches(), m.items()
}

// items returns how many items there are, without headings and separators.
// It counts them the first time it's called after the source changes.
func (m *Model) items() int {
	if m.total < 0 {
		m.total = 0
		for i := range (rows{m.src}).Len() {
			if !m.src.Item(i).inert {
				m.total++
			}
		}
	}
	return m.total
}

// Cursor returns the item under the cursor, its key, and whether there is
// one.
func (m *Model) Cursor() (Item, string, bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return Item{}, "", false
	}
	return m.src.Item(r.Index), r.Key, true
}

// SetCursor moves the cursor to the item with key k, and reports whether
// that item is shown. If it isn't, the cursor stays. It doesn't run OnMove.
func (m *Model) SetCursor(k string) bool { return m.rows.SetCursor(k) }

// Selected returns the keys of the selected items, in the order of the
// source. It includes items that the filter hides.
func (m *Model) Selected() []string { return m.rows.Selected() }

// IsSelected reports whether the item with key k is selected.
func (m *Model) IsSelected(k string) bool { return m.rows.IsSelected(k) }

// SetSelected selects the items with keys ks, and no others. A single
// selection takes only the first key. It doesn't run OnSelect.
func (m *Model) SetSelected(ks ...string) *Model {
	m.rows.SetSelected(ks...)
	return m
}

// Collection returns the collection under the list. Use it for what the list
// has no method for, for example to move the cursor with
// [collection.Model.Step]. Set the collection's keys, styles, source,
// rendering and hooks through the list instead.
func (m *Model) Collection() *collection.Model { return m.rows }

// Update handles a message, and reports whether it used it. f is the frame
// on screen. The only messages it uses are text that the terminal pastes
// into the open filter, so pass it every message. It ignores key presses,
// which reach the list's node through [bloom.Root.Update], or
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.sh.Update(msg, f)
}

// HandleKey handles key press k with the list's keys, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program
// that routes keys itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.sh.HandleKey(k, f, m.handlers)
}

// matchSuffix returns the text at the end of the filter's line: how many
// items matched, of how many there are.
func (m *Model) matchSuffix() string {
	shown, total := m.Matched()
	return strconv.Itoa(shown) + " of " + strconv.Itoa(total)
}

// Event identifies an item of a list that something happened to.
type Event struct {
	// ID is the list's ID.
	ID bloom.ID
	// Key is the item's key, and Item the item.
	Key  string
	Item Item
	// Index is the item's position in the list's source.
	Index int
}

// MoveMsg is sent when the cursor moves onto another item, unless
// [Model.OnMove] is set.
type MoveMsg struct{ Event }

// ActivateMsg is sent when an item is activated, unless [Model.OnActivate]
// is set.
type ActivateMsg struct{ Event }

// SelectMsg is sent when the selection changes, unless [Model.OnSelect] is
// set.
type SelectMsg struct {
	ID bloom.ID
	// Keys are the selected items' keys, in the order of the source.
	Keys []string
}

func moveMsg(e Event) tea.Msg     { return MoveMsg{e} }
func activateMsg(e Event) tea.Msg { return ActivateMsg{e} }

// emit turns the collection's event e into the list's, and runs fn with it.
// If fn is nil, it sends the message that msg makes from the event.
func (m *Model) emit(e collection.Event, fn func(Event) tea.Cmd, msg func(Event) tea.Msg) tea.Cmd {
	ev := Event{ID: m.sh.ID, Key: e.Key, Item: m.src.Item(e.Index), Index: e.Index}
	if fn != nil {
		return fn(ev)
	}
	return func() tea.Msg { return msg(ev) }
}

// selected runs OnSelect with msg, or sends it, with the list's ID in place
// of the collection's.
func (m *Model) selected(msg collection.SelectMsg) tea.Cmd {
	out := SelectMsg{ID: m.sh.ID, Keys: msg.Keys}
	if m.onSelect != nil {
		return m.onSelect(out)
	}
	return func() tea.Msg { return out }
}
