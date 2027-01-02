// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"context"
	"slices"

	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/overlay"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// SubmitMsg reports that it's the turn of a message: the user sent it, or the program is
// done with the one before it in the queue. The composer sends it when [Model.OnSubmit]
// isn't set.
type SubmitMsg struct {
	Message

	// ID is the composer's ID.
	ID bloom.ID
}

// StopMsg asks the program to stop what it's doing. The composer sends it when
// [Model.OnStop] isn't set.
type StopMsg struct {
	// ID is the composer's ID.
	ID bloom.ID
}

// ChangeMsg reports that the user changed the text. The composer sends it when
// [Model.OnChange] isn't set.
type ChangeMsg struct {
	// ID is the composer's ID.
	ID bloom.ID
	// Text is what [Model.Text] returns.
	Text string
}

// ModeMsg reports that the user picked another of the [Model.Modes]. The composer
// sends it when [Model.OnMode] isn't set.
type ModeMsg struct {
	// ID is the composer's ID.
	ID   bloom.ID
	Mode string
}

// Mode is one of the ways that a program can work, such as to only plan.
type Mode struct {
	Name string
	// Tone is the color of the mode while it's on, such as [style.Danger] for one
	// that doesn't ask before it changes anything.
	Tone style.Tone
}

// The default sizes of a composer, and how long a paste is before it becomes a chip.
const (
	defaultRows = 10
	foldLines   = 10
	foldChars   = 1000
)

// Model is a composer. Make one with [New], and keep it in the model.
type Model struct {
	area     *input.Area
	attached []Attachment
	sources  []Source
	taken    map[taken]Item // the commands that were picked, which may be from a Find
	modes    []Mode
	mode     int
	badge    string
	err      error

	placeholder string
	rows        int // that the text has at least

	queue  []Message
	busy   bool
	paused bool // the user stopped the program, so the queue waits for them

	history *input.History

	menu     *overlay.Float
	finder   *finder.Model // what's in the menu
	from     Source        // where that's from
	wide     *widths
	complete completion
	x        int // where in the frame the menu goes
	seq      int // of the search for suggestions that's running, or ran last
	stop     context.CancelFunc

	seen    seen
	hidden  int // the editor's count of hidden characters, when it was last looked at
	dropped int // how many of them the last edit had

	note string // from the program

	counter   func(text string) string
	count     string
	countedAt uint64 // the version of the text that count is for
	counted   bool

	enhanced bool // the terminal can tell shift+enter apart from enter

	focus  *bloom.Focus
	styles styled.Styles[Styles]
	look   Look
	drawn  Styles      // the styles of the layout drawn last
	method ansi.Method // how the terminal measures text, as of that layout
	keys   key.Keys[KeyMap]

	onSubmit func(SubmitMsg) tea.Cmd
	onStop   func(StopMsg) tea.Cmd
	onChange func(ChangeMsg) tea.Cmd
	onMode   func(ModeMsg) tea.Cmd
	onBadge  func() tea.Cmd
}

// seen is the state of the text when it was last looked at.
type seen struct {
	version uint64
	at      textedit.Range
	focused bool
}

// New returns an empty composer with the default styles and keys. It starts focused, and
// grows from one row of text to 10.
//
// A paste of more than 10 lines or 1000 characters becomes a chip, and characters that
// can't be seen are dropped (see [textedit.Model.DropHidden]).
func New() *Model {
	m := &Model{
		area:     input.NewArea().Rows(1, defaultRows).FoldPastes(foldLines, foldChars),
		taken:    map[taken]Item{},
		wide:     &widths{},
		complete: nothing(),
		look:     Boxed,
		keys:     key.NewKeys(DefaultKeyMap()),
	}
	m.area.Editor().DropHidden(true)
	// settle sends the composer's own.
	m.area.OnChange(func(input.ChangeMsg) tea.Cmd { return nil }).
		StylesFunc(func(style.Scope) input.Styles { return m.drawn.text() }).
		Marks(m.marks)
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	m.finder = finder.New().Detached(true).PickOnClick(true).
		StylesFunc(func(style.Scope) finder.Styles {
			st := finder.Styles{Rows: m.drawn.List.Rows}
			st.Rows.Chosen = ""
			return st
		}).
		OnMove(func(finder.MoveMsg) tea.Cmd { return nil }).
		OnPick(func(msg finder.PickMsg) tea.Cmd {
			return tea.Batch(m.accept(itemOf(msg.Items[0])), m.Focus())
		})
	m.menu = overlay.New(nil, "").Side(bloom.Top, bloom.Start).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float })
	m.rekeyed()
	return m.SetID(bloom.NewID("prompt"))
}

