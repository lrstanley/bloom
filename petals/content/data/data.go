// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Model shows one or more documents as a tree that folds, with a cursor over
// its values, a filter typed into a line above them, and the path of the value
// under the cursor below them. It lays out only the rows in sight. Make one with
// [New].
type Model struct {
	// sh handles the filter, the focus and the frame around the rows. rows
	// is the same collection as sh.Rows, for short.
	sh   *shell.Model
	rows *collection.Model

	docs []*node
	top  []row // the rows of docs (see [node.Len])
	// hidden is the only document, while its values are the top level of rows
	// and it has no row of its own.
	hidden *node

	syntax   Syntax
	noGuides bool
	look     Look
	boxed    bool
	noPath   bool
	levels   int

	styles styled.Styles[Styles]
	drawn  Styles      // the styles of the last layout, which its rows are drawn with
	method ansi.Method // how the terminal measures text, as of the last layout
	inks   inks
	keys   key.Keys[KeyMap]
	frame  func() *bloom.Frame // returns the frame on screen, once laid out

	found found

	path        *nav.Breadcrumbs[string]
	copied      string // what was copied last, "path" or "value"
	copiedUntil time.Time
	now         func() time.Time // time.Now, but for tests

	onMove, onActivate func(Event) tea.Cmd
	onCopy             func(text string) tea.Cmd
}

// New returns an explorer of docs, usually one document, such as [ParseJSON]
// returns. It starts focused, with the cursor on the first row, the values at
// the top of each document showing and those inside them folded, and a filter
// that / opens.
func New(docs ...Node) *Model {
	m := &Model{
		keys:   key.NewKeys(DefaultKeyMap()),
		levels: 1,
		onCopy: tea.SetClipboard,
		now:    time.Now,
		frame:  func() *bloom.Frame { return nil },
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, !m.noGuides) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.drawn = m.styles.Get()
	// The explorer places the rows' scrollbar itself, and draws their indent
	// and arrows as part of their content.
	m.rows = collection.New(nil).HideScrollbar(true).SkipDisabled(true).
		Matcher(m.matcher).
		Render(m.content).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.rows() }).
		OnMove(m.moved).
		OnActivate(func(e collection.Event) tea.Cmd {
			return emit(m.event(rowOf(e.Source, e.Index).of), m.onActivate, func(e Event) tea.Msg { return ActivateMsg{e} })
		}).
		OnExpand(func(collection.ExpandMsg) tea.Cmd { return nil })
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.filterStyles() }, m.matchSuffix)
	m.sh.FilterRows = m.filterRows
	m.sh.Filter.Placeholder(".path, select(…) or text").
		Marks(func(style.Scope) func(int, string) []bloom.Mark { return m.drawn.Tokens.marks })
	m.path = nav.NewBreadcrumbs[string]().
		StylesFunc(func(style.Scope) nav.BreadcrumbsStyles { return m.drawn.Path }).
		OnGo(func(msg nav.CrumbMsg[string]) tea.Cmd {
			if !m.rows.SetCursor(msg.Value) {
				return nil
			}
			return m.sendMove()
		})
	return m.SetID(bloom.NewID("data")).SetNodes(docs...)
}

// ID returns the explorer's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.sh.ID }

// SetID sets the explorer's ID, in place of the one [New] made. Use it to give
// the explorer an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.sh.SetID(id)
	m.path.SetID(id.Sub("path"))
	return m
}

// ListID returns the ID of the [bloom.List] that holds the rows, for use with
// [bloom.Frame.List].
func (m *Model) ListID() bloom.ID { return m.rows.ListID() }

// SetNodes replaces the documents. The nodes aren't copied, so don't change them
// while they show.
//
// The cursor and what's expanded stay with their paths, so a document that's
// read again keeps its place. If the value under the cursor is gone, the cursor
// goes to the nearest value above it that's still there. A document that wasn't
// there before is expanded as [Model.ExpandTo] says.
func (m *Model) SetNodes(docs ...Node) *Model {
	was, cur := m.docs, m.cursor()
	now := make([]*node, len(docs))
	for i := range docs {
		now[i] = &node{m: m, of: &docs[i], index: i}
	}
	var open []string
	for n := range opened(was) {
		if to, there := n.follow(now); there {
			open = append(open, to.id())
		}
	}
	for _, d := range now[min(len(was), len(now)):] {
		open = branches(open, d, m.levels)
	}
	if cur != nil {
		cur, _ = cur.follow(now)
	}
	m.load(now, open, cur)
	return m
}

