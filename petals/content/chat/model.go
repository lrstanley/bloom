// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Model shows a conversation. Make one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	looks  int // how many times the styles were made
	look   Look
	opts   Options
	extra  []key.Handler

	format    func(r Role) Prose
	highlight func(name string) syntax.Highlighter
	empty     bloom.Child
	working   string
	onCopy    func(string) tea.Cmd

	focused bool
	focus   *bloom.Focus

	entries []*Entry
	units   []unit
	tall    heights
	// epoch counts what changes how tall everything is.
	epoch uint32

	at      place // what's at the top, unless the end is in sight and stays there
	follow  bool
	holds   bool        // what's at the top stays there, even if that leaves room at the bottom
	seen    int         // how many messages there were when the end went out of sight
	cur     int         // the unit that the keys are on, or -1
	hover   int         // the unit under the pointer, or -1
	pressed image.Point // where the button went down on something, and whether it still is
	down    bool
	copied  int // the unit that was just copied, until when it says so
	until   time.Time
	all     bool // everything shows in full

	open   int            // how many messages are being written
	live   map[*part]bool // the calls that are going on
	late   []*part        // the texts that don't all show yet
	moving map[int]*turn  // the units that unfold or fold
	born   time.Time      // when the last message came in, unless it was there from the start
	tick   ticks
	now    func() time.Time

	laid   laid
	method ansi.Method // how the terminal measures text, as of the last layout
	frame  uint64      // how many were laid out
	kept   []*part     // those with a view

	find finder

	differs [2]*diff.View // what the diffs are made of
}

// place is a row of a unit.
type place struct{ unit, row int }

// unit is a part of a message in the list: its name, one of its parts, or its end.
type unit struct {
	e    *Entry
	part int32 // or [nameUnit] or [endUnit]
	// It was measured for these. gap is how many of its rows are empty ones over it.
	epoch, rev uint32
	gap        int8
}

const (
	nameUnit = -1
	endUnit  = -2
)

// of returns the part of the unit, or nil.
func (u *unit) of() *part {
	if u.part < 0 {
		return nil
	}
	return u.e.parts[u.part]
}

// New returns an empty conversation, with the default styles, keys and options. It starts
// focused.
func New() *Model {
	m := &Model{
		keys: key.NewKeys(DefaultKeyMap()), onCopy: tea.SetClipboard, focused: true,
		opts: DefaultOptions(), format: func(Role) Prose { return nil }, working: "Working",
		follow: true, cur: -1, hover: -1, epoch: 1,
		live: map[*part]bool{}, moving: map[int]*turn{}, now: time.Now,
		highlight: func(name string) syntax.Highlighter { return lang.For(name) },
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) }).
		Finish(func(s Styles, _ style.Scope) Styles { m.looks++; return s })
	m.find = m.newFinder()
	return m.SetID(bloom.NewID("chat"))
}

// ID returns the conversation's ID, which is the ID of its node in the frame.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the conversation's ID, in place of the one [New] made. Use it to give it an ID
// the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.find.field.SetID(id.Sub("find"))
	return m
}

// TextID returns the ID of what can be selected, for [bloom.Root.SelectAll].
func (m *Model) TextID() bloom.ID { return m.id.Sub("text") }

// Options returns the options.
func (m *Model) Options() Options { return m.opts }

// SetOptions sets what the user can want to have another way. What they unfolded or folded
// stays that way.
func (m *Model) SetOptions(o Options) *Model {
	regroup := o.Group != m.opts.Group || o.Tools != m.opts.Tools || len(o.ToolsBy)+len(m.opts.ToolsBy) > 0
	if o.Split != m.opts.Split || o.SplitFrom != m.opts.SplitFrom || o.Numbers != m.opts.Numbers {
		m.undiff()
	}
	m.opts = o
	if regroup {
		for _, e := range m.entries {
			e.regroupAll()
		}
	}
	if !m.smooth() {
		m.reveal()
	}
	m.remeasure()
	m.again() // other parts can be hidden now
	return m
}

// undiff has the diffs made again, for another look.
func (m *Model) undiff() {
	m.differs = [2]*diff.View{}
	for _, p := range m.kept {
		p.view.diff = nil
	}
}

func (e *Entry) regroupAll() {
	for i := 0; i < len(e.parts); i++ {
		e.parts[i].run = 0
		e.regroup(i)
		_, n := e.group(i)
		i += n - 1
	}
}

// Look sets how messages are set apart. The default is [Rails].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Styles draws the conversation in s, whatever the theme. See [Model.StylesFunc].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc draws the conversation in the styles fn returns for what it's on, for example to
// change a few of those of [StylesFor].
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// Format sets what draws the texts of the messages from r. fn is called for each that's about
// to be seen, and can return nil for one to be drawn as it is, which is the default. For
// Markdown, use the viewer's. Agents write that, but what users write often only looks like it:
//
//	md := markdown.New("")
//	m.chat.Format(func(r chat.Role) chat.Prose {
//		if r == chat.User {
//			return nil
//		}
//		return md.Prose()
//	})
//
// A fn of nil goes back to the default.
func (m *Model) Format(fn func(r Role) Prose) *Model {
	if fn == nil {
		fn = func(Role) Prose { return nil }
	}
	m.format = fn
	m.forget(0)
	m.remeasure()
	m.again()
	return m
}