// ID returns the composer's ID. It's the ID of the node that takes the focus.
func (m *Model) ID() bloom.ID { return m.area.ID() }

// SetID sets the composer's ID, in place of the one [New] made. Use it to give the
// composer an ID that the program can focus with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.area.SetID(id)
	m.finder.SetID(id.Sub("list"))
	m.menu.SetID(id.Sub("menu")).Anchor(m.boxID())
	return m
}

// boxID is the ID of the frame, which is around the node that takes the focus.
func (m *Model) boxID() bloom.ID { return m.ID().Sub("box") }

// Editor returns the model of the text. Use it to move the caret, to limit the text, or
// to set how cutting and pasting reach the clipboard.
func (m *Model) Editor() *textedit.Model { return m.area.Editor() }

// InsertChip puts c at the caret, in place of what's selected, for example for an image
// that was pasted. f is the frame on screen. It reports whether it did, as
// [textedit.Model.InsertChip] does. The command is for the [ChangeMsg].
func (m *Model) InsertChip(c textedit.Chip, f *bloom.Frame) (tea.Cmd, bool) {
	_, ok := m.area.InsertChip(c, f)
	return m.settle(f), ok
}

// Sources sets what the menu suggests, such as [Commands] and [Files], each after a trigger
// of its own. Calling it again replaces them, for example once the user has changed a
// trigger. If more than one fits what's typed, the first is used.
func (m *Model) Sources(sources ...Source) *Model {
	m.closeMenu()
	m.sources, m.taken = sources, map[taken]Item{}
	return m
}

// Modes sets the modes that the user can pick from, at the start of the top edge. The
// first one is on, unless one that's on already has the same name as one of these.
func (m *Model) Modes(modes ...Mode) *Model {
	on := m.Mode()
	m.modes, m.mode = modes, 0
	return m.SetMode(on)
}

// SetMode turns on the mode called name. It does nothing if there's none. It doesn't
// send a [ModeMsg].
func (m *Model) SetMode(name string) *Model {
	if i := slices.IndexFunc(m.modes, func(mode Mode) bool { return mode.Name == name }); i >= 0 {
		m.mode = i
	}
	return m
}

// Mode returns the name of the mode that's on, or "" if there are none.
func (m *Model) Mode() string {
	if len(m.modes) == 0 {
		return ""
	}
	return m.modes[m.mode].Name
}

// pickMode turns on the mode at i for the user.
func (m *Model) pickMode(i int) tea.Cmd {
	if i == m.mode {
		return nil
	}
	m.mode = i
	return m.modeChanged()
}

func (m *Model) modeChanged() tea.Cmd {
	msg := ModeMsg{ID: m.ID(), Mode: m.Mode()}
	if m.onMode != nil {
		return m.onMode(msg)
	}
	return func() tea.Msg { return msg }
}

// Badge sets the text at the end of the top edge, such as the model that's used.
func (m *Model) Badge(s string) *Model { m.badge = s; return m }

// Counter sets fn to return the text that says how long the message is, such as
// [Tokens] or [Characters]. fn gets all of the text, with what its chips stand for, each
// time it has changed and the composer is drawn. Nil, the default, shows nothing.
func (m *Model) Counter(fn func(text string) string) *Model {
	m.counter, m.counted = fn, false
	return m
}

// length returns what the counter says.
func (m *Model) length() string {
	if m.counter == nil {
		return ""
	}
	if v := m.Editor().Version(); !m.counted || v != m.countedAt {
		m.count, m.countedAt, m.counted = m.counter(m.Text()), v, true
	}
	return m.count
}

// Placeholder sets the text shown while there's none.
func (m *Model) Placeholder(s string) *Model { m.placeholder = s; return m }

// Rows sets how many rows of text the composer has before it's typed in, and how many it
// grows to before the text scrolls.
func (m *Model) Rows(lo, hi int) *Model {
	m.rows = lo
	m.area.Rows(lo, max(hi, 1))
	return m
}

