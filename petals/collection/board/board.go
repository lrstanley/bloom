// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Model is a kanban board: cards in columns, with a cursor over them, that the user moves
// from one column to another. Make one with [New].
type Model struct {
	id      bloom.ID
	columns []Column
	lanes   []Lane
	items   []Item
	// cells has the cards of each column, a lane at a time, as indexes into items.
	// While a card is dragged, it's where it would drop.
	cells   [][]int
	footers bool // whether any card has something under its title

	// shut are the keys of the collapsed columns, and rolled of the folded lanes.
	shut, rolled map[string]bool

	styles styled.Styles[Styles]
	look   Look
	keys   key.Keys[KeyMap]
	extra  []key.Handler
	render func(c Card) bloom.Child

	least, most        int
	titleLines         int
	empty              string
	doubleClick, fixed bool

	focus   *bloom.Focus
	focused bool

	// cur is where the cursor is, and curKey the key of the card there. goal is how far
	// down in sight the cursor keeps to as it moves across columns, though one of them
	// has fewer cards, or -1 for where it is.
	cur    place
	curKey string
	goal   int
	hover  bloom.ID // the part under the pointer
	held   drag

	// tops is the first card in sight in each list, by its ID, and left is the first
	// column in sight. loose and aside are set while they're scrolled away from the
	// cursor.
	tops         map[bloom.ID]int
	left         int
	loose, aside bool

	// moved is when a key last moved a card, which then glides to its place.
	moved time.Time
	now   func() time.Time

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd
	onDrop     func(DropMsg) tea.Cmd
	onFold     func(FoldMsg) tea.Cmd

	// These are of the last layout. starts is the line that each lane starts on, and
	// after them how many lines there are. fresh is set until the frame that came of it
	// has been looked at (see [Model.sync]).
	drawn  Styles
	method ansi.Method // how the terminal measures text
	starts []int
	frame  func() *bloom.Frame
	fresh  bool
}

