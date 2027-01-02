// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback"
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

// Option is one of the options of a [Select], a [Combo] or a [MultiSelect]
// whose values have type T.
type Option[T comparable] struct {
	// Value is the field's value once the option is picked.
	Value T
	// Label names the option in the menu, and in the field once it's picked.
	// In a select, typing its first letters finds the option. If it's empty,
	// the label is the value as fmt.Sprint prints it, so options of strings
	// need only their values.
	Label string
	// Detail says more about the option, for example "eu-west-1" for
	// "Dublin". It's shown beside the label in the menu, in a column of
	// its own.
	Detail string
	// Hint explains the option. It shows on a line under the options while
	// the cursor is on this one.
	Hint string
	// Group is the heading the option goes under. Options next to each other
	// with the same group share its heading, and a line separates one group
	// from the next. Empty shows no heading.
	Group string
	// Disabled shows the option but keeps it from being picked. Why says
	// why, for example "no quota", and is shown beside the label in place of
	// the detail. In a select or a multi-select, the cursor can still rest on
	// the option. In a combo, the cursor passes over it.
	Disabled bool
	Why      string
}

// labeled returns opts, giving each option that has no label its value as a
// label. It doesn't change the slice it's given, and copies it only if an
// option needs a label.
func labeled[T comparable](opts []Option[T]) []Option[T] {
	out, copied := opts, false
	for i := range opts {
		if opts[i].Label != "" {
			continue
		}
		if !copied {
			out, copied = slices.Clone(opts), true
		}
		out[i].Label = fmt.Sprint(opts[i].Value)
	}
	return out
}

// ErrRequired is the error of a required field while nothing is picked, for
// example of a [Select.Required] select.
var ErrRequired = errors.New("required")

// ChangeMsg is sent when the user picks another option or clears the value.
// A free text [Combo] sends it for text the user types as well. A [Select]
// with [Select.OnChange] set, or a Combo with [Combo.OnChange] set, passes
// it to that function instead.
type ChangeMsg[T comparable] struct {
	// ID is the ID of the select or combo.
	ID bloom.ID
	// Index is the index of the option among the options the field has now.
	// It's -1 for a cleared value, for free text, and for a recent option
	// that isn't one of the field's options. Value is the option's value, or
	// the zero value if there is no option.
	Index int
	Value T
	// Text is what the field shows: the option's label, or the text typed in
	// a free text combo.
	Text string
}

// PreviewMsg is sent when a select with [Select.Preview] on changes the
// value it shows, as the cursor moves over the options of its open menu. The
// page can use it to show the value too, before the user picks it. If the
// menu closes without a pick, it's sent once more with Restored set and the
// value picked before, to put the page back.
//
// A select with [Select.OnPreview] set passes it to that function instead.
type PreviewMsg[T comparable] struct {
	// ID is the ID of the select.
	ID bloom.ID
	// Index is the index of the option shown, or -1 for none. Value is its
	// value, or the zero value.
	Index int
	Value T
	// Restored is set when the menu closed without a pick. The value is then
	// the one that was picked before the menu opened.
	Restored bool
}

// Select is a field that shows a value and opens a menu of options to pick
// another. The menu floats in a layer of the select's own, so it can extend
// past the edges of a dialog the select is in. It opens above the field
// where there's no room below. Make one with [New].
type Select[T comparable] struct {
	id     bloom.ID
	opts   []Option[T]
	rowOf  []int // the row of each option in the menu's list
	chosen int   // -1 for none

	label, placeholder string
	required, shown    bool // shown: the error shows, because Check was called
	clearable          bool
	typeahead, preview bool
	disabled           bool
	status             feedback.Status
	why                string

	styles  styled.Styles[SelectStyles]
	look    Look
	drawn   SelectStyles // the styles of the layout drawn last
	method  ansi.Method  // how the terminal measures text, as of the last layout
	keys    key.Keys[SelectKeyMap]
	rowKeys key.Keys[collection.KeyMap]

	list        *list.Model
	menu        *overlay.Float
	noScrollbar bool

	focus   *bloom.Focus
	focused bool

	moved bool // the cursor moved since the menu opened
	// sent is the option the select last reported as shown, for PreviewMsg.
	// It's -2 if that option has since been removed.
	sent int

	wide  widths           // the widest of each of the options' texts
	typed typeahead.Buffer // the letters typed to find an option
	pinTo time.Time        // the reason the select can't open shows until then

	now       func() time.Time
	after     func(time.Duration) tea.Cmd // redraw.After, or nothing in tests
	onChange  func(ChangeMsg[T]) tea.Cmd
	onPreview func(PreviewMsg[T]) tea.Cmd
}