// History sets the messages that up and down go through, and that each message sent is
// added to. It has their text, with what chips stand for, and not their attachments. The
// program can save them with its Values.
func (m *Model) History(h *input.History) *Model {
	m.history = h
	m.area.History(h)
	return m
}

// SetErr sets an error to show under the composer, such as why a message couldn't be
// sent. It's there until the text changes. Nil takes it away.
func (m *Model) SetErr(err error) *Model { m.err = err; return m }

// Err returns the error that's shown.
func (m *Model) Err() error { return m.err }

// SetNote shows s in place of the keys at the bottom, such as "ctrl+c again to exit". It's
// there until it's set to something else. An empty one takes it away.
func (m *Model) SetNote(s string) *Model { m.note = s; return m }

// Disabled sets whether the composer is disabled. A disabled one can't be focused or
// changed. To have the user wait for the program, use [Model.SetBusy] instead, so that
// they can go on writing.
func (m *Model) Disabled(disabled bool) *Model {
	if disabled {
		m.closeMenu()
	}
	m.area.Disabled(disabled)
	return m
}

// IsDisabled reports whether the composer is disabled.
func (m *Model) IsDisabled() bool { return m.area.IsDisabled() }

// Look sets how the composer is framed. The default is [Boxed].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Styles sets how the composer looks, whatever the theme. It replaces the styles of its
// [Model.Look].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the composer's styles, in place of those of its
// [Model.Look]. The scope passed to fn is for the theme and the layer the composer is
// drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the composer is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the composer's keys.
func (m *Model) KeyMap(km KeyMap) *Model {
	m.keys.Set(km)
	m.rekeyed()
	return m
}

// Rebind has the composer look up its keys in lk by their IDs, for example in the user's
// keymap.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.rekeyed()
	return m
}

func (m *Model) km() *KeyMap {
	if m.keys.Sync() {
		m.rekeyed()
	}
	return m.keys.Get()
}

func (m *Model) rekeyed() {
	km := m.keys.Get()
	m.area.KeyMap(input.AreaKeyMap{Edit: km.Edit, Older: km.Older, Newer: km.Newer})
	m.menu.KeyMap(overlay.KeyMap{Close: km.Close})
}

// OnSubmit sets fn to run when it's a message's turn to be sent. Without it, the
// composer sends a [SubmitMsg].
func (m *Model) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Model { m.onSubmit = fn; return m }

// OnStop sets fn to run when the user asks the program to stop. Without it, the composer
// sends a [StopMsg]. The program still calls [Model.SetBusy] once it has stopped.
func (m *Model) OnStop(fn func(StopMsg) tea.Cmd) *Model { m.onStop = fn; return m }

// OnChange sets fn to run when the user changes the text, for example to save a draft.
// Without it, the composer sends a [ChangeMsg].
func (m *Model) OnChange(fn func(ChangeMsg) tea.Cmd) *Model { m.onChange = fn; return m }

// OnMode sets fn to run when the user picks another mode. Without it, the composer sends
// a [ModeMsg].
func (m *Model) OnMode(fn func(ModeMsg) tea.Cmd) *Model { m.onMode = fn; return m }

// OnBadge makes the badge a button, and sets fn to run when it's clicked or its key is
// pressed, for example to pick another model.
func (m *Model) OnBadge(fn func() tea.Cmd) *Model { m.onBadge = fn; return m }

// FocusFrom has the composer take its focus from f, the model's focus. It's then focused
// while f has its ID, and with [bloom.WithFocus], tab and a click can focus it. Without
// FocusFrom, the composer keeps its own focus.
func (m *Model) FocusFrom(f *bloom.Focus) *Model {
	m.focus = f
	m.area.FocusFrom(f)
	m.menu.Focus(f)
	return m
}

// Focus focuses the composer, unless it's disabled.
func (m *Model) Focus() tea.Cmd { return m.area.Focus() }

// Blur takes the focus from the composer and closes its menu.
func (m *Model) Blur() tea.Cmd {
	closed := m.closeMenu() // first, because it gives the focus back to the composer
	m.area.Blur()
	return closed
}

// Focused reports whether the composer has focus.
func (m *Model) Focused() bool { return m.area.Focused() }

