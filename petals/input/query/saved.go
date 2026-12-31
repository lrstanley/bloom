// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Search is a query with a name.
type Search struct {
	Name string
	// Query is the query as it's typed, such as "status:open label:bug".
	Query string
	// Count is how many items it finds. Counts are left out if no search has one.
	Count int
}

// SavedMsg reports that the user saved or removed a search. A [Saved] sends it when
// [Saved.OnChange] isn't set.
type SavedMsg struct {
	// ID is the list's ID.
	ID bloom.ID
	// Searches are all there are now, to be saved for the next time the program runs.
	Searches []Search
}

// addKey is the key of the row that saves the query. A name can't start with a space.
const addKey = " add"

// Saved is a list of saved searches, for beside what they search. Picking one puts it in the
// field and submits it, and the one that's in the field is marked. The last row saves the query in
// the field under a name. Make one with [NewSaved].
type Saved struct {
	of       *Model
	searches []Search
	asks     []string // what each search asks for, or "" if there's something wrong with it
	list     *list.Model
	name     *input.Text
	naming   bool
	had      bool // the name had the focus when leave last ran

	focus *bloom.Focus
	back  bloom.ID // what had the focus before the name did

	styles styled.Styles[SavedStyles]
	drawn  SavedStyles
	fill   lipgloss.Style // of the row that asks for a name
	keys   key.Keys[SavedKeyMap]

	onChange func(SavedMsg) tea.Cmd
}

// NewSaved returns a list of searches for the field of. The field's Save key, ctrl+s, then asks for
// a name in the list to save its query as. The list isn't focused.
func NewSaved(of *Model, searches ...Search) *Saved {
	s := &Saved{of: of, keys: key.NewKeys(DefaultSavedKeyMap())}
	s.styles = styled.New(DefaultSavedStyles)
	s.drawn = s.styles.Get()
	rows := collection.DefaultKeyMap()
	rows.Activate.Label = "search"
	rows.Toggle = rows.Toggle.WithDisabled(true) // what's selected follows the field
	s.list = list.New(nil).Title("Saved").RowKeyMap(rows).Filterable(false).Selection(list.SelectSingle).
		Render(s.row).
		StylesFunc(func(style.Scope) list.Styles { return s.listStyles() }).
		OnSelect(func(list.SelectMsg) tea.Cmd { return nil }).
		OnMove(func(list.Event) tea.Cmd { return s.leave() }).
		OnActivate(func(e list.Event) tea.Cmd { return s.pick(e.Index) })
	s.list.Blur()
	km := input.DefaultTextKeyMap()
	km.Submit.Label = "save"
	s.name = input.NewText().Placeholder("name").KeyMap(km).
		StylesFunc(func(style.Scope) input.Styles { return s.nameStyles() }).
		OnChange(func(input.ChangeMsg) tea.Cmd { return nil }).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return s.save() })
	s.name.Blur()
	of.saved = s
	return s.SetID(bloom.NewID("saved")).SetSearches(searches...)
}

// ID returns the list's ID. It's the ID of the node that takes the focus.
func (s *Saved) ID() bloom.ID { return s.list.ID() }

// SetID sets the list's ID, in place of the one [NewSaved] made.
func (s *Saved) SetID(id bloom.ID) *Saved {
	s.list.SetID(id)
	s.name.SetID(id.Sub("name"))
	return s
}

// List returns the list under it, for what Saved has no method for, such as the title. Don't set its
// source, rendering, styles or hooks, which are the Saved's own.
func (s *Saved) List() *list.Model { return s.list }

// Searches returns the searches, in the order they're shown.
func (s *Saved) Searches() []Search { return slices.Clone(s.searches) }

// SetSearches replaces the searches, for example when their counts change. Their names have to be
// unique. It doesn't run [Saved.OnChange].
func (s *Saved) SetSearches(searches ...Search) *Saved {
	s.searches, s.asks = slices.Clone(searches), s.asks[:0]
	counted := false
	items := make(list.Items, 0, len(searches)+1)
	for _, q := range searches {
		s.asks = append(s.asks, asks(Parse(q.Query, s.of.fields...)))
		counted = counted || q.Count > 0
		items = append(items, list.Item{Key: q.Name, Title: q.Name})
	}
	if counted {
		for i := range searches {
			items[i].Hint = strconv.Itoa(searches[i].Count)
		}
	}
	s.list.SetSource(append(items, list.Item{Key: addKey, Title: "save this query"}))
	s.mark()
	return s
}

// asks returns what q asks for, to compare it to another, or "" if that's nothing or there's
// something wrong with it.
func asks(q Query) string {
	if q.Err != nil {
		return ""
	}
	return q.String()
}

