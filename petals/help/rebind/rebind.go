// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Change is a binding whose keys the user changed or reset.
type Change struct {
	// ID is the binding's ID.
	ID string
	// Keys are the keys it has now, and Was the ones it had. A binding without keys is
	// turned off.
	Keys, Was []string
	// Unset is set if Keys are the default ones. Take the ID out of the config file then,
	// rather than writing Keys to it.
	Unset bool
}

// ChangeMsg reports what the user changed. An editor sends it when [Model.OnChange] isn't
// set.
type ChangeMsg struct {
	// ID is the editor's ID.
	ID bloom.ID
	// Changes has one for each binding. It's more than one for a swap, for a reset of
	// a widget, and when one of those is undone.
	Changes []Change
}

// mode is what has the keys.
type mode uint8

const (
	rowsMode   mode = iota
	searchMode      // the search is typed
	recordMode      // the next keys are recorded
	typeMode        // a key is typed as text
	askMode         // what to do about a key that's taken
)

// Model is a keybinding editor: the bindings of a program, whose keys the user changes. Make
// one with [New].
type Model struct {
	saver

	id      bloom.ID
	km      *key.Map
	version uint64 // of km, as of the last refresh
	title   string
	only    func(key.Binding) bool
	named   []named // by [Model.Group]

	groups []*group
	rows   []*row
	byID   map[string]*row
	scopes [][]key.Binding // those of them that work at the same time, by default

	list   *collection.Model
	search *input.Text
	typed  *input.Text

	boxed    bool
	noFooter bool
	hideIDs  bool
	wait     time.Duration
	empty    func(query string) bloom.Child

	// What's shown, which refresh makes.
	entries   []entry
	clashes   int // how many keys more than one binding has
	sizes     sizes
	method    ansi.Method // how the terminal measures text, as of the last layout
	query     string
	before    string          // the binding the cursor was on, if the search finds none
	stay      map[string]bool // what the search found before a key changed
	onlyBound bool            // only what's rebound

	focus   *bloom.Focus
	focused bool
	mode    mode
	pick    int // which of the keys under the cursor, or how many there are for the "+"
	rec     recording
	ask     question

	done, undone []step
	note         note

	onChange func(ChangeMsg) tea.Cmd
	keys     key.Keys[KeyMap]
	rowKeys  key.Keys[collection.KeyMap]
	extra    []key.Handler
	styles   styled.Styles[Styles]
	now      func() time.Time
}

// New returns an editor of the bindings that are registered with [key.Register], whose keys
// it changes in km. That's the keymap the program gave its Root with [bloom.WithKeymap], so
// that each change takes effect at once. If km is nil, the editor makes one (see
// [Model.Map]). It starts focused.
//
// [bloom.WithKeymap]: https://pkg.go.dev/bloomfx.dev/bloom#WithKeymap
// [key.Register]: https://pkg.go.dev/bloomfx.dev/bloom/key#Register
func New(km *key.Map) *Model {
	if km == nil {
		km = &key.Map{}
	}
	m := &Model{
		id:      bloom.NewID("rebind"),
		km:      km,
		wait:    time.Second,
		focused: true,
		keys:    key.NewKeys(DefaultKeyMap()),
		rowKeys: key.NewKeys(collection.DefaultKeyMap()),
		styles:  styled.New(DefaultStyles),
		now:     time.Now,
	}
	m.list = collection.New(nil).ActivateOnDoubleClick(true).
		Render(m.render).
		StylesFunc(func(style.Scope) collection.Styles {
			st := m.styles.Get()
			return collection.Styles{Scrollbar: st.Scrollbar, ScrollbarHover: st.ScrollbarHover}
		}).
		OnMove(func(collection.Event) tea.Cmd { m.moved(); return nil }).
		OnActivate(func(collection.Event) tea.Cmd {
			if m.current() == nil {
				return nil // each click folded the widget, or unfolded it
			}
			return m.Change()
		})
	text := input.DefaultTextKeyMap()
	// The editor takes these itself.
	text.Submit, text.Clear = text.Submit.WithDisabled(true), text.Clear.WithDisabled(true)
	m.search = input.NewText().KeyMap(text).Prefix("/").Placeholder("search keys").
		StylesFunc(func(style.Scope) input.Styles { return m.styles.Get().Search }).
		OnChange(func(msg input.ChangeMsg) tea.Cmd { m.find(msg.Value); return nil })
	m.typed = input.NewText().KeyMap(text).Placeholder("ctrl+s").
		StylesFunc(func(style.Scope) input.Styles { return m.styles.Get().Typed }).
		OnChange(func(input.ChangeMsg) tea.Cmd { m.rec.err = nil; return nil })
	m.SetID(m.id)
	m.Rebind(km)
	m.setMode(rowsMode)
	m.Load().top()
	return m
}

