// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys that a [View] handles while it has focus.
type KeyMap struct {
	// Left, Right, Up and Down move the cursor by a byte or a row, RowStart and RowEnd to
	// the ends of the row, and the others by a screen, half of one, or to the ends.
	Left, Right, Up, Down, RowStart, RowEnd         key.Binding
	PageUp, PageDown, HalfUp, HalfDown, Top, Bottom key.Binding
	// SelectLeft, SelectRight, SelectUp and SelectDown move it too, and select the bytes on
	// the way. Select has all keys do so, until it's pressed again.
	SelectLeft, SelectRight, SelectUp, SelectDown, Select key.Binding
	// Text puts the cursor into the pane with the characters, and Digits back into the other.
	// Where it's there already, the key does nothing, so that tab goes on to what's next in
	// the program.
	Text, Digits key.Binding
	// Find opens the find bar, and Next and Prev go to the next match and the one before.
	// FindBytes switches the bar between bytes and text.
	Find, Next, Prev, FindBytes key.Binding
	// NextRange and PrevRange go to the start of a [Range].
	NextRange, PrevRange key.Binding
	// Copy copies what's selected, or without a selection, the byte at the cursor. They're
	// copied as the cursor's pane shows them. CopyOffset copies where that is.
	Copy, CopyOffset key.Binding
	// Endian switches the order of the bytes that the inspector reads numbers in, and
	// Inspect shows it or hides it.
	Endian, Inspect key.Binding
	// Group goes through how many bytes are written together, and Binary switches between
	// [Hex] and [Binary].
	Group, Binary key.Binding
	// Clear ends the selection, and if there's none, the search.
	Clear key.Binding
}

