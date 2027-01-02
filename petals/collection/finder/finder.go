// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Item is something to find.
type Item struct {
	// Key identifies the item, and no other item can have the same one. If it's
	// empty, Text is the key.
	Key string
	// Text is what the query is matched to, and what the item's row shows. It can
	// come from anywhere, such as the name of a file: characters that could
	// change the terminal are shown as symbols.
	Text string
	// Detail goes at the right edge of the row, such as a size or a date. The query
	// doesn't match it.
	Detail string
	// Data is the program's own, such as what the item stands for.
	Data any
}

func (it *Item) key() string { return cmp.Or(it.Key, it.Text) }

// tag returns what tells the item from others and from "", which is for no item. An
// empty line is an item too, and its key is empty.
func (it *Item) tag() string { return "=" + it.key() }

type (
	// PickMsg says that the user picked items. It's sent unless [Model.OnPick] is
	// set.
	PickMsg struct {
		ID bloom.ID
		// Items are the marked items, in the order they were marked, or the one
		// under the cursor if none are. There is at least one.
		Items []Item
	}
	// CancelMsg says that the user wants to leave without picking anything. It's
	// sent unless [Model.OnCancel] is set.
	CancelMsg struct{ ID bloom.ID }
	// MoveMsg says that another item is under the cursor, because the user moved it
	// or the results changed. It's sent unless [Model.OnMove] is set.
	MoveMsg struct {
		ID   bloom.ID
		Item Item
	}
	// MarkMsg says that the user marked items, or took marks off. It's sent
	// unless [Model.OnMark] is set.
	MarkMsg struct {
		ID bloom.ID
		// Items are all marked items, in the order they were marked.
		Items []Item
	}
)

// mark is a marked item, and a number that is higher for those marked later.
type mark struct {
	item Item
	n    int
}

// Model is a fuzzy finder: a query, and the items that match it, best first. Make
// one with [New].
type Model struct {
	id     bloom.ID
	styles styled.Styles[Styles]
	look   collection.Look
	boxed  bool
	drawn  Styles // the styles of the last layout
	keys   key.Keys[KeyMap]
	frame  func() *bloom.Frame // the frame on screen, as of the last layout
	method ansi.Method         // how the terminal measures text, as of the last layout

	focus   *bloom.Focus
	focused bool

	title, empty string
	footer       bloom.Child
	inline       int // the most rows, or 0 to fill the space
	reverse      bool
	scores       bool
	multiple     bool
	detached     bool
	render       func(Row) bloom.Child
	part         func(Row) bloom.Child // draws the rows of the last [Parts]

	in      *input.Text
	rows    *collection.Model
	split   *nav.Split
	spinner *feedback.Spinner
	spin    func() tea.Cmd // the spinner's Start, which tests replace to drop its frames

	// items only ever grows at its end, or is replaced, because it's read in the
	// background.
	items   []Item
	marks   map[string]mark
	markSeq int

	// shown is what the rows show: the results of the query asked, which match
	// compiled. With a nil match, all items are results, in order. It keeps the items
	// that it's about, as there can be others while those are still being matched.
	shown *results
	asked string
	match collection.MatchFunc
	pos   []int // scratch space for match

	matcher   collection.Matcher
	keepOrder bool
	matchSeq  int
	stopMatch context.CancelFunc // set while items are being matched in the background
	picking   bool               // pick once they are
	stale     bool               // the matcher or the order has changed since

	// moved is set once the user has moved the cursor since the query changed. Until
	// then, it stays on the best result.
	moved   bool
	placing bool   // the cursor is being moved by the finder
	told    string // the item that the last MoveMsg was for (see tag)

	loadSeq  int
	stopLoad context.CancelFunc // set during a load
	err      error

	previewer func(ctx context.Context, it Item) (Preview, error)
	pv        preview

	onPick   func(PickMsg) tea.Cmd
	onCancel func(CancelMsg) tea.Cmd
	onMove   func(MoveMsg) tea.Cmd
	onMark   func(MarkMsg) tea.Cmd
}