// New returns a select of opts with the default styles and keys. Nothing is
// picked, and the select is focused.
func New[T comparable](opts ...Option[T]) *Select[T] {
	m := &Select[T]{
		chosen: -1, sent: -1,
		placeholder: "Choose…",
		typeahead:   true, focused: true,
		keys:    key.NewKeys(DefaultSelectKeyMap()),
		rowKeys: key.NewKeys(DefaultRowKeyMap()),
		now:     time.Now,
		after:   redraw.After,
	}
	m.styles = styled.New(func(sc style.Scope) SelectStyles { return SelectStylesFor(sc, m.look) })
	m.drawn = m.st()
	m.list = list.New(nil).Filterable(false).HideScrollbar(true).Selection(list.SelectSingle).
		Render(m.row).
		StylesFunc(func(style.Scope) list.Styles { return m.drawn.List }).
		OnMove(func(list.Event) tea.Cmd { m.moved = true; return m.sync() }).
		OnActivate(func(e list.Event) tea.Cmd { return m.pick(index(e.Key)) }).
		OnSelect(func(list.SelectMsg) tea.Cmd { return nil })
	m.list.RowKeyMap(*m.rowKeys.Get())
	m.menu = overlay.New(nil, "").Side(bloom.Bottom, bloom.Stretch).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float }).
		KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	m.SetID(bloom.NewID("select"))
	return m.SetOptions(opts...)
}

// index returns the index of the option for the key of a row in the menu's
// list, or -1 if the row isn't an option.
func index(k string) int {
	i, err := strconv.Atoi(k)
	if err != nil {
		return -1
	}
	return i
}

// ID returns the select's ID. It's the ID of the field's node in the frame,
// which takes focus and which the menu is anchored to.
func (m *Select[T]) ID() bloom.ID { return m.id }

// SetID sets the select's ID, in place of the one [New] made. Use it
// to give the select an ID the program knows, for example to focus it
// with [bloom.Focus].
func (m *Select[T]) SetID(id bloom.ID) *Select[T] {
	m.id = id
	m.list.SetID(id.Sub("list"))
	m.menu.SetID(id.Sub("menu")).Anchor(id)
	return m
}

// SetOptions replaces the options. The value picked stays picked if one of
// the new options has it. Otherwise nothing is picked. SetOptions also
// closes the menu, and puts back the value if another was previewed.
func (m *Select[T]) SetOptions(opts ...Option[T]) *Select[T] {
	v, ok := m.Value()
	previewed := m.sent != m.chosen
	m.menu.Close()
	opts = labeled(opts)
	m.opts = opts
	m.wide = widths{}
	m.rowOf = make([]int, len(opts))
	items := make(list.Items, 0, len(opts)+4)
	for i, o := range opts {
		if i == 0 || o.Group != opts[i-1].Group {
			if i > 0 {
				sep := list.Separator()
				sep.Key = "sep:" + strconv.Itoa(i)
				items = append(items, sep)
			}
			if o.Group != "" {
				h := list.Heading(o.Group)
				h.Key = "group:" + strconv.Itoa(i)
				items = append(items, h)
			}
		}
		m.wide.add(o.Label, o.Detail, o.Why, o.Group, o.Disabled, o.Hint != "")
		m.rowOf[i] = len(items)
		items = append(items, list.Item{
			Key: strconv.Itoa(i), Title: o.Label, Detail: o.Detail,
			Disabled: o.Disabled, Reason: o.Why,
		})
	}
	m.list.SetSource(items)
	m.Select(-1)
	if ok {
		m.SetValue(v)
	}
	if previewed {
		// The page still shows an option that is gone. The next message the
		// select handles puts the value back.
		m.sent = -2
	}
	return m
}

// Options returns the options.
func (m *Select[T]) Options() []Option[T] { return m.opts }

// Label sets the select's label. It's drawn on the field's top border if the
// look has one, or else before the field.
func (m *Select[T]) Label(s string) *Select[T] { m.label = s; return m }

// Placeholder sets the text shown while nothing is picked. The default
// is "Choose…".
func (m *Select[T]) Placeholder(s string) *Select[T] { m.placeholder = s; return m }