// Update handles what the composer gets other than keys and the mouse: pasted text, and
// what a [Source] found. It also brings the menu in line with the text. f is the frame on
// screen. Update reports whether it used msg.
//
// Pass it every message, after [bloom.Root.Update] has handled it. Update ignores key
// presses. They reach the composer with Root.Update, or through [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case foundMsg:
		if msg.id != m.ID() {
			return nil, false
		}
		return m.found(msg), true
	case tea.KeyboardEnhancementsMsg:
		m.enhanced = msg.SupportsKeyDisambiguation()
	}
	if cmd, used := m.finder.Update(msg, f); used {
		if m.complete.source >= 0 && !m.complete.dropped {
			cmd = tea.Batch(cmd, m.show())
		}
		return tea.Batch(cmd, m.settle(f)), true // what was picked may need more
	}
	cmd, used := m.area.Update(msg, f)
	settled := m.settle(f) // first, since it can close the menu for good
	closed, _ := m.menu.Update(msg, f)
	return tea.Batch(cmd, settled, closed), used
}

// HandleKey handles key press k while the composer has focus, as [key.Run] does. f is the
// frame on screen. It reports whether it used k. It's for a program that routes keys
// itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	m.area.Intercept(m.handlers()...)
	cmd, used := m.area.HandleKey(k, f)
	return tea.Batch(cmd, m.settle(f)), used
}

// handlers returns the key handlers that come before those of the text.
func (m *Model) handlers() []key.Handler {
	km := m.km()
	submit := km.Submit
	switch { // for help
	case m.takes():
		submit.Label = km.Accept.Label
	case m.busy:
		submit.Label = "queue"
	}
	step := func(n int) func() tea.Cmd {
		return func() tea.Cmd { m.complete.moved = true; return m.finder.Step(n) }
	}
	return []key.Handler{
		key.Do(km.Next, step(1)).When(m.menuOpen),
		key.Do(km.Prev, step(-1)).When(m.menuOpen),
		key.Do(km.Accept, func() tea.Cmd { return m.pick(false) }).When(m.menuOpen),
		key.Do(km.Close, m.dropMenu).When(m.menu.IsOpen),
		key.Do(submit, func() tea.Cmd {
			if m.takes() {
				return m.pick(true)
			}
			return m.Submit()
		}),
		key.Do(km.Stop, m.Stop).When(m.IsBusy),
		key.Do(km.Mode, func() tea.Cmd { return m.pickMode((m.mode + 1) % len(m.modes)) }).
			When(func() bool { return len(m.modes) > 1 }),
		key.Do(km.Badge, func() tea.Cmd { return m.onBadge() }).When(func() bool { return m.onBadge != nil }),
		key.Do(km.Detach, func() tea.Cmd { m.Detach(len(m.attached) - 1); return nil }).When(func() bool {
			return len(m.attached) > 0 && m.Editor().Range() == textedit.Range{}
		}),
		key.Do(km.EditQueued, func() tea.Cmd { return m.editQueued(len(m.queue) - 1) }).When(func() bool {
			return len(m.queue) > 0 && m.bare()
		}),
	}
}

func (m *Model) state() seen {
	ed := m.Editor()
	return seen{version: ed.Version(), at: ed.Range(), focused: m.Focused()}
}

// settled records the state of the text after the program changed it, so that the next
// [Model.settle] doesn't take it for an edit.
func (m *Model) settled() {
	m.closeMenu()
	m.seen = m.state()
	m.hidden, m.dropped, m.err = m.Editor().Hidden(), 0, nil
}

// settle brings the rest of the composer in line with the text, if that has changed or the
// caret has moved since it was last called.
func (m *Model) settle(f *bloom.Frame) tea.Cmd {
	ed, now := m.Editor(), m.state()
	changed := now.version != m.seen.version
	if n := ed.Hidden() - m.hidden; changed || n > 0 {
		m.dropped = n
		m.hidden += n
	}
	if now == m.seen {
		return nil
	}
	m.seen = now
	if !changed {
		return m.suggest(false, f)
	}
	m.err = nil
	m.area.ShowCaret(f)
	// A message from the history isn't an edit, and can't be undone.
	cmd := m.suggest(ed.CanUndo() || ed.CanRedo(), f)
	msg := ChangeMsg{ID: m.ID(), Text: m.Text()}
	if m.onChange != nil {
		return tea.Batch(cmd, m.onChange(msg))
	}
	return tea.Batch(cmd, func() tea.Msg { return msg })
}