// New returns a finder of items. It starts focused, with an empty query, which all
// items match. To add them as they're found, use [Model.Load].
func New(items ...Item) *Model {
	m := &Model{
		keys:    key.NewKeys(DefaultKeyMap()),
		focused: true,
		empty:   "Nothing here",
		matcher: collection.Fuzzy,
		marks:   map[string]mark{},
		items:   slices.Clone(items),
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.drawn = m.styles.Get()
	m.in = input.NewText().Clearable(true).Placeholder("Search").
		StylesFunc(func(style.Scope) input.Styles { return m.drawn.Input }).
		OnChange(func(input.ChangeMsg) tea.Cmd { return m.edited() })
	// The query takes the keys, and the rows take the mouse.
	m.rows = collection.New(nil).KeyMap(collection.KeyMap{}).
		HideScrollbar(true).
		ActivateOnDoubleClick(true).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.Rows }).
		Render(m.row).
		OnMove(func(collection.Event) tea.Cmd {
			if m.placing {
				return nil
			}
			m.moved, m.picking = true, false
			return m.follow()
		}).
		OnActivate(func(collection.Event) tea.Cmd { return m.Pick() })
	m.split = nav.NewSplit(bloom.LayoutFunc(m.results), bloom.LayoutFunc(m.previewPane)).
		Start(0.45).Min(leastResults, leastPreview).Collapsible(false, true).
		StylesFunc(func(style.Scope) nav.SplitStyles { return m.drawn.Split }).
		OnChange(func(nav.SplitMsg) tea.Cmd { return m.syncPreview() })
	m.spinner = feedback.NewSpinner("scanning").Delay(spinAfter).
		StylesFunc(func(style.Scope) feedback.SpinnerStyles { return m.drawn.Scanning })
	m.spin = m.spinner.Start
	m.syncInput()
	m.SetID(bloom.NewID("finder"))
	m.shown = m.all()
	m.place()
	return m
}

// spinAfter is how long a load goes on before the finder says so.
const spinAfter = 120 * time.Millisecond

// ID returns the finder's ID, which is the one that takes the focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID replaces the ID that [New] made.
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.in.SetID(id.Sub("query"))
	m.rows.SetID(id.Sub("rows"))
	m.split.SetID(id.Sub("split"))
	return m
}

// Title sets the title on the border of the finder's box. Without [Model.Boxed], it
// goes on a line above everything else.
func (m *Model) Title(s string) *Model { m.title = s; return m }

// Boxed sets whether the finder has a box around it, for a finder that isn't in one
// already. The title, how many items are marked, and the footer go on its border.
func (m *Model) Boxed(on bool) *Model { m.boxed = on; m.styles.Refresh(); return m }

// Footer sets what goes on the bottom border of the finder's box, or without
// [Model.Boxed], on a line below everything else. It's meant for the keys, in
// a [bloomfx.dev/petals/help.Bar]. Nil, the default, is nothing.
func (m *Model) Footer(c bloom.Child) *Model { m.footer = c; return m }

// Inline makes the finder only as tall as its results, up to rows of them, and the
// query. Use it for a finder in a dialog, or under the shell's prompt in a program
// that doesn't take the whole screen. Zero, the default, fills the space there is.
func (m *Model) Inline(rows int) *Model { m.inline = max(rows, 0); return m }

// Reverse sets whether the query is at the bottom, with the best result right above
// it and the others going up from there.
func (m *Model) Reverse(on bool) *Model {
	if on != m.reverse {
		m.reverse = on
		m.place()
	}
	return m
}

// Scores sets whether each row shows the score of its match at its right edge, in
// place of the item's Detail, while there's a query.
func (m *Model) Scores(on bool) *Model { m.scores = on; return m }

// Placeholder sets the text that shows while the query is empty. The default is
// "Search".
func (m *Model) Placeholder(s string) *Model { m.in.Placeholder(s); return m }