// Clearable sets whether the user can clear the select's value, for a value
// that's optional. While an option is picked, the select shows a button that
// clears it, and the Clear key clears it too.
func (m *Select[T]) Clearable(on bool) *Select[T] { m.clearable = on; return m }

// Required makes the select invalid while nothing is picked, with the error
// [ErrRequired]. Use it for a form that needs an answer, for example.
func (m *Select[T]) Required(on bool) *Select[T] { m.required = on; return m }

// IsRequired reports whether the user has to pick an option.
func (m *Select[T]) IsRequired() bool { return m.required }

// Err returns [ErrRequired] while the select is required and nothing is
// picked, whether or not the error shows yet. Otherwise it returns nil.
func (m *Select[T]) Err() error {
	if m.required && m.chosen < 0 {
		return ErrRequired
	}
	return nil
}

// Check returns the select's error, if it has one. From then on, the select
// shows its error under the field whenever it has one. Call it when a form
// is submitted, for example.
func (m *Select[T]) Check() error {
	m.shown = true
	return m.Err()
}

// ShowsErr reports whether the select shows its error now.
func (m *Select[T]) ShowsErr() bool { return m.shown && m.Err() != nil }

// HideErr hides the select's error until the next Check. Use it to start over, for
// example when a form is reset. Err still returns the error.
func (m *Select[T]) HideErr() { m.shown = false }

// Typeahead sets whether typing the first letters of an option's label moves
// the cursor to it, opening the menu if it's closed. It's on by default.
// When it's off, letters are left to the nodes around the select.
func (m *Select[T]) Typeahead(on bool) *Select[T] { m.typeahead = on; return m }

// HideScrollbar sets whether the menu's scrollbar is left out. The scrollbar
// shows by default, on the menu's right border. In a menu without that
// border, it's in a column beside the options while they scroll.
func (m *Select[T]) HideScrollbar(hide bool) *Select[T] { m.noScrollbar = hide; return m }

// Preview sets whether the field shows the option under the cursor while the
// menu is open. The select then sends a [PreviewMsg] each time that changes,
// for a page that shows the option too. It's off by default, and
// [Select.OnPreview] turns it on.
func (m *Select[T]) Preview(on bool) *Select[T] { m.preview = on; return m }

// Disabled stops the select from opening or taking focus, and dims it. To
// disable one option, use [Option.Disabled].
func (m *Select[T]) Disabled(disabled bool) *Select[T] {
	m.disabled = disabled
	if disabled {
		m.Blur()
	}
	return m
}

// IsDisabled reports whether the select is disabled.
func (m *Select[T]) IsDisabled() bool { return m.disabled }

// Status sets whether the select can be changed, and why not. It's marked
// as [feedback] marks actions everywhere, and why is the app's own reason.
// If s doesn't run (see [feedback.Status.Runs]), the value is struck
// through, the status's mark takes the place of the arrow, and the field's
// tooltip says why.
//
// Such a select still takes focus, so that keyboard users can reach the
// reason. A key or a click that would open the menu shows the reason for a
// while instead.
func (m *Select[T]) Status(s feedback.Status, why string) *Select[T] {
	m.status, m.why = s, why
	if !m.opens() {
		m.menu.Close()
	}
	return m
}

// opens reports whether the menu can open.
func (m *Select[T]) opens() bool { return !m.disabled && m.status.Runs() }

// Look sets how the select's field is framed. The default is [Inset].
func (m *Select[T]) Look(l Look) *Select[T] {
	m.look = l
	m.styles.Reset()
	return m
}

// Styles sets how the select looks, whatever the theme. It replaces the
// styles of its [Select.Look].
func (m *Select[T]) Styles(s SelectStyles) *Select[T] {
	m.styles.Set(s)
	return m
}

// StylesFunc sets fn to return the select's styles, in place of those of its
// [Select.Look]. The scope passed to fn is for the theme and the layer the
// select is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the select is drawn. If the styles are slow to make,
// keep them until what they're made from changes.
func (m *Select[T]) StylesFunc(fn func(sc style.Scope) SelectStyles) *Select[T] {
	m.styles.Func(fn)
	return m
}

func (m *Select[T]) st() SelectStyles { return m.styles.Get() }

