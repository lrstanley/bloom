// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"slices"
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

// SelectionMode is how many items can be selected.
type SelectionMode = collection.SelectionMode

const (
	// SelectNone selects nothing: the cursor moves, and items are activated.
	SelectNone = collection.SelectNone
	// SelectSingle selects one item: the item activated, or the item under
	// the cursor when space is pressed.
	SelectSingle = collection.SelectSingle
	// SelectMultiple marks any number of items, with space, a click, shift
	// with a move or a click, or a drag. The count of them shows beside the
	// title.
	SelectMultiple = collection.SelectMultiple
)

// Model is a grid of cards: the items of a [Source], with a cursor that moves
// in two dimensions, a selection, and a filter typed into a line above them. It
// lays out only the cards in sight. Make one with [New].
type Model struct {
	// sh handles the filter, the focus and the frame around the cards. rows
	// is the same collection as sh.Rows, for short.
	sh   *shell.Model
	rows *collection.Model
	src  Source

	styles styled.Styles[Styles]
	look   Look
	boxed  bool
	drawn  Styles      // the styles of the last layout, which its cards are drawn with
	method ansi.Method // how the terminal measures text, as of the last layout
	keys   key.Keys[KeyMap]

	minWidth, maxWidth int
	metaLines          int
	actions            []Action
	render             func(c Card) bloom.Child

	// total is how many items there are, without headings and separators. It
	// is -1 until it's needed, because counting reads every item.
	total int

	onMove, onActivate func(Event) tea.Cmd
	onSelect           func(SelectMsg) tea.Cmd
}

// New returns cards for the items of src, each at least 24 cells wide. It
// starts focused, with the cursor on the first item, nothing selected, and a
// filter that / opens.
func New(src Source) *Model {
	m := &Model{keys: key.NewKeys(DefaultKeyMap()), minWidth: 24, metaLines: 1}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.drawn = m.styles.Get()
	// The shell places the scrollbar, on the border of the frame if there is
	// one. The cards draw all of themselves, so the rows around them have only
	// the styles of what isn't a card.
	m.rows = collection.New(nil).HideScrollbar(true).WheelStep(1).
		Render(m.card).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.rows() }).
		OnMove(func(e collection.Event) tea.Cmd { return m.emit(m.event(e.Key, e.Index), m.onMove, moveMsg) }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.emit(m.event(e.Key, e.Index), m.onActivate, activateMsg) }).
		OnSelect(m.selected)
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.drawn.Filter }, m.matchSuffix)
	m.grid()
	return m.SetID(bloom.NewID("cards")).SetSource(src)
}

// ID returns the ID of the cards, which is the ID of their node in the frame.
func (m *Model) ID() bloom.ID { return m.sh.ID }

// SetID sets the ID of the cards, in place of the one [New] made. Use it to
// give them an ID the program knows, for example to focus them with
// [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.sh.SetID(id)
	return m
}

// ListID returns the ID of the [bloom.List] that holds the cards, for use with
// [bloom.Frame.List]. Each of its rows is a line of cards.
func (m *Model) ListID() bloom.ID { return m.rows.ListID() }

// SetSource replaces the items. The cursor and the selection stay with their
// keys. If the item under the cursor is gone, the cursor stays at the same
// place, on the item now there. Selected items that are gone are no longer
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

// Title sets the title of the cards. It goes on the top border of the [Styles]
// Frame if that has one, and otherwise on a line above the cards. The count
// of selected items goes beside it.
func (m *Model) Title(s string) *Model { m.sh.Title = s; return m }

// Info sets the text at the other end of the title's line, for example how many
// items there are. In a multiple selection, the count of selected items goes
// there instead, unless [Model.HideCount] is set.
func (m *Model) Info(s string) *Model { m.sh.Info = s; return m }

// HideCount sets whether the count of selected items is left out, for a
// program that shows it somewhere else, for example in [Model.Info]. Without a
// title or a border to go on, the count otherwise takes a line above the cards.
func (m *Model) HideCount(hide bool) *Model { m.sh.NoCount = hide; return m }

// CardWidth sets how wide the cards are, in cells. As many go side by side as
// fit at least wide, and they share the width there is, up to most each. If
// most is zero, there's no limit. If it's the same as least, they always have
// that width.
//
// If least is zero, there's one card on each line, as wide as there is room
// for. The default is 24, with no limit.
func (m *Model) CardWidth(least, most int) *Model {
	m.minWidth, m.maxWidth = max(least, 0), max(most, 0)
	m.grid()
	return m
}

// grid puts the cards in columns, as wide as [Model.CardWidth] says and as far
// apart as the styles do.
func (m *Model) grid() {
	m.rows.Grid(collection.Grid{MinWidth: m.minWidth, MaxWidth: m.maxWidth, Gap: m.drawn.Gap})
}