// Empty sets the text that shows when there are no items. The default is "Nothing
// here".
func (m *Model) Empty(s string) *Model { m.empty = s; return m }

// Scanning sets the text that shows with the spinner during a [Model.Load]. The
// default is "scanning".
func (m *Model) Scanning(s string) *Model { m.spinner.Label(s); return m }

// Render sets fn to draw the content of each row, in place of the item's text and
// detail. The row has the key and the text of the item. Matches are where the query
// matched the text, for [collection.Highlight], Ink has the styles to draw it in, and
// Index is the item's position among all items, or for a moment after [Model.SetItems],
// among those before, while the query is matched with many new ones. See [Model.Content] to only put
// something before the text. Nil goes back to the finder's own.
func (m *Model) Render(fn func(r Row) bloom.Child) *Model { m.render = fn; return m }

// Matcher sets how the query matches the items. The default is [collection.Fuzzy].
// fn and what it returns run outside the program's Update, and fn can run on several
// goroutines at once, so they can't change anything they share. It applies from the next
// change of the query or the items.
func (m *Model) Matcher(fn collection.Matcher) *Model {
	if fn == nil {
		fn = collection.Fuzzy
	}
	m.matcher, m.stale = fn, true
	return m
}

// KeepOrder sets whether the results stay in the order of the items, rather than the
// best first. Use it for items whose order says more than how well they match, such
// as the commands in a history. It applies from the next change of the query or the items.
func (m *Model) KeepOrder(on bool) *Model { m.keepOrder, m.stale = on, true; return m }

// Multiple sets whether the user can mark several items, and pick them together.
func (m *Model) Multiple(on bool) *Model {
	m.multiple = on
	if !on {
		clear(m.marks)
	}
	return m
}

// Detached sets whether the query is typed somewhere else, for example in a text editor
// that suggests names in a menu. The finder then doesn't show a query, and takes no keys and
// no pasted text. The program calls [Model.SetQuery] as what's typed changes,
// [Model.Step] to move the cursor, and [Model.Pick]. The mouse works as always.
func (m *Model) Detached(on bool) *Model {
	m.detached = on
	m.focusParts()
	return m
}

// PickOnClick sets whether one click picks a result, as in a menu. By default, it takes a
// double click.
func (m *Model) PickOnClick(on bool) *Model { m.rows.ActivateOnDoubleClick(!on); return m }

// Look sets how the row under the cursor is marked. The default is
// [collection.Bar].
func (m *Model) Look(l collection.Look) *Model { m.look = l; m.styles.Reset(); return m }

// Styles sets how the finder looks, whatever the theme. It replaces the styles that
// [Model.Look] gives.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles for the theme and layer that the finder is
// drawn on (see [bloom.Context.Theme]), in place of those that [Model.Look] gives. fn
// runs each time the finder is drawn, so cache styles that are slow to make.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the finder's keys.
func (m *Model) KeyMap(km KeyMap) *Model {
	m.keys.Set(km)
	m.syncInput()
	return m
}

// Rebind has the finder and its query look their keys up in lk, such as the user's
// keymap, by the IDs of their bindings.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.in.Rebind(lk)
	m.syncInput()
	return m
}

// OnPick sets fn to run when the user picks items, in place of the [PickMsg].
func (m *Model) OnPick(fn func(PickMsg) tea.Cmd) *Model { m.onPick = fn; return m }

// OnCancel sets fn to run when the user cancels, in place of the [CancelMsg].
func (m *Model) OnCancel(fn func(CancelMsg) tea.Cmd) *Model { m.onCancel = fn; return m }

// OnMove sets fn to run when another item is under the cursor, in place of the
// [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnMark sets fn to run when the marks change, in place of the [MarkMsg].
func (m *Model) OnMark(fn func(MarkMsg) tea.Cmd) *Model { m.onMark = fn; return m }

