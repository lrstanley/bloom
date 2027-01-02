// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

// edit is an edit in progress.
type edit struct {
	at Ref
	in *input.Text
	// started is set if the edit was started by typing. Up and down then end it, as there's nothing in
	// the cell to go back to.
	started bool
	was     string // what was in the field at first
	preview Value  // what the formula comes to so far
	uses    []used // what it refers to
	point   *point
}

// point is a cell or a range that's picked in the grid for a formula, and where it's written there.
type point struct {
	anchor, head Ref
	from, to     int
}

// picked returns what was just picked, if the caret is still after it.
func (e *edit) picked() *point {
	if p := e.point; p != nil && p.to == e.in.Editor().Cursor().Col {
		return p
	}
	return nil
}

// Editing reports whether a cell is being edited.
func (v *View) Editing() bool { return v.edit != nil }

// Edit starts an edit of the cell with the cursor, as the [KeyMap] Edit key does. It does nothing in a
// view that's [View.ReadOnly].
func (v *View) Edit() tea.Cmd { return v.editWith(v.sheet.Text(v.at), false) }

// editWith starts an edit with a text in place of what the cell holds.
func (v *View) editWith(text string, started bool) tea.Cmd {
	if v.edit != nil || v.readOnly {
		return nil
	}
	e := &edit{at: v.at, started: started}
	km := input.DefaultTextKeyMap()
	km.Submit, km.Clear = km.Submit.WithDisabled(true), km.Clear.WithDisabled(true)
	e.in = input.NewText().SetID(v.id.Sub("edit")).KeyMap(km).
		StylesFunc(func(style.Scope) input.Styles { return v.styles.Get().Edit }).
		Marks(func(style.Scope) func(int, string) []bloom.Mark { return v.marks }).
		SetValue(text).
		OnChange(func(input.ChangeMsg) tea.Cmd { e.point = nil; v.typedIn(); return nil })
	if lk := v.lookup; lk != nil {
		e.in.Rebind(lk)
	}
	v.edit, e.was = e, e.in.Value()
	move := v.moving(func() { v.anchor, v.keep, v.drawn.follow = v.at, false, true })
	v.typedIn()
	return tea.Batch(move, e.in.Focus())
}

// typedIn reads what's typed.
func (v *View) typedIn() {
	e := v.edit
	text := e.in.Value()
	e.uses, e.preview = uses(text), Value{}
	if len(text) > 1 && text[0] == '=' {
		e.preview = v.sheet.Eval(e.at, text)
	}
}

// CancelEdit ends an edit, and leaves the cell as it was.
func (v *View) CancelEdit() *View { v.edit = nil; return v }

// CommitEdit ends an edit, and puts what was typed into the cell. A formula gets the closing brackets
// that it lacks at its end.
func (v *View) CommitEdit() tea.Cmd {
	e := v.edit
	if e == nil {
		return nil
	}
	v.edit = nil
	text := e.in.Value()
	if !e.started && text == e.was {
		return nil // the field has no line breaks, which the cell may have
	}
	return v.apply([]change{{at: e.at, to: closed(text)}})
}

// editHandlers returns the keys of an edit, which go before those of its input. They stay on the last
// frame after the edit ends, where a help bar still asks whether they apply.
func (v *View) editHandlers() []key.Handler {
	e := v.edit
	km := v.keys.Get()
	going := func() bool { return v.edit == e }
	done := func(b key.Binding, cols, rows int) key.Handler {
		return key.Do(b, func() tea.Cmd {
			cmd := v.CommitEdit()
			return tea.Batch(cmd, v.moving(func() { v.move(e.at.add(cols, rows), false) }))
		}).When(going)
	}
	// The arrows pick a cell for the formula where there can be one. They go on to
	// move the caret otherwise, as the view's own letters go on to be typed. Left and right always do so
	// at first in an edit of what was there.
	arrow := func(b key.Binding, cols, rows int, extend bool) key.Handler {
		b = without(b, key.TypesText).WithHidden()
		return key.Do(b, func() tea.Cmd {
			p := e.picked()
			if p == nil {
				p = &point{anchor: e.at, head: e.at}
			}
			to := v.clamp(p.head.add(cols, rows))
			if extend {
				v.pointTo(p.anchor, to)
			} else {
				v.pointTo(to, to)
			}
			return nil
		}).When(func() bool {
			return going() && e.in.Editor().AtEnd() && v.canPoint() && (cols == 0 || e.started || e.picked() != nil)
		})
	}
	leave := func(b key.Binding, rows int) key.Handler {
		return done(without(b, key.TypesText).WithHidden(), 0, rows).When(func() bool { return going() && e.started })
	}
	return []key.Handler{
		done(km.Commit, 0, 1), done(km.CommitUp, 0, -1), done(km.CommitRight, 1, 0), done(km.CommitLeft, -1, 0),
		key.Do(km.Cancel, func() tea.Cmd { v.CancelEdit(); return nil }).When(going),
		arrow(km.Left, -1, 0, false), arrow(km.Right, 1, 0, false),
		arrow(km.Up, 0, -1, false), arrow(km.Down, 0, 1, false),
		arrow(km.SelectLeft, -1, 0, true), arrow(km.SelectRight, 1, 0, true),
		arrow(km.SelectUp, 0, -1, true), arrow(km.SelectDown, 0, 1, true),
		leave(km.Up, -1), leave(km.Down, 1),
	}
}

// canPoint reports whether a cell of the grid can go into the formula at the caret: it's after an
// operator, for example, or after another cell that was just picked.
func (v *View) canPoint() bool {
	e := v.edit
	text, at := e.in.Value(), e.in.Editor().Cursor().Col
	if e.picked() != nil {
		return true
	}
	if text == "" || text[0] != '=' || at == 0 {
		return false
	}
	for _, t := range tokens(text) {
		if t.to <= at {
			continue
		}
		if t.from < at || t.kind != tokClose && t.kind != tokComma && (t.kind != tokOp || t.text == ":") {
			return false // it's in the middle of something, or before a value
		}
		break
	}
	before := tokens(text[:at])
	if len(before) == 0 {
		return true
	}
	last := before[len(before)-1]
	return last.kind == tokOpen || last.kind == tokComma || last.kind == tokOp && last.text != "%"
}

// pointTo writes a range into the formula, in place of the one that was just picked.
func (v *View) pointTo(anchor, head Ref) {
	e := v.edit
	ed := e.in.Editor()
	from := ed.Cursor().Col
	to := from
	if p := e.picked(); p != nil {
		from = p.from
	}
	name := span(anchor, head).String()
	ed.Replace(bloom.Pos{Col: from}, bloom.Pos{Col: to}, name)
	ed.SetCursor(bloom.Pos{Col: from + len(name)}, false)
	e.point = &point{anchor: anchor, head: head, from: from, to: from + len(name)}
	v.drawn.follow = true
	v.typedIn()
}

// marks colors what the formula refers to, as the cells in the grid are.
func (v *View) marks(int, string) []bloom.Mark {
	st := v.styles.Get()
	if v.edit == nil || len(st.Refs) == 0 {
		return nil
	}
	out := make([]bloom.Mark, len(v.edit.uses))
	for i, u := range v.edit.uses {
		out[i] = bloom.Mark{Start: u.from, End: u.to, Style: st.Refs[i%len(st.Refs)].Text}
	}
	return out
}
