// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/collection/finder"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/safe"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// place is the word that the menu completes.
type place struct {
	source   int // of the model's, or -1 for no word to complete
	from, to textedit.Pos
	typed    string // what's between the trigger and the caret

	// For an argument, arg is its number, from 1, and cmd the command that it's of, which
	// starts the message if leads is set. before are the arguments before it.
	arg    int
	cmd    Item
	leads  bool
	before []string
}

// same reports whether p is the word that q is, whatever else was typed in it.
func (p place) same(q place) bool { return p.source == q.source && p.from == q.from && p.arg == q.arg }

// completion is the menu's state. What's in it is in the finder.
type completion struct {
	place

	dropped bool // the user closed it, for as long as it's the same word
	finding bool // a [Source.Find] is running
	err     error
	send    bool // what's picked next can send the message
	moved   bool // the user moved the cursor since they last typed
}

// nothing is the state while there's nothing to complete.
func nothing() (c completion) {
	c.source = -1
	return c
}

// foundMsg has what a [Source.Find] returned.
type foundMsg struct {
	id    bloom.ID
	seq   int
	items []Item
	err   error
}

// caretPlace returns the word at the caret, if there's something to complete it with.
func (m *Model) caretPlace() place {
	none := place{source: -1}
	ed := m.area.Editor()
	if !m.Focused() || !ed.Range().Empty() {
		return none
	}
	at := ed.Cursor()
	line := m.masked(at.Line, ed.Chips(), ' ')
	start, end := 0, len(line)
	if i := strings.LastIndexFunc(line[:at.Col], unicode.IsSpace); i >= 0 {
		_, size := utf8.DecodeRuneInString(line[i:])
		start = i + size
	}
	for start < at.Col && strings.IndexByte(openers, line[start]) >= 0 {
		start++
	}
	if i := strings.IndexFunc(line[at.Col:], unicode.IsSpace); i >= 0 {
		end = at.Col + i
	}
	end = at.Col + len(strings.TrimRight(line[at.Col:end], closers))
	for i := range m.sources {
		s := &m.sources[i]
		typed, ok := strings.CutPrefix(line[start:at.Col], s.Trigger)
		if !ok || s.Trigger == "" || s.First && m.lead() != (textedit.Pos{Line: at.Line, Col: start}) {
			continue
		}
		return place{
			source: i, typed: typed,
			from: textedit.Pos{Line: at.Line, Col: start}, to: textedit.Pos{Line: at.Line, Col: end},
		}
	}
	return m.argPlace(at)
}

// Suggest opens the menu if the caret is after a word that a source has something for, also
// if the user closed it. If it's open already, its items are read again. Call it for example
// after [Model.Sources], or for a key that brings the menu back. f is the frame on screen.
func (m *Model) Suggest(f *bloom.Frame) tea.Cmd {
	return tea.Batch(m.closeMenu(), m.suggest(true, f))
}

// suggest brings the menu in line with what's at the caret. With edited, it can open.
func (m *Model) suggest(edited bool, f *bloom.Frame) tea.Cmd {
	p, c := m.caretPlace(), &m.complete
	if p.source < 0 {
		return m.closeMenu()
	}
	if !p.same(c.place) {
		m.cancel()
		*c = nothing()
	}
	if c.dropped || !edited && !m.menu.IsOpen() {
		return nil
	}
	fresh := c.source < 0
	again := fresh || c.typed != p.typed
	c.place = p
	m.place(f)
	var cmds []tea.Cmd
	if fresh { // first, so that what was in it before isn't matched
		cmds = append(cmds, m.fill(m.sourceOf(&p)))
	}
	s := &m.from
	if again {
		c.moved = false
		cmds = append(cmds, m.finder.SetQuery(p.typed))
	}
	if again && s.Find != nil && s.Load == nil {
		cmds = append(cmds, m.find(s, p.typed))
	}
	return tea.Batch(append(cmds, m.show())...)
}

// sourceOf returns the source of what goes at p.
func (m *Model) sourceOf(p *place) Source {
	if p.arg == 0 {
		return m.sources[p.source]
	}
	return p.cmd.Args[p.arg-1].source(p.before)
}

// fill gives the finder the items of s.
func (m *Model) fill(s Source) tea.Cmd {
	wide := &widths{}
	m.from, m.wide = s, wide
	if wide.lead = s.Trigger; s.Icon != nil {
		wide.lead = "▸ " // an icon is as wide
	}
	items := wide.measured(s.Items)
	if s.Load == nil {
		return m.finder.SetItems(items...)
	}
	return m.finder.Load(func(ctx context.Context, send func(...finder.Item)) error {
		send(items...)
		return s.Load(ctx, func(more ...Item) { send(wide.measured(more)...) })
	})
}

// show opens the menu if it has something in it, and closes it if not.
func (m *Model) show() tea.Cmd {
	if m.finder.Matches() == 0 && !m.searching() && m.failed() == nil {
		return m.menu.Close()
	}
	return m.menu.Open()
}

// searching reports whether there may be more to suggest in a moment.
func (m *Model) searching() bool {
	return m.complete.finding || m.finder.Loading() || m.finder.Matching()
}

// failed returns why there may be less to suggest than there should be.
func (m *Model) failed() error { return cmp.Or(m.complete.err, m.finder.Err()) }

// place puts the menu above the word it completes.
func (m *Model) place(f *bloom.Frame) {
	m.x = 0
	if f == nil {
		return
	}
	box, ok := f.Rect(m.boxID())
	text, shown := f.Rect(m.area.TextID())
	vp, drawn := f.Viewport(m.area.TextID())
	if !ok || !shown || !drawn {
		return
	}
	at, _ := vp.CellOf(m.complete.from)
	m.x = at.Add(image.Pt(text.Min.X-box.Min.X, 0)).X
}

