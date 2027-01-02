// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// moving runs fn, and tells the program if that moved the cursor or selected something else.
func (v *View) moving(fn func()) tea.Cmd {
	at, anchor := v.at, v.anchor
	fn()
	if v.at == at && v.anchor == anchor {
		return nil
	}
	msg := MoveMsg{ID: v.id, At: v.at, Selection: v.Selection()}
	if v.onMove != nil {
		return v.onMove(msg)
	}
	return func() tea.Msg { return msg }
}

// move moves the cursor to a cell, or the one nearest to it. With extend set, it selects what's on
// the way.
func (v *View) move(to Ref, extend bool) {
	v.at, v.drawn.follow = v.clamp(to), true
	if !extend && !v.keep {
		v.anchor = v.at
	}
}

// jump returns where the cells that hold something end in a direction, or where they start again if the
// next one holds nothing. Past the last of them, it's the edge of the grid.
func (v *View) jump(cols, rows int) Ref {
	held := func(at Ref) bool { return v.sheet.cell(at) != nil }
	at := v.at
	next := v.clamp(at.add(cols, rows))
	if held(at) && held(next) {
		for next != at && held(next) {
			at, next = next, v.clamp(next.add(cols, rows))
		}
		return at
	}
	for next != at && !held(next) {
		at, next = next, v.clamp(next.add(cols, rows))
	}
	return next
}

// handlers returns the view's bindings. While a cell is edited, its input has others.
func (v *View) handlers() []key.Handler {
	if v.edit != nil {
		return nil
	}
	km := v.km()
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { return v.moving(fn) })
	}
	by := func(b key.Binding, cols, rows int, extend bool) key.Handler {
		return do(b, func() { v.move(v.at.add(cols, rows), extend) })
	}
	jump := func(b key.Binding, cols, rows int) key.Handler {
		return do(b, func() { v.move(v.jump(cols, rows), false) })
	}
	page := func(b key.Binding, dir int) key.Handler {
		return do(b, func() {
			rows := dir * max(v.drawn.rows, 1)
			v.move(v.at.add(0, rows), false)
			v.drawn.top += rows // so that the cursor stays where it is on the screen
		})
	}
	writable := func() bool { return !v.readOnly }
	change := func(b key.Binding, fn func() tea.Cmd) key.Handler { return key.Do(b, fn).When(writable) }
	restructure := func(b key.Binding, cols bool, fn func() tea.Cmd) key.Handler {
		return key.Do(b, fn).When(func() bool { return !v.readOnly && v.restructures(cols) })
	}
	cp := km.Copy
	if v.anchor == v.at {
		cp = without(cp, func(k string) bool { return k == "ctrl+c" })
	}
	hs := []key.Handler{
		by(km.Left, -1, 0, false), by(km.Right, 1, 0, false), by(km.Up, 0, -1, false), by(km.Down, 0, 1, false),
		jump(km.JumpLeft, -1, 0), jump(km.JumpRight, 1, 0), jump(km.JumpUp, 0, -1), jump(km.JumpDown, 0, 1),
		do(km.RowStart, func() { v.move(Ref{0, v.at.Row}, false) }),
		do(km.RowEnd, func() { v.move(Ref{v.extent().To.Col, v.at.Row}, false) }),
		page(km.PageUp, -1), page(km.PageDown, 1),
		do(km.Top, func() { v.move(Ref{}, false) }),
		do(km.Bottom, func() { v.move(v.extent().To, false) }),
		by(km.SelectLeft, -1, 0, true), by(km.SelectRight, 1, 0, true), by(km.SelectUp, 0, -1, true), by(km.SelectDown, 0, 1, true),
		do(km.Select, func() {
			if v.keep = !v.keep; !v.keep {
				v.anchor = v.at
			}
		}),
		do(km.SelectColumn, func() { r := v.Selection(); v.selectColumns(r.From.Col, r.To.Col) }),
		do(km.SelectRow, func() { r := v.Selection(); v.selectRows(r.From.Row, r.To.Row) }),
		do(km.SelectAll, func() { v.anchor, v.at, v.drawn.follow = v.extent().To, Ref{}, false }),
		change(km.Edit, v.Edit), change(km.Clear, v.Clear),
		change(km.FillDown, v.FillDown), change(km.FillRight, v.FillRight),
		restructure(km.InsertRows, false, v.InsertRows), restructure(km.InsertColumns, true, v.InsertColumns),
		restructure(km.DeleteRows, false, v.DeleteRows), restructure(km.DeleteColumns, true, v.DeleteColumns),
		key.Do(cp, v.Copy), change(km.Cut, v.Cut), change(km.Paste, v.Paste),
		key.Do(km.Undo, v.Undo).When(func() bool { return !v.readOnly && v.CanUndo() }),
		key.Do(km.Redo, v.Redo).When(func() bool { return !v.readOnly && v.CanRedo() }),
		do(km.Narrow, func() { v.Width(v.at.Col, max(v.widthOf(v.at.Col)-1, 1)) }),
		do(km.Widen, func() { v.Width(v.at.Col, v.widthOf(v.at.Col)+1) }),
		do(km.Fit, func() { v.Width(v.at.Col, 0) }).When(func() bool { return v.widths[v.at.Col] > 0 }),
		do(km.Deselect, func() { v.anchor, v.keep = v.at, false }).When(func() bool { return v.keep || v.anchor != v.at }),
	}
	if v.typing() {
		hs = append(hs, key.Captures(key.CaptureText), key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if !key.IsText(k) {
				return nil, false
			}
			return v.editWith(k.Text, true), true
		}))
	}
	return append(hs, v.extra...)
}

