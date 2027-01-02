// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"slices"
	"strings"

	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/recall"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/overlay"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ChangeMsg reports that the user changed what the field asks for. The field sends it
// when [Model.OnChange] isn't set.
type ChangeMsg struct {
	// ID is the field's ID.
	ID    bloom.ID
	Query Query
}

// SubmitMsg reports that the user submitted a query without anything wrong in it. The
// field sends it when [Model.OnSubmit] isn't set.
type SubmitMsg struct {
	// ID is the field's ID.
	ID    bloom.ID
	Query Query
	// Text is the query as it's in the field, to save it or to put it back with
	// [Model.SetText].
	Text string
}

// Model is a search field whose filters, such as status:open, become chips as they're
// typed. It suggests fields and their values in a menu. Make one with [New].
type Model struct {
	id     bloom.ID
	ed     *textedit.Model
	fields []Field
	query  Query // what was sent last

	// parts are the filters in the text, as of version of the editor. stale is set
	// once the fields have changed since.
	parts   []part
	version uint64
	stale   bool

	label, placeholder string
	shown, total       int
	counted            bool // shown and total are set
	disabled           bool

	menu  *overlay.Float
	list  *list.Model
	found found
	place place        // what the menu completes
	rows  []suggestion // what it suggests
	wide  widths
	moved bool // the user moved the menu's cursor since the last edit
	// opened is the value of the filter that was last turned back into text. The menu
	// shows every value until it's edited.
	opened string

	past  recall.Walk
	saved *Saved // the list the query can be saved to, or nil

	focus   *bloom.Focus
	focused bool
	had     bool // the field had the focus when leave last ran

	pos bloom.ViewportPos // where the text is scrolled to
	// pressed is the chip that the mouse button went down on, while it's down, and again the one
	// for Update to select.
	pressed, again textedit.Range

	styles styled.Styles[Styles]
	look   Look
	drawn  Styles      // the styles of the layout drawn last
	method ansi.Method // how the terminal measures text, as of that layout
	keys   key.Keys[KeyMap]

	onChange func(ChangeMsg) tea.Cmd
	onSubmit func(SubmitMsg) tea.Cmd
}

// part is a filter in the field.
type part struct {
	token // its positions are those in the field's line

	chip bool
	text string // the text of a chip whose field isn't there anymore
}

// touches reports whether the caret at col is in the part or at either end.
func (p *part) touches(col int) bool { return p.from <= col && col <= p.to }

// New returns an empty search field for filters by fields. It has the default styles and
// keys, and starts focused.
func New(fields ...Field) *Model {
	m := &Model{
		ed:      textedit.New(),
		fields:  fields,
		focused: true,
		keys:    key.NewKeys(DefaultKeyMap()),
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	m.ed.KeyMap(m.keys.Get().Edit)
	m.list = list.New(nil).Filterable(false).HideScrollbar(true).
		Render(m.row).
		StylesFunc(func(style.Scope) list.Styles { return m.listStyles() }).
		OnActivate(func(e list.Event) tea.Cmd { return m.accept(e.Index) }).
		// The field handles the keys, so the menu's list only handles the mouse.
		RowKeyMap(collection.KeyMap{})
	m.menu = overlay.New(nil, "").Side(bloom.Bottom, bloom.Start).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float }).
		KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
	return m.SetID(bloom.NewID("query"))
}

// ID returns the field's ID. It's the ID of the node that takes the focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the field's ID, in place of the one [New] made. Use it to give the field an ID
// that the program can focus with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.list.SetID(id.Sub("list"))
	m.menu.SetID(id.Sub("menu")).Anchor(id)
	return m
}

// SetFields replaces what the query can filter by. Filters by a field that's gone become
// text to search for. It doesn't run [Model.OnChange].
func (m *Model) SetFields(fields ...Field) *Model {
	m.fields, m.stale = fields, true
	m.query = m.read()
	m.refresh()
	if m.saved != nil { // what the searches ask for depends on the fields
		m.saved.SetSearches(m.saved.searches...)
	}
	return m
}

