// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"image"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/lexed"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys that a [View] handles while it has focus.
type KeyMap struct {
	// Up, Down, Left and Right scroll by a row or some columns, and the others by a
	// screen, half of one, or to the ends.
	Up, Down, Left, Right                           key.Binding
	PageUp, PageDown, HalfUp, HalfDown, Top, Bottom key.Binding
	// Find opens the find bar.
	Find key.Binding
	// Next and Prev go to the next match of the search and the one before, and
	// NextProblem and PrevProblem to the diagnostics.
	Next, Prev, NextProblem, PrevProblem key.Binding
	// Copy copies what's selected, or without a selection, all of the text. CopyAll
	// always copies all of it.
	Copy, CopyAll key.Binding
	// Clear ends the search and the selection.
	Clear key.Binding
	// Wrap switches between wrapping the lines and scrolling them sideways, and
	// Whitespace shows spaces, tabs and line ends.
	Wrap, Whitespace key.Binding
	// FoldAll folds all blocks away, and UnfoldAll opens them. They need [View.Folding].
	FoldAll, UnfoldAll key.Binding
}

// DefaultKeyMap returns the default keys, which are those of a pager.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:          key.New("code.up", "up", "up", "k").WithHelp("↑").WithGroup("scroll"),
		Down:        key.New("code.down", "down", "down", "j").WithHelp("↓").WithGroup("scroll"),
		Left:        key.New("code.left", "left", "left", "h").WithSecondary(),
		Right:       key.New("code.right", "right", "right", "l").WithSecondary(),
		PageUp:      key.New("code.page-up", "page up", "pgup", "b").WithSecondary(),
		PageDown:    key.New("code.page-down", "page down", "pgdown", "f", "space").WithSecondary(),
		HalfUp:      key.New("code.half-up", "half a page up", "ctrl+u", "u").WithSecondary(),
		HalfDown:    key.New("code.half-down", "half a page down", "ctrl+d", "d").WithSecondary(),
		Top:         key.New("code.top", "start", "home", "g").WithSecondary(),
		Bottom:      key.New("code.bottom", "end", "end", "G").WithSecondary(),
		Find:        key.New("code.find", "find", "/", "ctrl+f"),
		Next:        key.New("code.next", "next match", "n").WithGroup("matches"),
		Prev:        key.New("code.prev", "previous match", "N").WithGroup("matches"),
		NextProblem: key.New("code.next-problem", "next problem", "]").WithGroup("problems"),
		PrevProblem: key.New("code.prev-problem", "previous problem", "[").WithGroup("problems"),
		Copy:        key.New("code.copy", "copy", "y"),
		CopyAll:     key.New("code.copy-all", "copy all", "Y").WithSecondary(),
		Clear:       key.New("code.clear", "clear", "esc").WithSecondary(),
		Wrap:        key.New("code.wrap", "wrap", "w"),
		Whitespace:  key.New("code.whitespace", "whitespace", "s").WithSecondary(),
		FoldAll:     key.New("code.fold-all", "fold all", "-").WithGroup("folds"),
		UnfoldAll:   key.New("code.unfold-all", "unfold all", "+", "=").WithHelp("+").WithGroup("folds"),
	}
}

// Registered so that a [key.Map] knows the view's IDs.
var _ = key.Register(DefaultKeyMap())

// sideways is how many columns the left and right keys scroll.
const sideways = 4

