// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/handle"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// noLimit is the least space that stands for no limit, as in a [bloom.Scroll].
const noLimit = 1 << 15

// ResizeMsg says that the size of a [Sidebar] changed, for example to remember it until
// the program runs again. The sidebar sends it when [Sidebar.OnResize] isn't set. It
// isn't sent when the sidebar folds only because there's no room for it.
type ResizeMsg struct {
	// ID is the ID of the [Sidebar].
	ID bloom.ID
	// Width is how many cells wide the sidebar is, without its edge. While it's folded
	// to the rail, it's the width from before that, which the sidebar comes back at.
	Width int
	// Rail is whether the sidebar is folded to the rail.
	Rail bool
	// Done is false while the edge is being dragged. When the drag ends, one more message
	// has Done set, as every other change has. Wait for it before doing something slow,
	// such as writing a file. A drag that's canceled, such as with esc, ends with the
	// width from before it.
	Done bool
}

// extent is the size of a sidebar as it was chosen.
type extent struct {
	width int // or 0 for the one it starts with
	rail  bool
}

// peek is the whole sidebar shown over the page, where there's no room beside it.
type peek struct {
	on     bool
	before bloom.ID // what had the focus, for the model's focus
	own    bool     // whether the sidebar had it, without the model's focus
	find   bool     // it was opened to filter the items of the rail
}

// Start sets how many cells wide the sidebar is until something changes that, without its
// edge. [Sidebar.Reset] goes back to it. The default is 26.
func (s *Sidebar[T]) Start(width int) *Sidebar[T] { s.size.start = max(width, 1); return s }

// Limits sets the fewest and the most cells wide that the user can make the sidebar. Less
// than the fewest folds it to the rail. The default is 16, and 0 for no most.
func (s *Sidebar[T]) Limits(least, most int) *Sidebar[T] {
	s.size.least, s.size.most = max(least, 1), max(most, 0)
	return s
}

// PageMin sets the fewest cells that [Sidebar.Beside] leaves for the page. Where there
// would be fewer, the sidebar gets narrower, and then folds to the rail. The default is
// 48.
func (s *Sidebar[T]) PageMin(cells int) *Sidebar[T] { s.size.page = max(cells, 0); return s }

// Width returns how many cells wide the sidebar is as it was chosen, without its edge.
// What's drawn can be narrower, where there's no room. While the sidebar is folded to the
// rail, it's the width the sidebar comes back at.
func (s *Sidebar[T]) Width() int {
	w := s.size.at.width
	if w <= 0 {
		w = s.size.start
	}
	return s.limit(w)
}

// limit limits width w to what [Sidebar.Limits] allows.
func (s *Sidebar[T]) limit(w int) int {
	if s.size.most > 0 {
		w = min(w, s.size.most)
	}
	return max(w, s.size.least)
}

// SetWidth sets the width at once, such as to what it was when the program last ran. It
// doesn't unfold the rail, or run [Sidebar.OnResize].
func (s *Sidebar[T]) SetWidth(w int) *Sidebar[T] { return s.resize(extent{max(w, 1), s.size.at.rail}) }

// IsRail reports whether the sidebar is folded to the rail. One that's folded only because
// there's no room for it isn't.
func (s *Sidebar[T]) IsRail() bool { return s.size.at.rail }

// SetRail folds the sidebar to the rail at once, or unfolds it. It doesn't run
// [Sidebar.OnResize].
func (s *Sidebar[T]) SetRail(on bool) *Sidebar[T] { return s.resize(extent{s.size.at.width, on}) }

func (s *Sidebar[T]) resize(at extent) *Sidebar[T] {
	// A program can set what it was just sent, which mustn't stop the sidebar on its way
	// there.
	if at.rail != s.size.at.rail || at.width != s.size.at.width && at.width != s.Width() {
		s.size.glide.Stop()
	}
	s.size.at = at
	return s
}

// ToggleRail folds the sidebar to the rail, or unfolds it, and runs [Sidebar.OnResize].
// Where [Sidebar.Beside] has no room for the sidebar, it shows all of it over the page
// instead, or hides that again.
func (s *Sidebar[T]) ToggleRail() tea.Cmd {
	if s.peek.on {
		return s.closePeek()
	}
	if total, ok := s.total(); ok && !s.fits(total) {
		return s.openPeek()
	}
	return s.glideTo(extent{s.size.at.width, !s.size.at.rail})
}

// Reset goes back to the width of [Sidebar.Start], unfolds the sidebar, and runs
// [Sidebar.OnResize].
func (s *Sidebar[T]) Reset() tea.Cmd { return s.glideTo(extent{}) }

// openPeek shows the whole sidebar over the page, and gives it the focus.
func (s *Sidebar[T]) openPeek() tea.Cmd {
	s.peek = peek{on: true, own: s.focused}
	if s.focus != nil {
		s.peek.before = s.focus.Current()
	}
	s.scrolled = false
	return tea.Batch(s.menu.Close(), s.Focus())
}

// closePeek hides it, and gives the focus back to what had it.
func (s *Sidebar[T]) closePeek() tea.Cmd {
	if !s.peek.on {
		return nil
	}
	s.peek.on, s.peek.find = false, false
	s.unfilter()
	switch {
	case s.focus == nil:
		s.focused = s.peek.own
	case !s.Focused():
	case s.peek.before == "":
		s.focus.Clear()
	default:
		s.focus.Set(s.peek.before)
	}
	return nil
}

// area returns the ID of the node around the sidebar and the page.
func (s *Sidebar[T]) area() bloom.ID { return s.id.Sub("area") }

