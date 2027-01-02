// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"context"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/overlay"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// CreateMsg is sent when the user asks a [Combo.Creatable] combo to create
// an option for what's typed, because no option has that label. A combo with
// [Combo.OnCreate] set passes it to that function instead.
type CreateMsg struct {
	// ID is the ID of the combo.
	ID bloom.ID
	// Text is what's typed, without spaces at its start and end.
	Text string
}

// These are the keys of the menu's rows that aren't options. An option's row
// has the key "o" followed by its index, and a recent option's row "r"
// followed by its index.
const (
	keyCreate  = "create"
	keyLoading = "loading"
	keyFailed  = "failed"
	keyRecent  = "group:recent"
)

// Combo is a text input that suggests options in a menu under it while the
// user types, with the letters that matched highlighted. It works as a
// combobox or an autocomplete.
//
// In a strict combo, the default, the value is one of the options. In a free
// text combo, the value is whatever is typed, and also an option if one has
// that label (see [Combo.Strict]). The menu floats in a layer of the combo's
// own, like that of a [Select]. Make one with [NewCombo].
type Combo[T comparable] struct {
	in     *input.Text
	opts   []Option[T]
	recent []Option[T]
	keep   int // how many recent picks to keep

	picked    Option[T] // the value, while has is set
	has       bool
	committed string // the text when it was last picked or taken
	// filtering is set once the text has been edited since it was last
	// picked or taken. The menu then shows the options that match it. Until
	// then, the menu shows every option.
	filtering bool

	strict, ghostOnly, creatable bool
	matcher                      collection.Matcher
	empty                        string

	list    *list.Model
	menu    *overlay.Float
	okeys   []string   // the keys of the options' rows, made once per set of options
	creates string     // what the menu's create row creates, or empty if there is none
	wide    widths     // the widest texts of the options and recent options
	f       match.Func // matches what's typed, to highlight it in the rows
	// dismissed is set when the menu is closed without a pick. It's cleared
	// when what's typed changes or the menu is opened again.
	dismissed bool
	moved     bool // the user moved the cursor since what's typed changed

	load      func(ctx context.Context, query string) ([]Option[T], error)
	stop      context.CancelFunc // cancels the request in progress, or nil
	loadDelay time.Duration
	seq       int  // the number of the last request for options
	loading   bool // a request is in progress
	loaded    bool // the options are those a request loaded for loadedFor
	loadedFor string
	loadErr   error
	spinner   *feedback.Spinner
	spin      func() tea.Cmd // starts the spinner; tests leave out its ticks

	styles styled.Styles[ComboStyles]
	look   Look
	drawn  ComboStyles // the styles of the layout drawn last
	method ansi.Method // how the terminal measures text, as of the last layout
	keys   key.Keys[ComboKeyMap]

	had bool // the combo had focus when leave last ran

	// These are for a petal made of a combo, such as [Tags]. skip leaves out
	// the options it reports true for, and locked keeps the menu closed while
	// it reports true. Both can be nil. settle runs once the focus has left,
	// and is commit by default. sparse keeps the menu of free text closed while
	// it has no rows, where it would otherwise say that nothing matches.
	skip   func(v T) bool
	locked func() bool
	settle func() tea.Cmd
	sparse bool

	onChange func(ChangeMsg[T]) tea.Cmd
	onCreate func(CreateMsg) tea.Cmd
}

// NewCombo returns a strict combo of opts with the default styles and keys.
// Nothing is picked, and the combo is focused.
func NewCombo[T comparable](opts ...Option[T]) *Combo[T] {
	m := &Combo[T]{
		in:        input.NewText(),
		strict:    true,
		matcher:   collection.Fuzzy,
		empty:     "No matches",
		loadDelay: 120 * time.Millisecond,
		keys:      key.NewKeys(DefaultComboKeyMap()),
	}
	m.styles = styled.New(func(sc style.Scope) ComboStyles { return ComboStylesFor(sc, m.look) })
	m.drawn = m.st()
	m.in.StylesFunc(func(style.Scope) input.Styles { return m.drawn.Input }).OnChange(m.edited)
	m.list = list.New(nil).Filterable(false).HideScrollbar(true).SkipDisabled(true).
		Selection(list.SelectSingle).
		Render(m.row).
		StylesFunc(func(style.Scope) list.Styles { return m.drawn.List }).
		OnMove(func(list.Event) tea.Cmd { m.ghost(); return nil }).
		OnActivate(func(e list.Event) tea.Cmd { return m.activate(e.Key) }).
		OnSelect(func(list.SelectMsg) tea.Cmd { return nil })
	// The field handles the keys, so the menu's list only handles the mouse.
	m.list.RowKeyMap(collection.KeyMap{})
	m.menu = overlay.New(nil, "").Side(bloom.Bottom, bloom.Stretch).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float }).
		KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	m.spinner = feedback.NewSpinner("Searching…").
		StylesFunc(func(style.Scope) feedback.SpinnerStyles { return m.drawn.Loading })
	m.spin = m.spinner.Start
	m.settle = m.commit
	m.SetID(bloom.NewID("combo"))
	return m.SetOptions(opts...)
}