// mark marks the search that's in the field.
func (s *Saved) mark() {
	s.list.SetSelected()
	if now := asks(s.of.query); now != "" {
		if i := slices.Index(s.asks, now); i >= 0 {
			s.list.SetSelected(s.searches[i].Name)
		}
	}
}

// Styles sets how the list looks, whatever the theme.
func (s *Saved) Styles(st SavedStyles) *Saved { s.styles.Set(st); return s }

// StylesFunc sets fn to return the list's styles for the theme and the layer it's drawn on (see
// [bloom.Context.Theme]). fn runs each time the list is drawn.
func (s *Saved) StylesFunc(fn func(sc style.Scope) SavedStyles) *Saved { s.styles.Func(fn); return s }

// KeyMap sets the list's own keys. Set those that move through it with [Saved.List].
func (s *Saved) KeyMap(km SavedKeyMap) *Saved { s.keys.Set(km); return s }

// Rebind has the list look up its keys in lk by their IDs, for example in the user's keymap.
func (s *Saved) Rebind(lk key.Lookup) *Saved {
	s.keys.Use(lk)
	s.list.Rebind(lk)
	s.name.Rebind(lk)
	return s
}

func (s *Saved) km() *SavedKeyMap {
	s.keys.Sync()
	return s.keys.Get()
}

// OnChange sets fn to run when the user saves or removes a search, for example to write them to a
// file. Without it, the list sends a [SavedMsg].
func (s *Saved) OnChange(fn func(SavedMsg) tea.Cmd) *Saved { s.onChange = fn; return s }

// FocusFrom has the list, and the input for the name of a search, take their focus from f, the
// model's focus.
func (s *Saved) FocusFrom(f *bloom.Focus) *Saved {
	s.focus = f
	s.list.FocusFrom(f)
	s.name.FocusFrom(f)
	return s
}

// Focus focuses the list.
func (s *Saved) Focus() tea.Cmd { return s.list.Focus() }

// Blur takes the focus from the list. A search that's being named isn't saved.
func (s *Saved) Blur() {
	s.naming, s.had = false, false
	s.name.Blur()
	s.list.Blur()
}

// Focused reports whether the list has focus, or the name of a new search in it.
func (s *Saved) Focused() bool { return s.list.Focused() || s.naming && s.name.Focused() }

// IsNaming reports whether the user is asked for the name of a search.
func (s *Saved) IsNaming() bool { return s.naming }

// Add asks for a name to save the query in the field as, and focuses that. It does nothing while the
// field is empty.
func (s *Saved) Add() tea.Cmd {
	if s.of.ed.Empty() || s.naming {
		return nil
	}
	s.naming = true
	s.name.SetValue("")
	s.list.SetCursor(addKey)
	if s.focus != nil {
		s.back = s.focus.Current()
		return s.name.Focus()
	}
	cmd := s.of.Blur()
	s.list.Blur()
	return tea.Batch(cmd, s.name.Focus())
}

// done stops asking for a name, and gives the focus back.
func (s *Saved) done() tea.Cmd {
	s.naming, s.had = false, false
	if s.focus == nil {
		s.name.Blur()
		return s.of.Focus()
	}
	s.focus.Set(cmp.Or(s.back, s.of.id))
	return nil
}

// leave stops asking for a name once the cursor has moved to another row, and focuses the list.
func (s *Saved) leave() tea.Cmd {
	if !s.naming {
		return nil
	}
	s.naming, s.had = false, false
	s.name.Blur()
	return s.list.Focus()
}

// save saves the query under the name that's typed. It takes the place of a search with that name.
func (s *Saved) save() tea.Cmd {
	name := strings.TrimSpace(s.name.Value())
	if name == "" {
		return nil
	}
	q := Search{Name: name, Query: s.of.Text()}
	if s.of.counted {
		q.Count = s.of.shown
	}
	all := s.Searches()
	if i := slices.IndexFunc(all, func(o Search) bool { return strings.EqualFold(o.Name, name) }); i >= 0 {
		all[i] = q
	} else {
		all = append(all, q)
	}
	s.SetSearches(all...)
	s.list.SetCursor(name)
	return tea.Batch(s.done(), s.changed())
}

// remove removes the search called name.
func (s *Saved) remove(name string) tea.Cmd {
	all := slices.DeleteFunc(s.Searches(), func(q Search) bool { return q.Name == name })
	if len(all) == len(s.searches) {
		return nil
	}
	s.SetSearches(all...)
	return s.changed()
}

