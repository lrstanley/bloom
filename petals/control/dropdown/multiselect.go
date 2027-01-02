// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/internal/typeahead"
	"bloomfx.dev/petals/overlay"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Display is how a [MultiSelect] shows the options picked in its field.
type Display uint8

const (
	// Chips shows each option as a tag, with a mark that removes it.
	Chips Display = iota
	// List shows the options as text, with commas between them.
	List
)

// String returns the display's name, such as "chips".
func (d Display) String() string {
	switch d {
	case Chips:
		return "chips"
	case List:
		return "list"
	}
	return "display(" + strconv.Itoa(int(d)) + ")"
}

// MultiChangeMsg is sent when the user picks options in a [MultiSelect], or takes
// some away. One with [MultiSelect.OnChange] set passes it to that function
// instead.
type MultiChangeMsg[T comparable] struct {
	// ID is the ID of the multi-select, and Value what [MultiSelect.Value]
	// returns now.
	ID    bloom.ID
	Value []T
}

// MultiSelect is a field for several of a list of options. Its menu has a check
// box for each and a search, and stays open while the user picks. The field shows
// what's picked on one line, and says how many more there are if they don't all
// fit. With [MultiSelect.HidePicked], what's picked moves from the menu to the field
// instead. Make one with [NewMultiSelect].
type MultiSelect[T comparable] struct {
	id   bloom.ID
	opts []Option[T]
	src  multiRows[T] // the menu's rows, with headings and separators

	// picks are the indexes of the options picked, in the order that they're
	// shown and returned. place is where in picks each option is, counted from
	// one, or zero if it isn't picked. chips has the tag of each option that has
	// been picked.
	picks []int
	place []int
	chips []*feedback.Tag
	// sel is the option whose tag the keys act on, or -1 for none. tall is the
	// most rows that the menu has had since it opened. Both are for HidePicked.
	sel, tall int

	label, placeholder string
	required, shown    bool // shown: the error shows, because Check was called
	given              error
	max                int
	enough             string // why an option can't be picked once enough are
	ordered            bool
	display            Display
	hide               bool // whether what's picked leaves the menu
	searchable         bool
	typeahead          bool
	disabled           bool
	noScrollbar        bool
	status             feedback.Status
	why                string

	styles  styled.Styles[MultiSelectStyles]
	look    Look
	drawn   MultiSelectStyles // the styles of the layout drawn last
	method  ansi.Method       // how the terminal measures text, as of the last layout
	keys    key.Keys[MultiSelectKeyMap]
	rowKeys key.Keys[collection.KeyMap]

	rows   *collection.Model
	search *input.Text
	menu   *overlay.Float
	wide   widths // the widest of each of the options' texts
	// matcher is the search's, for the options that aren't in the menu.
	matcher collection.Matcher

	focus   *bloom.Focus
	focused bool

	// These say what can be done with the options that the menu shows: whether
	// some can be picked, whether some that are picked can be taken away, and
	// whether a space after what's typed in the search still matches one.
	canAll, canNone, spaced bool

	pinTo    time.Time // the reason the menu can't open shows until then
	now      func() time.Time
	after    func(time.Duration) tea.Cmd // redraw.After, or nothing in tests
	onChange func(MultiChangeMsg[T]) tea.Cmd
}