// ID returns the combo's ID. It's the ID of the field's node in the frame,
// which takes focus and which the menu is anchored to.
func (m *Combo[T]) ID() bloom.ID { return m.in.ID() }

// SetID sets the combo's ID, in place of the one [NewCombo] made. Use it
// to give the combo an ID the program knows, for example to focus it
// with [bloom.Focus].
func (m *Combo[T]) SetID(id bloom.ID) *Combo[T] {
	m.in.SetID(id)
	m.list.SetID(id.Sub("list"))
	m.menu.SetID(id.Sub("menu")).Anchor(id)
	return m
}

// Input returns the combo's text input. Use it for what the combo doesn't
// set itself, for example a prefix, a limit, validation, or what submitting
// does. Don't set its styles, OnChange, suggestions or Intercept, because
// the combo uses them.
func (m *Combo[T]) Input() *input.Text { return m.in }

// SetOptions replaces the options, and keeps the value picked and what's
// typed. A combo that loads its options (see [Combo.Load]) shows these until
// it has loaded some.
func (m *Combo[T]) SetOptions(opts ...Option[T]) *Combo[T] {
	m.setOptions(opts)
	m.loaded = false
	m.rebuild()
	return m
}

// setOptions makes opts the options, and makes the keys of their rows. It
// also measures them all, so that the menu keeps its width as typing narrows
// the options.
func (m *Combo[T]) setOptions(opts []Option[T]) {
	m.opts = labeled(opts)
	m.okeys = m.okeys[:0]
	for i := range m.opts {
		m.okeys = append(m.okeys, "o"+strconv.Itoa(i))
	}
	m.measure()
}

// measure measures the texts of the options and the recent options.
func (m *Combo[T]) measure() {
	m.wide = widths{}
	for _, opts := range [][]Option[T]{m.opts, m.recent} {
		for i := range opts {
			o := &opts[i]
			m.wide.add(o.Label, o.Detail, o.Why, o.Group, o.Disabled, o.Hint != "")
		}
	}
}

// Options returns the options, as last set or loaded.
func (m *Combo[T]) Options() []Option[T] { return m.opts }

// Label sets the combo's label. It's drawn on the field's top border if the
// look has one, or else before the field.
func (m *Combo[T]) Label(s string) *Combo[T] { m.in.Label(s); return m }

// Placeholder sets the text shown while nothing is typed.
func (m *Combo[T]) Placeholder(s string) *Combo[T] { m.in.Placeholder(s); return m }

// Clearable sets whether the field shows a button at its end that clears
// what's typed. The input's clear key, esc, then clears it too while the
// menu is closed.
func (m *Combo[T]) Clearable(on bool) *Combo[T] { m.in.Clearable(on); return m }

// Required makes the combo invalid while nothing is typed, with the error
// [input.ErrRequired]. In a strict combo, nothing is typed only while
// nothing is picked.
func (m *Combo[T]) Required(on bool) *Combo[T] { m.in.Required(on); return m }

// IsRequired reports whether the combo needs a value.
func (m *Combo[T]) IsRequired() bool { return m.in.IsRequired() }

// Check returns the combo's error, if it has one. From then on, the combo
// shows its error under the field whenever it has one. Call it when a form
// is submitted, for example.
func (m *Combo[T]) Check() error { return m.in.Check() }

// Err returns the combo's error, whether or not it shows yet.
func (m *Combo[T]) Err() error { return m.in.Err() }