// FocusFrom has the finder take its focus from f, the model's focus, which the
// program also gives to its Root with [bloom.WithFocus]. Without it, only
// [Model.Focus] and [Model.Blur] change the focus.
func (m *Model) FocusFrom(f *bloom.Focus) *Model {
	m.focus = f
	m.focusParts()
	return m
}

// Focus focuses the finder.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	m.focusParts()
	return nil
}

// Blur takes the focus from the finder.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
	m.focusParts()
}

// Focused reports whether the finder has the focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// focusParts focuses or blurs the query and the rows, to follow the finder. With the
// model's focus, they always have it, and whether it reaches them depends on the node
// around them (see [bloom.Context.Focus]).
func (m *Model) focusParts() {
	if m.detached { // the keys come from elsewhere
		m.in.Blur()
		m.rows.Focus()
		return
	}
	if m.focus != nil || m.focused {
		m.in.Focus()
		m.rows.Focus()
		return
	}
	m.in.Blur()
	m.rows.Blur()
}

// Query returns what's typed.
func (m *Model) Query() string { return m.in.Value() }

// SetQuery replaces what's typed. Return the command it returns from the program's
// Update, because many items are matched in the background.
func (m *Model) SetQuery(s string) tea.Cmd {
	m.in.SetValue(s)
	m.moved = false
	return m.rematch()
}

// edited runs when the user changes the query.
func (m *Model) edited() tea.Cmd {
	if m.term() == m.asked && m.stopMatch == nil && !m.stale {
		return nil // only spaces at its ends changed
	}
	m.moved = false
	return m.rematch()
}

// term returns the query without the spaces at its ends.
func (m *Model) term() string { return strings.TrimSpace(m.in.Value()) }

// SetItems replaces the items, and ends the [Model.Load] if there is one. Marks stay
// on the items that are still there. Return the command it returns from the program's
// Update.
func (m *Model) SetItems(items ...Item) tea.Cmd {
	m.Stop()
	if old := m.marks; len(old) > 0 {
		m.marks = make(map[string]mark, len(old))
		for i := range items {
			k := items[i].key()
			if mk, ok := old[k]; ok {
				m.marks[k] = mark{items[i], mk.n}
			}
		}
	}
	return m.replace(slices.Clone(items))
}

func (m *Model) replace(items []Item) tea.Cmd {
	m.items = items
	return m.rematch()
}

// Len returns how many items there are.
func (m *Model) Len() int { return len(m.items) }

// Matches returns how many items the query matches. While many are being matched in the
// background, that's how many the query before it did.
func (m *Model) Matches() int { return m.rows.Len() }

// Matching reports whether items are being matched in the background. What shows is then for
// the query before.
func (m *Model) Matching() bool { return m.stopMatch != nil }

// Cursor returns the item under the cursor. It returns false if there are no results.
func (m *Model) Cursor() (Item, bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return Item{}, false
	}
	return m.shown.items[m.shown.index(r.Index)], true
}

// SetCursor puts the cursor on the item with the given key, and reports whether it's
// among the results.
func (m *Model) SetCursor(k string) bool {
	if !m.rows.SetCursor(k) {
		return false
	}
	m.moved = true
	return true
}

// Step moves the cursor by n results, down or if n is negative, up. Return the command it
// returns from the program's Update.
func (m *Model) Step(n int) tea.Cmd { return m.rows.Step(n) }

// Marked returns the marked items, in the order they were marked. They can include
// some that the query doesn't match.
func (m *Model) Marked() []Item {
	ms := slices.SortedFunc(maps.Values(m.marks), func(a, b mark) int { return cmp.Compare(a.n, b.n) })
	items := make([]Item, len(ms))
	for i := range ms {
		items[i] = ms[i].item
	}
	return items
}

