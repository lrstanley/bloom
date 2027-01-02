// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // Keys are clearest by their names.
package vim

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// Mode is what the keys do at the moment.
type Mode uint8

const (
	// Normal has keys for commands, Insert types text, and Replace types over it.
	Normal Mode = iota
	Insert
	Replace
	// Visual selects characters, VisualLine whole lines, and VisualBlock a rectangle.
	Visual
	VisualLine
	VisualBlock
)

var modeNames = [...]string{"NORMAL", "INSERT", "REPLACE", "VISUAL", "V-LINE", "V-BLOCK"}

// String returns the mode's name as it's shown, such as "NORMAL".
func (m Mode) String() string {
	if int(m) < len(modeNames) {
		return modeNames[m]
	}
	return "MODE"
}

func (m Mode) visual() bool { return m >= Visual }

// Keys are the keys of vim. Make them with [New], and give them to
// [editor.Editor.Keys].
type Keys struct {
	mode    Mode
	pending []string // the keys of the command so far
	goal    int      // the column for up and down, or -1
	last    command  // the last f, F, t or T
	back    bool     // the search goes backwards

	dragged bool // the mouse selected something, and no key was pressed since

	anchor pos // where a visual mode started
	was    struct {
		mode         Mode
		anchor, head pos
	}

	registers map[rune]register
	clipboard bool
	marks     map[string]pos
	jumps     []pos
	jump      int

	insert    session
	recording string // the register that keys are recorded in, or empty
	macros    map[string][]stroke
	playing   int
	stroke    stroke // the one that's played

	since  []tea.KeyPressMsg // the keys of the command that's going on
	dot    repeat
	redoes bool // the dot is being done

	onCommand func(CommandMsg) tea.Cmd
}

type register struct {
	text  string
	lines bool
}

// stroke is a key of a macro. For one that asks for something under the text, it has what
// the user typed there, which was the answer or what to find.
type stroke struct {
	key    tea.KeyPressMsg
	answer string
	find   code.Query
}

// recorded returns the key that was recorded last, or nil if keys aren't recorded.
func (k *Keys) recorded() *stroke {
	keys := k.macros[k.recording]
	if k.recording == "" || k.playing > 0 || len(keys) == 0 {
		return nil
	}
	return &keys[len(keys)-1]
}

// session is a stay in the insert mode.
type session struct {
	from   pos    // where it started
	rev    uint64 // the text that's in
	whole  bool   // everything typed is from there to the caret
	n      int    // how often the text goes in
	open   bool   // it's one step to undo
	block  []int
	col    int // the column of a block's text
	home   pos // where the caret goes after a block's text
	end    bool
	prefix int      // how many keys led here
	over   []string // what was typed over, in the replace mode
}

// repeat is what the dot does.
type repeat struct {
	keys []tea.KeyPressMsg
	// text is what was typed after the keys, if insert is set.
	text   string
	insert bool
	// For a command on a selection, mode is the kind it was, over so many lines and
	// characters.
	mode        Mode
	lines, cols int
}

// CommandMsg is a command that the user typed after a colon, and that the keys don't
// know, such as "w" to save the file. They are sent unless [Keys.OnCommand] is set.
type CommandMsg struct {
	// ID is the editor's ID.
	ID bloom.ID
	// Name is the command, such as "w" or "q". Bang is set if it ended in an
	// exclamation mark, and Args is what came after it.
	Name string
	Bang bool
	Args string
}

// New returns the keys of vim, in the normal mode.
func New() *Keys {
	return &Keys{goal: -1, registers: map[rune]register{}, marks: map[string]pos{}, macros: map[string][]stroke{}}
}

// Clipboard sets whether what's copied or deleted also goes to the clipboard, as with
// clipboard=unnamedplus. Otherwise, only the registers + and * do.
func (k *Keys) Clipboard(on bool) *Keys { k.clipboard = on; return k }

