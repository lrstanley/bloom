// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"image"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
)

const (
	// startWidth is how wide a sheet on the left or the right starts.
	startWidth = 44
	// leastWidth and leastHeight are the smallest sizes the user can make a sheet.
	leastWidth, leastHeight = 16, 3
	// pageWidth and pageHeight are how much of the page shows beside a sheet, where
	// there's room.
	pageWidth, pageHeight = 4, 2
	// peekWidth and peekHeight are how much smaller a sheet starts than the one below it.
	peekWidth, peekHeight = 4, 2
)

// ResizeMsg says that the size of a [Sheet] changed, for example to remember it until the
// program runs again. The sheet sends it when [Sheet.OnResize] isn't set.
type ResizeMsg struct {
	// ID is the ID of the [Sheet].
	ID bloom.ID
	// Size is how many cells wide the sheet is, or how tall at the top or the bottom. It's 0
	// once the sheet is back at the size it started with. Pass it to [Sheet.SetSize].
	Size int
	// Done is false while the edge is being dragged. When the drag ends, one more message
	// has Done set, as every other change has. Wait for it before doing something slow,
	// such as writing a file. A drag that's canceled, such as with esc, ends with the
	// size from before it.
	Done bool
}

// pull is a drag of the edge.
type pull struct {
	on, sent bool
	was      int // the size before it began
	size     int // where the pointer is, which can be less than the smallest size
}

// Start sets how many cells wide the sheet is, or how tall at the top or the bottom, until
// something changes that. [Sheet.Reset] goes back to it. With 0, it's as large as its
// content needs, so give a long list or log a size.
//
// The default is 44 on the left and the right, and 0 at the top and the bottom. With
// [Sheet.Over], it's a little less than the sheet below, if that's at the same edge.
func (s *Sheet) Start(cells int) *Sheet { s.start, s.started = max(cells, 0), true; return s }

// Limits sets the fewest and the most cells that the sheet can have, including its edge.
// Dragged to less than half the fewest, it closes. The default is 16 on the left and the
// right, 3 at the top and the bottom, and 0 for no most.
func (s *Sheet) Limits(least, most int) *Sheet {
	s.least, s.most = max(least, 1), max(most, 0)
	return s
}

// Resizable sets whether the user can resize the sheet. It's on by default.
func (s *Sheet) Resizable(on bool) *Sheet { s.fixed = !on; return s }

// OnResize sets fn to run when the size changes. Without it, the sheet sends a
// [ResizeMsg].
func (s *Sheet) OnResize(fn func(ResizeMsg) tea.Cmd) *Sheet { s.onResize = fn; return s }

// Size returns how many cells wide the sheet is, or how tall at the top or the bottom, as
// it was chosen. It's 0 while that's the size of [Sheet.Start]. What's drawn can be
// smaller, where there's no room.
func (s *Sheet) Size() int { return s.at }

// SetSize sets the size at once, such as to what it was when the program last ran. With 0,
// that's the size of [Sheet.Start]. It doesn't run [Sheet.OnResize].
func (s *Sheet) SetSize(cells int) *Sheet {
	cells = max(cells, 0)
	// A program can set what it was just sent, which mustn't stop the sheet on its way there.
	if cells != s.at {
		s.glide.Stop()
	}
	s.at = cells
	return s
}

// Resize makes the sheet cells wide, or tall at the top or the bottom, within its
// [Sheet.Limits], and runs [Sheet.OnResize].
func (s *Sheet) Resize(cells int) tea.Cmd { return s.glideTo(s.limit(cells)) }

// Reset goes back to the size of [Sheet.Start], and runs [Sheet.OnResize].
func (s *Sheet) Reset() tea.Cmd { return s.glideTo(0) }

func (s *Sheet) glideTo(at int) tea.Cmd {
	if at == s.at {
		return nil
	}
	from, _, _ := s.shown()
	s.at = at
	return tea.Batch(s.glideFrom(from), s.resized(true))
}

// glideFrom has the edge go from where a sheet of from cells has it to where it belongs.
func (s *Sheet) glideFrom(from int) tea.Cmd {
	tr := s.styles.Get().Edge.Glide
	if from <= 0 || !tr.Move {
		s.glide.Stop()
		return nil
	}
	return s.glide.Start(float64(from), tr, s.now())
}

func (s *Sheet) resized(done bool) tea.Cmd {
	msg := ResizeMsg{ID: s.id, Size: s.at, Done: done}
	if s.onResize != nil {
		return s.onResize(msg)
	}
	return func() tea.Msg { return msg }
}

// stacked reports whether the sheet is at the top or the bottom, so that its size is a
// height.
func (s *Sheet) stacked() bool { return s.side == bloom.Top || s.side == bloom.Bottom }

// along returns whichever of w and h the sheet's size is.
func (s *Sheet) along(w, h int) int {
	if s.stacked() {
		return h
	}
	return w
}

// fewest returns the smallest size of [Sheet.Limits].
func (s *Sheet) fewest() int {
	if s.least > 0 {
		return s.least
	}
	return s.along(leastWidth, leastHeight)
}

// limit limits n cells to what [Sheet.Limits] allows.
func (s *Sheet) limit(n int) int {
	if s.most > 0 {
		n = min(n, s.most)
	}
	return max(n, s.fewest())
}

// room returns the most of total cells that the sheet can have. Some of the page shows,
// unless the smallest sheet needs all of them.
func (s *Sheet) room(total int) int {
	return max(total-s.along(pageWidth, pageHeight), min(s.fewest(), total), 1)
}

