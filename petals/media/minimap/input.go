// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"math"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// drag is a drag of the part in sight.
type drag struct {
	on    bool
	y     int // the cell it started in
	first int // the first line in sight when it started, after any jump
	moved bool
}

// scrollable reports whether some of the text is out of sight.
func (m *Map) scrollable(f *bloom.Frame) bool {
	v, ok := m.view(f)
	return ok && seen(v).scrolls
}

// bottom is past the last row of any text. A viewport scrolled there follows its end,
// if it's meant to.
const bottom = math.MaxInt

// scrollTo scrolls the text to have row at the top, or as near as it goes. It returns
// what the program wants to do then, and reports whether that moved the text.
func (m *Map) scrollTo(v bloom.ViewportView, row int) (cmd tea.Cmd, moved bool) {
	was := topRow(v)
	v.Pos = v.AtRow(row)
	*m.pos = v.Pos
	if topRow(v) == was {
		return nil, false
	}
	if m.onScroll != nil {
		cmd = m.onScroll(v.Pos)
	}
	return cmd, true
}

// onDrag moves the part in sight along with the pointer. A press beside it goes there
// first, and one on the glyph of a mark goes to the mark.
func (m *Map) onDrag(e on.Event, f *bloom.Frame) tea.Cmd {
	v, ok := m.view(f)
	// Anything but a release that ends the drag comes after a release that was missed,
	// and can be anywhere.
	_, released := e.Msg.(tea.MouseReleaseMsg)
	if e.Msg == nil || e.Done && !released || !ok || m.buf.Len() == 0 {
		m.drag = drag{}
		return nil
	}
	st := m.styles.Get()
	s := seen(v)
	p := newPlan(m.buf.Len(), e.H, down(&st, e.W), m.linesPerDot, s)

	if _, press := e.Msg.(tea.MouseClickMsg); press {
		var cmd tea.Cmd
		if g, line := m.marked(p.cell(e.Y)); g != nil && e.X == e.W-1 {
			cmd = m.goTo(v, g, line)
		} else if s.scrolls && (e.Y < p.from || e.Y >= p.to) {
			cmd, _ = m.scrollTo(v, rowOf(v, p.middle(e.Y))-v.Rows/2)
		}
		v.Pos = *m.pos
		m.drag = drag{on: true, y: e.Y, first: seen(v).first}
		return cmd
	}
	if !m.drag.on {
		return nil
	}
	// The move is measured from where the drag started, so that coming back there
	// undoes it.
	var cmd tea.Cmd
	if by := e.Y - m.drag.y; s.lastFirst > 0 && (by != 0 || m.drag.moved) {
		m.drag.moved = true
		if first := p.moved(m.drag.first, by, s.lastFirst); first == s.lastFirst {
			cmd, _ = m.scrollTo(v, bottom) // its last line can be partly above the top
		} else {
			cmd, _ = m.scrollTo(v, rowOf(v, first))
		}
	}
	if e.Done {
		m.drag = drag{}
	}
	return cmd
}

// onWheel scrolls the text by rows. At its ends, the wheel is left to the nodes around
// the map.
func (m *Map) onWheel(rows int, f *bloom.Frame) tea.Cmd {
	if v, ok := m.view(f); rows != 0 && ok {
		if cmd, moved := m.scrollTo(v, topRow(v)+rows); moved {
			return cmd
		}
	}
	return on.Pass
}

// goTo scrolls to have line in the middle, which is marked in g.
func (m *Map) goTo(v bloom.ViewportView, g *Marks, line int) tea.Cmd {
	cmd, _ := m.scrollTo(v, rowOf(v, line)-v.Rows/2)
	m.at = line
	msg := MarkMsg{ID: m.id, Name: g.Name, Line: line}
	if m.onMark != nil {
		return tea.Batch(cmd, m.onMark(msg))
	}
	return tea.Batch(cmd, func() tea.Msg { return msg })
}

// Next goes to the next mark, and starts over after the last one. It goes on from the
// mark it was last at while that's in sight, or else from the first line in sight.
// With names, it goes only to the marks of the groups with those names. f is the
// frame on screen, from [bloom.Root.Frame].
func (m *Map) Next(f *bloom.Frame, names ...string) tea.Cmd { return m.step(f, false, names) }