// OnCommand sets fn to run for a command that's typed after a colon and that the keys
// don't know. Without it, they send a [CommandMsg].
func (k *Keys) OnCommand(fn func(CommandMsg) tea.Cmd) *Keys { k.onCommand = fn; return k }

// Mode returns the mode.
func (k *Keys) Mode() Mode { return k.mode }

// Register returns the text in a register, such as 'a', or '"' for what was copied or
// deleted last.
func (k *Keys) Register(name rune) string { return k.registers[name].text }

// Rebind implements [editor.Keys]. The keys are always those of vim.
func (k *Keys) Rebind(key.Lookup) {}

// State implements [editor.Keys].
func (k *Keys) State() editor.State {
	mode := k.mode
	if mode == Normal && k.dragged {
		mode = Visual
	}
	s := editor.State{Mode: mode.String(), Pending: strings.Join(k.pending, ""), Cursor: tea.CursorBlock}
	switch k.mode {
	case Insert:
		s.Cursor = tea.CursorBar
	case Replace:
		s.Cursor = tea.CursorUnderline
	case Normal, Visual, VisualLine, VisualBlock:
		if len(k.pending) > 0 {
			s.Cursor = tea.CursorUnderline
		}
	}
	if k.recording != "" {
		s.Pending = strings.TrimSpace("@" + k.recording + " " + s.Pending)
	}
	return s
}

// Moved implements [editor.Keys].
func (k *Keys) Moved(e *editor.Editor, by editor.Mover) {
	e.View().KeepFind(false)
	k.pending, k.goal = nil, -1
	sel := e.Selection()
	if by == editor.ByScroll && k.mode != Normal {
		if k.insert.whole = false; k.mode.visual() {
			k.show(e)
		}
		return
	}
	k.dragged = by == editor.ByMouse && !sel.Empty()
	switch by {
	case editor.ByPaste:
		if k.mode == Normal {
			k.settle(e, text{e.Buffer()}.Prev(sel.Head))
		}
		return
	case editor.ByFind:
		if r := k.recorded(); r != nil {
			r.find = e.View().Query()
		}
		k.jumped(e)
		k.settle(e, sel.From())
		return
	case editor.ByScroll:
	case editor.ByProgram:
		if k.mode == Insert || k.mode == Replace {
			k.leave(e)
		}
		k.mode = Normal
	case editor.ByMouse:
		if k.mode == Insert || k.mode == Replace {
			k.insert.whole = false
			if sel.Empty() {
				return
			}
			k.leave(e)
			e.Select(sel)
		}
		if k.mode = Normal; !sel.Empty() {
			return // the drag goes on with this selection, which the next key adopts
		}
	}
	k.settle(e, sel.Head)
}

// adopt turns what's selected with the mouse into a selection of the visual mode.
func (k *Keys) adopt(e *editor.Editor) {
	sel := e.Selection()
	if sel.Empty() {
		return
	}
	t := text{e.Buffer()}
	k.mode, k.dragged = Visual, false
	if k.anchor = sel.Anchor; sel.Anchor.Before(sel.Head) {
		k.settle(e, t.Prev(sel.Head))
		return
	}
	k.anchor = t.Prev(sel.Anchor)
	k.settle(e, sel.Head)
}

// Handlers implements [editor.Keys].
func (k *Keys) Handlers(e *editor.Editor) []key.Handler {
	normal := func() bool { return k.mode == Normal }
	show := func(id, label, keys string, when func() bool) key.Handler {
		return key.Show(key.New("vim."+id, label, keys)).When(when)
	}
	return []key.Handler{
		show("insert", "insert", "i", normal),
		show("visual", "select", "v", normal),
		show("command", "command", ":", normal),
		show("find", "find", "/", normal),
		show("undo", "undo", "u", normal),
		show("normal", "normal mode", "esc", func() bool { return k.mode != Normal }),
		key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) { return k.press(e, msg) }),
	}
}

