// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Model is a picker of glyphs: a grid of them in sets, with a search, tabs to go
// from set to set, and what there is to know about the glyph under the cursor. Make
// one with [New].
type Model struct {
	// sh handles the search, the focus and the frame. rows is the same collection
	// as sh.Rows.
	sh   *shell.Model
	rows *collection.Model
	tabs *nav.Tabs[int]

	sets   []Set
	src    *source
	total  int
	widest int // the cells of the widest glyph, as it shows

	query   query
	matcher collection.Matcher
	matched int
	hits    []int  // how many match in each set
	origin  string // the key of where the cursor was when the search began
	only    bool
	tone    Tone
	toned   bool // some of the glyphs come in skin tones

	styles    styled.Styles[Styles]
	look      Look
	boxed     bool
	drawn     Styles // the styles of the last layout
	keys      key.Keys[KeyMap]
	method    ansi.Method // how the terminal measures text, as of the last layout
	nameWidth int
	noTabs    bool
	noDetails bool
	double    bool // a pick takes a double click
	pointing  bool // the pointer moved after the cursor did

	copied      string // the key of the glyph copied last
	copiedUntil time.Time
	now         func() time.Time
	frame       func() *bloom.Frame // the frame on screen, or nil before the first layout

	onMove, onPick func(Event) tea.Cmd
	onTone         func(Tone) tea.Cmd
	onCopy         func(Glyph) tea.Cmd
}

// New returns a picker of the glyphs in sets, such as those of [Symbols]. It starts
// focused, with the cursor on the first glyph.
func New(sets ...Set) *Model {
	m := &Model{
		matcher: collection.Contains, keys: key.NewKeys(DefaultKeyMap()),
		nameWidth: 24, now: time.Now, onCopy: copyText,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) }).
		Finish(func(s Styles, sc style.Scope) Styles {
			if m.boxed {
				return boxed(s, sc)
			}
			return s
		})
	m.rows = collection.New(nil).HideScrollbar(true).SkipDisabled(true).
		Free(true).WheelStep(3).Drag(false). // the wheel is for looking around
		RenderLine(m.line).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.rows() }).
		OnMove(func(collection.Event) tea.Cmd {
			it := m.at()
			if it == nil {
				return nil
			}
			m.origin, m.pointing = it.key, false
			return m.emit(it, m.onMove, func(e Event) tea.Msg { return MoveMsg{e} })
		}).
		OnActivate(func(collection.Event) tea.Cmd {
			return m.emit(m.at(), m.onPick, func(e Event) tea.Msg { return PickMsg{e} })
		})
	// The tabs' keys are the picker's own, which work without the tabs too.
	m.tabs = nav.NewTabs[int]().KeyMap(nav.TabsKeyMap{}).
		StylesFunc(func(style.Scope) nav.TabsStyles { return m.drawn.Tabs }).
		OnChange(func(msg nav.TabMsg[int]) tea.Cmd { return m.goTo(msg.Value) })
	m.sh = shell.New(m.rows, func(style.Scope) input.Styles { return m.drawn.Filter }, func() string {
		return strconv.Itoa(m.matched) + " of " + strconv.Itoa(m.total)
	})
	m.sh.FilterRows = m.search
	m.sh.Empty, m.sh.NoMatch = "No glyphs", "No glyphs match"
	m.sh.Filter.Placeholder("name or code point")
	m.sh.RowKeyMap(DefaultRowKeyMap())
	return m.SetID(bloom.NewID("glyphs")).SetSets(sets...)
}

// ID returns the picker's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.sh.ID }

// SetID sets the picker's ID, in place of the one [New] made. Use it to give the
// picker an ID that the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.sh.SetID(id)
	m.tabs.SetID(id.Sub("tabs"))
	return m
}

// SetSets replaces the sets. The cursor stays on its glyph if a set of the same name
// still has it. The glyphs aren't copied, so don't change them.
func (m *Model) SetSets(sets ...Set) *Model {
	cur := m.at()
	m.sets, m.hits = sets, make([]int, len(sets))
	n := 0
	for i := range sets {
		n += len(sets[i].Glyphs) + 1
	}
	all := make([]item, 0, n)
	m.total, m.toned = 0, false
	for i := range sets {
		s := &sets[i]
		m.total += len(s.Glyphs)
		prefix := s.Name + "/" // the same glyph can be in more than one set
		if len(sets) > 1 {
			all = append(all, item{set: i, key: prefix})
		}
		for j := range s.Glyphs {
			g := &s.Glyphs[j]
			it := item{plain: g, set: i, key: prefix + g.Text}
			it.tone(m.tone)
			all = append(all, it)
			m.toned = m.toned || g.Toned != nil
		}
	}
	m.src = &source{all: all, sets: sets}
	m.measure()
	from := ""
	if cur != nil {
		from = cur.key
	}
	m.apply(from)
	return m
}