// NewMultiSelect returns a multi-select of opts with the default styles and keys.
// Nothing is picked, and it's focused.
func NewMultiSelect[T comparable](opts ...Option[T]) *MultiSelect[T] {
	m := &MultiSelect[T]{
		placeholder: "Choose…",
		searchable:  true, typeahead: true, focused: true,
		sel:     -1,
		matcher: collection.Fuzzy,
		keys:    key.NewKeys(DefaultMultiSelectKeyMap()),
		rowKeys: key.NewKeys(DefaultMultiSelectRowKeyMap()),
		now:     time.Now,
		after:   redraw.After,
	}
	m.styles = styled.New(func(sc style.Scope) MultiSelectStyles { return MultiSelectStylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	m.rows = collection.New(nil).Selection(collection.SelectMultiple).HideScrollbar(true).
		Render(m.row).
		StylesFunc(func(style.Scope) collection.Styles { return m.rowStyles() }).
		OnMove(func(collection.Event) tea.Cmd { return nil }).
		OnActivate(func(e collection.Event) tea.Cmd {
			if m.hide {
				return m.pick(index(e.Key))
			}
			// This is a double click, each of whose clicks has toggled the row.
			return nil
		}).
		OnSelect(m.marked)
	skm := input.DefaultTextKeyMap()
	for _, b := range []*key.Binding{&skm.Accept, &skm.Submit, &skm.Clear} {
		*b = b.WithDisabled(true)
	}
	m.search = input.NewText().Placeholder(searchText).KeyMap(skm).
		StylesFunc(func(style.Scope) input.Styles { return m.drawn.Search }).
		OnChange(func(msg input.ChangeMsg) tea.Cmd { m.filter(msg.Value); return nil })
	m.menu = overlay.New(nil, "").Side(bloom.Bottom, bloom.Stretch).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float })
	m.SetID(bloom.NewID("multiselect"))
	return m.SetOptions(opts...)
}

// multiRows is the source of the menu's rows, and keys has the key of each option.
// Options that can't be picked now, because enough are, are disabled as they're
// read.
type multiRows[T comparable] struct {
	m     *MultiSelect[T]
	items collection.Items
	keys  []string
}

// Len implements [collection.Source].
func (s *multiRows[T]) Len() int { return len(s.items) }

// Item implements [collection.Source].
func (s *multiRows[T]) Item(i int) collection.Item {
	it := s.items[i]
	if s.m.full() && !it.Disabled {
		if o := index(it.Key); o >= 0 && s.m.place[o] == 0 {
			it.Disabled, it.Reason = true, s.m.enough
		}
	}
	return it
}

// ID returns the multi-select's ID. It's the ID of the field's node in the frame,
// which takes focus and which the menu is anchored to.
func (m *MultiSelect[T]) ID() bloom.ID { return m.id }

// SetID sets the ID, in place of the one [NewMultiSelect] made. Use it to give
// the field an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *MultiSelect[T]) SetID(id bloom.ID) *MultiSelect[T] {
	m.id = id
	m.rows.SetID(id.Sub("rows"))
	m.search.SetID(id.Sub("search"))
	m.menu.SetID(id.Sub("menu")).Anchor(id)
	return m
}

// SetOptions replaces the options, and closes the menu. The values picked stay
// picked if the new options have them.
func (m *MultiSelect[T]) SetOptions(opts ...Option[T]) *MultiSelect[T] {
	value, given := m.Value(), m.given
	m.menu.Close()
	m.opts = labeled(opts)
	m.picks, m.chips, m.place = nil, make([]*feedback.Tag, len(opts)), make([]int, len(opts))
	m.src = multiRows[T]{m: m, keys: make([]string, len(opts))}
	for i := range m.opts {
		m.src.keys[i] = strconv.Itoa(i)
	}
	m.sel = -1
	m.fill()
	m.measure()
	m.rows.SetSource(&m.src)
	m.SetValue(value)
	m.given = given
	return m
}

// fill makes the menu's rows from the options. With [MultiSelect.HidePicked], those
// picked are left out, and so is the heading of a group with no others.
func (m *MultiSelect[T]) fill() {
	s := &m.src
	s.items = s.items[:0]
	var prev *Option[T]
	for i := range m.opts {
		if m.hide && m.place[i] > 0 {
			continue
		}
		o := &m.opts[i]
		if prev == nil || o.Group != prev.Group {
			if prev != nil {
				s.items = append(s.items, collection.Item{Key: "sep:" + s.keys[i], Inert: true})
			}
			if o.Group != "" {
				s.items = append(s.items, collection.Item{Key: "group:" + s.keys[i], Text: o.Group, Inert: true})
			}
		}
		prev = o
		s.items = append(s.items, collection.Item{Key: s.keys[i], Text: o.Label, Disabled: o.Disabled, Reason: o.Why})
	}
	m.tall = max(m.tall, len(s.items))
}