// load shows docs, with the branches with IDs open expanded, and the cursor on
// cur if it isn't nil.
func (m *Model) load(docs []*node, open []string, cur *node) {
	// Fold everything first. The collection would otherwise look through all of
	// docs for what's expanded, which would make a node for every value.
	var shut []string
	for n := range opened(m.docs) {
		shut = append(shut, n.id())
	}
	m.rows.SetExpandedKeys(false, shut...)

	m.docs, m.hidden = docs, nil
	var src collection.Source = &documents{m}
	if m.syntax == YAML && len(docs) == 1 && docs[0].branch() {
		m.hidden, src = docs[0], docs[0]
	}
	m.forget()
	if q := m.Query(); q != "" {
		m.find(q)
	}
	m.rows.SetSource(src)
	m.rows.SetExpandedKeys(true, open...)
	m.rest(cur)
	m.sh.Counted()
}

// rest moves the cursor to n, or the nearest node above it that shows. It stays
// where it is if n is nil.
func (m *Model) rest(n *node) {
	for ; n != nil; n = n.parent {
		if m.rows.SetCursor(n.id()) {
			return
		}
	}
}

// Syntax sets how the values are written. The default is [JSON].
//
// It's how they look, and not how the document was read, so a YAML file can show
// as JSON, and JSON as YAML.
func (m *Model) Syntax(s Syntax) *Model {
	if s == m.syntax {
		return m
	}
	m.syntax = s
	var open []string
	for n := range opened(m.docs) {
		open = append(open, n.id())
	}
	m.load(m.docs, open, m.cursor())
	return m
}

// Title sets the explorer's title, for example the name of the file. It goes on
// the top border of the [Styles] Frame if that has one, and otherwise on a line
// above the rows.
func (m *Model) Title(s string) *Model { m.sh.Title = s; return m }

// Info sets the text at the other end of the title's line, for example the size
// of the file.
func (m *Model) Info(s string) *Model { m.sh.Info = s; return m }

// Guides sets whether lines in the indent show how deep each row is. They're on
// by default.
func (m *Model) Guides(on bool) *Model { m.noGuides = !on; m.styles.Reset(); return m }

// Look sets how the explorer marks the row under its cursor. The default is
// [Bar].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Boxed sets whether the explorer is in a box. The box has the title and the
// info on its top border, and the scrollbar on its right border. Its border is
// brighter while the explorer has the focus. The box also applies to styles set
// with [Model.Styles] and [Model.StylesFunc].
func (m *Model) Boxed(on bool) *Model { m.boxed = on; m.styles.Refresh(); return m }

// HidePath sets whether the line under the rows, with the path of the value under
// the cursor, is left out. The path can still be copied.
func (m *Model) HidePath(hide bool) *Model { m.noPath = hide; return m }

// HideScrollbar sets whether the scrollbar is left out of the explorer's layout.
// Use it to place [Model.Scrollbar] somewhere else.
func (m *Model) HideScrollbar(hide bool) *Model { m.sh.NoScrollbar = hide; return m }

// Empty sets the text that shows when there are no documents. hint shows under
// it, and says what to do about it. An empty hint shows nothing.
func (m *Model) Empty(text, hint string) *Model { m.sh.Empty, m.sh.EmptyHint = text, hint; return m }

// EmptyView sets fn to return what shows in place of the rows while there are
// none, such as a [bloomfx.dev/petals/feedback/blank.Slate] with a button. query
// is what the filter has, or "" without a filter. If fn returns nil, the text of
// [Model.Empty] shows, or with a filter, that nothing matches. fn runs each time
// the explorer is drawn without rows.
//
// With [Model.FocusFrom], the keys of the view work only while the explorer has the
// focus. Don't give the view a focus of its own, or the focus is lost with it
// once there are documents.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model {
	m.sh.EmptyView = fn
	return m
}