// Load reads the registered bindings and the keymap again, and forgets what could be undone.
// The editor does that by itself once the program changed the keymap, with the next message.
func (m *Model) Load() *Model {
	m.cancel()
	folded := map[string]bool{}
	for _, g := range m.groups {
		folded[g.prefix] = g.closed
	}
	m.read()
	for _, g := range m.groups {
		g.closed = folded[g.prefix]
	}
	m.done, m.undone = nil, nil
	m.measure()
	m.reread()
	return m
}

// Map returns the keymap that the editor changes.
func (m *Model) Map() *key.Map { return m.km }

// Overrides returns the keys of the bindings that aren't the default ones, by ID, as
// [key.NewMap] takes them. It's what goes in a config file.
//
// [key.NewMap]: https://pkg.go.dev/bloomfx.dev/bloom/key#NewMap
func (m *Model) Overrides() map[string][]string { return m.km.Overrides() }

// Only has the editor list just the bindings that fn reports true for. A program registers
// those of each package it imports, so leave out the widgets that it doesn't show:
//
//	m.Only(func(b key.Binding) bool { return !strings.HasPrefix(b.ID, "editor.") })
//
// The editor doesn't warn about a key that one of the others has.
func (m *Model) Only(fn func(b key.Binding) bool) *Model {
	m.only = fn
	m.Load().top()
	return m
}

// Group titles the bindings whose IDs start with prefix and a dot, such as "app". By default
// that's the prefix with a capital letter. Groups that have a title here come before the
// others, in the order they got it.
func (m *Model) Group(prefix, title string) *Model {
	m.named = slices.DeleteFunc(m.named, func(n named) bool { return n.prefix == prefix })
	m.named = append(m.named, named{prefix: prefix, title: title})
	m.Load().top()
	return m
}

// Fold folds or unfolds the bindings whose IDs start with prefix and a dot.
func (m *Model) Fold(prefix string, folded bool) *Model {
	for _, g := range m.groups {
		if g.prefix == prefix {
			g.closed = folded
		}
	}
	m.refresh()
	m.moved() // if the cursor's row isn't there anymore
	return m
}

// Wait sets how long a recording waits for another key, in case it's a sequence such as
// "g g". The default is a second.
func (m *Model) Wait(d time.Duration) *Model { m.wait = max(d, 0); return m }

// ID returns the editor's ID, which is also that of its node.
func (m *Model) ID() bloom.ID { return m.id }

// SetID replaces the ID that [New] made.
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.list.SetID(id.Sub("rows"))
	m.search.SetID(id.Sub("search"))
	m.typed.SetID(id.Sub("typed"))
	return m
}

// Title sets the title. It goes on the box's edge if there's one, and otherwise before the
// search.
func (m *Model) Title(s string) *Model { m.title = s; return m }

// Boxed draws a box around the editor.
func (m *Model) Boxed(boxed bool) *Model { m.boxed = boxed; return m }

// Footer sets whether the ID and the default keys of the binding under the cursor show at the
// bottom. It's on by default.
func (m *Model) Footer(on bool) *Model { m.noFooter = !on; return m }

// ShowIDs sets whether the IDs of the bindings show beside their labels, where there's room.
// It's on by default.
func (m *Model) ShowIDs(on bool) *Model { m.hideIDs = !on; return m }