// name returns the key as it's parsed: the text it types, or its name.
func name(msg tea.KeyPressMsg) string {
	switch s := msg.String(); s {
	case "space", "ctrl+[":
		return map[string]string{"space": " ", "ctrl+[": "esc"}[s]
	case "enter", "ctrl+m":
		return "enter"
	default:
		if key.IsText(msg) {
			return msg.Text
		}
		return s
	}
}

// press handles a key.
func (k *Keys) press(e *editor.Editor, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if k.playing == 0 && !k.redoes && k.recording != "" {
		k.macros[k.recording] = append(k.macros[k.recording], stroke{key: msg})
	}
	s := name(msg)
	if k.mode == Insert || k.mode == Replace {
		k.since = append(k.since, msg)
		return k.typed(e, msg, s)
	}
	k.adopt(e)
	if s == "q" && len(k.pending) == 0 && k.recording != "" && k.playing == 0 {
		keys := k.macros[k.recording]
		k.macros[k.recording], k.recording = keys[:len(keys)-1], ""
		return nil, true
	}
	if s == "esc" || s == "ctrl+c" {
		idle := len(k.pending) == 0 && !k.mode.visual()
		k.pending, k.since = nil, nil
		k.leaveVisual(e)
		return nil, !idle
	}
	if len(k.pending) == 0 {
		k.since = nil
	}
	k.since = append(k.since, msg)
	k.pending = append(k.pending, s)
	c, st := parse(k.pending, k.mode.visual())
	if st == unfinished {
		return nil, true
	}
	first := len(k.pending) == 1
	k.pending = nil
	if st == invalid {
		return nil, true
	}
	cmd, used := k.do(e, &c)
	return cmd, used || !first || key.IsText(msg)
}

// head returns where the caret is.
func (k *Keys) head(e *editor.Editor) pos { return e.Caret() }

// settle puts the caret on a character, at p or before it, and shows what's selected.
func (k *Keys) settle(e *editor.Editor, p pos) {
	t := text{e.Buffer()}
	p = t.Clamp(p)
	if k.mode == Normal || k.mode == VisualBlock {
		if last := t.last(p.Line); last.Before(p) {
			p = last
		}
	}
	e.Select(bloom.Range{Anchor: p, Head: p})
	k.show(e)
}

// show marks what the visual mode selects.
func (k *Keys) show(e *editor.Editor) {
	if !k.mode.visual() {
		e.View().Selected()
		return
	}
	if k.mode == VisualBlock {
		e.View().SelectedOn(k.block(e))
		return
	}
	e.View().Selected(k.selected(e)...)
}

// selected returns what the visual mode selects, a range for each line of a block.
func (k *Keys) selected(e *editor.Editor) []bloom.Range {
	t := text{e.Buffer()}
	a, b := k.anchor, k.head(e)
	if b.Before(a) {
		a, b = b, a
	}
	switch k.mode {
	case VisualLine:
		first, _ := folded(e, a.Line)
		_, last := folded(e, b.Line)
		return []bloom.Range{{Anchor: pos{Line: first}, Head: pos{Line: last + 1}}}
	case VisualBlock:
		first, last := k.span(e)
		on, out := k.block(e), make([]bloom.Range, 0, last-first+1)
		for l := first; l <= last; l++ {
			out = append(out, on(l)...)
		}
		return out
	case Normal, Insert, Replace, Visual:
	}
	if to := t.Next(b); k.goal != endGoal || b != k.head(e) || to.Line > b.Line {
		return []bloom.Range{{Anchor: a, Head: to}}
	}
	return []bloom.Range{{Anchor: a, Head: t.Next(t.end(b.Line))}} // after $, with the line's end
}

// span returns the first line of what the visual mode selects, and the last.
func (k *Keys) span(e *editor.Editor) (first, last int) {
	// The anchor can be past the end, if a program took lines away.
	a, b := e.Buffer().Clamp(k.anchor).Line, k.head(e).Line
	return min(a, b), max(a, b)
}