// Styles sets how the explorer looks, in place of the styles of its [Model.Look]
// and [Model.Guides]. The styles stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the explorer's styles, in place of those of its
// [Model.Look] and [Model.Guides]. It is called each time the explorer is drawn,
// with the theme and the layer it's drawn on (see [bloom.Context.Theme]). If the
// styles are slow to build, fn should keep them until what they're built from
// changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the explorer's own keys, which are those of its filter, and those
// that fold and copy.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys of the collection under the explorer. They move
// through the rows, and expand, collapse and activate them.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.sh.RowKeyMap(km); return m }

// Rebind has the explorer look its keys up in lk by their IDs. That covers its
// own keys, the rows', the filter's and the path's. Use it to apply the user's
// keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	m.path.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the explorer's node, after the
// explorer's own. They work while the explorer has focus, and help lists them
// with its own. While the filter is open, the letters they're bound to are typed
// into it instead.
func (m *Model) Keys(hs ...key.Handler) *Model { m.sh.Extra = append(m.sh.Extra, hs...); return m }

// Wrap sets whether moving one row past either end goes around to the other end.
func (m *Model) Wrap(on bool) *Model { m.rows.Wrap(on); return m }

// Free sets whether the wheel and the scrollbar scroll the rows without moving
// the cursor. The cursor then stays where it is until it next moves. By default,
// they take the cursor along.
func (m *Model) Free(on bool) *Model { m.rows.Free(on); return m }