func (s *Saved) changed() tea.Cmd {
	msg := SavedMsg{ID: s.ID(), Searches: s.Searches()}
	if s.onChange != nil {
		return s.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// pick runs search i, or in the last row, saves the query.
func (s *Saved) pick(i int) tea.Cmd {
	if i < 0 || i >= len(s.searches) {
		s.mark() // the list has selected the row
		return s.Add()
	}
	cmd := s.of.Run(s.searches[i].Query)
	s.mark()
	return cmd
}

// HandleKey handles key press k while the list has focus, as [key.Run] does. f is the frame on
// screen. It reports whether it used k. It's for a program that routes keys itself rather than with
// [bloom.Root.Update].
func (s *Saved) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	switch {
	case s.naming && s.name.Focused():
		s.name.Intercept(s.nameKeys()...)
		cmd, used := s.name.HandleKey(k, f)
		if used || s.focus != nil {
			return cmd, used
		}
		// The list is around the name, so it's next to get the key. It takes keys only with the
		// focus, and keeps it if the key moved the cursor away from the name.
		s.list.Focus()
		cmd, used = s.list.HandleKey(k, f)
		if s.naming {
			s.list.Blur()
		}
		return cmd, used
	case !s.list.Focused():
		return nil, false
	}
	if cmd, used := s.list.HandleKey(k, f); used {
		return cmd, true
	}
	return key.Run(k, s.rowKeys()...)
}

// Update handles text pasted into the name of a search, and with the model's focus (see
// [Saved.FocusFrom]), stops asking for one once the focus has left it. f is the frame on screen. Pass it
// every message after [bloom.Root.Update] has handled it.
func (s *Saved) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	cmd, used := s.name.Update(msg, f)
	more, ok := s.list.Update(msg, f)
	if has := s.name.Focused(); s.naming && s.had && !has {
		s.naming, s.had = false, false
	} else {
		s.had = has
	}
	return tea.Batch(cmd, more), used || ok
}

// nameKeys returns the keys that go before those of the name's input.
func (s *Saved) nameKeys() []key.Handler {
	return []key.Handler{key.Do(s.km().Cancel, s.done)}
}

// rowKeys returns the keys that go after those of the list.
func (s *Saved) rowKeys() []key.Handler {
	return []key.Handler{key.Do(s.km().Remove, func() tea.Cmd {
		_, k, _ := s.list.Cursor()
		return s.remove(k)
	}).When(func() bool {
		_, k, ok := s.list.Cursor()
		return ok && k != addKey && s.list.Focused()
	})}
}

// listStyles returns the styles of the list. While a search is being named in it, it's drawn as with
// the focus.
func (s *Saved) listStyles() list.Styles {
	st := s.drawn.List
	if s.naming && s.name.Focused() {
		st.Frame = st.FrameFocused
		rs := &st.Rows
		rs.CursorBlurred, rs.CursorBlurredHover, rs.LeadBlurred = rs.Cursor, rs.CursorHover, rs.LeadStyle
	}
	return st
}

// nameStyles returns the styles of the name's input, on the fill of its row.
func (s *Saved) nameStyles() input.Styles {
	st := s.drawn.Name
	bg := s.fill.GetBackground()
	st.Field, st.Focused = st.Field.Background(bg), st.Focused.Background(bg)
	return st
}

// Layout implements [bloom.Child].
func (s *Saved) Layout(ctx bloom.Context) bloom.Child {
	s.drawn = s.styles.In(ctx)
	s.name.Intercept(s.nameKeys()...)
	s.list.Info(s.of.km().Save.Glyph())
	return bloom.Box(lipgloss.NewStyle(), s.list).Keys(s.rowKeys()...)
}

// row returns what's in row r: a search, its count and the button that removes it, or the row that
// saves the query.
func (s *Saved) row(r list.Row) bloom.Child {
	st, base := &s.drawn, r.TextStyle()
	if r.Item.Key != addKey {
		var remove bloom.Child
		if st.Remove != "" && (r.Hovered || r.Cursor && r.Focused) {
			remove = bloom.Text(" " + st.Remove).Style(style.Onto(st.RemoveStyle, base)).
				HoverStyle(style.Onto(st.RemoveHover, base)).NoWrap().
				On(on.Click(func() tea.Cmd { return s.remove(r.Item.Key) }))
		}
		return bloom.Row(bloom.Fill(s.list.Content(r)), bloom.Fixed(2, remove))
	}
	mark := bloom.Auto(bloom.Text(st.AddMark + " ").Style(style.Onto(st.Add, base)).NoWrap())
	if s.naming {
		s.fill = base
		return bloom.Row(mark, bloom.Fill(s.name))
	}
	add := st.Add
	if s.of.ed.Empty() {
		add = r.Ink.Disabled
	}
	return bloom.Row(mark, bloom.Fill(bloom.Text(r.Item.Title).Style(style.Onto(add, base)).Truncate()))
}