// target returns how many of total cells the sheet has at rest.
func (s *Sheet) target(total int) int {
	n := s.chosen(total)
	if n == 0 {
		n = s.natural
	}
	return min(s.limit(n), s.room(total))
}

// chosen returns the size the sheet was given, before its limits, or 0 for what its content
// needs.
func (s *Sheet) chosen(total int) int {
	switch {
	case s.at > 0:
		return s.at
	case s.started:
		return s.start
	case s.below != nil && s.below.open && s.below.side == s.side:
		return max(s.below.target(total)-s.along(peekWidth, peekHeight), 1)
	case s.stacked():
		return 0
	}
	return startWidth
}

// drawnSize returns how many of total cells the sheet is drawn with. Fewer than it can have
// puts some of it out of sight.
func (s *Sheet) drawnSize(total int) int {
	if s.pull.on {
		return s.pull.size
	}
	to, now := s.target(total), s.now()
	if !s.glide.Moving(now) {
		return to
	}
	at := s.glide.At(float64(to), s.drawn.Edge.Glide, now)
	return max(int(math.Round(at)), 1)
}

// area returns the ID of the node around the page and the sheet.
func (s *Sheet) area() bloom.ID { return s.id.Sub("area") }

// shown returns how many cells of the sheet are on screen, and how many it shares with the
// page. It reports false if it isn't on screen.
func (s *Sheet) shown() (n, total int, ok bool) {
	if s.frame == nil {
		return 0, 0, false
	}
	f := s.frame()
	area, drawn := f.Rect(s.area())
	r, open := f.Rect(s.id)
	if !drawn || !open {
		return 0, 0, false
	}
	area = area.Inset(s.drawn.Margin)
	switch s.side { //nolint:exhaustive // It's never a corner.
	case bloom.Left:
		n = r.Max.X - area.Min.X
	case bloom.Top:
		n = r.Max.Y - area.Min.Y
	case bloom.Bottom:
		n = area.Max.Y - r.Min.Y
	default:
		n = area.Max.X - r.Min.X
	}
	return n, s.along(area.Dx(), area.Dy()), true
}

// place returns where a sheet that's drawn with n cells goes in space. One with fewer than
// it can have is as large as that, with the rest past the edge of the screen.
func (s *Sheet) place(space image.Point, n int) image.Rectangle {
	total := s.along(space.X, space.Y)
	size := max(n, min(s.fewest(), total))
	r := image.Rectangle{Max: space}
	switch s.side { //nolint:exhaustive // It's never a corner.
	case bloom.Left:
		r.Min.X, r.Max.X = n-size, n
	case bloom.Top:
		r.Min.Y, r.Max.Y = n-size, n
	case bloom.Bottom:
		r.Min.Y = total - n
		r.Max.Y = r.Min.Y + size
	default:
		r.Min.X = total - n
		r.Max.X = r.Min.X + size
	}
	return r
}

// edge returns what the edge resizes.
func (s *Sheet) edge() handle.Edge {
	return handle.Edge{
		Down:   s.stacked(),
		Before: s.side == bloom.Right || s.side == bloom.Bottom,
		Size:   func() int { n, _, _ := s.shown(); return n },
		Drag:   s.drag,
		Cancel: s.cancelDrag,
		Reset:  s.Reset,
		Step:   s.step,
	}
}

// step returns what makes the sheet by cells larger for a key, or nil if it can't get any
// larger or smaller.
func (s *Sheet) step(by int) func() tea.Cmd {
	_, total, ok := s.shown()
	if !ok {
		return nil
	}
	now := s.target(total)
	to := min(s.limit(now+by), s.room(total))
	if to == now {
		return nil
	}
	return func() tea.Cmd { return s.Resize(to) }
}

// drag gives the sheet n cells. With fewer than it can have, it goes off the screen with
// the pointer, and closes if most of it is out of sight when the drag ends.
func (s *Sheet) drag(n int, done bool) tea.Cmd {
	p := &s.pull
	_, total, ok := s.shown()
	if !p.on {
		*p = pull{on: true, was: s.at, size: n}
		s.glide.Stop()
	}
	if ok {
		to := min(s.limit(n), s.room(total))
		p.size = max(min(n, to), 1)
		if to != s.target(total) {
			s.at, p.sent = to, true
			if !done {
				return s.resized(false)
			}
		}
	}
	if !done {
		return nil
	}
	end := *p
	*p = pull{}
	var cmds []tea.Cmd
	least := min(s.fewest(), s.room(total))
	shut := ok && 2*n < least
	if shut {
		s.at = end.was // for when it opens again
	}
	if end.sent {
		cmds = append(cmds, s.resized(true))
	}
	if shut {
		cmds = append(cmds, s.dismiss(overlay.DraggedShut))
	}
	if s.open && end.size < least {
		cmds = append(cmds, s.glideFrom(end.size))
	}
	return tea.Batch(cmds...)
}

// cancelDrag gives the sheet the size it had before the drag.
func (s *Sheet) cancelDrag() tea.Cmd {
	end := s.pull
	s.pull = pull{}
	if !end.on {
		return nil
	}
	s.at = end.was
	var cmds []tea.Cmd
	if end.sent {
		cmds = append(cmds, s.resized(true))
	}
	if _, total, ok := s.shown(); ok && s.open && end.size != s.target(total) {
		cmds = append(cmds, s.glideFrom(end.size))
	}
	return tea.Batch(cmds...)
}