// SetTone sets the skin tone of the emoji that come in them, such as those of [Emoji].
// They show in it, and what's picked and copied has it. The t key goes from tone to
// tone. To keep the user's choice, save what [Model.OnTone] gets, and set it here the
// next time. It doesn't run OnTone.
func (m *Model) SetTone(t Tone) *Model {
	if t = t.valid(); t == m.tone {
		return m
	}
	m.tone = t
	for i := range m.src.all {
		if it := &m.src.all[i]; it.plain != nil {
			it.tone(t)
		}
	}
	m.measure()
	return m
}

// measure works out how many cells each glyph takes, and which take more than most.
func (m *Model) measure() {
	m.widest = 1
	counts := make([]map[int]int, len(m.sets)) // how many glyphs of each set have a width
	for i := range counts {
		counts[i] = map[int]int{}
	}
	for i := range m.src.all {
		if it := &m.src.all[i]; it.glyph != nil {
			it.width = m.method.StringWidth(it.glyph.Text)
			if !it.glyph.split(it.width) { // what stands in for it is no wider than others
				m.widest = max(m.widest, it.width)
			}
			counts[it.set][it.width]++
		}
	}
	// A glyph as wide as most in its set is no surprise, such as an emoji.
	for i := range m.src.all {
		it := &m.src.all[i]
		it.odd = it.width != 1 && counts[it.set][it.width]*2 <= len(m.sets[it.set].Glyphs)
	}
}

// Tone returns the skin tone.
func (m *Model) Tone() Tone { return m.tone }

// NextTone goes to the next skin tone, as t does, and after the last to none.
func (m *Model) NextTone() tea.Cmd {
	m.SetTone((m.tone + 1) % Tone(len(tones)))
	if m.onTone != nil {
		return m.onTone(m.tone)
	}
	msg := ToneMsg{ID: m.sh.ID, Tone: m.tone}
	return func() tea.Msg { return msg }
}

// OnTone sets fn to run when the user goes to another skin tone. Without it, the picker
// sends a [ToneMsg].
func (m *Model) OnTone(fn func(t Tone) tea.Cmd) *Model { m.onTone = fn; return m }

// Sets returns the sets.
func (m *Model) Sets() []Set { return m.sets }

// Title sets the picker's title. It goes on the top border of the [Styles] Frame if
// that has one, and otherwise on a line above the glyphs.
func (m *Model) Title(s string) *Model { m.sh.Title = s; return m }

// Info sets the text at the other end of the title's line.
func (m *Model) Info(s string) *Model { m.sh.Info = s; return m }

// Look sets how the picker looks. The default is [Grid].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Boxed sets whether the picker is in a box, with the title on its top border and the
// scrollbar on its right one. The border is brighter while the picker has the focus.
// The box also applies to styles set with [Model.Styles] and [Model.StylesFunc].
func (m *Model) Boxed(enabled bool) *Model {
	m.boxed = enabled
	m.styles.Refresh()
	return m
}

// NameWidth sets the least width of a glyph with its name, in the [Named] look. As
// many go side by side as fit, and they share the width there is. The default is 24.
func (m *Model) NameWidth(cells int) *Model { m.nameWidth = max(cells, 8); return m }

// HideTabs sets whether the tabs are left out. A picker with only one set has none.
func (m *Model) HideTabs(hide bool) *Model { m.noTabs = hide; return m }

// HideDetails sets whether what there is to know about the glyph under the cursor is
// left out.
func (m *Model) HideDetails(hide bool) *Model { m.noDetails = hide; return m }

// OnlyMatches sets whether a search hides the glyphs that don't match. By default
// they stay where they are, dimmed, so that you keep your place in the grid.
func (m *Model) OnlyMatches(only bool) *Model {
	if only != m.only {
		m.only = only
		m.search(m.query.text)
	}
	return m
}