// handlers returns the view's bindings. frame returns the frame on screen.
func (v *View) handlers(frame func() *bloom.Frame) []key.Handler {
	if v.driver != nil {
		return append(v.driver(frame), v.extra...)
	}
	km := v.keys.Get()
	scroll := func(b key.Binding, to func(vp *bloom.ViewportView) bloom.ViewportPos) key.Handler {
		return key.Do(b, func() tea.Cmd {
			if vp, ok := v.Viewport(frame()); ok {
				v.pos = to(&vp)
			}
			return nil
		})
	}
	flat := func() bool { return !v.wrap }
	found := func() bool { return len(v.search.found) > 0 }
	problems := func() bool { return len(v.problems) > 0 }
	hs := []key.Handler{
		scroll(km.Up, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.Up(1) }),
		scroll(km.Down, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.Down(1) }),
		scroll(km.Left, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.Left(sideways) }).When(flat),
		scroll(km.Right, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.Right(sideways) }).When(flat),
		scroll(km.PageUp, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.PageUp() }),
		scroll(km.PageDown, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.PageDown() }),
		scroll(km.HalfUp, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.HalfPageUp() }),
		scroll(km.HalfDown, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.HalfPageDown() }),
		scroll(km.Top, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.Top() }),
		scroll(km.Bottom, func(vp *bloom.ViewportView) bloom.ViewportPos { return vp.Bottom() }),
		key.Do(km.Find, func() tea.Cmd { v.OpenFind(); return nil }),
		key.Do(km.Next, func() tea.Cmd { return v.toMatch(true) }).When(found),
		key.Do(km.Prev, func() tea.Cmd { return v.toMatch(false) }).When(found),
		key.Do(km.NextProblem, func() tea.Cmd { v.toProblem(true, frame()); return nil }).When(problems),
		key.Do(km.PrevProblem, func() tea.Cmd { v.toProblem(false, frame()); return nil }).When(problems),
		key.Do(km.Copy, v.Copy),
		key.Do(km.CopyAll, func() tea.Cmd { return v.onCopy(v.Text()) }),
		key.Do(km.Wrap, func() tea.Cmd { v.Wrap(!v.wrap); return nil }),
		key.Do(km.Whitespace, func() tea.Cmd { v.ToggleWhitespace(); return nil }),
		key.Do(km.FoldAll, func() tea.Cmd { v.FoldAll(); return nil }).When(v.Folds),
		key.Do(km.UnfoldAll, func() tea.Cmd { v.UnfoldAll(); return nil }).When(v.Folds),
		key.Do(km.Clear, func() tea.Cmd {
			v.CloseFind()
			*v.sel = v.sel.Collapse()
			return nil
		}).When(func() bool { return v.search.re != nil || !v.sel.Empty() }),
	}
	return append(hs, v.extra...)
}

// here returns where to look for the next match from: the one that was gone to last,
// or the top of what's in sight.
func (v *View) here(next bool) bloom.Pos {
	if m, ok := v.Match(); ok {
		if next {
			return bloom.Pos{Line: m.Line, Col: m.End}
		}
		return bloom.Pos{Line: m.Line, Col: m.Start}
	}
	if v.caret {
		if next {
			return v.sel.To()
		}
		return v.sel.From()
	}
	return bloom.Pos{Line: v.pos.Line}
}

// NextProblem returns the first diagnostic that starts after p, or before it with
// next unset, around the ends of the text, and whether there is one.
func (v *View) NextProblem(p bloom.Pos, next bool) (Diagnostic, bool) {
	v.sync()
	n := len(v.problems)
	if n == 0 {
		return Diagnostic{}, false
	}
	i := 0
	for i < n && (v.problems[i].From.Before(p) || next && v.problems[i].From == p) {
		i++
	}
	if !next {
		i += n - 1
	}
	return v.problems[i%n], true
}

// toProblem selects the next diagnostic, or the one before, and scrolls to it.
func (v *View) toProblem(next bool, f *bloom.Frame) {
	if d, ok := v.NextProblem(v.sel.From(), next); ok {
		v.Select(bloom.Range{Anchor: d.From, Head: d.From})
		v.Reveal(d.From.Line, f)
	}
}

// lineAt returns the line under the pointer.
func (v *View) lineAt(e on.Event) (int, bool) {
	row := e.Y
	if row < 0 || v.drawn.view == nil {
		return 0, false
	}
	vp, ok := v.Viewport(v.drawn.view())
	if !ok || vp.Row+row >= vp.TotalRows {
		return 0, false
	}
	return vp.PosAt(image.Pt(0, row)).Line, true
}

