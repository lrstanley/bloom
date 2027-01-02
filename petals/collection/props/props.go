// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"fmt"
	"time"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/hosted"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Change is a setting whose value the user changed or reset.
type Change struct {
	// Key is the setting's key.
	Key string
	// Value is the value it has now, and Was the one it had. They have the type of
	// the variable the setting is bound to, or of its control's value if it isn't
	// bound. Both are nil where nothing is picked.
	Value, Was any
	// Unset is set when the setting was reset. Take its key out of the file then,
	// rather than writing Value, which is the default. The setting follows
	// the default from then on, even if a later version of the program has another.
	Unset bool
}

// ChangeMsg reports what the user changed. An inspector sends it when
// [Model.OnChange] isn't set.
type ChangeMsg struct {
	// ID is the inspector's ID.
	ID bloom.ID
	// Changes has one for each setting. It's more than one when the user resets
	// a category, or undoes that.
	Changes []Change
}

// part is what of an inspector has the keys.
type part uint8

const (
	rowsPart part = iota
	pagesPart
	searchPart
)

// Model is an inspector: settings that are changed in place. Make one with [New].
type Model struct {
	saver

	id    bloom.ID
	rows  []*Row
	byKey map[string]*Row
	secs  []*Section // the categories
	title string

	list   *collection.Model
	pages  *collection.Model // the categories beside the settings
	tabs   *nav.Tabs[int]    // the categories above them
	search *input.Text

	arrange    Arrangement
	look       Look
	labels     lipgloss.Position // in their column
	controls   lipgloss.Position // in theirs
	fields     *input.Look       // of the controls that have one, or nil for their own
	boxed      bool
	searchable bool
	noFooter   bool
	showKeys   bool
	dropSame   bool
	isSet      func(key string) bool
	empty      func(query string) bloom.Child

	// What's shown, which refresh makes.
	entries []entry
	sizes   sizes
	method  ansi.Method // how the terminal measures text, as of the last layout
	// described is whether anything has a description, for the footer.
	described bool
	hits      map[*Section]int // how many of its settings the search found
	query     string
	before    *Row // the cursor was on it before the search
	only      bool // only the settings that are set
	page      *Section

	focus   *bloom.Focus
	focused bool
	part    part
	edit    *edit // the edit in progress, or nil

	done, undone []step
	stepped      time.Time
	note         note

	onChange func(ChangeMsg) tea.Cmd
	keys     key.Keys[KeyMap]
	rowKeys  key.Keys[collection.KeyMap]
	extra    []key.Handler
	lookup   key.Lookup
	styles   styled.Styles[Styles]
	now      func() time.Time
}

// edit is an edit of a setting, whose control has the keys until it ends.
type edit struct {
	r      *Row
	was    hosted.Value
	opened bool // the control had its menu open
}