// Styles sets how the picker looks, in place of the styles of the [Model.Look]. They
// stay the same whatever the theme is.
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the styles, in place of those of the [Model.Look]. It
// is called each time the picker is drawn, with the theme and the layer it's drawn on
// (see [bloom.Context.Theme]). If the styles are slow to build, fn should keep them
// until what they're built from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the picker's own keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys of the collection under the glyphs, which move over them
// and pick one. Start from [DefaultRowKeyMap]. The label of its Activate binding is
// what the details say that enter does, such as "insert".
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.sh.RowKeyMap(km); return m }

// Rebind has the picker look all its keys up in lk by their IDs. Use it to apply the
// user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.sh.Rebind(lk)
	return m
}

// Keys adds the program's own bindings to the picker's node, after the picker's own.
// They work while the picker has the focus, and help lists them with the others.
func (m *Model) Keys(hs ...key.Handler) *Model { m.sh.Extra = append(m.sh.Extra, hs...); return m }

// Filterable sets whether / opens the search. It's on by default. Turning it off
// clears the search.
func (m *Model) Filterable(on bool) *Model { m.sh.SetFilterable(on); return m }

// Filter searches for query, as typing it does, without opening the search for
// typing.
func (m *Model) Filter(query string) *Model { m.sh.SetFilter(query); return m }

// Query returns what's searched for.
func (m *Model) Query() string { return m.query.text }

// Filtering reports whether the search is open for typing.
func (m *Model) Filtering() bool { return m.sh.Filtering() }

// OpenFilter opens the search for typing, as / does. Call it as a popover with the
// picker opens, for example, to type right away.
func (m *Model) OpenFilter() *Model { m.sh.OpenFilter(); return m }

// ApplyFilter closes the search for typing and keeps what it found, as enter does
// while typing.
func (m *Model) ApplyFilter() *Model { m.sh.ApplyFilter(); return m }

// ClearFilter clears the search and closes it, as esc does. The cursor stays on what
// was found.
func (m *Model) ClearFilter() *Model { m.sh.ClearFilter(); return m }

// NoMatch sets the text that shows when nothing matches a search. The search goes
// after it.
func (m *Model) NoMatch(text string) *Model { m.sh.NoMatch = text; return m }

// Matcher sets how names and keywords match a search. The default is
// [collection.Contains], because in thousands of names, [collection.Fuzzy] finds too
// much. fn gets the search in lower case.
func (m *Model) Matcher(fn collection.Matcher) *Model {
	m.matcher = fn
	m.search(m.query.text)
	return m
}

// PickOnDoubleClick sets whether picking a glyph with the mouse takes a double click.
// A single click then only moves the cursor.
func (m *Model) PickOnDoubleClick(on bool) *Model {
	m.double = on
	m.rows.ActivateOnDoubleClick(on)
	return m
}

// OnMove sets fn to run when the cursor moves onto another glyph. Without it, the
// picker sends a [MoveMsg].
func (m *Model) OnMove(fn func(e Event) tea.Cmd) *Model { m.onMove = fn; return m }

// OnPick sets fn to run when a glyph is picked, by enter or a click. Without it, the
// picker sends a [PickMsg]. [Insert] is what to do with the glyph in many programs.
func (m *Model) OnPick(fn func(e Event) tea.Cmd) *Model { m.onPick = fn; return m }

// OnCopy sets fn to copy a glyph, in place of [tea.SetClipboard], which asks the
// terminal to. Use it to write to the system's clipboard as well, or to say what was
// copied. A nil fn sets the default again.
func (m *Model) OnCopy(fn func(g Glyph) tea.Cmd) *Model {
	if fn == nil {
		fn = copyText
	}
	m.onCopy = fn
	return m
}

func copyText(g Glyph) tea.Cmd { return tea.SetClipboard(g.Text) }

// FocusFrom has the picker take its focus from f, the model's focus, which the
// program also gives to its Root with [bloom.WithFocus]. Tab and a click can then
// focus it. Without it, only [Model.Focus] and [Model.Blur] change the focus.
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.sh.FocusFrom(f); return m }

// Focus focuses the picker.
func (m *Model) Focus() tea.Cmd { m.sh.Focus(); return nil }

// Blur takes the focus from the picker.
func (m *Model) Blur() { m.sh.Blur() }