// OnMove sets fn to run when the cursor moves onto another value. Without it,
// the explorer sends a [MoveMsg].
func (m *Model) OnMove(fn func(e Event) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when a value that can't be expanded is activated, by
// enter or a click. Without it, the explorer sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(e Event) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnCopy sets fn to run with the text to copy, in place of [tea.SetClipboard],
// which asks the terminal to copy it. Use it to write to the system's clipboard
// too, for example. A nil fn restores the default.
func (m *Model) OnCopy(fn func(text string) tea.Cmd) *Model {
	if fn == nil {
		fn = tea.SetClipboard
	}
	m.onCopy = fn
	return m
}

// FocusFrom has the explorer take its focus from f, the model's focus. The
// explorer is focused while f has its ID. This also makes its node focusable, so
// [bloom.Root] routes keys to it only while it's focused, and a click focuses it
// if the Root has [bloom.WithFocus].
//
// Without it, the explorer keeps its own focus, which only [Model.Focus] and
// [Model.Blur] change. It is then drawn focused only while the focus reaches it
// as well (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.sh.FocusFrom(f); return m }

// Focus focuses the explorer.
func (m *Model) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the explorer.
func (m *Model) Blur() { m.sh.Blur() }

// Focused reports whether the explorer has focus.
func (m *Model) Focused() bool { return m.sh.Focused() }

// Collection returns the collection under the explorer. Use it for what the
// explorer has no method for, for example to move the cursor with
// [collection.Model.Step]. Set the collection's keys, styles, source, rendering
// and hooks through the explorer instead.
func (m *Model) Collection() *collection.Model { return m.rows }

// Event identifies a value that something happened to.
type Event struct {
	// ID is the explorer's ID.
	ID bloom.ID
	// Doc is which document the value is in, from 0.
	Doc int
	// Path is where in the document it is, for example
	// ".spec.containers[0].image". The document itself is ".". A key that isn't
	// a plain name goes in brackets, as in `.labels["app.kubernetes.io/name"]`.
	// The path is also an expression that finds the value, in the filter and in
	// jq. If an object has the same key twice, it finds the last one, as jq does.
	Path string
	// Node is the value.
	Node Node
}

// MoveMsg is sent when the cursor moves onto another value, unless
// [Model.OnMove] is set.
type MoveMsg struct{ Event }

// ActivateMsg is sent when a value that can't be expanded is activated, unless
// [Model.OnActivate] is set.
type ActivateMsg struct{ Event }

func (m *Model) event(n *node) Event {
	return Event{ID: m.sh.ID, Doc: n.root().index, Path: n.String(), Node: *n.of}
}

// emit runs fn with e. If fn is nil, it sends the message that msg makes from e.
func emit(e Event, fn func(Event) tea.Cmd, msg func(Event) tea.Msg) tea.Cmd {
	if fn != nil {
		return fn(e)
	}
	return func() tea.Msg { return msg(e) }
}

// cursor returns the node under the cursor, or nil.
func (m *Model) cursor() *node {
	if r, ok := m.rows.Cursor(); ok {
		return rowOf(r.Source, r.Index).of
	}
	return nil
}

// Cursor returns the value under the cursor, and whether there is one.
func (m *Model) Cursor() (Event, bool) {
	n := m.cursor()
	if n == nil {
		return Event{}, false
	}
	return m.event(n), true
}

func (m *Model) sendMove() tea.Cmd {
	n := m.cursor()
	if n == nil {
		return nil
	}
	return emit(m.event(n), m.onMove, func(e Event) tea.Msg { return MoveMsg{e} })
}

func (m *Model) moved(collection.Event) tea.Cmd {
	m.showEnd()
	return m.sendMove()
}

// showEnd scrolls to the end when the cursor is on the last row it can rest on.
// The brackets after that would otherwise never be in sight.
func (m *Model) showEnd() {
	c, ok := m.rows.Cursor()
	n := m.rows.Len()
	if !ok || c.At == n-1 {
		return
	}
	for j := c.At + 1; j < n; j++ {
		if r := m.rows.Row(j); !r.Item.Disabled {
			return
		}
	}
	f := m.frame()
	if v, drawn := m.rows.Scrolled(f); drawn && n-v.Visible > v.First {
		m.rows.ScrollTo(min(n-v.Visible, c.At), f)
	}
}

// Reveal moves the cursor to the first value that path finds in document doc, and
// expands what it's in. path is the Path of an [Event], or any other expression
// of the filter. It reports whether there's such a value, and doesn't run OnMove.
// A filter that leaves the value out is cleared.
func (m *Model) Reveal(doc int, path string) bool {
	if doc < 0 || doc >= len(m.docs) {
		return false
	}
	e, err := parse(path)
	if err != nil {
		return false
	}
	ns, err := e.results(m.docs[doc : doc+1])
	if err != nil || len(ns) == 0 {
		return false
	}
	n := ns[0]
	if m.Query() != "" && !n.within() && !n.above {
		m.ClearFilter()
	}
	var open []string
	for p := n.parent; p != nil; p = p.parent {
		open = append(open, p.id())
	}
	m.rows.SetExpandedKeys(true, open...)
	return m.rows.SetCursor(n.id())
}

// branches appends the IDs of n and the nodes inside it that can be expanded to
// ids, down to levels deep. With levels less than 0, it appends all of them.
func branches(ids []string, n *node, levels int) []string {
	if levels == 0 || !n.branch() {
		return ids
	}
	ids = append(ids, n.id())
	for i := range n.of.Children {
		if len(n.of.Children[i].Children) > 0 {
			ids = branches(ids, n.children()[i], levels-1)
		}
	}
	return ids
}

// ExpandTo expands each document down to levels deep, and folds what's deeper.
// With 0, only a row for each document shows, and with 1, the default, the
// values at its top do too. A negative number expands everything. Documents set
// later start out expanded as far (see [Model.SetNodes]).
func (m *Model) ExpandTo(levels int) *Model {
	m.levels = levels
	var open []string
	for _, d := range m.docs {
		open = branches(open, d, levels)
	}
	m.load(m.docs, open, m.cursor())
	return m
}

// ExpandInside expands the value under the cursor, and everything inside it. On a
// value that can't be expanded, it expands what the value is in.
func (m *Model) ExpandInside() {
	if n := m.around(); n != nil {
		m.rows.SetExpandedKeys(true, branches(nil, n, -1)...)
	}
}

// CollapseInside folds the value under the cursor, and everything inside it. On a
// value that isn't expanded, it folds what the value is in, and moves the cursor
// there.
func (m *Model) CollapseInside() {
	n := m.cursor()
	if n != nil && (!n.branch() || !n.open()) && n.parent != nil {
		n = n.parent
	}
	if n == nil {
		return
	}
	var shut []string
	for k := range opened([]*node{n}) {
		shut = append(shut, k.id())
	}
	cur := m.cursor()
	m.rows.SetExpandedKeys(false, shut...)
	if !m.rows.SetCursor(n.id()) {
		m.rows.SetCursor(cur.id()) // n has no row of its own
	}
}

// around returns the node under the cursor, or if it can't be expanded, the one
// it's in.
func (m *Model) around() *node {
	n := m.cursor()
	if n != nil && !n.branch() && n.parent != nil {
		return n.parent
	}
	return n
}

// CopyPath copies the path of the value under the cursor, as [Event] has it. The
// line under the rows says so for a moment.
func (m *Model) CopyPath() tea.Cmd {
	n := m.cursor()
	if n == nil {
		return nil
	}
	return m.copy("path", n.String())
}

// CopyValue copies the value under the cursor: the text of a string without its
// quotes, a number as it's written, or an object or array as JSON. The line under
// the rows says so for a moment.
func (m *Model) CopyValue() tea.Cmd {
	n := m.cursor()
	if n == nil {
		return nil
	}
	return m.copy("value", n.of.text())
}

func (m *Model) copy(what, text string) tea.Cmd {
	m.copied, m.copiedUntil = what, m.now().Add(redraw.TipFor)
	return tea.Batch(m.onCopy(text), redraw.After(redraw.TipFor))
}

// Update handles a message, and reports whether it used it. f is the frame on
// screen. It uses text that the terminal pastes into the open filter, so pass it
// every message. It ignores key presses, which reach the explorer's node through
// [bloom.Root.Update], or [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	cmd, used := m.sh.Update(msg, f)
	if used {
		return cmd, true
	}
	return m.path.Update(msg, f)
}