// ShowsErr reports whether the combo shows its error now.
func (m *Combo[T]) ShowsErr() bool { return m.in.ShowsErr() }

// HideErr hides the combo's error, as before the first edit. Use it to start over,
// for example when a form is reset. Err still returns the error, which shows again
// once the next edit ends, or with Check.
func (m *Combo[T]) HideErr() { m.in.HideErr() }

// Disabled stops the combo from opening or taking focus, and dims it.
func (m *Combo[T]) Disabled(on bool) *Combo[T] {
	if on {
		m.menu.Close() // first, as in Blur
	}
	m.in.Disabled(on)
	return m
}

// IsDisabled reports whether the combo is disabled.
func (m *Combo[T]) IsDisabled() bool { return m.in.IsDisabled() }

// Strict sets whether the value has to be one of the options. It's on by
// default. When the focus leaves a strict combo, or enter is pressed with no
// option to pick, text that isn't an option's label is replaced by the label
// of the value picked. If nothing is typed, the value is cleared.
//
// With Strict off, the combo takes free text. The value is what's typed, and
// also the option with that label, if there is one.
func (m *Combo[T]) Strict(on bool) *Combo[T] { m.strict = on; return m }

// IsStrict reports whether the value has to be one of the options.
func (m *Combo[T]) IsStrict() bool { return m.strict }

// GhostOnly sets whether the combo keeps its menu closed and suggests only
// with ghost text after what's typed. It suggests the first option whose
// label starts with what's typed. In [ComboKeyMap], Down and Up go through
// the other options that do, and Accept picks the one suggested. It's off
// by default.
func (m *Combo[T]) GhostOnly(on bool) *Combo[T] {
	m.ghostOnly = on
	if on {
		m.menu.Close()
	}
	m.rebuild()
	return m
}

// Matcher sets how what's typed is matched to the options' labels. The
// default is [collection.Fuzzy]. [collection.Contains] is another, or the
// program can give its own. The menu shows the options that match, best
// match first. A nil fn sets the default.
func (m *Combo[T]) Matcher(fn collection.Matcher) *Combo[T] {
	if fn == nil {
		fn = collection.Fuzzy
	}
	m.matcher = fn
	m.rebuild()
	return m
}

// Empty sets what the menu says when no option matches what's typed. The
// default is "No matches".
func (m *Combo[T]) Empty(s string) *Combo[T] { m.empty = s; return m }

// Creatable sets whether the menu offers to create an option for what's
// typed. The offer is a row after the options, shown while no option has
// that label. When the user picks the row, the combo runs [Combo.OnCreate],
// or sends a [CreateMsg].
//
// The program then adds the option, and picks it with [Combo.SetValue].
// Until it does, the field keeps what was typed. A free text combo also
// takes the text as its value.
func (m *Combo[T]) Creatable(on bool) *Combo[T] {
	m.creatable = on
	m.rebuild()
	return m
}

// OnCreate turns on [Combo.Creatable], and sets fn to run when the user asks
// to create an option for what's typed, in place of sending a [CreateMsg]. A
// nil fn turns Creatable off.
func (m *Combo[T]) OnCreate(fn func(CreateMsg) tea.Cmd) *Combo[T] {
	m.onCreate = fn
	return m.Creatable(fn != nil)
}

// Recent sets how many of the options picked last the combo keeps. The menu
// shows them first, under a heading, while it shows every option. The
// default is zero, which keeps none.
func (m *Combo[T]) Recent(n int) *Combo[T] {
	m.keep = max(n, 0)
	m.recent = m.recent[:min(len(m.recent), m.keep)]
	m.measure()
	m.rebuild()
	return m
}

// SetRecent sets the options picked last, latest first, for example those
// saved the last time the program ran. It keeps only as many as
// [Combo.Recent] allows, so call Recent first. They don't have to be among
// the options.
func (m *Combo[T]) SetRecent(opts ...Option[T]) *Combo[T] {
	m.recent = slices.Clone(labeled(opts[:min(len(opts), m.keep)]))
	m.measure()
	m.rebuild()
	return m
}

// RecentOptions returns the options picked last, latest first.
func (m *Combo[T]) RecentOptions() []Option[T] { return m.recent }