// DefaultKeyMap returns the default keys.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:        key.New("hex.left", "left", "left", "h").WithHelp("←").WithGroup("move"),
		Right:       key.New("hex.right", "right", "right", "l").WithHelp("→").WithGroup("move"),
		Up:          key.New("hex.up", "up", "up", "k").WithHelp("↑").WithGroup("move"),
		Down:        key.New("hex.down", "down", "down", "j").WithHelp("↓").WithGroup("move"),
		RowStart:    key.New("hex.row-start", "start of the row", "home", "0").WithSecondary(),
		RowEnd:      key.New("hex.row-end", "end of the row", "end", "$").WithSecondary(),
		PageUp:      key.New("hex.page-up", "page up", "pgup", "ctrl+b").WithSecondary(),
		PageDown:    key.New("hex.page-down", "page down", "pgdown", "ctrl+f", "space").WithSecondary(),
		HalfUp:      key.New("hex.half-up", "half a page up", "ctrl+u", "u").WithSecondary(),
		HalfDown:    key.New("hex.half-down", "half a page down", "ctrl+d", "d").WithSecondary(),
		Top:         key.New("hex.top", "start", "g", "ctrl+home").WithSecondary(),
		Bottom:      key.New("hex.bottom", "end", "G", "ctrl+end").WithSecondary(),
		SelectLeft:  key.New("hex.select-left", "select left", "shift+left", "H").WithSecondary(),
		SelectRight: key.New("hex.select-right", "select right", "shift+right", "L").WithSecondary(),
		SelectUp:    key.New("hex.select-up", "select up", "shift+up", "K").WithSecondary(),
		SelectDown:  key.New("hex.select-down", "select down", "shift+down", "J").WithSecondary(),
		Select:      key.New("hex.select", "select", "v"),
		Text:        key.New("hex.text", "text", "tab"),
		Digits:      key.New("hex.digits", "digits", "shift+tab"),
		Find:        key.New("hex.find", "find", "/"),
		Next:        key.New("hex.next", "next match", "n").WithGroup("matches"),
		Prev:        key.New("hex.prev", "previous match", "N").WithGroup("matches"),
		FindBytes:   key.New("hex.find-bytes", "bytes or text", "alt+x").WithSecondary(),
		NextRange:   key.New("hex.next-range", "next range", "]").WithGroup("ranges"),
		PrevRange:   key.New("hex.prev-range", "previous range", "[").WithGroup("ranges"),
		Copy:        key.New("hex.copy", "copy", "y"),
		CopyOffset:  key.New("hex.copy-offset", "copy offset", "Y").WithSecondary(),
		Endian:      key.New("hex.endian", "endian", "e"),
		Inspect:     key.New("hex.inspect", "inspector", "i"),
		Group:       key.New("hex.group", "group", "w"),
		Binary:      key.New("hex.binary", "binary", "b"),
		Clear:       key.New("hex.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the view's IDs.
var _ = key.Register(DefaultKeyMap())

// moving runs fn, and tells the program if that moved the cursor.
func (v *View) moving(fn func()) tea.Cmd {
	was := v.at
	fn()
	if v.at == was {
		return nil
	}
	if v.onMove != nil {
		return v.onMove(v.at)
	}
	msg := MoveMsg{ID: v.id, Offset: v.at}
	return func() tea.Msg { return msg }
}

// do returns a handler that runs fn.
func (v *View) do(b key.Binding, fn func()) key.Handler {
	return key.Do(b, func() tea.Cmd { return v.moving(fn) })
}

// move moves the cursor to an offset, or the byte nearest to it. With extend set, it selects
// what's on the way.
func (v *View) move(to int, extend bool) {
	switch {
	case extend && !v.selecting:
		v.anchor, v.selecting = v.at, true
	case !extend && !v.keep:
		v.selecting = false
	}
	v.at, v.drawn.follow = v.clamp(to), near
}

// down moves the cursor by some rows. In the first row and the last, it stays.
func (v *View) down(rows int, extend bool) {
	cols := max(v.drawn.cols, 1)
	row, last := v.at/cols, v.total(cols)-1
	v.move(max(min(row+rows, last), 0)*cols+v.at%cols, extend)
}

// page moves the cursor by some rows, and scrolls by as many.
func (v *View) page(rows int) {
	v.down(rows, false)
	v.scroll(v.drawn.top/max(v.drawn.cols, 1) + rows)
	v.drawn.follow = near
}

// scroll puts a row at the top, as far as there are more below it. It reports whether that's
// another one than before.
func (v *View) scroll(row int) bool {
	d := &v.drawn
	if d.cols == 0 {
		return false // it wasn't drawn yet
	}
	row = max(min(row, v.total(d.cols)-d.rows), 0)
	if row == d.top/d.cols {
		return false
	}
	d.top, d.follow = row*d.cols, stay
	return true
}

// handlers returns the view's bindings.
func (v *View) handlers() []key.Handler {
	km := v.keys.Get()
	shown := func() bool { return len(v.data) > 0 }
	do := func(b key.Binding, fn func()) key.Handler { return v.do(b, fn).When(shown) }
	to := func(b key.Binding, by int, extend bool) key.Handler {
		return do(b, func() { v.move(v.at+by, extend) })
	}
	down := func(b key.Binding, rows int, extend bool) key.Handler {
		return do(b, func() { v.down(rows, extend) })
	}
	page := func(b key.Binding, by func(rows int) int) key.Handler {
		return do(b, func() { v.page(by(max(v.drawn.rows, 1))) })
	}
	found := func() bool { return len(v.search.found) > 0 }
	ranged := func() bool { return shown() && len(v.ranges) > 0 }
	// in is for the keys that leave a pane. In the find bar, they go to what's next.
	in := func(p Pane) func() bool {
		return func() bool { return shown() && v.hasText() && v.Pane() == p && !v.find.typed }
	}
	hs := []key.Handler{
		to(km.Left, -1, false), to(km.Right, 1, false), down(km.Up, -1, false), down(km.Down, 1, false),
		do(km.RowStart, func() { v.move(v.at-v.at%max(v.drawn.cols, 1), false) }),
		do(km.RowEnd, func() {
			cols := max(v.drawn.cols, 1)
			v.move(v.at-v.at%cols+cols-1, false)
		}),
		page(km.PageUp, func(rows int) int { return -rows }),
		page(km.PageDown, func(rows int) int { return rows }),
		page(km.HalfUp, func(rows int) int { return -(rows + 1) / 2 }),
		page(km.HalfDown, func(rows int) int { return (rows + 1) / 2 }),
		do(km.Top, func() { v.move(0, false) }),
		do(km.Bottom, func() { v.move(len(v.data)-1, false) }),
		to(km.SelectLeft, -1, true), to(km.SelectRight, 1, true),
		down(km.SelectUp, -1, true), down(km.SelectDown, 1, true),
		do(km.Select, func() {
			if v.keep {
				v.ClearSelection()
				return
			}
			v.move(v.at, true)
			v.keep = true
		}),
		do(km.Text, func() { v.pane = Text }).When(in(Digits)),
		do(km.Digits, func() { v.pane = Digits }).When(in(Text)),
		do(km.Find, func() { v.OpenFind() }),
		v.do(km.Next, func() { v.Next() }).When(found),
		v.do(km.Prev, func() { v.Prev() }).When(found),
		do(km.NextRange, func() { v.toRange(true) }).When(ranged),
		do(km.PrevRange, func() { v.toRange(false) }).When(ranged),
		key.Do(km.Copy, v.Copy).When(shown),
		key.Do(km.CopyOffset, func() tea.Cmd {
			off := v.at
			if from, _, ok := v.Selection(); ok {
				off = from
			}
			return v.onCopy(v.address(off))
		}).When(shown),
		do(km.Endian, func() { v.big = !v.big }),
		do(km.Inspect, func() { v.inspect = !v.inspect }).When(func() bool { return shown() && v.drawn.roomy }),
		do(km.Group, func() { v.Group(v.group * 2 % (2 * perBlock)) }),
		do(km.Binary, func() { v.Format(Binary - v.format) }),
		key.Do(km.Clear, func() tea.Cmd {
			if v.selecting {
				v.ClearSelection()
			} else {
				v.EndSearch()
			}
			return nil
		}).When(func() bool { return v.selecting || v.find.shown || len(v.search.pattern) > 0 }),
	}
	return append(hs, v.extra...)
}

// hasText reports whether the characters were last drawn.
func (v *View) hasText() bool { return !v.noText && v.drawn.text >= 0 }

// Copy copies what's selected, or without a selection, the byte at the cursor: as digits if
// the cursor is among those, and otherwise as they are.
func (v *View) Copy() tea.Cmd {
	from, to, ok := v.Selection()
	if !ok {
		from, to = v.at, min(v.at+1, len(v.data))
	}
	if from == to {
		return nil
	}
	if v.Pane() == Text {
		return v.onCopy(string(v.data[from:to]))
	}
	verb := "% x"
	if v.format == Binary {
		verb = "%08b"
	}
	return v.onCopy(strings.Trim(fmt.Sprintf(verb, v.data[from:to]), "[]"))
}

// under returns the byte at a cell of what's drawn, or the one nearest to it, and its pane.
func (v *View) under(x, y int) (off int, pane Pane) {
	d := &v.drawn
	if v.ruler {
		y--
	}
	if d.text >= 0 && x >= d.text-1 {
		return v.inRow(y, x-d.text), Text
	}
	return v.inDigits(x, y), Digits
}

// inDigits returns the byte at a cell, as if all of them were in the pane with the digits.
// The space after a byte is the byte's.
func (v *View) inDigits(x, y int) int {
	d := &v.drawn
	i := 0
	for i+1 < d.cols && d.digits+d.pos(i+1) <= x {
		i++
	}
	return v.inRow(y, i)
}

// inRow returns byte i of row y of those in sight.
func (v *View) inRow(y, i int) int {
	d := &v.drawn
	row := d.top/d.cols + max(min(y, d.rows-1), 0)
	row = min(row, v.total(d.cols)-1)
	return v.clamp(row*d.cols + max(min(i, d.cols-1), 0))
}

// onDrag moves the cursor to what's pressed, and selects up to where the pointer goes.
func (v *View) onDrag(e on.Event) tea.Cmd {
	if e.Msg == nil || v.drawn.cols == 0 || len(v.data) == 0 {
		return nil
	}
	if v.focus == nil {
		v.focused = true
	}
	if press, ok := e.Msg.(tea.MouseClickMsg); ok {
		off, pane := v.under(e.X, e.Y)
		v.pane, v.keep = pane, false
		v.find.typed = false
		v.focusFind()
		return v.moving(func() { v.move(off, press.Mod.Contains(tea.ModShift)) })
	}
	if e.Screen == e.Start && !v.selecting {
		return nil // it's a click
	}
	y := e.Y
	if v.ruler {
		y--
	}
	switch row := v.drawn.top / v.drawn.cols; {
	case e.Done: // it scrolled when the pointer got there
	case y < 0:
		v.scroll(row - 1)
	case y >= v.drawn.rows:
		v.scroll(row + 1)
	}
	off := v.inDigits(e.X, y)
	if v.pane == Text {
		off = v.inRow(y, e.X-v.drawn.text)
	}
	if off == v.at {
		return nil
	}
	return v.moving(func() { v.move(off, true) })
}

// onWheel scrolls the rows.
func (v *View) onWheel(rows int) tea.Cmd {
	if v.drawn.cols == 0 || !v.scroll(v.drawn.top/v.drawn.cols+rows) {
		return on.Pass
	}
	return nil
}

// Update handles a message, and reports whether it was for the view. Give it every message.
// It takes what's pasted into the find bar. It ignores keys, which reach the view's node
// through [bloom.Root.Update].
func (v *View) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if v.find.typed && v.Focused() {
		return v.find.text.Update(msg, f)
	}
	return nil, false
}

// HandleKey handles key press k while the view has focus, and reports whether it used the
// key. f is the frame on screen. Use it only in a program that routes keys itself instead of
// with [bloom.Root.Update].
func (v *View) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !v.Focused() {
		return nil, false
	}
	if v.find.typed {
		v.find.text.Intercept(v.findHandlers()...)
		if cmd, used := v.find.text.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return key.Run(k, v.handlers()...)
}