// SetMarked marks the items with the given keys, in that order, and no others. It
// needs [Model.Multiple].
func (m *Model) SetMarked(keys ...string) *Model {
	clear(m.marks)
	if !m.multiple || len(keys) == 0 {
		return m
	}
	at := make(map[string]int, len(keys))
	for i, k := range keys {
		at[k] = i
	}
	for i := range m.items {
		k := m.items[i].key()
		if n, ok := at[k]; ok {
			m.marks[k] = mark{m.items[i], m.markSeq + n}
		}
	}
	m.markSeq += len(keys)
	return m
}

// show shows r.
func (m *Model) show(r *results) tea.Cmd {
	m.shown = r
	m.place()
	return m.follow()
}

// all returns the results without a query.
func (m *Model) all() *results { return &results{items: m.items, all: true} }

// place gives the results to the rows, and places the cursor. The cursor stays on the
// best one until the user moves it. After that it stays on its item, and the item
// stays in its place on the screen.
func (m *Model) place() {
	above := -1 // how many rows there are between the top and the cursor
	if r, ok := m.rows.Cursor(); ok && m.moved && m.frame != nil {
		v, _ := m.rows.Scrolled(m.frame())
		above = r.At - v.First
	}
	m.shown.reverse = m.reverse
	if !m.moved {
		m.rows.SetSource(nil) // so that they don't look for the item under the cursor
	}
	m.rows.SetSource(m.shown)
	if !m.moved {
		m.placing = true
		if m.reverse {
			m.rows.End()
		} else {
			m.rows.Home()
		}
		m.placing = false
	} else if r, ok := m.rows.Cursor(); ok && above >= 0 {
		m.rows.RevealFrom(max(r.At-above, 0))
	}
}

// follow tells the program if another item is under the cursor, and has it previewed.
func (m *Model) follow() tea.Cmd {
	it, ok := m.Cursor()
	var moved tea.Cmd
	switch {
	case !ok:
		m.told = ""
	case m.told != it.tag():
		m.told = it.tag()
		moved = emit(MoveMsg{m.id, it}, m.onMove)
	}
	return tea.Batch(moved, m.syncPreview())
}

// emit runs fn with msg, or if it's nil, sends msg.
func emit[M any](msg M, fn func(M) tea.Cmd) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// Pick picks the marked items, or the one under the cursor, as the key does. If the query is
// still being matched, it waits for what that finds.
func (m *Model) Pick() tea.Cmd {
	if m.stopMatch != nil {
		m.picking = true
		return nil
	}
	items := m.Marked()
	if len(items) == 0 {
		it, ok := m.Cursor()
		if !ok {
			return nil
		}
		items = []Item{it}
	}
	return emit(PickMsg{m.id, items}, m.onPick)
}

// toggle marks the item under the cursor, or takes its mark off. The cursor then goes
// on by n results.
func (m *Model) toggle(n int) tea.Cmd {
	it, ok := m.Cursor()
	if !ok {
		return nil
	}
	if _, on := m.marks[it.key()]; on {
		delete(m.marks, it.key())
	} else {
		m.mark(it)
	}
	if m.reverse {
		n = -n
	}
	return tea.Batch(m.marked(), m.rows.Step(n))
}

func (m *Model) mark(it Item) {
	m.markSeq++
	m.marks[it.key()] = mark{it, m.markSeq}
}

// toggleAll marks all results, or if they're all marked, takes their marks off.
func (m *Model) toggleAll() tea.Cmd {
	src := m.shown
	n := src.Len()
	if n == 0 {
		return nil
	}
	all := true
	for j := range n {
		it := &src.items[src.index(j)]
		if _, on := m.marks[it.key()]; !on {
			all = false
			break
		}
	}
	for j := range n {
		if m.reverse {
			j = n - 1 - j
		}
		it := src.items[src.index(j)]
		_, on := m.marks[it.key()]
		switch {
		case all:
			delete(m.marks, it.key())
		case !on:
			m.mark(it)
		}
	}
	return m.marked()
}

func (m *Model) marked() tea.Cmd { return emit(MarkMsg{m.id, m.Marked()}, m.onMark) }