// Load sets fn to return the options for what's typed, for example from a
// server, in place of matching the options that were set. fn runs in a
// command of its own, so it can take its time. The combo calls it when
// typing pauses for [Combo.LoadDelay], and when the menu opens.
//
// While options load, a row under the options says so, and the options the
// combo has are matched to what's typed. The options fn returns are shown in
// the order given, with the letters that match highlighted. An error is
// shown in place of the loading row, and the combo keeps the options it had.
//
// ctx is canceled when the options are no longer wanted, because what's
// typed was edited, which makes another request, or because another function
// was set. fn can stop then, because its result is dropped. ctx is also
// canceled once the options arrive, to release it.
func (m *Combo[T]) Load(fn func(ctx context.Context, query string) ([]Option[T], error)) *Combo[T] {
	if m.loading {
		// The options the last function returns are no longer wanted.
		m.seq++
		m.loading = false
		m.spinner.Finish(feedback.Running)
	}
	m.cancel()
	m.load, m.loaded, m.loadErr = fn, false, nil
	m.rebuild()
	return m
}

// LoadDelay sets how long typing has to pause before the function set with
// [Combo.Load] is called, so that it isn't called for each letter typed. The
// default is 120ms.
func (m *Combo[T]) LoadDelay(d time.Duration) *Combo[T] { m.loadDelay = max(d, 0); return m }

// LoadingText sets what the menu says while options load. The default
// is "Searching…".
func (m *Combo[T]) LoadingText(s string) *Combo[T] { m.spinner.Label(s); return m }

// Look sets how the combo's field is framed. The default is [Inset].
func (m *Combo[T]) Look(l Look) *Combo[T] {
	m.look = l
	m.styles.Reset()
	return m
}

// Styles sets how the combo looks, whatever the theme. It replaces the
// styles of its [Combo.Look].
func (m *Combo[T]) Styles(s ComboStyles) *Combo[T] {
	m.styles.Set(s)
	return m
}

// StylesFunc sets fn to return the combo's styles, in place of those of its
// [Combo.Look]. The scope passed to fn is for the theme and the layer the
// combo is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the combo is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Combo[T]) StylesFunc(fn func(sc style.Scope) ComboStyles) *Combo[T] {
	m.styles.Func(fn)
	return m
}

func (m *Combo[T]) st() ComboStyles { return m.styles.Get() }

// KeyMap sets the combo's own keys. Set the keys of its text input through
// [Combo.Input].
func (m *Combo[T]) KeyMap(km ComboKeyMap) *Combo[T] {
	m.keys.Set(km)
	m.menu.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	return m
}

// Rebind makes the combo look up its keys by ID in lk, for example in the
// user's keymap. This covers its own keys and those of its text input.
func (m *Combo[T]) Rebind(lk key.Lookup) *Combo[T] {
	m.keys.Use(lk)
	m.in.Rebind(lk)
	m.menu.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	return m
}

// km returns the combo's keys, as the user's keymap has them now.
func (m *Combo[T]) km() *ComboKeyMap {
	if m.keys.Sync() {
		m.menu.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	}
	return m.keys.Get()
}

// OnChange sets fn to run when the user picks another option or clears the
// value. In a free text combo, fn also runs when the user enters other text.
// Without it, the combo sends a [ChangeMsg].
func (m *Combo[T]) OnChange(fn func(ChangeMsg[T]) tea.Cmd) *Combo[T] {
	m.onChange = fn
	return m
}

// FocusFrom makes the combo take its focus from f, the model's focus. The
// combo is then focused while f has its ID, and with [bloom.WithFocus], tab
// and a click can focus it. Its menu closes when the focus leaves it.
//
// Without FocusFrom, the combo keeps its own focus, which only
// [Combo.Focus], [Combo.Blur] and a mouse press on the field change.
func (m *Combo[T]) FocusFrom(f *bloom.Focus) *Combo[T] {
	m.in.FocusFrom(f)
	m.menu.Focus(f)
	return m
}

// Focus focuses the combo, unless it's disabled.
func (m *Combo[T]) Focus() tea.Cmd { return m.in.Focus() }

// Blur takes the focus from the combo and closes its menu. It then settles
// what's typed, as described at [Combo.Strict].
func (m *Combo[T]) Blur() tea.Cmd {
	closed := m.menu.Close() // first, because it gives the focus back to the combo
	m.in.Blur()
	m.had = false
	return tea.Batch(closed, m.settle())
}