// EmptyView sets fn to draw what shows when there are no bindings to show. query is what
// they're searched for, or empty.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model { m.empty = fn; return m }

// Styles sets how the editor looks, whatever the theme.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles for the theme and the layer the editor is drawn on.
// Start from [DefaultStyles].
//
// fn runs each time the editor is drawn.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the editor's own keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys that move the cursor. Of the collection's keys, those that
// activate, expand and select aren't used.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model {
	m.rowKeys.Set(km)
	m.applyKeys()
	return m
}

// Rebind has the editor look up its own keys in lk by their IDs. By default it looks in the
// keymap that it changes, so that its own keys can be changed too.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.rowKeys.Use(lk)
	m.search.Rebind(lk)
	m.typed.Rebind(lk)
	m.applyKeys()
	return m
}

// Keys sets the program's own handlers, after the editor's. They get only the keys that it
// doesn't use. Calling Keys again replaces them.
func (m *Model) Keys(hs ...key.Handler) *Model { m.extra = hs; return m }

// OnChange sets fn to run when the user changes or resets a binding. Without it, the editor
// sends a [ChangeMsg].
func (m *Model) OnChange(fn func(ChangeMsg) tea.Cmd) *Model { m.onChange = fn; return m }

// Modified returns the IDs of the bindings that are rebound, in order.
func (m *Model) Modified() []string {
	var out []string
	for _, r := range m.rows {
		if r.set {
			out = append(out, r.b.ID)
		}
	}
	return out
}

// Cursor returns the ID of the binding under the cursor. It reports false while the cursor is
// on a widget's row, or there's nothing to show.
func (m *Model) Cursor() (id string, ok bool) {
	if r := m.current(); r != nil {
		return r.b.ID, true
	}
	return "", false
}

// SetCursor moves the cursor to the binding with the given ID, and unfolds its widget. It
// reports false if the binding isn't listed, or if a search leaves it out.
func (m *Model) SetCursor(id string) bool {
	r := m.byID[id]
	if r == nil {
		return false
	}
	if r.g.closed && !m.filtered() {
		r.g.closed = false
		m.refresh()
	}
	ok := m.list.SetCursor(id)
	m.moved()
	return ok
}

// FocusFrom has the editor take its focus from f, the model's focus. It has one tab stop, and
// with [bloom.WithFocus], tab and a click can focus it. Without FocusFrom, it keeps its own
// focus.
//
// [bloom.WithFocus]: https://pkg.go.dev/bloomfx.dev/bloom#WithFocus
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; m.focusParts(); return m }

// Focus focuses the editor.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	m.focusParts()
	return nil
}

// Blur takes the focus from the editor, and ends a recording.
func (m *Model) Blur() {
	m.cancel()
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
	m.focusParts()
}

// Focused reports whether the editor has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// setMode gives the keys to what md says.
func (m *Model) setMode(md mode) {
	m.mode = md
	m.focusParts()
	m.applyKeys()
}

// focusParts focuses the part that has the keys while the editor has the focus. With the
// model's focus, the editor's node decides whether that reaches it.
func (m *Model) focusParts() {
	on := m.focus != nil || m.focused
	give := func(has bool, p interface {
		Focus() tea.Cmd
		Blur()
		Focused() bool
	},
	) {
		switch {
		case on && has:
			p.Focus()
		case p.Focused():
			p.Blur()
		}
	}
	give(true, m.list) // the arrows move the cursor while a search is typed
	give(m.mode == searchMode, m.search)
	give(m.mode == typeMode, m.typed)
}

// applyKeys gives the list its keys: none while a key is recorded, and only those that don't
// type while the search is typed.
func (m *Model) applyKeys() {
	var km collection.KeyMap
	switch m.mode {
	case rowsMode, searchMode:
		km = *m.rowKeys.Get()
		for _, b := range []*key.Binding{&km.Activate, &km.Toggle, &km.Expand, &km.Collapse} {
			*b = b.WithDisabled(true)
		}
		if m.mode == searchMode {
			km = km.Typing()
		}
	case recordMode, typeMode, askMode:
	}
	m.list.KeyMap(km)
}