// KeyMap sets the select's own keys. For the keys of the options in its
// menu, use [Select.RowKeyMap].
func (m *Select[T]) KeyMap(km SelectKeyMap) *Select[T] {
	m.keys.Set(km)
	m.syncKeys()
	return m
}

// RowKeyMap sets the keys that move through the options of an open
// menu and pick one. The list in the menu handles them. The default
// is [DefaultRowKeyMap].
func (m *Select[T]) RowKeyMap(km collection.KeyMap) *Select[T] {
	m.rowKeys.Set(km)
	m.syncKeys()
	return m
}

// Rebind makes the select look up its keys by ID in lk, for example in
// the user's keymap. This covers its own keys and those of the options in
// its menu.
func (m *Select[T]) Rebind(lk key.Lookup) *Select[T] {
	m.keys.Use(lk)
	m.rowKeys.Use(lk)
	m.syncKeys()
	return m
}

// syncKeys gives the menu's list and float their keys, as the user's keymap
// has them now.
func (m *Select[T]) syncKeys() {
	m.keys.Sync()
	m.rowKeys.Sync()
	m.list.RowKeyMap(*m.rowKeys.Get())
	m.menu.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
}

// km returns the select's keys, as the user's keymap has them now.
func (m *Select[T]) km() *SelectKeyMap {
	if m.keys.Sync() || m.rowKeys.Sync() {
		m.syncKeys()
	}
	return m.keys.Get()
}

// OnChange sets fn to run when the user picks another option, or clears
// the value. Without it, the select sends a [ChangeMsg].
func (m *Select[T]) OnChange(fn func(ChangeMsg[T]) tea.Cmd) *Select[T] {
	m.onChange = fn
	return m
}

// OnPreview turns previewing on (see [Select.Preview]), and sets fn to run
// in place of sending a [PreviewMsg]. fn runs each time the value the select
// shows changes while its menu is open, and once more if the menu closes
// without a pick. A nil fn turns previewing off.
func (m *Select[T]) OnPreview(fn func(PreviewMsg[T]) tea.Cmd) *Select[T] {
	m.onPreview = fn
	m.preview = fn != nil
	return m
}

// FocusFrom makes the select take its focus from f, the model's focus. The
// select is then focused while f has its ID, and with [bloom.WithFocus], tab
// and a click can focus it. When the focus leaves the select, its menu
// closes, and the value is put back if another was previewed.
//
// Without FocusFrom, the select keeps its own focus, which only
// [Select.Focus], [Select.Blur] and a click on the field change.
func (m *Select[T]) FocusFrom(f *bloom.Focus) *Select[T] {
	m.focus = f
	m.menu.Focus(f)
	return m
}