// HandleKey handles key press k with the explorer's keys, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program that
// routes keys itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if m.path.Menu().IsOpen() {
		return m.path.HandleKey(k, f)
	}
	return m.sh.HandleKey(k, f, m.handlers)
}

// Filterable sets whether / opens the filter. It's on by default. Turning it off
// clears the filter.
func (m *Model) Filterable(on bool) *Model { m.sh.SetFilterable(on); return m }

// Filter shows only the values that query finds, and what they're in, expanded.
// Clearing the filter puts back what was expanded.
//
// A query that starts with a dot or "select(" is an expression, such as
// ".items[] | select(.replicas > 1)". Any other query is text to find in keys and
// values. The package's documentation says what each can do.
//
// The filter's line shows query, but isn't opened for typing.
func (m *Model) Filter(query string) *Model { m.sh.SetFilter(query); return m }

// Query returns the filter's query.
func (m *Model) Query() string { return m.rows.Query() }

// Matches returns how many values the filter found, or 0 without a query. It
// doesn't count what they're in.
func (m *Model) Matches() int {
	if m.Query() == "" {
		return 0
	}
	return m.found.n
}

// FilterErr returns what's wrong with the filter's expression, or nil. While
// there's something wrong, the filter keeps showing what it last found. The end
// of its line says what's wrong.
func (m *Model) FilterErr() error {
	if m.Query() == "" {
		return nil
	}
	return m.found.err
}

// Filtering reports whether the filter is open for typing.
func (m *Model) Filtering() bool { return m.sh.Filtering() }

// OpenFilter opens the filter for typing, as / does.
func (m *Model) OpenFilter() *Model { m.sh.OpenFilter(); return m }

// ApplyFilter closes the filter for typing and keeps what it shows, as enter
// does while typing. The keys then move through the rows again.
func (m *Model) ApplyFilter() *Model { m.sh.ApplyFilter(); return m }

// ClearFilter clears the filter and closes it, as esc does. The cursor stays on
// its value, or goes to the nearest value above it that still shows.
func (m *Model) ClearFilter() *Model { m.sh.ClearFilter(); return m }

// filterRows filters the rows by query. The collection would move the cursor to
// the first row once the query is empty.
func (m *Model) filterRows(query string) {
	cur := m.cursor()
	m.rows.Filter(query)
	if query == "" {
		m.rest(cur)
	}
}

// found is what the filter found.
type found struct {
	// n is how many nodes were found, and ids are their keys, which is what the
	// collection asks for. marked are the nodes with hit or above set.
	n      int
	ids    map[string]struct{}
	marked []*node
	expr   bool    // whether it was found by an expression
	text   *finder // finds the text in a row, to highlight it
	err    error
}

// matcher finds what query q does, and returns a function that tells the
// collection which items that is.
func (m *Model) matcher(q string) collection.MatchFunc {
	m.find(q)
	return func(id string, pos []int) (int, []int, bool) {
		_, ok := m.found.ids[id]
		return 0, pos, ok
	}
}