// pointed tells the program what's under the pointer.
func (v *View) pointed(e on.Event) tea.Cmd {
	m, ok := e.Msg.(tea.MouseMotionMsg)
	if !ok || v.drawn.view == nil {
		return on.Pass
	}
	vp, ok := v.Viewport(v.drawn.view())
	if !ok {
		return on.Pass
	}
	cell := image.Pt(e.X, e.Y)
	p := vp.PosAt(cell)
	at, _ := vp.CellOf(p)
	// Past the text, the nearest position is another cell's. The second cell of a wide
	// character is still over it.
	over := m.Button == tea.MouseNone && at.Y == cell.Y && at.X <= cell.X && p.Col < len(v.buf.Text(p.Line))
	return v.onPoint(p, over)
}

// SelectLines selects the lines from from to to, in either order, counted from 0.
func (v *View) SelectLines(from, to int) *View {
	from, to = min(from, to), max(from, to)
	head := bloom.Pos{Line: to + 1}
	return v.Select(bloom.Range{Anchor: bloom.Pos{Line: from}, Head: head})
}

// selectLines selects the lines, and tells the program about it.
func (v *View) selectLines(from, to int) tea.Cmd {
	v.SelectLines(from, to)
	if v.focus == nil {
		v.focused = true
	}
	msg := LinesMsg{ID: v.id, From: min(from, to), To: max(from, to)}
	var cmd tea.Cmd
	if v.onCaret != nil {
		cmd = v.onCaret(*v.sel)
	}
	if v.onLines != nil {
		return tea.Batch(cmd, v.onLines(msg))
	}
	return tea.Batch(cmd, func() tea.Msg { return msg })
}

// textIn returns the text from from to to, with the line endings of the file.
func (v *View) textIn(from, to bloom.Pos) string {
	s := v.buf.TextIn(from, to)
	if v.crlf {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

// Copy copies what's selected, or without a selection, all of the text.
func (v *View) Copy() tea.Cmd {
	if v.sel.Empty() {
		return v.onCopy(v.Text())
	}
	return v.onCopy(v.textIn(v.sel.From(), v.sel.To()))
}

// Init returns the command that starts a [syntax.Whole] highlighter. Return it from
// the model's Init. It's nil without one.
func (v *View) Init() tea.Cmd { return v.colors.Read() }

// Update handles a message, and reports whether it was for the view. Give it every
// message. It takes what a [syntax.Whole] highlighter found, and starts it again once
// the text has changed. It ignores keys, which reach the view's node through
// [bloom.Root.Update].
func (v *View) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	v.sync()
	if v.find.typed && v.Focused() {
		in := v.find.text
		if v.find.inWith {
			in = v.find.with
		}
		if cmd, used := in.Update(msg, f); used { // a paste
			return tea.Batch(cmd, v.colors.Read()), true
		}
	}
	if m, ok := msg.(flashMsg); ok && m.id == v.id {
		if m.n == v.flashes {
			v.flash = nil
		}
		return nil, true
	}
	if m, ok := msg.(lexed.Msg); ok && v.colors.Took(m) {
		return v.colors.Read(), true
	}
	return v.colors.Read(), false
}

// HandleKey handles key press k while the view has focus, and reports whether it
// used the key. f is the frame on screen. Use it only in a program that routes keys
// itself instead of with [bloom.Root.Update].
func (v *View) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !v.Focused() {
		return nil, false
	}
	if v.find.typed {
		in := v.find.text
		if v.find.inWith {
			in = v.find.with
		}
		hs := v.findHandlers()
		v.find.text.Intercept(hs...)
		v.find.with.Intercept(hs...)
		if cmd, used := in.HandleKey(k, f); used {
			return cmd, true
		}
	}
	return key.Run(k, v.handlers(func() *bloom.Frame { return f })...)
}