// clickMark marks the item with key k, whose mark was clicked.
func (m *Model) clickMark(k string) tea.Cmd {
	if !m.SetCursor(k) {
		return nil
	}
	return tea.Batch(m.toggle(0), m.follow())
}

// km returns the finder's keys in effect. It updates those of the query first if they
// changed.
func (m *Model) km() *KeyMap {
	if m.keys.Sync() {
		m.syncInput()
	}
	return m.keys.Get()
}

// syncInput gives the query the finder's keys, which go before its own. Help leaves the
// query's editing keys out, because users expect them anyway.
func (m *Model) syncInput() {
	km := m.keys.Get()
	ik := input.DefaultTextKeyMap()
	ik.Submit, ik.Accept = ik.Submit.WithDisabled(true), ik.Accept.WithDisabled(true)
	key.Each(&ik, func(b *key.Binding) { *b = b.WithHidden() })
	ik.Clear = km.Clear
	step := func(n func() int) func() tea.Cmd {
		return func() tea.Cmd { return m.rows.Step(n()) }
	}
	multiple := func() bool { return m.multiple }
	m.in.KeyMap(ik).Intercept(
		key.Do(km.Up, step(func() int { return -1 })),
		key.Do(km.Down, step(func() int { return 1 })),
		key.Do(km.PageUp, step(func() int { return -m.rows.Page() })),
		key.Do(km.PageDown, step(m.rows.Page)),
		key.Do(km.Mark, func() tea.Cmd { return m.toggle(1) }).When(multiple),
		key.Do(km.MarkBack, func() tea.Cmd { return m.toggle(-1) }).When(multiple),
		key.Do(km.MarkAll, m.toggleAll).When(multiple),
		key.Do(km.Pick, m.Pick),
		key.Do(km.Preview, func() tea.Cmd { return m.split.Toggle(nav.SplitSecond) }).When(func() bool { return m.previewer != nil }),
		key.Do(km.PreviewUp, func() tea.Cmd { return m.scrollPreview(-1) }).When(m.previewScrolls),
		key.Do(km.PreviewDown, func() tea.Cmd { return m.scrollPreview(1) }).When(m.previewScrolls),
	)
}

// handlers returns the bindings of the finder's node, which come after those of the
// query.
func (m *Model) handlers() []key.Handler {
	if m.detached {
		return nil
	}
	return []key.Handler{key.Do(m.km().Cancel, func() tea.Cmd {
		m.picking = false
		return emit(CancelMsg{m.id}, m.onCancel)
	})}
}

// HandleKey handles key press k while the finder has the focus, and reports whether it
// used the key. f is the frame on screen. Use it only in a program that routes keys
// itself, rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if m.detached || !m.Focused() {
		return nil, false
	}
	hs := m.handlers()
	if cmd, used := m.in.HandleKey(k, f); used {
		return cmd, true
	}
	return key.Run(k, hs...)
}

// Update handles the finder's own messages, and reports whether it used msg. They are
// the items that it loads, what it matches in the background, previews, and text that
// the terminal pastes. f is the frame on screen. Pass it every message.
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	cmd, used := m.update(msg, f)
	// The setters can change what's under the cursor too.
	return tea.Batch(cmd, m.follow()), used
}

func (m *Model) update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case fedMsg:
		if msg.id != m.id {
			return nil, false
		}
		if msg.seq != m.loadSeq {
			return nil, true
		}
		return m.fed(msg), true
	case rankedMsg:
		if msg.id != m.id {
			return nil, false
		}
		if msg.seq != m.matchSeq {
			return nil, true
		}
		return m.matched(msg), true
	}
	if cmd, used := m.updatePreview(msg); used {
		return cmd, true
	}
	if cmd, used := m.spinner.Update(msg); used {
		return cmd, true
	}
	if !m.detached && m.Focused() {
		return m.in.Update(msg, f)
	}
	return nil, false
}