// selectColumns selects whole columns. The cursor goes to the top of the last, but what's in sight
// stays.
func (v *View) selectColumns(from, to int) {
	_, rows := v.size()
	v.anchor, v.at, v.keep = Ref{from, rows - 1}, Ref{to, 0}, false
	v.drawn.follow = false
}

// selectRows selects whole rows.
func (v *View) selectRows(from, to int) {
	cols, _ := v.size()
	v.anchor, v.at, v.keep = Ref{cols - 1, from}, Ref{0, to}, false
	v.drawn.follow = false
}

// part is a part of the grid that can be pressed.
type part uint8

const (
	nowhere part = iota
	onCell
	onColumn // the letter of a column
	onEdge   // the right edge of one
	onRow    // the number of a row
	onCorner
)

// press is what a button went down on.
type press struct {
	part  part
	at    Ref
	width int // of the column whose edge is dragged
	set   bool
	moved bool
	held  bool // the button is still down
}

// under returns what's at a cell of the screen, relative to the grid. In the space past the last
// column or row, it's that one.
func (v *View) under(x, y int) (part, Ref) {
	d := &v.drawn
	if len(d.across) == 0 {
		return nowhere, Ref{}
	}
	at := Ref{d.colAt(x), d.rowAt(y - d.head)}
	switch {
	case x < d.gutter && y < d.head:
		return onCorner, at
	case x < d.gutter:
		return onRow, at
	case y >= d.head:
		return onCell, at
	}
	for i := range d.across {
		if c := &d.across[i]; x >= c.x+c.w-1 && x < c.x+c.w+c.sep {
			return onEdge, Ref{c.col, at.Row}
		}
	}
	return onColumn, at
}

// onDrag moves the cursor to what's pressed, and selects up to where the pointer goes.
func (v *View) onDrag(e on.Event) tea.Cmd {
	p := &v.press
	if e.Canceled {
		if p.part == onEdge && p.moved {
			v.Width(p.at.Col, 0)
			if p.set {
				v.Width(p.at.Col, p.width)
			}
		}
		*p = press{}
		return nil
	}
	if down, ok := e.Msg.(tea.MouseClickMsg); ok {
		return tea.Batch(v.pressed(), v.onPress(e, down.Mod.Contains(tea.ModShift)))
	}
	p.held = !e.Done
	if e.Screen == e.Start && !p.moved {
		return nil // it's a click
	}
	p.moved = true
	if p.part == onEdge {
		v.Width(p.at.Col, max(p.width+e.Screen.X-e.Start.X, 1))
		return nil
	}
	if !e.Done { // it scrolled when the pointer got there
		v.scrollTo(e.X, e.Y, p.part)
	}
	to := Ref{v.drawn.colAt(e.X), v.drawn.rowAt(e.Y - v.drawn.head)}
	switch p.part {
	case onCell:
		if v.edit != nil {
			if p := v.edit.picked(); p != nil {
				v.pointTo(p.anchor, to)
			}
			return nil
		}
		return v.moving(func() { v.move(to, true) })
	case onColumn:
		return v.moving(func() { v.selectColumns(p.at.Col, to.Col) })
	case onRow:
		return v.moving(func() { v.selectRows(p.at.Row, to.Row) })
	case nowhere, onEdge, onCorner:
	}
	return nil
}

// pressed focuses the view, unless the program's focus does that.
func (v *View) pressed() tea.Cmd {
	if v.focus != nil || v.focused {
		return nil
	}
	return v.Focus()
}