// Focused reports whether the combo has focus.
func (m *Combo[T]) Focused() bool { return m.in.Focused() }

// IsOpen reports whether the menu is open.
func (m *Combo[T]) IsOpen() bool { return m.menu.IsOpen() }

// Value returns the value of the option picked, and whether one is picked.
func (m *Combo[T]) Value() (T, bool) { return m.picked.Value, m.has }

// Text returns what's typed.
func (m *Combo[T]) Text() string { return m.in.Value() }

// SetValue picks the first option with value v, and puts its label in the
// field. It looks through the options first, then the recent options, and
// reports whether it found one. It doesn't run [Combo.OnChange].
func (m *Combo[T]) SetValue(v T) bool {
	for _, opts := range [][]Option[T]{m.opts, m.recent} {
		for _, o := range opts {
			if o.Value == v {
				m.take(o)
				return true
			}
		}
	}
	return false
}

// SetText puts s in the field, and picks the option with that label, or none
// if there is no such option. It doesn't run [Combo.OnChange].
func (m *Combo[T]) SetText(s string) *Combo[T] {
	if o, _, ok := m.exact(s); ok {
		m.take(o)
		return m
	}
	m.drop(s)
	return m
}

// Clear empties the field and leaves nothing picked. It doesn't
// run [Combo.OnChange].
func (m *Combo[T]) Clear() *Combo[T] { m.drop(""); return m }

// take makes o the value, with its label in the field.
func (m *Combo[T]) take(o Option[T]) {
	m.picked, m.has, m.committed = o, true, o.Label
	m.reset(o.Label)
}

// drop makes no option the value, with s in the field.
func (m *Combo[T]) drop(s string) {
	m.picked, m.has, m.committed = Option[T]{}, false, s
	m.reset(s)
}

// reset puts s in the field as text that was picked or taken, so the menu
// shows every option until the text is edited.
func (m *Combo[T]) reset(s string) {
	if m.in.Value() != s {
		m.in.SetValue(s)
	}
	m.filtering = false
	m.rebuild()
}

// Open opens the menu. The menu shows every option, or once what's typed has
// been edited, those that match it. If the combo loads its options and
// hasn't loaded them for what's typed, Open requests them. It does nothing
// if the combo is disabled or [Combo.GhostOnly].
func (m *Combo[T]) Open() tea.Cmd {
	if m.shut() {
		return nil
	}
	m.dismissed = false
	var load tea.Cmd
	if m.load != nil && !m.loading && !m.fresh() {
		load = m.request()
	}
	if m.menu.IsOpen() {
		return load
	}
	m.rebuild()
	m.moved = false
	return tea.Batch(load, m.show())
}

// Close closes the menu without picking.
func (m *Combo[T]) Close() tea.Cmd {
	m.dismissed = true
	return m.menu.Close()
}

// shut reports whether the menu can't open.
func (m *Combo[T]) shut() bool {
	return m.in.IsDisabled() || m.ghostOnly || m.locked != nil && m.locked()
}

// show opens the menu if there's something for it to show, and closes it
// otherwise. It leaves the menu as it is if it can't open (see shut), if the
// combo isn't focused, or if the user closed it without a pick.
func (m *Combo[T]) show() tea.Cmd {
	switch {
	case m.shut() || m.dismissed || !m.Focused():
		return nil
	case m.list.Len() > 0 || m.query() != "" && (!m.sparse || m.strict):
		return m.menu.Open()
	}
	return m.menu.Close()
}

// query returns the text the options are matched to. That is what's typed,
// or empty if it hasn't been edited since it was last picked or taken.
func (m *Combo[T]) query() string {
	if !m.filtering {
		return ""
	}
	return m.in.Value()
}

// fresh reports whether the options are those loaded for the query.
func (m *Combo[T]) fresh() bool { return m.loaded && m.loadedFor == m.query() }

// edited runs when the user changes what's typed. It matches the options to
// the new text and opens the menu.
func (m *Combo[T]) edited(input.ChangeMsg) tea.Cmd {
	m.filtering, m.dismissed, m.moved = true, false, false
	var load tea.Cmd
	if m.load != nil {
		load = m.request()
	}
	m.rebuild()
	return tea.Batch(load, m.show())
}