// SetValues replaces the values that the menu suggests for the field called name, for
// example once they're loaded, or when their counts change. It doesn't run
// [Model.OnChange].
func (m *Model) SetValues(name string, values ...Value) *Model {
	fields := slices.Clone(m.fields)
	for i := range fields {
		if strings.EqualFold(fields[i].Name, name) {
			fields[i].Values = values
		}
	}
	return m.SetFields(fields...)
}

// Label sets the field's label. It goes on the top edge of a field with a top border, as in
// the [Boxed] look, and otherwise before the field.
func (m *Model) Label(s string) *Model { m.label = s; return m }

// Placeholder sets the text shown while the field is empty.
func (m *Model) Placeholder(s string) *Model { m.placeholder = s; return m }

// Count sets how many items the query finds, of how many there are. It's shown on the top
// edge of a field with a top border, and otherwise at the end of the field. Set it when the
// query changes:
//
//	m.search.OnChange(func(msg query.ChangeMsg) tea.Cmd {
//		m.found = m.find(msg.Query)
//		m.search.Count(len(m.found), len(m.issues))
//		return nil
//	})
func (m *Model) Count(shown, total int) *Model {
	m.shown, m.total, m.counted = shown, total, true
	return m
}

// HideCount takes the count away again, for example while the program is searching.
func (m *Model) HideCount() *Model { m.counted = false; return m }

// History sets the queries that up and down go through, and that each query submitted is
// added to. The program can save them with its Values.
func (m *Model) History(h *input.History) *Model {
	m.past = recall.Of(h)
	return m
}

// Disabled sets whether the field is disabled. A disabled field can't be focused or changed.
func (m *Model) Disabled(disabled bool) *Model {
	if disabled {
		m.Blur()
	}
	m.disabled = disabled
	return m
}

// IsDisabled reports whether the field is disabled.
func (m *Model) IsDisabled() bool { return m.disabled }

// Value returns what the field asks for. A filter isn't part of it while it's being typed.
func (m *Model) Value() Query { return m.query }

// Err returns what's wrong with the first filter that can't be used. It's shown under the
// field.
func (m *Model) Err() error { return m.query.Err }

// Text returns the query as it's in the field, for example to save it.
func (m *Model) Text() string {
	var b strings.Builder
	line, at := m.ed.Line(0), 0
	for _, c := range m.ed.Chips() {
		b.WriteString(line[at:c.From.Col])
		b.WriteString(" " + c.Text + " ") // it can be right beside a word
		at = c.To.Col
	}
	b.WriteString(line[at:])
	return tidy(b.String())
}

// tidy returns s with one space between its words, apart from those in quotes.
func tidy(s string) string {
	var b strings.Builder
	quoted, space := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' && !quoted {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteByte(c)
		switch {
		case quoted && c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case c == '"':
			quoted = !quoted
		}
	}
	return b.String()
}

// SetText replaces what's in the field, and puts the caret at its end. It doesn't run
// [Model.OnChange].
func (m *Model) SetText(s string) *Model {
	m.load(s)
	m.past.Reset()
	m.menu.Close()
	m.query = m.read()
	m.mark()
	return m
}

// Clear empties the field. It doesn't run [Model.OnChange].
func (m *Model) Clear() *Model { return m.SetText("") }

// Run replaces what's in the field and submits it, as though the user had. Use it for
// example when a label of an item is clicked, to find others with that label.
func (m *Model) Run(s string) tea.Cmd {
	m.load(s)
	m.past.Reset()
	return m.submit()
}

// Look sets how the field is framed. The default is [Inset].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Styles sets how the field looks, whatever the theme. It replaces the styles of its
// [Model.Look].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the field's styles, in place of those of its [Model.Look]. The
// scope passed to fn is for the theme and the layer the field is drawn on (see
// [bloom.Context.Theme]).
//
// fn runs each time the field is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the field's keys.
func (m *Model) KeyMap(km KeyMap) *Model {
	m.keys.Set(km)
	m.rekeyed()
	return m
}

// Rebind has the field look up its keys in lk by their IDs, for example in the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

