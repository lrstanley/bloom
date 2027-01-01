// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys that a [Model] handles while it has focus.
type KeyMap struct {
	// Up and Down scroll by a row, and the others by a screen, half of one, or to the ends.
	Up, Down, PageUp, PageDown, HalfUp, HalfDown, Top, Bottom key.Binding
	// NextMessage and PrevMessage go to the next message and the one before, and NextBlock
	// and PrevBlock to what can be unfolded, such as the call of a tool.
	NextMessage, PrevMessage, NextBlock, PrevBlock key.Binding
	// Toggle unfolds the current block or folds it, and ToggleAll all of them.
	Toggle, ToggleAll key.Binding
	// Find opens the find bar, and NextMatch and PrevMatch go to the next match and the one
	// before.
	Find, NextMatch, PrevMatch key.Binding
	// Copy copies the current message, or what came back from the current call. Without one,
	// it copies the last answer.
	Copy key.Binding
	// Clear ends the search, or else has nothing be the current one.
	Clear key.Binding
}

// DefaultKeyMap returns the default keys, which are those of a pager, with brackets for
// what's in the conversation.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:          key.New("chat.up", "up", "up", "k").WithHelp("↑").WithGroup("scroll"),
		Down:        key.New("chat.down", "down", "down", "j").WithHelp("↓").WithGroup("scroll"),
		PageUp:      key.New("chat.page-up", "page up", "pgup", "b").WithSecondary(),
		PageDown:    key.New("chat.page-down", "page down", "pgdown", "f", "space").WithSecondary(),
		HalfUp:      key.New("chat.half-up", "half a page up", "ctrl+u", "u").WithSecondary(),
		HalfDown:    key.New("chat.half-down", "half a page down", "ctrl+d", "d").WithSecondary(),
		Top:         key.New("chat.top", "start", "home", "g").WithSecondary(),
		Bottom:      key.New("chat.bottom", "latest", "end", "G").WithHelp("G"),
		PrevMessage: key.New("chat.prev-message", "previous message", "{").WithGroup("messages"),
		NextMessage: key.New("chat.next-message", "next message", "}").WithGroup("messages"),
		PrevBlock:   key.New("chat.prev-block", "previous block", "[").WithGroup("blocks"),
		NextBlock:   key.New("chat.next-block", "next block", "]").WithGroup("blocks"),
		Toggle:      key.New("chat.toggle", "toggle block", "enter"),
		ToggleAll:   key.New("chat.toggle-all", "toggle all", "e"),
		Find:        key.New("chat.find", "find", "/", "ctrl+f"),
		NextMatch:   key.New("chat.next-match", "next match", "n").WithGroup("matches"),
		PrevMatch:   key.New("chat.prev-match", "previous match", "N").WithGroup("matches"),
		Copy:        key.New("chat.copy", "copy", "y"),
		Clear:       key.New("chat.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the conversation's IDs.
var _ = key.Register(DefaultKeyMap())

// bindings returns the conversation's own handlers.
func (m *Model) bindings() []key.Handler {
	km := m.keys.Get()
	some := func() bool { return len(m.units) > 0 }
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return nil }).When(some)
	}
	finds := func() bool { return m.find.what != nil }
	match := func(b key.Binding, fn func() bool) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return m.Tick() }).When(finds)
	}
	current := func() bool { return m.cur >= 0 && m.cur < len(m.units) }
	return []key.Handler{
		do(km.Up, func() { m.Scroll(-1) }),
		do(km.Down, func() { m.Scroll(1) }),
		do(km.PageUp, func() { m.Page(-1) }),
		do(km.PageDown, func() { m.Page(1) }),
		do(km.HalfUp, func() { m.Page(-0.5) }),
		do(km.HalfDown, func() { m.Page(0.5) }),
		do(km.Top, m.ScrollToTop),
		do(km.Bottom, m.ScrollToEnd),
		do(km.PrevMessage, func() { m.step(-1, m.isMessage) }),
		do(km.NextMessage, func() { m.step(1, m.isMessage) }),
		do(km.PrevBlock, func() { m.step(-1, m.isBlock) }),
		do(km.NextBlock, func() { m.step(1, m.isBlock) }),
		key.Do(km.Toggle, func() tea.Cmd { return m.toggle(m.cur) }).
			When(func() bool { return current() && m.isBlock(m.cur) }),
		key.Do(km.ToggleAll, m.ToggleAll).When(some),
		key.Do(km.Copy, m.Copy).When(some),
		do(km.Find, func() { m.OpenFind() }),
		match(km.NextMatch, m.NextMatch),
		match(km.PrevMatch, m.PrevMatch),
		key.Do(km.Clear, func() tea.Cmd { m.CloseFind(); return nil }).When(func() bool { return m.find.shown || finds() }),
		do(km.Clear, func() { m.cur = -1 }).When(current),
	}
}

func (m *Model) isMessage(u int) bool { return m.units[u].part == nameUnit }

// isBlock reports whether a unit shows something that can be unfolded.
func (m *Model) isBlock(u int) bool {
	x := &m.units[u]
	return x.part >= 0 && !x.e.hides(int(x.part)) && m.foldable(x.e, int(x.part))
}