// New returns an inspector of items, in the [Sections] arrangement and the [Lines]
// look. It starts focused.
//
// New panics if two settings have the same key.
func New(items ...Item) *Model {
	m := &Model{
		id:         bloom.NewID("props"),
		searchable: true,
		showKeys:   true,
		focused:    true,
		keys:       key.NewKeys(DefaultKeyMap()),
		rowKeys:    key.NewKeys(collection.DefaultKeyMap()),
		now:        time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.list = collection.New(nil).ActivateOnDoubleClick(true).
		Render(m.render).RenderInert(m.render).
		StylesFunc(func(style.Scope) collection.Styles {
			st := m.styles.Get()
			return collection.Styles{Scrollbar: st.Scrollbar, ScrollbarHover: st.ScrollbarHover}
		}).
		OnMove(func(collection.Event) tea.Cmd { return m.moved() }).
		OnActivate(func(collection.Event) tea.Cmd { return m.Change() })
	m.pages = collection.New(nil).HideScrollbar(true).Render(m.renderPage).
		StylesFunc(func(style.Scope) collection.Styles { return m.styles.Get().Pages }).
		OnMove(func(e collection.Event) tea.Cmd { return m.turnTo(e.Index) }).
		OnActivate(func(e collection.Event) tea.Cmd {
			cmd := m.turnTo(e.Index)
			return tea.Batch(cmd, m.setPart(rowsPart))
		})
	m.tabs = nav.NewTabs[int]().
		StylesFunc(func(style.Scope) nav.TabsStyles { return m.styles.Get().Tabs }).
		OnChange(func(msg nav.TabMsg[int]) tea.Cmd { return tea.Batch(m.setPart(rowsPart), m.turnTo(msg.Value)) })
	m.tabs.KeyMap(nav.TabsKeyMap{}).Blur() // the inspector has keys for it
	km := input.DefaultTextKeyMap()
	// The inspector takes these itself.
	km.Submit, km.Clear = km.Submit.WithDisabled(true), km.Clear.WithDisabled(true)
	m.search = input.NewText().KeyMap(km).Prefix("/").Placeholder("search settings").
		StylesFunc(func(style.Scope) input.Styles { return m.styles.Get().Search }).
		OnChange(func(msg input.ChangeMsg) tea.Cmd { m.find(msg.Value); return nil })
	m.SetID(m.id)
	m.applyKeys()
	m.focusParts()
	return m.SetItems(items...)
}

// SetItems replaces the settings. The cursor stays on the same key. What could be
// undone no longer can be, and the values are loaded as [Model.Load] does.
func (m *Model) SetItems(items ...Item) *Model {
	m.endEdit(false)
	at, onRow := m.Cursor()
	m.rows, m.secs, m.byKey = nil, nil, map[string]*Row{}
	var add func(items []Item, in *Section)
	add = func(items []Item, in *Section) {
		for _, it := range items {
			switch it := it.(type) {
			case *Section:
				it.up, it.rows = in, nil
				it.key = "category:" + it.title
				if in != nil {
					it.key = in.key + "/" + it.title
				} else {
					m.secs = append(m.secs, it)
				}
				add(it.items, it)
			case *Row:
				if m.byKey[it.key] != nil {
					panic(fmt.Sprintf("props: two settings have the key %q", it.key))
				}
				it.sec, m.byKey[it.key] = in, it
				m.rows = append(m.rows, it)
				for s := in; s != nil; s = s.up {
					s.rows = append(s.rows, it)
				}
				if it.c.OnSubmit != nil {
					it.c.OnSubmit(func() tea.Cmd { return m.submitted(it) })
				}
				if m.lookup != nil && it.c.Rebind != nil {
					it.c.Rebind(m.lookup)
				}
				if m.fields != nil && it.c.Look != nil {
					it.c.Look(*m.fields)
				}
			}
		}
	}
	add(items, nil)
	m.page, m.before = nil, nil
	m.Load()
	if onRow {
		m.SetCursor(at)
	}
	return m
}

// Load takes in the values of the variables the settings are bound to, for example once
// the program has read its file again. It ends an edit without keeping it, and clears
// what can be undone. Changes that couldn't be saved, or that wait for a save to end, are
// dropped. It also makes room for a default or a tag that changed.
func (m *Model) Load() *Model {
	m.endEdit(false)
	for _, r := range m.rows {
		r.load(m.isSet)
	}
	m.done, m.undone = nil, nil
	// A save in progress goes on, and the next one waits for it.
	m.waiting, m.failed, m.why, m.gen = nil, nil, nil, m.gen+1
	m.measure()
	m.refresh()
	return m
}

// IsSet sets fn to report whether the file has a setting, by its key. The mark of
// a setting follows that, so one that the file sets to its default is marked too, and
// can be reset. fn runs as the inspector loads, and after that the inspector keeps track
// itself.
//
// Without fn, a setting is set if the pointer it's bound to isn't nil (see [Row.Bind]), or
// else if its value isn't the default.
func (m *Model) IsSet(fn func(key string) bool) *Model {
	m.isSet = fn
	return m.Load()
}

// DropDefaults sets whether a setting that the user changes back to its default is unset
// then, as [Model.Reset] does. By default it stays set, with the default as its value,
// until the user resets it. The program can then tell a value that someone chose from
// one that nobody did.
func (m *Model) DropDefaults(drop bool) *Model { m.dropSame = drop; return m }

// ID returns the inspector's ID, which is also that of its node.
func (m *Model) ID() bloom.ID { return m.id }

// SetID replaces the ID that [New] made.
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.list.SetID(id.Sub("rows"))
	m.pages.SetID(id.Sub("pages"))
	m.tabs.SetID(id.Sub("tabs"))
	m.search.SetID(id.Sub("search"))
	return m
}