// MetaLines sets how many lines an item's meta, or the reason it's disabled,
// can take. It's wrapped at words. If it needs more, the last line is cut with
// "…", and the whole text shows as its tooltip. The default is one.
func (m *Model) MetaLines(n int) *Model { m.metaLines = max(n, 1); return m }

// Actions sets what can be done with an item, in place of what was set before.
// The card under the cursor shows each action's key and label, after those that
// activate it, and so do help and the footer. Every card keeps a line free for
// them, so that nothing moves as the cursor does. The [Compact] look doesn't
// show them, but their keys work.
//
// The card under the pointer shows their labels too. A click on one moves the
// cursor there and runs it. Actions that don't fit on the card are left out,
// from the last.
//
// While the filter is open, letters are typed into it instead.
func (m *Model) Actions(as ...Action) *Model { m.actions = slices.Clone(as); return m }

// Render sets fn to draw what's in each card, in place of [Model.Content]. The
// box around it, the selection's check and the actions are still drawn. A card
// can be any number of lines tall, and those side by side are as tall as the
// tallest. Only the cards in sight are drawn. A nil fn draws the default
// content again.
func (m *Model) Render(fn func(c Card) bloom.Child) *Model { m.render = fn; return m }

// Look sets how the cards look. The default is [Outlined].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Boxed sets whether the cards are in a box. The box has the title and the
// count of selected items on its top border, and the scrollbar on its right
// border. Its border is brighter while the cards have the focus. The box also
// applies to styles set with [Model.Styles] and [Model.StylesFunc].
func (m *Model) Boxed(enabled bool) *Model {
	m.boxed = enabled
	m.styles.Refresh()
	return m
}

// Styles sets how the cards look, in place of the styles of the [Model.Look].
// They stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles, in place of those of the
// [Model.Look]. It is called each time the cards are drawn, with the theme and
// the layer they're drawn on (see [bloom.Context.Theme]). If the styles are
// slow to build, fn should keep them until what they're built from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the cards' own keys, which are those of their filter.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys of the collection under the cards. They move over
// the cards, and select and activate them. The label of its Activate binding is
// also what a card says it does.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.sh.RowKeyMap(km); return m }

// Rebind has the cards look their keys up in lk by their IDs. That covers
// their own keys, the rows' and the filter's. It doesn't cover the keys of
// [Model.Actions], which are the program's. Use it to apply the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the cards' node, after the cards'
// own. An example is a key that adds an item. For what's done with one item,
// use [Model.Actions], which show on its card too. The bindings work while the
// cards have focus, and help lists them with the cards' own. While the filter is open, the letters they're bound to are
// typed into it instead.
func (m *Model) Keys(hs ...key.Handler) *Model { m.sh.Extra = append(m.sh.Extra, hs...); return m }

// Filterable sets whether / opens the filter. The filter is a line above the
// cards, and shows only the items whose titles match what's typed into it.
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
// does while typing. The keys then move over the cards again.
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

// Wrap sets whether moving one item or one line past either end goes around to
// the other end.
func (m *Model) Wrap(on bool) *Model { m.rows.Wrap(on); return m }

// Free sets whether the wheel and the scrollbar scroll the cards without
// moving the cursor. The cursor then stays where it is until it next moves.
// By default, they take the cursor along.
func (m *Model) Free(on bool) *Model { m.rows.Free(on); return m }

// Sticky sets whether the [Heading] of the group at the top stays
// there while the group's items scroll. The next heading or [Separator] pushes
// it off. The cursor is never left beneath it. It's off by default.
func (m *Model) Sticky(on bool) *Model { m.rows.Sticky(on); return m }

// Drag sets whether dragging across the cards takes the cursor along. In a
// multiple selection, it also marks the cards from where it started, in reading
// order. It's on by
// default.
func (m *Model) Drag(on bool) *Model { m.rows.Drag(on); return m }

// Typeahead sets whether typing a letter that none of the collection's keys
// use moves the cursor to an item by its title. The cursor goes to the next
// item whose title starts with the letters typed in quick succession, less than a
// second apart. It does nothing while the filter is open.
//
// The cards take letters before the keys of [Model.Actions] and [Model.Keys],
// and before the filter's /. Turn [Model.Filterable] off when using it.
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

// HideScrollbar sets whether the scrollbar is left out of the layout. Use it to
// place [Model.Scrollbar] somewhere else. By default, the scrollbar is on the
// right border of the frame if there is one (see [Styles] Frame), and otherwise
// in a column beside the cards.
func (m *Model) HideScrollbar(hide bool) *Model { m.sh.NoScrollbar = hide; return m }