// measure finds the widest of the options' texts.
func (m *MultiSelect[T]) measure() {
	m.wide = widths{}
	for i := range m.opts {
		o := &m.opts[i]
		m.wide.add(o.Label, o.Detail, o.Why, o.Group, o.Disabled, o.Hint != "")
	}
	if m.max > 0 {
		m.wide.add("", "", m.enough, "", true, false)
	}
}

// Options returns the options.
func (m *MultiSelect[T]) Options() []Option[T] { return m.opts }

// Label sets the field's label. It's drawn on the field's top border if the look
// has one, or else before the field.
func (m *MultiSelect[T]) Label(s string) *MultiSelect[T] { m.label = s; return m }

// Placeholder sets the text shown while nothing is picked. The default is
// "Choose…".
func (m *MultiSelect[T]) Placeholder(s string) *MultiSelect[T] { m.placeholder = s; return m }

// Display sets how the field shows what's picked. The default is [Chips], and the
// only one with [MultiSelect.HidePicked].
func (m *MultiSelect[T]) Display(d Display) *MultiSelect[T] { m.display = d; return m }

// Ordered sets whether the order in which the options are picked matters. The
// field and the menu then number them in that order, and [MultiSelect.Value]
// returns them in it. By default, they're in the order of the options.
func (m *MultiSelect[T]) Ordered(on bool) *MultiSelect[T] {
	m.ordered = on
	m.setPicks(slices.Clone(m.picks))
	return m
}

// Max sets how many options the user can pick. Once there are that many, the
// menu shows the others as disabled until one is taken away. Zero, the default,
// means no limit.
func (m *MultiSelect[T]) Max(n int) *MultiSelect[T] {
	m.max = max(n, 0)
	m.enough = "max " + strconv.Itoa(m.max)
	m.measure()
	m.rows.SetSource(&m.src)
	m.survey()
	return m
}

// full reports whether no more options can be picked.
func (m *MultiSelect[T]) full() bool { return m.max > 0 && len(m.picks) >= m.max }

// Searchable sets whether the menu has a search at its top, which the letters
// that the user types go to. It's on by default. When it's off, letters move the
// cursor to the option that starts with them, as in a [Select].
func (m *MultiSelect[T]) Searchable(on bool) *MultiSelect[T] {
	m.searchable = on
	m.reset()
	return m
}

// Matcher sets how the search matches the options' labels. The default is
// [collection.Fuzzy].
func (m *MultiSelect[T]) Matcher(fn collection.Matcher) *MultiSelect[T] {
	m.matcher = fn
	m.rows.Matcher(fn)
	m.survey()
	return m
}

// Typeahead sets whether a letter that an option starts with opens the menu, and
// is the first one typed there. It's on by default. When it's off, the closed
// field leaves letters to the nodes around it, and so does an open menu without
// a search.
func (m *MultiSelect[T]) Typeahead(on bool) *MultiSelect[T] {
	m.typeahead = on
	m.syncRows()
	return m
}

// HideScrollbar sets whether the menu's scrollbar is left out. It shows by
// default, where a [Select] has it.
func (m *MultiSelect[T]) HideScrollbar(hide bool) *MultiSelect[T] { m.noScrollbar = hide; return m }

// Required makes the field invalid while nothing is picked, with the error
// [ErrRequired].
func (m *MultiSelect[T]) Required(on bool) *MultiSelect[T] { m.required = on; return m }

// IsRequired reports whether the user has to pick an option.
func (m *MultiSelect[T]) IsRequired() bool { return m.required }