// Title sets the title. It goes on the box's edge if there's one, and otherwise before
// the search.
func (m *Model) Title(s string) *Model { m.title = s; return m }

// Boxed draws a box around the inspector.
func (m *Model) Boxed(boxed bool) *Model { m.boxed = boxed; return m }

// Arrange sets how the categories are laid out. The default is [Sections].
func (m *Model) Arrange(a Arrangement) *Model {
	m.arrange = a
	if !a.paged() && m.part == pagesPart {
		m.setPart(rowsPart)
	}
	m.refresh()
	return m
}

// Look sets how each setting is drawn. The default is [Lines]. The [Grid] look also gives
// the inputs the [input.Inline] look, without wells. Call [Model.Fields] after it for
// another.
//
// [input.Inline]: https://pkg.go.dev/bloomfx.dev/petals/input#Inline
func (m *Model) Look(l Look) *Model {
	if l == Grid && m.look != Grid {
		m.Fields(input.Inline)
	}
	m.look = l
	m.styles.Reset()
	m.refresh()
	return m
}

// Align sets where the labels and the controls are in their columns, such as [lipgloss.Right]
// and [lipgloss.Left] to have them meet in the middle. Both are at the left by default.
//
// It's for the [Lines] and [Grid] looks, where there's room for columns. The marks and the
// titles of the categories stay at the left.
func (m *Model) Align(labels, controls lipgloss.Position) *Model {
	m.labels, m.controls = labels, controls
	return m
}

// Fields sets how the fields of all the controls that have one are framed. It replaces
// styles that the program gave those controls.
func (m *Model) Fields(l input.Look) *Model {
	m.fields = &l
	for _, r := range m.rows {
		if r.c.Look != nil {
			r.c.Look(l)
		}
	}
	return m
}

// Searchable sets whether there's a line above the settings to search them by. It's on by
// default.
func (m *Model) Searchable(on bool) *Model {
	m.searchable = on
	if !on {
		m.ClearSearch()
	}
	return m
}

// Footer sets whether the description of the setting under the cursor shows at the
// bottom, in a look that doesn't show each one under its label. It's on by default.
func (m *Model) Footer(on bool) *Model { m.noFooter = !on; return m }

// ShowKeys sets whether the keys of the settings show, where there's room. It's on by
// default. Turn it off if the keys mean nothing to the user.
func (m *Model) ShowKeys(on bool) *Model { m.showKeys = on; return m }

// EmptyView sets fn to draw what shows when there are no settings to show. query is what
// they're searched for, or empty.
func (m *Model) EmptyView(fn func(query string) bloom.Child) *Model { m.empty = fn; return m }

// Styles sets how the inspector looks, whatever the theme. It replaces the styles made
// from [Model.Look].
func (m *Model) Styles(s Styles) *Model {
	m.look = s.Look
	m.styles.Set(s)
	m.refresh()
	return m
}

// StylesFunc sets fn to return the styles for the theme and the layer the inspector is
// drawn on. Start from [StylesFor], with the look given to [Model.Look].
//
// fn runs each time the inspector is drawn.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the inspector's own keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys that move the cursor. Of the collection's keys, those that
// activate, expand and select aren't used.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model {
	m.rowKeys.Set(km)
	m.applyKeys()
	return m
}

// Rebind has the inspector and its controls look up their keys in lk by their IDs, for
// example in the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.lookup = lk
	m.keys.Use(lk)
	m.rowKeys.Use(lk)
	m.search.Rebind(lk)
	for _, r := range m.rows {
		if r.c.Rebind != nil {
			r.c.Rebind(lk)
		}
	}
	m.applyKeys()
	return m
}

// Keys sets the program's own handlers, after the inspector's. They get only the keys that
// it doesn't use. Calling Keys again replaces them.
func (m *Model) Keys(hs ...key.Handler) *Model { m.extra = hs; return m }

// OnChange sets fn to run when the user changes or resets a setting. Without it, the
// inspector sends a [ChangeMsg]. Typing counts once the edit ends.
func (m *Model) OnChange(fn func(ChangeMsg) tea.Cmd) *Model { m.onChange = fn; return m }