// onPress handles the button going down.
func (v *View) onPress(e on.Event, extend bool) tea.Cmd {
	p := &v.press
	what, at := v.under(e.X, e.Y)
	*p = press{part: what, at: at, held: true}
	if what == onEdge {
		p.width, p.set = v.widthOf(at.Col), v.widths[at.Col] > 0
		return nil
	}
	if v.edit != nil {
		if what == onCell && v.canPoint() {
			v.pointTo(at, at)
			return nil
		}
		cmd := v.CommitEdit()
		return tea.Batch(cmd, v.onPress(e, extend))
	}
	return v.moving(func() {
		switch what {
		case onCell:
			v.keep = false
			v.move(at, extend)
		case onColumn:
			if extend {
				p.at.Col = v.anchor.Col
			}
			v.selectColumns(p.at.Col, at.Col)
		case onRow:
			if extend {
				p.at.Row = v.anchor.Row
			}
			v.selectRows(p.at.Row, at.Row)
		case onCorner:
			cols, rows := v.size()
			v.anchor, v.at, v.keep = Ref{cols - 1, rows - 1}, Ref{}, false
			v.drawn.follow = false
		case nowhere, onEdge:
		}
	})
}

// onDoubleClick edits the cell, or fits the column whose edge it's on.
func (v *View) onDoubleClick() tea.Cmd {
	switch v.press.part {
	case onEdge:
		v.Width(v.press.at.Col, 0)
	case onCell:
		return v.Edit()
	case nowhere, onColumn, onRow, onCorner:
	}
	return nil
}

// scrollTo scrolls by a cell if the pointer was dragged past the edge.
func (v *View) scrollTo(x, y int, p part) {
	d := &v.drawn
	cols, rows := 0, 0
	if p != onRow {
		if x < d.gutter {
			cols = -1
		} else if x >= d.w {
			cols = 1
		}
	}
	if p != onColumn {
		if y < d.head {
			rows = -1
		} else if y >= d.head+d.frozen.Row+d.rows {
			rows = 1
		}
	}
	v.scroll(cols, rows)
}

// scroll scrolls by some columns and rows, as far as there are more. It reports whether it did.
func (v *View) scroll(cols, rows int) bool {
	d := &v.drawn
	if len(d.across) == 0 {
		return false // it wasn't drawn yet
	}
	left, top := d.left, d.top
	d.left = max(min(d.left+cols, d.maxLeft), d.frozen.Col)
	d.top = max(min(d.top+rows, d.maxTop), d.frozen.Row)
	if left == d.left && top == d.top {
		return false
	}
	d.follow = false
	v.place() // for what's under the pointer before the next frame
	return true
}

// onWheel scrolls the cells. With shift, the wheel scrolls sideways.
func (v *View) onWheel(step int) func(e on.Event, dx, dy int) tea.Cmd {
	return func(e on.Event, dx, dy int) tea.Cmd {
		if e.Msg != nil && e.Msg.Mouse().Mod.Contains(tea.ModShift) {
			dx, dy = dx+dy, 0
		}
		if !v.scroll(dx, dy*step) {
			return on.Pass
		}
		return nil
	}
}

func (v *View) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside {
		v.hover.on, v.hover.x, v.hover.y = true, e.X, e.Y
	}
	return on.Pass
}

func (v *View) onHover(over bool) tea.Cmd {
	v.hover.on = v.hover.on && over
	return nil
}

// Update handles a message, and reports whether it was for the view. Give it every message. It takes
// what's pasted. It ignores keys, which reach the view's node through [bloom.Root.Update].
func (v *View) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if late, ok := msg.(pasteMsg); ok {
		return v.pasteLate(late)
	}
	if !v.Focused() {
		return nil, false
	}
	if v.edit != nil {
		return v.edit.in.Update(msg, f)
	}
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if v.readOnly {
			return nil, false
		}
		return v.PasteText(msg.Content), true
	case tea.ClipboardMsg:
		if v.clip.waiting == 0 || msg.Content == "" {
			return nil, false // the wait ends with what was copied here
		}
		return v.PasteText(msg.Content), true
	}
	return nil, false
}

// HandleKey handles key press k while the view has focus, and reports whether it used the key. f is the
// frame on screen. Use it only in a program that routes keys itself instead of with
// [bloom.Root.Update].
func (v *View) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !v.Focused() {
		return nil, false
	}
	if v.edit != nil {
		v.edit.in.Intercept(v.editHandlers()...)
		return v.edit.in.HandleKey(k, f)
	}
	return key.Run(k, v.handlers()...)
}