// HandleKey handles key press k while the combo has focus, as [key.Run]
// does. f is the frame on screen. It reports whether it used k. It's for a
// program that routes keys itself rather than with [bloom.Root.Update].
func (m *Combo[T]) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	m.in.Intercept(m.handlers()...)
	cmd, used := m.in.HandleKey(k, f)
	return tea.Batch(cmd, m.leave()), used
}

// Update handles the options the combo loads, and text pasted from the
// terminal. If the combo has the model's focus (see [Combo.FocusFrom]),
// Update also closes the menu and settles what's typed once the focus has
// moved out of the combo. f is the frame on screen. Update reports whether
// it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it, so that it
// sees the focus move. Update ignores key presses. They reach the combo's
// field with Root.Update, or through [Combo.HandleKey].
func (m *Combo[T]) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	switch msg := msg.(type) {
	case loadMsg:
		if msg.id != m.ID() {
			break
		}
		used = true
		if msg.seq == m.seq && m.load != nil {
			cmds = append(cmds, m.fetch())
		}
	case loadedMsg[T]:
		if msg.id != m.ID() {
			break
		}
		used = true
		if msg.seq == m.seq {
			m.cancel()
			m.loading, m.loaded, m.loadedFor, m.loadErr = false, msg.err == nil, msg.query, msg.err
			m.spinner.Finish(feedback.Running)
			if msg.err == nil {
				m.setOptions(msg.opts)
			}
			m.rebuild()
			// The menu may have closed since the request was made, for
			// example on a pick. It then stays closed.
			if m.menu.IsOpen() {
				cmds = append(cmds, m.show())
			}
		}
	case tea.PasteMsg, tea.ClipboardMsg:
		cmd, ok := m.in.Update(msg, f)
		cmds, used = append(cmds, cmd), ok
	}
	if cmd, ok := m.spinner.Update(msg); ok {
		cmds, used = append(cmds, cmd), true
	}
	cmd, _ := m.menu.Update(msg, f)
	return tea.Batch(append(cmds, cmd, m.leave())...), used
}

// leave closes the menu and settles what's typed, if the focus has left the
// combo since leave last ran.
func (m *Combo[T]) leave() tea.Cmd {
	left := m.had && !m.Focused()
	m.had = m.Focused()
	if !left {
		return nil
	}
	return tea.Batch(m.menu.Close(), m.settle())
}

// handlers returns the combo's key handlers. They go on its field before the
// input's own, so that the keys that move through the options and pick one
// come before those that edit.
func (m *Combo[T]) handlers() []key.Handler {
	km := m.km()
	open := m.menu.IsOpen
	ghost := func() bool { m.ghost(); return m.in.Ghost() != "" }
	return []key.Handler{
		key.Do(km.Accept, m.accept).When(ghost),
		key.Do(km.Close, m.Close).When(open),
		key.Do(km.Down, func() tea.Cmd { return m.step(1) }).When(func() bool { return m.listing() || !m.ghostOnly }),
		key.Do(km.Up, func() tea.Cmd { return m.step(-1) }).When(m.listing),
		key.Do(km.PageDown, func() tea.Cmd { return m.step(m.list.Collection().Page()) }).When(open),
		key.Do(km.PageUp, func() tea.Cmd { return m.step(-m.list.Collection().Page()) }).When(open),
		// This only lists pick in help, while there's an option to pick. The
		// function below handles the key itself.
		key.Show(km.Pick).When(func() bool { return m.listing() && m.pickable() }),
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if !km.Pick.Matches(k) {
				return nil, false
			}
			// Pick the option under the cursor. In a free text combo, do so
			// only once the cursor has moved onto it. Until then, the text
			// typed is taken as it is.
			if m.listing() && m.query() != "" && m.pickable() && (m.strict || m.moved || m.cursor() == keyCreate) {
				return m.activate(m.cursor()), true
			}
			if m.menu.IsOpen() && m.query() == "" && m.pickable() {
				return m.activate(m.cursor()), true
			}
			// There's no option to pick, so take what's typed. The key goes
			// on to the input, which submits the text.
			m.dismissed = true
			return tea.Batch(m.menu.Close(), m.commit()), false
		}),
	}
}