func (m *Model) km() *KeyMap {
	if m.keys.Sync() {
		m.rekeyed()
	}
	return m.keys.Get()
}

func (m *Model) rekeyed() {
	m.ed.KeyMap(m.keys.Get().Edit)
	m.menu.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close})
}

// OnChange sets fn to run when the user changes what the field asks for. Typing a filter
// doesn't until it's whole. Without OnChange, the field sends a [ChangeMsg].
func (m *Model) OnChange(fn func(ChangeMsg) tea.Cmd) *Model { m.onChange = fn; return m }

// OnSubmit sets fn to run when the user submits the query and there's nothing wrong with it.
// Without it, the field sends a [SubmitMsg].
func (m *Model) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Model { m.onSubmit = fn; return m }

// FocusFrom has the field take its focus from f, the model's focus. It's then focused while f
// has its ID, and with [bloom.WithFocus], tab and a click can focus it. Without FocusFrom, the
// field keeps its own focus.
func (m *Model) FocusFrom(f *bloom.Focus) *Model {
	m.focus = f
	m.menu.Focus(f)
	return m
}

// Focus focuses the field, unless it's disabled.
func (m *Model) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the field and closes its menu. A filter that's still text becomes
// a chip.
func (m *Model) Blur() tea.Cmd {
	closed := m.menu.Close() // first, because it gives the focus back to the field
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused, m.had = false, false
	return tea.Batch(closed, m.settle())
}

// Focused reports whether the field has focus.
func (m *Model) Focused() bool {
	switch {
	case m.disabled:
		return false
	case m.focus != nil:
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Open opens the menu of what can be typed where the caret is, if there's anything.
func (m *Model) Open() tea.Cmd {
	if m.menu.IsOpen() {
		return nil
	}
	m.find(true)
	if !m.canOpen() {
		return nil
	}
	m.moved = false
	m.home()
	return m.menu.Open()
}

// Close closes the menu.
func (m *Model) Close() tea.Cmd { return m.menu.Close() }

// IsOpen reports whether the menu is open.
func (m *Model) IsOpen() bool { return m.menu.IsOpen() }

// HandleKey handles key press k while the field has focus, as [key.Run] does. f is the frame on
// screen. It reports whether it used k. It's for a program that routes keys itself rather than
// with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	cmd, used := key.Run(k, m.handlers()...)
	more, _ := m.menu.Update(k, f)
	return tea.Batch(cmd, more, m.leave()), used
}

// Update handles pasted text. If the field has the model's focus (see [Model.FocusFrom]), it
// also closes the menu once the focus has left, and makes chips of filters that are still text.
// f is the frame on screen. Update reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it, so that it sees the focus
// move. Update ignores key presses. They reach the field with Root.Update, or through
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	var cmd tea.Cmd
	used := false
	if !m.again.Empty() {
		m.ed.SetRange(m.again)
		m.again = textedit.Range{}
		m.refresh()
	}
	if m.Focused() {
		before := m.ed.Version()
		if cmd, used = m.ed.Update(msg); used {
			cmd = tea.Batch(cmd, m.after(m.ed.Version() != before))
		}
	}
	more, _ := m.menu.Update(msg, f)
	return tea.Batch(cmd, more, m.leave()), used
}

// leave settles the field if the focus has left it since leave last ran.
func (m *Model) leave() tea.Cmd {
	left := m.had && !m.Focused()
	m.had = m.Focused()
	if !left {
		return nil
	}
	return tea.Batch(m.menu.Close(), m.settle())
}

// settle makes chips of all filters, once the focus has left.
func (m *Model) settle() tea.Cmd {
	m.ed.ClearSelection()
	m.fold(true)
	return m.changed()
}