// forget drops what the filter found.
func (m *Model) forget() {
	for _, n := range m.found.marked {
		n.hit, n.above = false, false
	}
	m.found = found{}
}

// find finds what query q does. If q isn't a valid expression, it keeps what the
// last one found, so that the rows don't jump around while the next is typed. If
// there was none, everything shows.
func (m *Model) find(q string) {
	ns, text, err := m.search(q)
	expr := isExpr(q)
	if err != nil {
		if m.found.expr {
			m.found.err = err
			return
		}
		ns = m.docs
	}
	m.forget()
	m.found = found{ids: make(map[string]struct{}, len(ns)), text: text, expr: expr, err: err}
	mark := func(n *node) {
		if !n.hit && !n.above {
			m.found.marked = append(m.found.marked, n)
		}
	}
	for _, n := range ns {
		if n.hit {
			continue // an expression can find the same value twice
		}
		mark(n)
		n.hit = true
		m.found.n++
		m.found.ids[n.id()] = struct{}{}
		for p := n.parent; p != nil && !p.above; p = p.parent {
			mark(p)
			p.above = true
		}
	}
	if m.hidden != nil && m.hidden.hit {
		// The document was found, but has no row to show it.
		for _, n := range m.hidden.children() {
			m.found.ids[n.id()] = struct{}{}
		}
	}
}

// search returns the nodes that query q finds, and for text, what finds it.
func (m *Model) search(q string) ([]*node, *finder, error) {
	if isExpr(q) {
		e, err := parse(q)
		if err != nil {
			return nil, nil, err
		}
		ns, err := e.results(m.docs)
		return ns, nil, err
	}
	t := newFinder(q)
	var ns []*node
	// Look through the values themselves, and make nodes only for what's found.
	var walk func(of *Node, at func() *node)
	walk = func(of *Node, at func() *node) {
		for i := range of.Children {
			c := &of.Children[i]
			if t.finds(c) {
				ns = append(ns, at().children()[i])
			}
			if len(c.Children) > 0 {
				walk(c, func() *node { return at().children()[i] })
			}
		}
	}
	for _, d := range m.docs {
		if t.finds(d.of) {
			ns = append(ns, d)
		}
		walk(d.of, func() *node { return d })
	}
	return ns, t, nil
}

// matchSuffix returns the text at the end of the filter's line: how many values
// it found, or what's wrong with the expression.
func (m *Model) matchSuffix() string {
	switch {
	case m.found.err != nil:
		return m.found.err.Error()
	case m.found.n == 1:
		return "1 match"
	}
	return strconv.Itoa(m.found.n) + " matches"
}

// finder finds a query's text in a key and a value.
type finder struct {
	match collection.MatchFunc
	// joined is set to look in the key and the value as one text, "key: value",
	// so that the query's words can be in either.
	joined bool
	buf    []int
}

func newFinder(q string) *finder {
	if s, ok := strings.CutPrefix(q, `"`); ok {
		return &finder{match: match.Phrase(strings.TrimSuffix(s, `"`)), joined: true}
	}
	return &finder{match: collection.Contains(q), joined: strings.ContainsAny(q, ": \t")}
}

const between = ": "

// finds reports whether the text is in n's key or value.
func (f *finder) finds(n *Node) bool {
	try := func(s string) bool {
		if s == "" {
			return false
		}
		_, pos, ok := f.match(s, f.buf[:0])
		f.buf = pos
		return ok
	}
	if f.joined && n.Key != "" {
		return try(n.Key + between + n.Value)
	}
	return try(n.Key) || try(n.Value)
}

// where returns where the text is in key and value, as offsets into each.
func (f *finder) where(k, v string) (inKey, inValue []int) {
	if f == nil {
		return nil, nil
	}
	if !f.joined || k == "" {
		if k != "" {
			_, inKey, _ = f.match(k, nil)
		}
		_, inValue, _ = f.match(v, nil)
		return inKey, inValue
	}
	_, pos, _ := f.match(k+between+v, nil)
	i, _ := slices.BinarySearch(pos, len(k))
	inKey, pos = pos[:i], pos[i:]
	for _, p := range pos {
		if p >= len(k)+len(between) {
			inValue = append(inValue, p-len(k)-len(between))
		}
	}
	return inKey, inValue
}