// Focus focuses the select, unless it's disabled.
func (m *Select[T]) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the select and closes its menu.
func (m *Select[T]) Blur() {
	m.menu.Close() // first, because it gives the focus back to the select
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the select has focus.
func (m *Select[T]) Focused() bool {
	if m.disabled {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Index returns the index of the option picked, or -1 if nothing is picked.
func (m *Select[T]) Index() int { return m.chosen }

// Value returns the value of the option picked, and whether one is picked.
func (m *Select[T]) Value() (T, bool) { return m.valueAt(m.chosen), m.chosen >= 0 }

// valueAt returns option i's value, or the zero value if i is out of range.
func (m *Select[T]) valueAt(i int) T {
	if i < 0 || i >= len(m.opts) {
		var zero T
		return zero
	}
	return m.opts[i].Value
}

// SetValue picks the first option with value v, even one the user can't
// pick. It reports whether there is such an option. It doesn't run
// [Select.OnChange].
func (m *Select[T]) SetValue(v T) bool {
	for i, o := range m.opts {
		if o.Value == v {
			m.Select(i)
			return true
		}
	}
	return false
}

// Select picks option i as [Select.SetValue] does, or no option if i is -1.
// It does nothing if i is out of range.
func (m *Select[T]) Select(i int) *Select[T] {
	if i < -1 || i >= len(m.opts) {
		return m
	}
	m.chosen = i
	if !m.menu.IsOpen() {
		m.sent = i
	}
	if i >= 0 {
		m.list.SetSelected(strconv.Itoa(i))
	} else {
		m.list.SetSelected()
	}
	return m
}

// Clear leaves nothing picked. Like [Select.SetValue], it doesn't
// run [Select.OnChange].
func (m *Select[T]) Clear() *Select[T] { return m.Select(-1) }

// IsOpen reports whether the menu is open.
func (m *Select[T]) IsOpen() bool { return m.menu.IsOpen() }

// Open opens the menu, with the cursor on the value picked, or on the first
// option if nothing is picked. It does nothing if the select is disabled or
// has no options. If the select's status keeps it from opening, it shows why
// for a while instead.
func (m *Select[T]) Open() tea.Cmd {
	if !m.opens() {
		return m.blocked()
	}
	if m.menu.IsOpen() || len(m.opts) == 0 {
		return nil
	}
	if m.chosen >= 0 {
		m.list.SetCursor(strconv.Itoa(m.chosen))
	} else {
		m.list.Collection().Home()
	}
	// The cursor is only where the menu opens. The user hasn't moved it yet.
	m.typed, m.moved = typeahead.Buffer{}, false
	return m.menu.Open()
}

// Close closes the menu without picking, and puts back the value if another
// was previewed.
func (m *Select[T]) Close() tea.Cmd {
	if !m.menu.IsOpen() {
		return nil
	}
	return tea.Batch(m.menu.Close(), m.sync())
}

// toggle opens the menu, or closes it without picking.
func (m *Select[T]) toggle() tea.Cmd {
	if m.menu.IsOpen() {
		return m.Close()
	}
	return m.Open()
}

// blocked shows why the select can't open, for a while.
func (m *Select[T]) blocked() tea.Cmd {
	if m.disabled || feedback.Tip(m.status, m.why) == "" {
		return nil
	}
	m.pinTo = m.now().Add(redraw.TipFor)
	return m.after(redraw.TipFor)
}

// pinned reports whether the reason the select can't open shows now.
func (m *Select[T]) pinned() bool { return m.now().Before(m.pinTo) }

// pick picks option i for the user, closes the menu, and sends the change if
// the value is another one.
func (m *Select[T]) pick(i int) tea.Cmd {
	if i < 0 || i >= len(m.opts) || m.opts[i].Disabled {
		return nil
	}
	changed := i != m.chosen
	m.chosen, m.sent = i, i
	closed := m.menu.Close()
	if !changed {
		return closed
	}
	return tea.Batch(closed, m.changed())
}

// StepBy picks the option n after the one picked as the user does, or before it if n is
// negative, and sends the change. It passes over the options that can't be picked, and stops
// at the last one. With none picked, it counts from the end that it comes from. It closes the
// menu, and does nothing while that can't open.
func (m *Select[T]) StepBy(n int) tea.Cmd {
	if !m.opens() || n == 0 {
		return nil
	}
	dir := 1
	if n < 0 {
		n, dir = -n, -1
	}
	to, i := m.chosen, m.chosen
	if i < 0 && dir < 0 {
		i = len(m.opts)
	}
	for i += dir; n > 0 && i >= 0 && i < len(m.opts); i += dir {
		if !m.opts[i].Disabled {
			to, n = i, n-1
		}
	}
	return m.pick(to)
}

// clear clears the value for the user, and sends the change.
func (m *Select[T]) clear() tea.Cmd {
	if m.chosen < 0 {
		return nil
	}
	m.Select(-1)
	return m.changed()
}

// changed sends the select's value, after the user changed it.
func (m *Select[T]) changed() tea.Cmd {
	msg := ChangeMsg[T]{ID: m.id, Index: m.chosen, Value: m.valueAt(m.chosen)}
	if m.chosen >= 0 {
		msg.Text = m.opts[m.chosen].Label
	}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// cursor returns the index of the option under the menu's cursor, or -1 if
// there is none.
func (m *Select[T]) cursor() int {
	if _, k, ok := m.list.Cursor(); ok {
		return index(k)
	}
	return -1
}

// showing returns the index of the option the field shows. That is normally
// the option picked. With previewing on, it's the option under the cursor
// while the menu is open, once the user has moved the cursor and if that
// option can be picked.
func (m *Select[T]) showing() int {
	if m.preview && m.moved && m.menu.IsOpen() {
		if i := m.cursor(); i >= 0 && !m.opts[i].Disabled {
			return i
		}
	}
	return m.chosen
}

// sync sends a [PreviewMsg] if the option the field shows has changed, for
// example because the cursor moved or the menu closed without a pick.
func (m *Select[T]) sync() tea.Cmd {
	i := m.showing()
	if i == m.sent {
		return nil
	}
	m.sent = i
	if !m.preview {
		return nil
	}
	msg := PreviewMsg[T]{ID: m.id, Index: i, Value: m.valueAt(i), Restored: !m.menu.IsOpen()}
	if m.onPreview != nil {
		return m.onPreview(msg)
	}
	return func() tea.Msg { return msg }
}

// find adds s to the letters typed so far, and moves the cursor to the next
// option whose label starts with them. It opens the menu if it's closed.
func (m *Select[T]) find(s string) tea.Cmd {
	// A first letter, or the same letter repeated, searches from the option
	// after the cursor. If the menu just opened with nothing picked, the
	// cursor is on the first option only by default, so the search includes
	// that option.
	past := m.menu.IsOpen() || m.chosen >= 0
	open := m.Open()
	prefix, next := m.typed.Type(m.now(), s)
	from := max(m.cursor(), 0)
	if next && past {
		from++
	}
	i := typeahead.Find(len(m.opts), from, prefix, m.findable)
	var moved tea.Cmd
	if i >= 0 {
		moved = m.list.Collection().MoveTo(m.rowOf[i], 1)
	}
	return tea.Batch(open, moved, m.after(typeahead.Timeout+50*time.Millisecond))
}

// typingNow returns the letters typed to find an option, while the next
// letter would still add to them.
func (m *Select[T]) typingNow() string { return m.typed.Typed(m.now()) }

// typeKey finds an option by the text of k, if k types text and typeahead
// is on.
//
// Space adds to letters already being typed. Otherwise it's left to the keys
// that open the menu and pick. While the menu is closed, a letter that no
// option starts with is left to the nodes around the select, for example for
// the program's own keys.
func (m *Select[T]) typeKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.typeahead || !m.opens() || !key.IsText(k) {
		return nil, false
	}
	if k.Text == " " && m.typingNow() == "" {
		return nil, false
	}
	if !m.menu.IsOpen() && typeahead.Find(len(m.opts), 0, k.Text, m.findable) < 0 {
		return nil, false
	}
	return m.find(k.Text), true
}

// findable returns option i's label, and whether typing can find the option,
// which is so if it can be picked.
func (m *Select[T]) findable(i int) (string, bool) { return m.opts[i].Label, !m.opts[i].Disabled }

// handlers returns the field's key handlers. While the menu is open, the
// field captures every key. The options therefore take the arrows before the
// nodes around the select do, and letters find options before the program's
// keys run.
func (m *Select[T]) handlers() []key.Handler {
	km := m.km()
	open := m.menu.IsOpen
	return []key.Handler{
		key.Captures(key.CaptureAll).When(open),
		key.Func(m.typeKey),
		key.Do(km.Open, m.Open).When(func() bool { return !open() }),
		key.Do(km.Clear, m.clear).When(func() bool { return !open() && m.clearable && m.chosen >= 0 && m.opens() }),
	}
}

// HandleKey handles the keys of the field while the select has focus, and
// those of the menu while it's open, as [key.Run] does. f is the frame on
// screen. It reports whether it used k. It's for a program that routes keys
// itself rather than with [bloom.Root.Update].
func (m *Select[T]) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() && !m.menu.IsOpen() {
		return nil, false
	}
	if cmd, used := key.Run(k, m.handlers()...); used {
		return cmd, true
	}
	if !m.menu.IsOpen() {
		return nil, false
	}
	if cmd, used := m.list.HandleKey(k, f); used {
		return cmd, true
	}
	return m.menu.HandleKey(k, f)
}

// Update handles the select's menu closing, and puts back the value if
// another was previewed. If the select has the model's focus (see
// [Select.FocusFrom]), Update also closes the menu once the focus has moved
// out of it, or once the field has left the screen. f is the frame on
// screen. Update reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it, so that
// the menu closes before the next frame is drawn when the focus moves.
//
// Update ignores key presses. They reach the select's nodes with
// Root.Update, or through [Select.HandleKey].
func (m *Select[T]) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if msg, ok := msg.(overlay.ClosedMsg); ok && msg.ID == m.menu.ID() {
		return m.sync(), true
	}
	cmd, _ := m.menu.Update(msg, f)
	if !m.menu.IsOpen() {
		// If something other than Close closed the menu, for example Blur,
		// put back the value it previewed now.
		cmd = tea.Batch(cmd, m.sync())
	}
	return cmd, false
}