// handlers returns the key handlers of the field.
func (m *Model) handlers() []key.Handler {
	km := m.km()
	open := m.menu.IsOpen
	submit := km.Submit
	if m.enters() {
		submit.Label = km.Accept.Label // for help
	}
	hs := []key.Handler{
		key.Captures(key.CaptureText),
		key.Do(km.Accept, func() tea.Cmd { return m.accept(m.cursor()) }).When(func() bool {
			return open() && len(m.rows) > 0
		}),
		key.Do(submit, m.enter),
		key.Do(km.Close, m.menu.Close).When(open),
		key.Do(km.Clear, func() tea.Cmd { m.ed.SetValue(""); return m.after(true) }).When(func() bool {
			return !m.ed.Empty()
		}),
		key.Do(km.Next, m.next).When(func() bool { return open() || !m.past.Walking() && m.canOpen() }),
		key.Do(km.Prev, m.prev).When(func() bool { return open() && m.moved }),
		key.Do(km.Reopen, m.reopen).When(m.afterChip),
		key.Do(km.Edit.OpenChip, m.reopen).When(m.byChip),
	}
	if m.past.HasHistory() { // without one, help leaves the keys out
		hs = append(hs,
			key.Do(km.Older, func() tea.Cmd { return m.older() }).When(func() bool {
				// At the oldest, up does nothing rather than reach the nodes around the
				// field, where it could move the focus away.
				return m.past.Walking() || m.past.CanGoBack(m.Text())
			}),
			key.Do(km.Newer, m.newer).When(m.past.Walking),
		)
	}
	if m.saved != nil {
		hs = append(hs, key.Do(km.Save, m.save).When(func() bool { return !m.ed.Empty() }))
	}
	return append(hs, m.ed.Handlers(m.after)...)
}

// after runs after the user moved the caret, or with changed set, edited the text.
func (m *Model) after(changed bool) tea.Cmd {
	if changed && m.ed.CanRedo() {
		// This was an undo. What it brought back is selected if it was a chip, and the next
		// letter typed would replace it.
		m.ed.ClearSelection()
	}
	m.fold(false)
	cmd := m.changed()
	m.suggest(changed)
	return cmd
}