// Scrollbar returns the scrollbar, for placing somewhere other than where the
// cards put it. For example, it can go on the edge of a box that the program
// draws around them. Use it with [Model.HideScrollbar]. ctx
// is the context of the layout the scrollbar is placed in.
//
// Dragging the scrollbar takes the cursor along, unless [Model.Free] is set.
func (m *Model) Scrollbar(ctx bloom.Context) bloom.ScrollbarNode {
	return m.sh.Scrollbar(ctx, m.styles.Beside(ctx).Scrollbar)
}

// Empty sets the text that shows when there are no items. hint shows under
// it, and says what to do about it, for example "a adds one". An empty hint
// shows nothing.
func (m *Model) Empty(text, hint string) *Model { m.sh.Empty, m.sh.EmptyHint = text, hint; return m }

// NoMatch sets the text that shows when the filter matches nothing, for
// example "No services match". The query goes after it, and how to clear the
// filter goes under it.
func (m *Model) NoMatch(text string) *Model { m.sh.NoMatch = text; return m }

// EmptyView sets fn to return what shows in place of the cards while there are
// none, such as a [bloomfx.dev/petals/feedback/blank.Slate] with a button.
// query is what the filter has, or "" without a filter. If fn returns nil, the
// text of [Model.Empty] or [Model.NoMatch] shows. fn runs each time there are
// no cards to draw.
//
// With [Model.FocusFrom], the keys of the view work only while the cards have
// the focus. Don't give the view a focus of its own, or the focus is lost with it
// once there are items.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model {
	m.sh.EmptyView = fn
	return m
}

// OnMove sets fn to run when the cursor moves onto another item. Without
// it, the cards send a [MoveMsg].
func (m *Model) OnMove(fn func(e Event) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when an item is activated, by enter or a click.
// Without it, the cards send an [ActivateMsg].
func (m *Model) OnActivate(fn func(e Event) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnSelect sets fn to run when the selection changes. Without it, the cards
// send a [SelectMsg].
func (m *Model) OnSelect(fn func(msg SelectMsg) tea.Cmd) *Model { m.onSelect = fn; return m }

// FocusFrom has the cards take their focus from f, the model's focus. They are
// focused while f has their ID. This also makes their node focusable, so
// [bloom.Root] routes keys to it only while it's focused, and a click focuses
// it if the Root has [bloom.WithFocus].
//
// Without it, the cards keep their own focus, which only [Model.Focus] and
// [Model.Blur] change. They are then drawn focused only while the focus reaches
// them as well. That means the nearest node around them that can take the focus has
// it, or there is no such node (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.sh.FocusFrom(f); return m }

// Focus focuses the cards.
func (m *Model) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the cards.
func (m *Model) Blur() { m.sh.Blur() }

// Focused reports whether the cards have focus.
func (m *Model) Focused() bool { return m.sh.Focused() }

// Len returns how many items are shown, including headings and separators.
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
	e, ok := m.current()
	return e.Item, e.Key, ok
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

// Collection returns the collection under the cards. Use it for what they have
// no method for, for example to move the cursor with
// [collection.Model.StepLines]. Set the collection's keys, styles, grid,
// source, rendering and hooks through the cards instead.
func (m *Model) Collection() *collection.Model { return m.rows }

// Update handles a message, and reports whether it used it. f is the frame
// on screen. The only messages it uses are text that the terminal pastes
// into the open filter, so pass it every message. It ignores key presses,
// which reach the cards' node through [bloom.Root.Update], or
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.sh.Update(msg, f)
}

// HandleKey handles key press k with the cards' keys, as [key.Run] does, and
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

// Event identifies an item that something happened to.
type Event struct {
	// ID is the ID of the cards.
	ID bloom.ID
	// Key is the item's key, and Item the item.
	Key  string
	Item Item
	// Index is the item's position in the source.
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

// event returns the event for the item at index i of the source, with key k.
func (m *Model) event(k string, i int) Event {
	return Event{ID: m.sh.ID, Key: k, Item: m.src.Item(i), Index: i}
}

// current returns the event for the item under the cursor, if there is one.
func (m *Model) current() (Event, bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return Event{}, false
	}
	return m.event(r.Key, r.Index), true
}

// emit runs fn with e. If fn is nil, it sends the message that msg makes from
// it.
func (m *Model) emit(e Event, fn func(Event) tea.Cmd, msg func(Event) tea.Msg) tea.Cmd {
	if fn != nil {
		return fn(e)
	}
	return func() tea.Msg { return msg(e) }
}

// selected runs OnSelect with msg, or sends it, with the cards' ID in
// place of the collection's.
func (m *Model) selected(msg collection.SelectMsg) tea.Cmd {
	out := SelectMsg{ID: m.sh.ID, Keys: msg.Keys}
	if m.onSelect != nil {
		return m.onSelect(out)
	}
	return func() tea.Msg { return out }
}