// Modified returns the keys of the settings that are set, in order.
func (m *Model) Modified() []string {
	var out []string
	for _, r := range m.rows {
		if r.set {
			out = append(out, r.key)
		}
	}
	return out
}

// Value returns the value of the setting with the given key, in the type that [Change] has
// it. It's nil if there's no such setting.
func (m *Model) Value(id string) any {
	if r := m.byKey[id]; r != nil {
		return r.value()
	}
	return nil
}

// SetValue sets a setting to v, as the program rather than as the user: it's set from
// then on, and nothing is sent or saved. It panics if v doesn't suit the setting's
// control, and does nothing if there's no such setting.
func (m *Model) SetValue(id string, v any) *Model {
	if r := m.byKey[id]; r != nil {
		r.put(r.c.As(r.who(), v), true)
		if m.edit != nil && m.edit.r == r {
			m.edit.was = r.last
		}
		m.refresh()
	}
	return m
}

// Cursor returns the key of the setting under the cursor. It reports false while the
// cursor is on a category, or there's nothing to show.
func (m *Model) Cursor() (id string, ok bool) {
	if r := m.current(); r != nil {
		return r.key, true
	}
	return "", false
}

// SetCursor moves the cursor to the setting with the given key. It unfolds its category, or
// goes to it. It reports false if the setting isn't there, or isn't shown because of
// [Row.When] or a search.
func (m *Model) SetCursor(id string) bool {
	r := m.byKey[id]
	if r == nil || !r.shown() {
		return false
	}
	m.showRow(r)
	return m.list.SetCursor(r.key)
}

// showRow has the list show r, if no search leaves it out.
func (m *Model) showRow(r *Row) {
	sec := r.sec.root()
	folded := sec != nil && sec.closed && !m.filtered()
	if folded {
		sec.closed = false
	}
	if folded || m.page != sec {
		m.page = sec
		m.refresh()
	}
}

// Fold folds or unfolds the category with the given title, in the [Sections] arrangement.
func (m *Model) Fold(title string, folded bool) *Model {
	for _, s := range m.secs {
		if s.title == title {
			s.closed = folded
		}
	}
	m.refresh()
	return m
}

// Show goes to the category with the given title: to its page in the [Split] and [Tabbed]
// arrangements, and otherwise to its row, or to its first setting if it has none.
func (m *Model) Show(title string) tea.Cmd {
	for _, s := range m.secs {
		if s.title == title && s.visible() {
			return m.goTo(s)
		}
	}
	return nil
}

// FocusFrom has the inspector take its focus from f, the model's focus. It has one tab stop
// for all its settings, and with [bloom.WithFocus], tab and a click can focus it. Without
// FocusFrom, it keeps its own focus.
//
// [bloom.WithFocus]: https://pkg.go.dev/bloomfx.dev/bloom#WithFocus
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; m.focusParts(); return m }

// Focus focuses the inspector.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	m.focusParts()
	return nil
}

// Blur takes the focus from the inspector, and keeps what's typed in it.
func (m *Model) Blur() tea.Cmd {
	cmd := m.endEdit(true)
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
	m.focusParts()
	return cmd
}

// Focused reports whether the inspector has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// setPart gives the keys to p, which ends an edit.
func (m *Model) setPart(p part) tea.Cmd {
	if p == m.part {
		return nil
	}
	cmd := m.endEdit(true)
	m.part = p
	m.focusParts()
	m.applyKeys()
	return cmd
}

// focusParts focuses the part that has the keys while the inspector has the focus. With
// the model's focus, the inspector's node decides whether that reaches it.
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
	give(m.part != pagesPart, m.list) // the arrows move the cursor while a search is typed
	give(m.part == pagesPart, m.pages)
	give(m.part == searchPart, m.search)
}

// applyKeys gives the lists their keys. While something is typed, that's only the keys
// that don't type.
func (m *Model) applyKeys() {
	km := *m.rowKeys.Get()
	for _, b := range []*key.Binding{&km.Activate, &km.Toggle, &km.Expand, &km.Collapse} {
		*b = b.WithDisabled(true)
	}
	m.pages.KeyMap(km)
	if m.part == searchPart || m.edit != nil {
		km = km.Typing()
	}
	m.list.KeyMap(km)
}