// changed sends what the field asks for, if that isn't what was sent last.
func (m *Model) changed() tea.Cmd {
	q := m.read()
	if q.equal(m.query) {
		return nil
	}
	m.query = q
	m.mark()
	msg := ChangeMsg{ID: m.id, Query: q}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// enter takes the suggestion if the user means that, and otherwise submits the query.
func (m *Model) enter() tea.Cmd {
	if m.enters() {
		return m.accept(m.cursor())
	}
	return m.submit()
}

func (m *Model) submit() tea.Cmd {
	m.fold(true)
	cmds := []tea.Cmd{m.menu.Close(), m.changed()}
	if m.query.Err != nil {
		return tea.Batch(cmds...)
	}
	msg := SubmitMsg{ID: m.id, Query: m.query, Text: m.Text()}
	m.past.Submitted(msg.Text) // first, so that the program can save the history when it gets the query
	if m.onSubmit != nil {
		return tea.Batch(append(cmds, m.onSubmit(msg))...)
	}
	return tea.Batch(append(cmds, func() tea.Msg { return msg })...)
}

// older shows the query before the one shown, and newer the one after it.
func (m *Model) older() tea.Cmd {
	m.past.Older(m.ed, m.Text(), m.load)
	return tea.Batch(m.menu.Close(), m.changed())
}

func (m *Model) newer() tea.Cmd {
	m.past.Newer(m.ed, m.Text(), m.load)
	return tea.Batch(m.menu.Close(), m.changed())
}

func (m *Model) save() tea.Cmd {
	m.fold(true)
	return tea.Batch(m.menu.Close(), m.changed(), m.saved.Add())
}

// mark has the list of saved searches mark the one that's in the field.
func (m *Model) mark() {
	if m.saved != nil {
		m.saved.mark()
	}
}

// load puts s in the field, with chips for its filters, and forgets the edits before.
func (m *Model) load(s string) {
	m.ed.Reset(s)
	m.fold(true)
	m.ed.SetCursor(m.ed.Buffer().End(), false)
	m.ed.Restore(m.ed.Snapshot())
}

// filters returns the filters in the field.
func (m *Model) filters() []part {
	if v := m.ed.Version(); m.stale || v != m.version {
		m.parts, m.version, m.stale = m.scan(m.parts[:0]), v, false
	}
	return m.parts
}

func (m *Model) scan(out []part) []part {
	line, at := m.ed.Line(0), 0
	text := func(to int) {
		for _, t := range scan(line[at:to], m.fields) {
			t.shift(at)
			out = append(out, part{token: t})
		}
	}
	for _, c := range m.ed.Chips() {
		text(c.From.Col)
		p := part{chip: true, text: c.Text}
		if ts := scan(c.Text, m.fields); len(ts) == 1 {
			p.token = ts[0]
		}
		p.from, p.to = c.From.Col, c.To.Col
		if p.field != nil {
			p.op += p.from + len(nbsp)
			p.value = p.op + len(p.filter.Op.String())
		}
		out = append(out, p)
		at = c.To.Col
	}
	text(len(line))
	return out
}

// nbsp is a no-break space, which a chip starts and ends with.
const nbsp = "\u00a0"

// read returns what the field asks for now.
func (m *Model) read() Query {
	var r reader
	line, at := m.ed.Line(0), 0
	parts := m.filters()
	for i := range parts {
		p := &parts[i]
		r.text(line[at:p.from])
		at = p.to
		switch {
		case p.field == nil:
			r.text(p.text)
		case p.chip || !m.Focused() || !p.touches(m.ed.Cursor().Col):
			r.filter(&p.token)
		}
	}
	r.text(line[at:])
	return r.query()
}

// chipOf returns the chip of the filter f.
func chipOf(f Filter) textedit.Chip {
	value := f.Value
	if value == "" {
		value = `""`
	}
	return textedit.Chip{Label: f.Field + ":" + f.Op.String() + value, Text: f.String(), Opens: true}
}

// fold makes chips of the filters that are still text, but not of one that the caret is in or
// beside, which is still being typed. With all set, that becomes one as well, and if it's at the
// end of the text, a space goes after it, for what's typed next.
func (m *Model) fold(all bool) {
	// After an undo, the filter would only be back as a chip.
	if !all && (m.ed.CanRedo() || !m.ed.Range().Empty()) {
		return
	}
	caret, folded := m.ed.Cursor().Col, false
	parts := slices.Clone(m.filters())
	for i := len(parts) - 1; i >= 0; i-- { // from the last, so that the others stay in place
		p := &parts[i]
		if p.chip || !p.whole() || !all && p.touches(caret) {
			continue
		}
		before := len(m.ed.Line(0))
		m.ed.Select(textedit.Pos{Col: p.from}, textedit.Pos{Col: p.to})
		if !m.ed.InsertChip(chipOf(p.filter)) {
			continue
		}
		folded = true
		if grown := len(m.ed.Line(0)) - before; caret >= p.to {
			caret += grown
		} else if caret > p.from {
			caret = p.to + grown
		}
	}
	if folded {
		m.ed.SetCursor(textedit.Pos{Col: caret}, false)
	}
	if chips := m.ed.Chips(); all && m.ed.AtEnd() && len(chips) > 0 && chips[len(chips)-1].To == m.ed.Cursor() {
		m.ed.Insert(" ")
	}
}

// chipAt returns the chip that's selected, or if nothing is, the one right before the caret, or
// with either set, after it.
func (m *Model) chipAt(either bool) *part {
	from, to, selected := m.ed.Selection()
	parts := m.filters()
	for i := range parts {
		p := &parts[i]
		switch {
		case !p.chip:
		case selected && either && p.from == from.Col && p.to == to.Col,
			!selected && p.to == from.Col,
			!selected && either && p.from == from.Col:
			return p
		}
	}
	return nil
}

func (m *Model) afterChip() bool { return m.chipAt(false) != nil }
func (m *Model) byChip() bool    { return m.chipAt(true) != nil }

// reopen turns a chip back into text, to change its value.
func (m *Model) reopen() tea.Cmd {
	p := m.chipAt(true)
	if p == nil {
		return nil
	}
	m.opened = p.filter.Value
	m.ed.OpenChip()
	return m.after(true)
}