// block returns what a block selects on a line: one range, or none outside of it.
func (k *Keys) block(e *editor.Editor) func(line int) []bloom.Range {
	t, cols := text{e.Buffer()}, columnsOf(e)
	first, last := k.span(e)
	left, right := k.columns(e)
	frame := e.Frame()
	return func(line int) []bloom.Range {
		if line < first || line > last {
			return nil
		}
		if f := e.Frame(); f != frame { // it can measure another way
			frame, cols = f, columnsOf(e)
			left, right = k.columns(e)
		}
		end := t.end(line)
		from, to := cols.At(line, left), end
		if right != endGoal {
			if to = cols.At(line, right); to != end {
				to = t.Next(to)
			}
		}
		if cols.Column(from) < left { // the line is shorter
			from = to
		}
		return []bloom.Range{{Anchor: from, Head: to}}
	}
}

// columns returns the first column of a block and the last.
func (k *Keys) columns(e *editor.Editor) (left, right int) {
	cols := columnsOf(e)
	a, b := cols.Column(k.anchor), cols.Column(k.head(e))
	if k.goal == endGoal {
		return min(a, b), endGoal
	}
	return min(a, b), max(a, b)
}

func (k *Keys) enterVisual(e *editor.Editor, m Mode) {
	switch k.mode {
	case m:
		k.leaveVisual(e)
		return
	case Normal:
		k.aim(e, k.head(e))
		k.anchor = k.head(e)
	case Insert, Replace, Visual, VisualLine, VisualBlock:
	}
	k.mode = m
	k.settle(e, k.head(e))
}

func (k *Keys) leaveVisual(e *editor.Editor) {
	if k.mode.visual() {
		k.was.mode, k.was.anchor, k.was.head = k.mode, k.anchor, k.head(e)
		a, b := k.anchor, k.head(e)
		if b.Before(a) {
			a, b = b, a
		}
		k.marks["<"], k.marks[">"] = a, b
	}
	k.mode = Normal
	k.settle(e, k.head(e))
}

// jumped remembers where the caret is, for ctrl+o.
func (k *Keys) jumped(e *editor.Editor) {
	const most = 100
	p := k.head(e)
	k.jumps = slices.DeleteFunc(k.jumps, func(q pos) bool { return q.Line == p.Line })
	k.jumps = append(k.jumps, p)
	if len(k.jumps) > most {
		k.jumps = k.jumps[1:]
	}
	k.jump = len(k.jumps)
	k.marks["'"], k.marks["`"] = p, p
}

func (k *Keys) goBack(e *editor.Editor, d int) {
	if d < 0 && k.jump == len(k.jumps) {
		k.jumped(e)
		k.jump = len(k.jumps) - 1
	}
	if to := k.jump + d; to >= 0 && to < len(k.jumps) {
		k.jump = to
		k.settle(e, k.jumps[to])
	}
}

// keep puts text in the register that c names, or the unnamed one.
func (k *Keys) keep(e *editor.Editor, c *command, s string, lines, yank bool) tea.Cmd {
	r := register{text: s, lines: lines}
	name := c.reg
	switch {
	case s == "":
		return nil // there was nothing
	case name == '_':
		return nil
	case name >= 'A' && name <= 'Z':
		name += 'a' - 'A'
		old := k.registers[name]
		if r.lines = old.lines || lines; r.lines && old.text != "" && !old.lines {
			old.text += "\n"
		}
		r.text = old.text + s
		if r.lines && !lines {
			r.text += "\n"
		}
	}
	k.registers['"'] = r
	if name != 0 {
		k.registers[name] = r
	} else if yank {
		k.registers['0'] = r
	}
	if name == '+' || name == '*' || k.clipboard {
		return e.Keep(r.text, r.lines)
	}
	return nil
}

// said says something under the text.
func said(e *editor.Editor, s string)   { e.Note(s, style.Neutral) }
func failed(e *editor.Editor, s string) { e.Note(s, style.Danger) }