// find asks s for what fits typed.
func (m *Model) find(s *Source, typed string) tea.Cmd {
	m.cancel()
	ctx, stop := context.WithCancel(context.Background()) //nolint:gosec // cancel calls it when the next one goes out, or this one comes back.
	m.stop = stop
	m.complete.finding, m.complete.err = true, nil
	id, seq, fn := m.ID(), m.seq, s.Find
	return func() tea.Msg {
		items, err := fn(ctx, typed)
		return foundMsg{id: id, seq: seq, items: items, err: err}
	}
}

// cancel has the answer of a [Source.Find] that's still running dropped.
func (m *Model) cancel() {
	m.seq++
	m.complete.finding = false
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
}

// found takes the answer of a [Source.Find].
func (m *Model) found(msg foundMsg) tea.Cmd {
	if msg.seq != m.seq || m.complete.source < 0 {
		return nil
	}
	m.cancel()
	if m.complete.err = msg.err; msg.err != nil {
		return m.show()
	}
	all := append(slices.Clone(m.from.Items), msg.items...)
	return tea.Batch(m.finder.SetItems(m.wide.measured(all)...), m.show())
}

func (m *Model) menuOpen() bool { return m.menu.IsOpen() && m.finder.Matches() > 0 }

// closeMenu closes the menu, and forgets what it was for. What's in it stays until the next
// one, for while it fades out.
func (m *Model) closeMenu() tea.Cmd {
	m.cancel()
	m.complete = nothing()
	m.finder.Stop()
	return m.menu.Close()
}

// dropMenu closes the menu for as long as the caret is in the same word.
func (m *Model) dropMenu() tea.Cmd {
	m.cancel()
	m.finder.Stop()
	m.complete.dropped = true
	return m.menu.Close()
}

// pick picks what's under the menu's cursor, once what's typed has been matched. With send, it
// can send the message (see [Model.accept]).
func (m *Model) pick(send bool) tea.Cmd {
	m.complete.send = send
	return m.finder.Pick()
}

// accept puts in the item it, in place of what's typed. If [Model.pick] said so, it sends the
// message if that is a command, or the last argument of one, that needs nothing else.
func (m *Model) accept(it Item) tea.Cmd {
	c := m.complete
	if c.source < 0 || c.dropped {
		return nil
	}
	s := &m.from
	closed := m.closeMenu()
	ed := m.area.Editor()
	was := ed.Range()
	ed.Select(c.from, c.to)
	var ok, typed bool
	if s.Chip {
		ok = ed.InsertChip(textedit.Chip{Label: s.Trigger + nameOf(&it), Text: s.Trigger + quoted(it.Name), Data: it.Data})
	} else if text := c.text(s, &it); ed.SelectedText() == text {
		ed.SetCursor(c.to, false)
		ok, typed = true, true
	} else {
		ok = ed.Insert(text)
	}
	if !ok {
		ed.SetRange(was)
		return closed
	}
	if !s.Chip && c.arg == 0 {
		m.taken[taken{c.source, it.Name}] = it
	}
	if c.send && !s.Chip && m.done(&c.place, &it, typed) {
		return tea.Batch(closed, m.Submit())
	}
	if at := ed.Cursor(); strings.HasPrefix(ed.Line(at.Line)[at.Col:], " ") {
		ed.SetCursor(textedit.Pos{Line: at.Line, Col: at.Col + 1}, false)
	} else {
		ed.Insert(" ")
	}
	return closed
}

// text returns what goes in the text for it.
func (c *completion) text(s *Source, it *Item) string {
	if c.arg > 0 {
		return quoted(it.Name)
	}
	return s.Trigger + it.Name
}

// nameOf returns the item's name as it's shown. A file can have any.
func nameOf(it *Item) string { return safe.Line(it.Name) }

// titleOf returns the item's name, with what goes after it if it's a command.
func titleOf(it *Item) string {
	return nameOf(it) + argsOf(it)
}

// argsOf returns the item's arguments, with a space before each.
func argsOf(it *Item) string {
	var b strings.Builder
	for _, a := range it.Args {
		b.WriteString(" " + a.String())
	}
	return b.String()
}

// widths are those of the widest items so far, so that the menu keeps its width as fewer fit.
// They're measured where the items are loaded, for each [ansi.Method], since the terminal's can
// change after that.
type widths struct {
	lead         string // what goes before each name
	name, detail [2]atomic.Int64
}

// measured returns items for the finder, and adds their widths.
func (w *widths) measured(items []Item) []finder.Item {
	out := make([]finder.Item, len(items))
	for i := range items {
		it := &items[i]
		out[i] = finder.Item{Text: it.Name, Detail: it.Detail}
		if len(it.Args) > 0 || it.Data != nil {
			out[i].Data = *it
		}
		w.add(&w.name, w.lead+titleOf(it))
		w.add(&w.detail, it.Detail)
	}
	return out
}

func (w *widths) add(to *[2]atomic.Int64, s string) {
	for _, method := range [...]ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		widen(&to[method], s, method)
	}
}

// widen sets to to the width of s, if that's wider.
func widen(to *atomic.Int64, s string, method ansi.Method) {
	// A cell takes at least a byte, so most of many don't have to be measured.
	for was := to.Load(); int64(len(s)) > was; was = to.Load() {
		if n := int64(method.StringWidth(s)); n <= was || to.CompareAndSwap(was, n) {
			return
		}
	}
}

// itemOf returns the item that f was made from.
func itemOf(f finder.Item) Item {
	if it, ok := f.Data.(Item); ok {
		return it
	}
	return Item{Name: f.Text, Detail: f.Detail}
}