// Prev is [Map.Next] for the mark before.
func (m *Map) Prev(f *bloom.Frame, names ...string) tea.Cmd { return m.step(f, true, names) }

func (m *Map) step(f *bloom.Frame, back bool, names []string) tea.Cmd {
	v, ok := m.view(f)
	if !ok {
		return nil
	}
	n := m.buf.Len()
	s := seen(v)
	// The search starts at from, and goes around the text to where it started.
	from := s.first
	if m.at >= s.first && m.at <= s.last {
		from = m.at
		if !back {
			from++
		}
	}
	var to *Marks
	best := -1
	for i := range slices.Backward(m.marks) {
		g := &m.marks[i]
		if len(names) > 0 && !slices.Contains(names, g.Name) {
			continue
		}
		var line int
		var found bool
		if back {
			if line, found = before(g.Lines, 0, from); !found {
				line, found = before(g.Lines, from, n)
			}
		} else if line, found = in(g.Lines, from, n); !found {
			line, found = in(g.Lines, 0, from)
		}
		// Compare how far they are from the start, around the text.
		if found && (to == nil || away(line, from, n, back) < away(best, from, n, back)) {
			to, best = g, line
		}
	}
	if to == nil {
		return nil
	}
	return m.goTo(v, to, best)
}

// before returns the last of lines, which are in order, that's at least from and less
// than to.
func before(lines []int, from, to int) (line int, ok bool) {
	i, _ := slices.BinarySearch(lines, to)
	if i > 0 && lines[i-1] >= from {
		return lines[i-1], true
	}
	return 0, false
}

// away returns how far line is after from in a text of n lines that starts over at its
// end, or before from if back is set.
func away(line, from, n int, back bool) int {
	if back {
		return (from - 1 - line + n) % n
	}
	return (line - from + n) % n
}

// handlers returns the map's key handlers, for while it has focus.
func (m *Map) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.keys.Get()
	scroll := func(b key.Binding, to func(v bloom.ViewportView) int) key.Handler {
		return key.Do(b, func() tea.Cmd {
			v, ok := m.view(frame())
			if !ok {
				return nil
			}
			cmd, _ := m.scrollTo(v, to(v))
			return cmd
		}).When(func() bool { return m.scrollable(frame()) })
	}
	by := func(cells int) func(bloom.ViewportView) int {
		return func(v bloom.ViewportView) int { return topRow(v) + cells*m.stride(frame()) }
	}
	mark := func(b key.Binding, back bool) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.step(frame(), back, nil) }).When(func() bool {
			return slices.ContainsFunc(m.marks, func(g Marks) bool { return len(g.Lines) > 0 })
		})
	}
	return []key.Handler{
		scroll(km.Up, by(-1)), scroll(km.Down, by(1)),
		scroll(km.PageUp, func(v bloom.ViewportView) int { return topRow(v) - v.Rows }),
		scroll(km.PageDown, func(v bloom.ViewportView) int { return topRow(v) + v.Rows }),
		scroll(km.Top, func(bloom.ViewportView) int { return 0 }),
		scroll(km.Bottom, func(bloom.ViewportView) int { return bottom }),
		mark(km.Next, false), mark(km.Prev, true),
	}
}

// stride returns how many lines a cell of the map stands for in f.
func (m *Map) stride(f *bloom.Frame) int {
	r, ok := f.Rect(m.id)
	if !ok || r.Empty() {
		return 1
	}
	st := m.styles.Get()
	p := newPlan(m.buf.Len(), r.Dy(), down(&st, r.Dx()), m.linesPerDot, sight{})
	if p.per == 0 {
		return max(p.lines/p.rows, 1)
	}
	return p.per
}

// HandleKey handles the keys of the map's [KeyMap] while it has focus, as [key.Run]
// does. It reports whether it used k, so that the owner can handle the keys it didn't
// use. It's for a program that routes keys itself rather than with
// [bloom.Root.Update]. f is the frame on screen, from [bloom.Root.Frame].
func (m *Map) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f })...)
}