// Err returns the error of [MultiSelect.SetErr], or [ErrRequired] while the field
// is required and nothing is picked, whether or not it shows yet.
func (m *MultiSelect[T]) Err() error {
	switch {
	case m.given != nil:
		return m.given
	case m.required && len(m.picks) == 0:
		return ErrRequired
	}
	return nil
}

// SetErr sets an error for what's picked and shows it, for example for two
// options that don't go together. It lasts until what's picked changes.
func (m *MultiSelect[T]) SetErr(err error) *MultiSelect[T] { m.given = err; return m }

// Check returns the field's error, if it has one. From then on, the field shows
// its error whenever it has one. Call it when a form is submitted, for example.
func (m *MultiSelect[T]) Check() error {
	m.shown = true
	return m.Err()
}

// ShowsErr reports whether the field shows its error now.
func (m *MultiSelect[T]) ShowsErr() bool { return m.given != nil || m.shown && m.Err() != nil }

// HideErr hides the error until the next Check, and drops one from
// [MultiSelect.SetErr]. Use it to start over, for example when a form is reset.
func (m *MultiSelect[T]) HideErr() { m.shown, m.given = false, nil }

// Disabled stops the field from opening or taking focus, and dims it. What's
// picked can't be removed then. To disable one option, use [Option.Disabled].
// The user can then neither pick it, nor take it away if the program picked it.
func (m *MultiSelect[T]) Disabled(on bool) *MultiSelect[T] {
	m.disabled = on
	if on {
		m.Blur()
	}
	return m
}

// IsDisabled reports whether the field is disabled.
func (m *MultiSelect[T]) IsDisabled() bool { return m.disabled }

// Status sets whether what's picked can be changed, and why not, as
// [Select.Status] does.
func (m *MultiSelect[T]) Status(s feedback.Status, why string) *MultiSelect[T] {
	m.status, m.why = s, why
	if !m.opens() {
		m.menu.Close()
	}
	return m
}

// opens reports whether the menu can open, and what's picked can be changed.
func (m *MultiSelect[T]) opens() bool { return !m.disabled && m.status.Runs() }

// Look sets how the field is framed. The default is [Inset].
func (m *MultiSelect[T]) Look(l Look) *MultiSelect[T] { m.look = l; m.styles.Reset(); return m }

// Styles sets how the multi-select looks, whatever the theme. It replaces the
// styles of its [MultiSelect.Look].
func (m *MultiSelect[T]) Styles(s MultiSelectStyles) *MultiSelect[T] { m.styles.Set(s); return m }