// Highlighter sets what colors commands, files and diffs. fn gets the name of the file, such
// as "main.go", and for a command "x.sh". With a fn of nil, all of it is in one color. The
// default is [lang.For].
func (m *Model) Highlighter[H syntax.Highlighter](fn func(name string) H) *Model {
	m.highlight = func(string) syntax.Highlighter { return nil }
	if fn != nil {
		m.highlight = func(name string) syntax.Highlighter { return fn(name) }
	}
	m.forget(0)
	m.undiff()
	m.remeasure()
	return m
}

// Empty sets what shows while there are no messages.
func (m *Model) Empty(c bloom.Child) *Model { m.empty = c; return m }

// Working sets what the line at the end of a message says while it's being written. The
// default is "Working", and "" leaves the line out.
func (m *Model) Working(label string) *Model {
	m.working = label
	m.remeasure()
	return m
}

// OnCopy sets what copies a text. By default it's given to the terminal, which not every one
// takes. It's for the keys and the buttons, and not for what was selected.
func (m *Model) OnCopy(fn func(text string) tea.Cmd) *Model { m.onCopy = fn; return m }

// KeyMap sets the keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind replaces the keys with those that lk has for their IDs, such as a [key.Map] with the
// user's. It applies to the keys set with [Model.KeyMap] too, before or after.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	m.find.keys.Use(lk)
	m.find.field.Rebind(lk)
	return m
}

// Keys sets more keys for while the conversation has focus. The conversation's own come first.
func (m *Model) Keys(hs ...key.Handler) *Model { m.extra = hs; return m }

// Focus gives the conversation the focus.
func (m *Model) Focus() tea.Cmd {
	m.focused = true
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focusFind()
	return nil
}

// Blur takes the focus away.
func (m *Model) Blur() {
	m.focused = false
	m.find.field.Blur()
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
}

// Focused reports whether the conversation has the focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// FocusFrom has f say whether the conversation has the focus, in place of [Model.Focus] and
// [Model.Blur]. The tab key and a click then go to it too.
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Len returns how many messages there are.
func (m *Model) Len() int { return len(m.entries) }

// Entry returns message i, counted from 0.
func (m *Model) Entry(i int) *Entry { return m.entries[i] }

// SetMessages replaces the conversation, for example with one from a file. It goes to the end.
//
// However long it is, this only counts its lines. They're laid out once they're about to be
// seen.
func (m *Model) SetMessages(msgs ...Message) *Model {
	m.forget(0)
	for _, e := range m.entries {
		e.leave()
	}
	m.entries = make([]*Entry, 0, len(msgs))
	m.open, m.live, m.late = 0, map[*part]bool{}, nil
	for i := range msgs {
		e := m.enter(&msgs[i])
		e.born = time.Time{}
	}
	m.born = time.Time{}
	m.cur, m.hover, m.follow = -1, -1, true
	m.rebuild()
	return m
}

// Clear removes every message.
func (m *Model) Clear() *Model { return m.SetMessages() }

// enter makes an entry of msg at the end, without units.
func (m *Model) enter(msg *Message) *Entry {
	e := &Entry{m: m, role: msg.Role, name: msg.Name, time: msg.Time, index: len(m.entries), born: m.now()}
	all := make([]part, 0, len(msg.Parts)) // in one piece
	for _, p := range msg.Parts {
		all = append(all, *newPart(p))
	}
	e.parts = make([]*part, len(all))
	for i := range all {
		p := &all[i]
		e.parts[i] = p
		if p.kind == toolPart && !p.tool.Status.Ended() {
			p.tail = true
			m.live[p] = true
		}
	}
	if m.opts.Group != Apart {
		e.regroupAll()
	}
	m.entries = append(m.entries, e)
	return e
}

// Add adds a message, which is complete. If it's the user's, the conversation goes to its
// end, since they'll want to see the answer. Otherwise it only does if it's there already.
func (m *Model) Add(msg Message) *Entry {
	e := m.enter(&msg)
	if m.laid.st == nil {
		e.born = time.Time{} // it was there before anyone looked
	}
	m.born = e.born
	e.first = len(m.units)
	m.append(unit{e: e, part: nameUnit})
	for i := range e.parts {
		m.append(unit{e: e, part: int32(i)}) //nolint:gosec // There are far fewer.
	}
	m.append(unit{e: e, part: endUnit})
	if msg.Role == User && !m.follow {
		m.ScrollToEnd()
	}
	return e
}

// Start adds a message that's still being written, and returns it to do so:
//
//	m.reply = m.chat.Start(chat.Message{Role: chat.Assistant, Time: time.Now()})
//
//	// as it comes in
//	m.reply.Write(msg.Text)
//
//	// at its end
//	m.reply.Done()
func (m *Model) Start(msg Message) *Entry {
	e := m.Add(msg)
	e.open, e.started = true, m.now()
	m.open++
	m.changed(e.end())
	return e
}

// Open reports whether a message is being written.
func (m *Model) Open() bool { return m.open > 0 }