// step goes to the next unit that is what's asked for, or for a by of -1 to the one before.
// Without a current unit, it starts from those in sight.
func (m *Model) step(by int, is func(u int) bool) {
	if m.laid.st == nil {
		return
	}
	u := m.cur
	if u < 0 || u >= len(m.units) {
		if u = m.laid.first - 1; by < 0 {
			u = m.laid.last + 1
		}
	}
	for u += by; u >= 0 && u < len(m.units); u += by {
		if is(u) {
			m.cur = u
			m.show(u)
			return
		}
	}
}

// toggle unfolds what's in a unit, or folds it if all of it shows.
func (m *Model) toggle(u int) tea.Cmd {
	if u < 0 || u >= len(m.units) || m.units[u].part < 0 || m.laid.st == nil {
		return nil
	}
	x := &m.units[u]
	e, i := x.e, int(x.part)
	p := e.parts[i]
	if first, n := e.group(i); n > 1 && first == i && (!m.unfolded(p) || !m.partial(e, i) || !m.has(p)) {
		if m.unfolded(p) && p.fold == opened {
			p.fold = unset // it's closed along with the group
		}
		return m.toggleGroup(u)
	}
	m.stay()
	m.head(u)
	m.glideFrom(u)
	if m.partial(e, i) {
		p.fold = opened
	} else {
		p.fold = closed
	}
	m.changed(u)
	m.follow = m.ends()
	return m.Tick()
}

// head has the line of a unit be in sight, if the unit is at the top and its line above that.
func (m *Model) head(u int) {
	if gap := int(m.units[u].gap); u == m.at.unit && m.at.row > gap {
		m.at.row = gap
	}
}

// has reports whether there's anything under the line of a call.
func (m *Model) has(p *part) bool {
	return p.text != "" && m.returns(p) || len(p.tool.Diff) > 0 && m.opts.Diffs != Hidden || len(p.tool.Images) > 0
}

// toggleGroup shows the calls of the group that starts at a unit, or only its line.
func (m *Model) toggleGroup(u int) tea.Cmd {
	if u >= len(m.units) || m.units[u].part < 0 {
		return nil
	}
	e := m.units[u].e
	first, n := e.group(int(m.units[u].part))
	u = e.first + 1 + first
	p, closes := e.parts[first], m.unfolded(e.parts[first])
	m.stay()
	m.head(u)
	m.glideGroup(u, n, closes, func() {
		if p.group = opened; closes {
			p.group = closed
		}
		for i := range n {
			m.changed(u + i)
		}
	})
	m.follow = m.ends()
	return m.Tick()
}

// unfolded reports whether the calls of the group that starts with p show.
func (m *Model) unfolded(p *part) bool { return p.group == opened || p.group == unset && m.all }

// Expanded reports whether everything that isn't hidden shows in full. See [Model.ToggleAll].
func (m *Model) Expanded() bool { return m.all }

// ToggleAll shows everything that isn't hidden in full, or as the options say again. It
// undoes what was done to single blocks. It's for a key that works anywhere in the program,
// while the focus is on where the user types.
func (m *Model) ToggleAll() tea.Cmd {
	m.all = !m.all
	for _, e := range m.entries {
		for _, p := range e.parts {
			p.fold, p.group = unset, unset
		}
	}
	clear(m.moving)
	m.remeasure()
	return nil
}

// Copy copies the current message, or what came back from the current call. Without one, it
// copies the last answer.
func (m *Model) Copy() tea.Cmd {
	if u := m.cur; u >= 0 && u < len(m.units) {
		if p := m.units[u].of(); p != nil {
			return m.copy(u, p.copies())
		}
		return m.copy(u, m.units[u].e.Text())
	}
	for _, e := range slices.Backward(m.entries) {
		if e.role == Assistant {
			if text := e.Text(); text != "" {
				return m.copy(e.first, text)
			}
		}
	}
	return nil
}

// copiedFor is how long a button says that it copied.
const copiedFor = 1500 * time.Millisecond

func (m *Model) copy(u int, text string) tea.Cmd {
	if text == "" || m.onCopy == nil {
		return nil
	}
	m.copied, m.until = u, m.now().Add(copiedFor)
	return tea.Batch(m.onCopy(text), redraw.After(copiedFor))
}

func patch(files []diff.File) string {
	var b strings.Builder
	for i := range files {
		b.WriteString(files[i].Patch())
	}
	return b.String()
}

// Update handles a message, and reports whether it was for the conversation. f is the frame
// on screen. Give it every message, and after the program did to the conversation what it
// wanted to: the command that Update returns has it drawn again for what moves in it. It
// ignores keys, which reach the conversation's node through [bloom.Root.Update].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tickMsg:
		if msg.m != m {
			break
		}
		if msg.n == m.tick.n {
			m.ticked()
		}
		return m.Tick(), true
	case foundMsg:
		if msg.m != m {
			break
		}
		m.took(msg)
		return m.Tick(), true
	default:
		if m.find.typed && m.Focused() {
			cmd, used := m.find.field.Update(msg, f) // such as what was pasted
			return tea.Batch(cmd, m.Tick()), used
		}
	}
	return m.Tick(), false
}

// HandleKey handles key press k while the conversation has focus, and reports whether it used
// the key. Use it only in a program that routes keys itself instead of with
// [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	if m.find.typed {
		m.find.field.Intercept(m.findHandlers()...)
		if cmd, used := m.find.field.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return key.Run(k, m.handlers()...)
}