// Focused reports whether the picker has the focus.
func (m *Model) Focused() bool { return m.sh.Focused() }

// Matched returns how many glyphs match the search, and how many there are.
func (m *Model) Matched() (matched, total int) { return m.matched, m.total }

// Cursor returns the glyph under the cursor. ok is false if there is none, for
// example because nothing matches the search.
func (m *Model) Cursor() (g Glyph, ok bool) {
	if it := m.at(); it != nil {
		return *it.glyph, true
	}
	return Glyph{}, false
}

// SetCursor moves the cursor to the first glyph whose text is text. It reports whether
// there's one that the search matches, and if not, the cursor stays. It doesn't run
// OnMove.
func (m *Model) SetCursor(text string) bool {
	for i := range m.src.all {
		if it := &m.src.all[i]; it.glyph != nil && it.hit && (it.glyph.Text == text || it.plain.Text == text) {
			m.origin = it.key
			return m.rows.SetCursor(it.key)
		}
	}
	return false
}

// Copy copies the glyph under the cursor, as y does, and the details say so for a
// moment.
func (m *Model) Copy() tea.Cmd {
	it := m.at()
	if it == nil {
		return nil
	}
	m.copied, m.copiedUntil = it.key, m.now().Add(redraw.TipFor)
	return tea.Batch(m.onCopy(*it.glyph), redraw.After(redraw.TipFor))
}

// Collection returns the collection under the glyphs. Use it for what the picker has
// no method for, for example to move the cursor with [collection.Model.StepLines]. Set
// its keys, styles, source and hooks through the picker instead.
func (m *Model) Collection() *collection.Model { return m.rows }

// Update handles a message, and reports whether it used it. f is the frame on screen.
// Pass it every message. It uses the text that the terminal pastes into the open search,
// and it looks at the pointer's moves, for the details to follow. It ignores key
// presses, which reach the picker's node through [bloom.Root.Update] or
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg.(type) {
	case tea.MouseMotionMsg, tea.MouseWheelMsg:
		m.pointing = true
	}
	return m.sh.Update(msg, f)
}

// HandleKey handles key press k with the picker's keys, as [key.Run] does, and reports
// whether it used it. f is the frame on screen. It's for a program that routes keys
// itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.sh.HandleKey(k, f, m.handlers)
}

// Insert returns a command that inserts g where text is typed, as if the terminal
// pasted it. Every input takes it while it has the focus, if the program gives it the
// messages that it gets. If the picker has the focus, move it to the input first.
// Closing a popover does:
//
//	picker.OnPick(func(e glyphs.Event) tea.Cmd {
//		return tea.Sequence(m.popover.Close(), glyphs.Insert(e.Glyph))
//	})
func Insert(g Glyph) tea.Cmd {
	return func() tea.Msg { return tea.PasteMsg{Content: g.Text} }
}

// Event identifies a glyph that something happened to.
type Event struct {
	// ID is the ID of the picker.
	ID    bloom.ID
	Glyph Glyph
	// Set is the name of the set that the glyph is in.
	Set string
}

// MoveMsg is sent when the cursor moves onto another glyph, unless [Model.OnMove] is
// set.
type MoveMsg struct{ Event }

// ToneMsg is sent when the user goes to another skin tone, unless [Model.OnTone] is set.
type ToneMsg struct {
	// ID is the ID of the picker.
	ID   bloom.ID
	Tone Tone
}

// PickMsg is sent when a glyph is picked, unless [Model.OnPick] is set.
type PickMsg struct{ Event }

// emit runs fn with the event for it. If fn is nil, it sends what msg makes of it.
func (m *Model) emit(it *item, fn func(Event) tea.Cmd, msg func(Event) tea.Msg) tea.Cmd {
	if it == nil {
		return nil
	}
	e := Event{ID: m.sh.ID, Glyph: *it.glyph, Set: m.sets[it.set].Name}
	if fn != nil {
		return fn(e)
	}
	return func() tea.Msg { return msg(e) }
}

// at returns the item under the cursor, or nil if there is none.
func (m *Model) at() *item {
	r, ok := m.rows.Cursor()
	if !ok {
		return nil
	}
	if it := &m.src.all[m.src.shown[r.Index]]; it.glyph != nil && it.hit {
		return it
	}
	return nil
}