// New returns a board with the given columns, and no cards. It starts focused.
func New(columns ...Column) *Model {
	m := &Model{
		id: bloom.NewID("board"), keys: key.NewKeys(DefaultKeyMap()), focused: true,
		least: 24, titleLines: 1, empty: "no cards", goal: -1, now: time.Now,
		shut: map[string]bool{}, rolled: map[string]bool{}, tops: map[bloom.ID]int{},
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	return m.SetColumns(columns...)
}

// ID returns the board's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the board's ID, in place of the one [New] made. Use it to give the board an
// ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// SetColumns replaces the columns, from left to right. The cards stay in theirs, by its
// key, and so does the cursor.
func (m *Model) SetColumns(columns ...Column) *Model {
	m.columns = slices.Clone(columns)
	return m.refresh()
}

// SetLanes replaces the lanes, from top to bottom. Each goes across all columns, under a
// heading. With none, the default, the cards of a column are together, and the columns
// scroll on their own.
func (m *Model) SetLanes(lanes ...Lane) *Model {
	m.lanes = slices.Clone(lanes)
	return m.refresh()
}

// SetItems replaces the cards. Those of a column go from top to bottom in the order
// they're given in. The cursor stays with its card, by its key. If that is gone, the
// cursor stays at the same place. It ends a drag.
func (m *Model) SetItems(items ...Item) *Model {
	m.items = slices.Clone(items)
	return m.refresh()
}

// Items returns the items, as the user has moved them. The cards of a column are in the
// order that they're shown in.
func (m *Model) Items() []Item { return slices.Clone(m.items) }

// refresh works out the cells again after what they're made from changed.
func (m *Model) refresh() *Model {
	if m.held.phase != dragIdle {
		m.held = drag{phase: dragOver}
		m.loose, m.aside = false, false
	}
	m.deal()
	m.restore()
	return m
}

// SetCollapsed collapses the column with key k to a narrow spine, or expands it. It
// doesn't run OnFold.
func (m *Model) SetCollapsed(k string, collapsed bool) *Model {
	set(m.shut, k, collapsed)
	m.goal = -1
	return m
}

// Collapsed reports whether the column with key k is collapsed.
func (m *Model) Collapsed(k string) bool { return m.shut[k] }

// SetFolded folds the lane with key k, which leaves only its heading, or unfolds it. It
// doesn't run OnFold.
func (m *Model) SetFolded(k string, folded bool) *Model {
	set(m.rolled, k, folded)
	m.goal = -1
	return m
}

// Folded reports whether the lane with key k is folded.
func (m *Model) Folded(k string) bool { return m.rolled[k] }

func set(in map[string]bool, k string, on bool) {
	if on {
		in[k] = true
	} else {
		delete(in, k)
	}
}

// ColumnWidth sets how wide the columns are, in cells. They share the width there is, from
// least up to most each. If most is zero, there's no limit. If they don't all fit at least
// wide, those around the cursor show, with arrows to the others. The default is 24, with no
// limit.
func (m *Model) ColumnWidth(least, most int) *Model {
	m.least, m.most = max(least, 1), max(most, 0)
	return m
}

// TitleLines sets how many lines a card's title can take. It's wrapped at words. If it
// needs more, the last line is cut with "…", and the whole title shows as its tooltip. The
// default is one. The [Compact] look always has one.
func (m *Model) TitleLines(n int) *Model { m.titleLines = max(n, 1); return m }

// EmptyText sets what shows in a column that has no cards. The default is "no cards".
func (m *Model) EmptyText(s string) *Model { m.empty = s; return m }

// Movable sets whether the user can move cards. It's on by default.
func (m *Model) Movable(on bool) *Model {
	m.fixed = !on
	if m.fixed {
		m.cancel()
	}
	return m
}

// ActivateOnDoubleClick sets whether activating a card with the mouse takes a double
// click. A single click then only moves the cursor to it.
func (m *Model) ActivateOnDoubleClick(on bool) *Model { m.doubleClick = on; return m }

// Render sets fn to draw what's in each card, in place of [Model.Content]. The box around it
// is still drawn. A card can be any number of lines tall. Only the cards in sight are drawn.
// A nil fn draws the default content again.
func (m *Model) Render(fn func(c Card) bloom.Child) *Model { m.render = fn; return m }

// Look sets how the cards look. The default is [Outlined].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Styles sets how the board looks, in place of the styles of its [Model.Look]. They stay
// the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles, in place of those of the [Model.Look]. It is
// called each time the board is drawn, with the theme and the layer it's drawn on (see
// [bloom.Context.Theme]). If the styles are slow to build, fn should keep them until what
// they're built from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the board handles.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind has the board look its keys up in lk by their IDs. Use it to apply the user's
// keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// Keys adds the program's own bindings to the board's node, after the board's own. An
// example is a key that adds a card to the column under the cursor (see [Model.Cursor]).
// The bindings work while the board has focus, and help lists them with the board's own.
func (m *Model) Keys(hs ...key.Handler) *Model { m.extra = append(m.extra, hs...); return m }

// OnMove sets fn to run when the cursor moves. Without it, the board sends a [MoveMsg].
func (m *Model) OnMove(fn func(msg MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when a card is activated, by enter or a click. Without it, the
// board sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(msg ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnDrop sets fn to run when the user has moved a card. Without it, the board sends a
// [DropMsg].
func (m *Model) OnDrop(fn func(msg DropMsg) tea.Cmd) *Model { m.onDrop = fn; return m }

// OnFold sets fn to run when the user collapses or expands a column, or folds or unfolds a
// lane. Without it, the board sends a [FoldMsg].
func (m *Model) OnFold(fn func(msg FoldMsg) tea.Cmd) *Model { m.onFold = fn; return m }

// Cursor returns where the cursor is. Its Key is empty if that isn't on a card.
func (m *Model) Cursor() Event { return m.event(m.cur) }

// SetCursor moves the cursor to the card with key k, and reports whether there is one. If
// there isn't, or it's in a collapsed column or a folded lane, the cursor stays. It doesn't
// run OnMove.
func (m *Model) SetCursor(k string) bool {
	m.sync()
	p, ok := m.find(k, m.cur)
	if !ok || !m.shows(p) || m.Dragging() {
		return false
	}
	m.cur, m.goal, m.loose, m.aside = p, -1, false, false
	m.remember()
	return true
}

// FocusFrom has the board take its focus from f, the model's focus. The board is focused
// while f has its ID. This also makes its node focusable, so [bloom.Root] routes keys to it
// only while it's focused, and a click focuses it if the Root has [bloom.WithFocus].
//
// Without it, the board keeps its own focus, which only [Model.Focus] and [Model.Blur]
// change. It is then drawn focused only while the focus reaches it as well. That means the
// nearest node around it that can take the focus has it, or there is no such node (see
// [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the board.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the board.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the board has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}