// total returns how many cells the sidebar shares with the page and the edge on screen.
// It reports false if it isn't laid out with [Sidebar.Beside].
func (s *Sidebar[T]) total() (int, bool) {
	if s.frame == nil {
		return 0, false
	}
	f := s.frame()
	if f == nil {
		return 0, false
	}
	r, ok := f.Rect(s.area())
	return r.Dx(), ok && r.Dx() > 0
}

// room returns the most cells the sidebar can have of total, beside the edge and the
// page.
func (s *Sidebar[T]) room(total int) int { return total - 1 - s.size.page }

// fits reports whether the sidebar fits beside the page without folding.
func (s *Sidebar[T]) fits(total int) bool { return s.room(total) >= s.size.least }

// iconWidth returns how many cells the rail has for an icon.
func (s *Sidebar[T]) iconWidth() int {
	return max(1, ansi.StringWidth(s.title.icon), s.iconsWidth())
}

// iconsWidth returns how many cells the icons outside a branch need.
func (s *Sidebar[T]) iconsWidth() int {
	w := 0
	for i := range s.sections {
		w = max(w, iconsWidth(s.sections[i].Items))
	}
	return w
}

// railWidth returns how many cells wide the rail is: a bar, a space, an icon, the mark of
// a badge, and the scrollbar, in the box around them.
func (s *Sidebar[T]) railWidth() int {
	st := s.styles.Get()
	return s.iconWidth() + 4 + st.inset()
}

// target returns how many of total cells the sidebar has once it's at rest.
func (s *Sidebar[T]) target(total int) int {
	if s.size.at.rail || !s.fits(total) {
		return s.railWidth()
	}
	return min(s.Width(), s.room(total))
}

// reached returns how many of total cells the sidebar has now, as it glides.
func (s *Sidebar[T]) reached(total int) float64 {
	to, now := float64(s.target(total)), s.now()
	if !s.size.glide.Moving(now) || !s.fits(total) {
		return to
	}
	return s.size.glide.At(to, s.styles.Get().Edge.Glide, now)
}

// drawn returns how many of total cells the sidebar is drawn with.
func (s *Sidebar[T]) drawn(total int) int { return max(int(math.Round(s.reached(total))), 0) }

// glideTo moves the edge to where at has it, and sends the change.
func (s *Sidebar[T]) glideTo(at extent) tea.Cmd {
	if at == s.size.at {
		return nil
	}
	total, ok := s.total()
	from := s.reached(total)
	s.size.at = at
	closed := s.menu.Close()
	tr, now := s.styles.Get().Edge.Glide, s.now()
	if !ok || !tr.Move || !s.fits(total) {
		s.size.glide.Stop()
		return tea.Batch(closed, s.sendSize(true))
	}
	return tea.Batch(closed, s.size.glide.Start(from, tr, now), s.sendSize(true))
}

func (s *Sidebar[T]) sendSize(done bool) tea.Cmd {
	msg := ResizeMsg{ID: s.id, Width: s.Width(), Rail: s.size.at.rail, Done: done}
	if s.size.changed != nil {
		return s.size.changed(msg)
	}
	return func() tea.Msg { return msg }
}

// edge returns what the edge resizes.
func (s *Sidebar[T]) edge() handle.Edge {
	return handle.Edge{
		Size: func() int { total, _ := s.total(); return s.drawn(total) },
		Drag: s.drag, Cancel: s.cancelDrag,
		Reset: s.Reset,
		Step:  s.step,
	}
}

// step returns what makes the sidebar by cells wider for a key, or nil if it can't get
// any wider or narrower. The narrowest sidebar folds to the rail, and a wider rail
// unfolds.
func (s *Sidebar[T]) step(by int) func() tea.Cmd {
	total, ok := s.total()
	if !ok || !s.fits(total) {
		return nil
	}
	at := s.size.at
	if at.rail {
		if by < 0 {
			return nil
		}
		return func() tea.Cmd { return s.glideTo(extent{at.width, false}) }
	}
	now := s.target(total)
	to := min(s.limit(now+by), s.room(total))
	switch {
	case to != now:
		return func() tea.Cmd { return s.glideTo(extent{width: to}) }
	case by < 0:
		return func() tea.Cmd { return s.glideTo(extent{at.width, true}) }
	}
	return nil
}

// drag makes the sidebar n cells wide, or folds it to the rail once n is nearer to that
// than to the narrowest sidebar.
func (s *Sidebar[T]) drag(n int, done bool) tea.Cmd {
	d := &s.size.dragged
	if !d.on {
		*d = hold{on: true, was: s.size.at}
		s.size.glide.Stop()
	}
	if total, ok := s.total(); ok && s.fits(total) {
		at := extent{width: min(s.limit(n), s.room(total))}
		switch {
		case 2*n < s.railWidth()+s.size.least:
			at = extent{d.was.width, true}
		case !s.size.at.rail && at.width == s.target(total):
			at = s.size.at // as it was chosen, which can differ from what fits
		}
		if at != s.size.at {
			s.size.at, d.sent = at, true
			if !done {
				return tea.Batch(s.menu.Close(), s.sendSize(false))
			}
		}
	}
	if !done {
		return nil
	}
	sent := d.sent
	*d = hold{}
	if !sent {
		return nil
	}
	return s.sendSize(true)
}

// cancelDrag moves the edge back to where it was before the drag.
func (s *Sidebar[T]) cancelDrag() tea.Cmd {
	d := s.size.dragged
	s.size.dragged = hold{}
	switch {
	case !d.on:
		return nil
	case s.size.at != d.was:
		return s.glideTo(d.was)
	case d.sent: // the pointer had taken it back there already
		return s.sendSize(true)
	}
	return nil
}