// StylesFunc sets fn to return the multi-select's styles, in place of those of
// its [MultiSelect.Look]. fn runs each time the field is drawn, with the scope of
// the theme and the layer it's drawn on (see [bloom.Context.Theme]).
func (m *MultiSelect[T]) StylesFunc(fn func(sc style.Scope) MultiSelectStyles) *MultiSelect[T] {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys of the field, and those of the menu that pick.
func (m *MultiSelect[T]) KeyMap(km MultiSelectKeyMap) *MultiSelect[T] {
	m.keys.Set(km)
	m.syncKeys()
	return m
}

// RowKeyMap sets the keys that move through the options of the open menu. The
// default is [DefaultMultiSelectRowKeyMap].
func (m *MultiSelect[T]) RowKeyMap(km collection.KeyMap) *MultiSelect[T] {
	m.rowKeys.Set(km)
	m.syncKeys()
	return m
}

// Rebind makes the multi-select look up its keys by ID in lk, for example in the
// user's keymap. This covers those of its options and its search too.
func (m *MultiSelect[T]) Rebind(lk key.Lookup) *MultiSelect[T] {
	m.keys.Use(lk)
	m.rowKeys.Use(lk)
	m.search.Rebind(lk)
	m.syncKeys()
	return m
}

// syncKeys gives the menu's rows and float their keys, as the user's keymap has
// them now.
func (m *MultiSelect[T]) syncKeys() {
	m.keys.Sync()
	m.rowKeys.Sync()
	m.menu.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	m.syncRows()
}

// syncRows gives the menu's rows the keys that they handle now. While there's
// text in the search, it takes the keys that go to either end of it.
func (m *MultiSelect[T]) syncRows() {
	km := *m.rowKeys.Get()
	if m.search.Value() != "" {
		for _, b := range []*key.Binding{&km.Home, &km.End, &km.ExtendHome, &km.ExtendEnd} {
			*b = b.WithDisabled(true)
		}
	}
	m.rows.KeyMap(km).Typeahead(m.typeahead && !m.searchable)
}

// km returns the multi-select's keys, as the user's keymap has them now.
func (m *MultiSelect[T]) km() *MultiSelectKeyMap {
	if m.keys.Sync() || m.rowKeys.Sync() {
		m.syncKeys()
	}
	return m.keys.Get()
}

// OnChange sets fn to run each time the user picks options, or takes some away.
// Without it, the field sends a [MultiChangeMsg].
func (m *MultiSelect[T]) OnChange(fn func(MultiChangeMsg[T]) tea.Cmd) *MultiSelect[T] {
	m.onChange = fn
	return m
}

// FocusFrom makes the field take its focus from f, the model's focus. It's then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can
// focus it. When the focus leaves the field, its menu closes.
//
// Without FocusFrom, the field keeps its own focus, which only
// [MultiSelect.Focus], [MultiSelect.Blur] and a click on it change.
func (m *MultiSelect[T]) FocusFrom(f *bloom.Focus) *MultiSelect[T] {
	m.focus = f
	m.menu.Focus(f)
	return m
}

// Focus focuses the field, unless it's disabled.
func (m *MultiSelect[T]) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the field and closes its menu.
func (m *MultiSelect[T]) Blur() {
	m.menu.Close() // first, because it gives the focus back to the field
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the field has focus.
func (m *MultiSelect[T]) Focused() bool {
	if m.disabled {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Value returns the values of the options picked, or nil if there are none.
// They're in the order of the options, or with [MultiSelect.Ordered], in the
// order they were picked.
func (m *MultiSelect[T]) Value() []T {
	if len(m.picks) == 0 {
		return nil
	}
	out := make([]T, len(m.picks))
	for i, o := range m.picks {
		out[i] = m.opts[o].Value
	}
	return out
}

// SetValue picks the options with these values, and no others. It ignores a value
// that no option has. It takes disabled options and more than [MultiSelect.Max],
// although the user can't pick those. It doesn't run [MultiSelect.OnChange].
func (m *MultiSelect[T]) SetValue(values []T) *MultiSelect[T] {
	m.given = nil
	var picks []int
	if len(values) > 0 {
		at := make(map[T]int, len(m.opts))
		for i := range m.opts {
			if _, ok := at[m.opts[i].Value]; !ok {
				at[m.opts[i].Value] = i
			}
		}
		for _, v := range values {
			if i, ok := at[v]; ok {
				picks = append(picks, i)
				delete(at, v) // a value given twice counts once
			}
		}
	}
	m.setPicks(picks)
	return m
}

// Clear leaves nothing picked. It doesn't run [MultiSelect.OnChange].
func (m *MultiSelect[T]) Clear() *MultiSelect[T] { return m.SetValue(nil) }

// setPicks replaces the options picked, and brings the menu in line with them. It
// keeps picks.
func (m *MultiSelect[T]) setPicks(picks []int) {
	if !m.ordered {
		slices.Sort(picks)
	}
	was := m.full()
	for _, o := range m.picks {
		m.place[o] = 0
	}
	m.picks = picks
	for i, o := range picks {
		m.place[o] = i + 1
		if m.chips[o] == nil {
			m.chips[o] = m.chip(o)
		}
	}
	if m.sel >= 0 && m.place[m.sel] == 0 {
		m.sel = -1
	}
	if m.hide {
		m.fill()
	} else {
		m.check()
	}
	if m.hide || was || m.full() {
		m.rows.SetSource(&m.src) // which options are disabled can have changed
	}
	m.survey()
}

// check checks the options picked in the menu, and no others. It leaves the rows
// alone if they are that way already, as after a click, because setting them walks
// all of the options.
func (m *MultiSelect[T]) check() {
	same := m.rows.SelectedLen() == len(m.picks)
	ks := make([]string, len(m.picks))
	for i, o := range m.picks {
		ks[i] = m.src.keys[o]
		same = same && m.rows.IsSelected(ks[i])
	}
	if !same {
		m.rows.SetSelected(ks...)
	}
}

// chip returns a tag for option o.
func (m *MultiSelect[T]) chip(o int) *feedback.Tag {
	return feedback.NewTag(m.opts[o].Label).
		StylesFunc(func(style.Scope) feedback.TagStyles { return m.tagFace(o) }).
		OnRemove(func() tea.Cmd { return tea.Batch(m.Focus(), m.remove(o)) })
}

// removable reports whether the user can take away option o.
func (m *MultiSelect[T]) removable(o int) bool { return m.opens() && !m.opts[o].Disabled }

// remove takes away option o for the user.
func (m *MultiSelect[T]) remove(o int) tea.Cmd {
	if !m.removable(o) {
		return nil
	}
	if o == m.sel {
		m.sel, _ = m.beside(1) // the one that takes its place
	}
	return m.take(slices.DeleteFunc(slices.Clone(m.picks), func(p int) bool { return p == o }))
}

// last returns the last of the options picked that can be taken away, or -1.
func (m *MultiSelect[T]) last() int {
	for _, o := range slices.Backward(m.picks) {
		if m.removable(o) {
			return o
		}
	}
	return -1
}

// marked runs when the user marks rows of the menu. Those marked since go after
// the others, as many as there's room for.
func (m *MultiSelect[T]) marked(msg collection.SelectMsg) tea.Cmd {
	picks := slices.DeleteFunc(slices.Clone(m.picks), func(o int) bool { return !m.rows.IsSelected(m.src.keys[o]) })
	for _, k := range msg.Keys {
		if m.max > 0 && len(picks) >= m.max {
			break
		}
		if o := index(k); m.place[o] == 0 {
			picks = append(picks, o)
		}
	}
	return m.take(picks)
}

// take makes picks the options picked for the user, and sends them if they
// changed.
func (m *MultiSelect[T]) take(picks []int) tea.Cmd {
	was := m.picks
	m.setPicks(picks)
	// The next letter typed starts another search. Until then, the rows stay as
	// they are.
	m.search.Editor().SelectAll()
	if slices.Equal(was, m.picks) {
		return nil
	}
	m.given = nil
	msg := MultiChangeMsg[T]{ID: m.id, Value: m.Value()}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// all picks the options that the menu shows, as many as there's room for.
func (m *MultiSelect[T]) all() tea.Cmd {
	picks := slices.Clone(m.picks)
	for j := range m.rows.Len() {
		if m.max > 0 && len(picks) >= m.max {
			break
		}
		if o := m.option(j); o >= 0 && m.place[o] == 0 && !m.opts[o].Disabled {
			picks = append(picks, o)
		}
	}
	return m.take(picks)
}

// none takes away the options picked that match the search.
func (m *MultiSelect[T]) none() tea.Cmd {
	shown := m.matches()
	return m.take(slices.DeleteFunc(slices.Clone(m.picks), func(o int) bool { return m.removable(o) && shown(o) }))
}

// option returns the option of row j of the menu, or -1 if it has none.
func (m *MultiSelect[T]) option(j int) int { return index(m.rows.Row(j).Item.Key) }

// query returns what the menu is searched for.
func (m *MultiSelect[T]) query() string { return strings.TrimSpace(m.search.Value()) }

// matches returns a function that reports whether option o matches the search.
func (m *MultiSelect[T]) matches() func(o int) bool {
	q := m.query()
	if q == "" {
		return func(int) bool { return true }
	}
	f := m.matcher(q)
	return func(o int) bool {
		_, _, ok := f(m.opts[o].Label, nil)
		return ok
	}
}

// survey finds out whether options that match the search can be picked, and taken
// away. It also sets what the menu says if it's empty, which it can be because
// those that match have left it.
func (m *MultiSelect[T]) survey() {
	m.canAll, m.canNone = false, false
	shown, some := m.matches(), false
	for _, o := range m.picks {
		if shown(o) {
			some = true
			if m.canNone = m.removable(o); m.canNone {
				break
			}
		}
	}
	switch {
	case !some:
		m.rows.Empty("No matches")
	case m.query() == "":
		m.rows.Empty("All picked")
	default:
		m.rows.Empty("Already picked")
	}
	if m.full() {
		return
	}
	for j := range m.rows.Len() {
		if o := m.option(j); o >= 0 && m.place[o] == 0 && !m.opts[o].Disabled {
			m.canAll = true
			return
		}
	}
}

// filter shows only the options that match query.
func (m *MultiSelect[T]) filter(query string) {
	m.spaced, m.sel = false, -1
	if query != "" {
		f := match.Phrase(query + " ")
		for i := range m.opts {
			if s := m.opts[i].Label; strings.Contains(s, " ") {
				if _, _, m.spaced = f(s, nil); m.spaced {
					break
				}
			}
		}
	}
	m.rows.Filter(strings.TrimSpace(query))
	m.syncRows()
	m.survey()
}

// reset empties the search, which shows every option.
func (m *MultiSelect[T]) reset() {
	m.search.SetValue("")
	m.filter("")
}

// IsOpen reports whether the menu is open.
func (m *MultiSelect[T]) IsOpen() bool { return m.menu.IsOpen() }

// Open opens the menu, with the cursor on the first option that's picked, or on
// the first of all if the menu has none that is. It does nothing if the field is
// disabled or has no options. If the field's status keeps the menu from opening, it
// shows why for a while instead.
func (m *MultiSelect[T]) Open() tea.Cmd {
	if !m.opens() {
		return m.blocked()
	}
	if m.menu.IsOpen() || len(m.opts) == 0 {
		return nil
	}
	m.reset()
	m.tall = len(m.src.items)
	if len(m.picks) > 0 && !m.hide {
		m.rows.SetCursor(m.src.keys[slices.Min(m.picks)])
	} else {
		m.rows.Home()
	}
	return m.menu.Open()
}

// Close closes the menu. What's picked stays picked.
func (m *MultiSelect[T]) Close() tea.Cmd { return m.menu.Close() }

func (m *MultiSelect[T]) toggle() tea.Cmd {
	if m.menu.IsOpen() {
		return m.Close()
	}
	return m.Open()
}

// blocked shows why the menu can't open, for a while.
func (m *MultiSelect[T]) blocked() tea.Cmd {
	if m.disabled || feedback.Tip(m.status, m.why) == "" {
		return nil
	}
	m.pinTo = m.now().Add(redraw.TipFor)
	return m.after(redraw.TipFor)
}

// pinned reports whether the reason the menu can't open shows now.
func (m *MultiSelect[T]) pinned() bool { return m.now().Before(m.pinTo) }

// typesSpace reports whether a space goes to the search. It does if what's typed
// there and a space still match an option.
func (m *MultiSelect[T]) typesSpace() bool {
	if !m.searchable || !m.spaced {
		return false
	}
	_, _, selected := m.search.Editor().Selection()
	return !selected
}

// typeKey types k in the search, if that's where it goes rather than to one of the
// menu's keys. It opens the menu for a letter that an option starts with.
func (m *MultiSelect[T]) typeKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !key.IsText(k) {
		return nil, false
	}
	if m.menu.IsOpen() {
		if k.Text != " " || !m.typesSpace() {
			return nil, false
		}
		return m.search.HandleKey(k, f)
	}
	if k.Text == " " || !m.typeahead || !m.opens() {
		return nil, false
	}
	if typeahead.Find(len(m.opts), 0, k.Text, func(i int) (string, bool) {
		return m.opts[i].Label, m.searchable || !m.hide || m.place[i] == 0
	}) < 0 {
		return nil, false
	}
	open := m.Open()
	var typed tea.Cmd
	if m.searchable {
		typed, _ = m.search.HandleKey(k, f)
	} else {
		if m.hide || len(m.picks) == 0 {
			// The cursor is on the first option only by default. Typing looks from
			// the one after the cursor, so go to the end for it to include the first.
			m.rows.End()
		}
		typed, _ = m.rows.HandleKey(k, f)
	}
	return tea.Batch(open, typed), true
}

// handlers returns the field's key handlers. While the menu is open, the field
// captures every key, so that the menu's rows and its search take theirs before
// the nodes around the field do. frame returns the frame on screen.
func (m *MultiSelect[T]) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	open := m.menu.IsOpen
	closed := func() bool { return !open() }
	hs := []key.Handler{key.Captures(key.CaptureAll).When(open)}
	toggle := m.rows.Toggle
	if m.hide {
		hs = append(hs, m.tagHandlers(km)...)
		toggle = m.rows.Activate
	}
	return append(hs,
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) { return m.typeKey(k, frame()) }),
		key.Do(km.Open, m.Open).When(closed),
		key.Do(km.Remove, func() tea.Cmd { return m.remove(m.last()) }).
			When(func() bool { return (closed() || m.hide && m.untyped()) && m.last() >= 0 }),
		key.Do(m.toggleKey(), toggle).When(open),
		key.Do(km.All, m.all).When(func() bool { return open() && m.canAll }),
		key.Do(km.None, m.none).When(func() bool { return open() && m.canNone }),
	)
}

// toggleKey returns the binding that acts on the option under the cursor. It only
// picks if those picked leave the menu, and says so unless the program named it.
func (m *MultiSelect[T]) toggleKey() key.Binding {
	b := m.km().Toggle
	if m.hide && b.Label == toggleLabel {
		b.Label = "pick"
	}
	return b
}

// HandleKey handles the keys of the field while it has focus, and those of the
// menu while it's open, as [key.Run] does. f is the frame on screen. It reports
// whether it used k. It's for a program that routes keys itself rather than with
// [bloom.Root.Update].
func (m *MultiSelect[T]) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() && !m.menu.IsOpen() {
		return nil, false
	}
	if cmd, used := key.Run(k, m.handlers(func() *bloom.Frame { return f })...); used {
		return cmd, true
	}
	if !m.menu.IsOpen() {
		return nil, false
	}
	if cmd, used := m.rows.HandleKey(k, f); used {
		return cmd, true
	}
	if m.searchable {
		if cmd, used := m.search.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return m.menu.HandleKey(k, f)
}

// Update handles text pasted into the search, and the menu closing. If the field
// has the model's focus (see [MultiSelect.FocusFrom]), Update also closes the menu
// once the focus has moved out of it, or once the field has left the screen. f is
// the frame on screen. Update reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. It ignores key
// presses, which reach the field's nodes with Root.Update, or through
// [MultiSelect.HandleKey].
func (m *MultiSelect[T]) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if msg, ok := msg.(overlay.ClosedMsg); ok && msg.ID == m.menu.ID() {
		return nil, true
	}
	cmd, _ := m.menu.Update(msg, f)
	if !m.menu.IsOpen() && !m.Focused() {
		m.sel = -1
	}
	if !m.searchable || !m.menu.IsOpen() {
		return cmd, false
	}
	typed, used := m.search.Update(msg, f)
	return tea.Batch(cmd, typed), used
}
