// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"math"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/handle"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// SplitPane is one of the two panes of a [Split].
type SplitPane uint8

const (
	// SplitNone is neither pane.
	SplitNone SplitPane = iota
	// SplitFirst is the pane on the left, or at the top with [Split.Stacked].
	SplitFirst
	// SplitSecond is the pane on the right, or at the bottom.
	SplitSecond
)

var splitPaneNames = [...]string{"none", "first", "second"}

// String returns the pane's name, such as "first".
func (p SplitPane) String() string {
	if int(p) < len(splitPaneNames) {
		return splitPaneNames[p]
	}
	return "pane(" + strconv.Itoa(int(p)) + ")"
}

// SplitMsg says that the panes of a [Split] changed size, for example to remember the
// sizes until the program runs again. The split sends it when [Split.OnChange] isn't
// set.
type SplitMsg struct {
	// ID is the ID of the [Split].
	ID bloom.ID
	// Ratio is the first pane's share of the room, from 0 to 1. While a pane is
	// collapsed, it's the share from before that, which the pane comes back at.
	Ratio float64
	// Collapsed is the pane that's collapsed, or [SplitNone].
	Collapsed SplitPane
	// Done is false while the divider is being dragged. When the drag ends, one more
	// message has Done set, as every other change has. Wait for it before doing
	// something slow, such as writing a file. A drag that's canceled, such as with esc,
	// ends with the sizes from before it.
	Done bool
}

// splitAt is how a [Split] divides its room.
type splitAt struct {
	ratio     float64
	collapsed SplitPane
}

// Split shows two panes with a divider between them, which the user can move. Make one
// with [NewSplit].
type Split struct {
	id      bloom.ID
	panes   [2]bloom.Child
	stacked bool
	styles  styled.Styles[SplitStyles]
	look    SplitLook
	tone    style.Tone
	keys    key.Keys[SplitKeyMap]

	start       float64
	least       [2]int
	collapsible [2]bool
	keep        SplitPane

	at     splitAt
	chosen bool // at has a ratio that was chosen, rather than the one it starts with

	focus   *bloom.Focus
	focused bool
	handle  handle.Handle
	dragged splitDrag
	frame   func() *bloom.Frame // the frame on screen, as of the last layout

	glide redraw.Glide // of how many cells the first pane has
	now   func() time.Time

	onChange func(SplitMsg) tea.Cmd
}

// NewSplit returns a split of first and second, side by side at half the room each.
func NewSplit(first, second bloom.Child) *Split {
	s := &Split{
		id:    bloom.NewID("split"),
		panes: [2]bloom.Child{first, second},
		tone:  style.Primary,
		keys:  key.NewKeys(DefaultSplitKeyMap()),
		start: 0.5,
		least: [2]int{4, 4},
		keep:  SplitFirst,
		at:    splitAt{ratio: 0.5},
		now:   time.Now,
	}
	s.styles = styled.New(func(sc style.Scope) SplitStyles { return SplitStylesFor(sc, s.look, s.tone) })
	return s
}

// ID returns the split's ID. It's the ID of the divider in the frame, which takes focus.
func (s *Split) ID() bloom.ID { return s.id }

// SetID replaces the ID that [NewSplit] made.
func (s *Split) SetID(id bloom.ID) *Split { s.id = id; return s }

// SetPanes replaces what's in the panes. Call it in View for panes that are built anew
// for each frame.
func (s *Split) SetPanes(first, second bloom.Child) *Split {
	s.panes = [2]bloom.Child{first, second}
	return s
}

// Stacked sets whether the first pane is above the second one, rather than left of it.
func (s *Split) Stacked(on bool) *Split { s.stacked = on; return s }

// Start sets the first pane's share of the room, from 0 to 1, until something changes
// it. [Split.Reset] goes back to it. The default is 0.5.
func (s *Split) Start(ratio float64) *Split {
	s.start = share(ratio)
	if !s.chosen {
		s.at.ratio = s.start
	}
	return s
}

// share limits ratio to between 0 and 1.
func share(ratio float64) float64 {
	if math.IsNaN(ratio) {
		return 0.5
	}
	return min(max(ratio, 0), 1)
}

// Min sets how few cells wide each pane can get, or how tall with [Split.Stacked].
// The default is 4 for both. Where there's no room for both, only one of the panes
// shows (see [Split.Keep]).
func (s *Split) Min(first, second int) *Split {
	s.least = [2]int{max(first, 0), max(second, 0)}
	return s
}

// Collapsible sets which panes the user can collapse, with [SplitKeyMap.Collapse] or
// by dragging the divider more than halfway over the least that the pane can be. The
// default is neither. The program can collapse either one with [Split.Collapse].
func (s *Split) Collapsible(first, second bool) *Split {
	s.collapsible = [2]bool{first, second}
	return s
}

// Keep sets which pane shows where there's no room for both. It then has all of the
// room, without a divider. The default is [SplitFirst].
func (s *Split) Keep(p SplitPane) *Split { s.keep = p; return s }

// Look sets how the divider is drawn. The default is [SplitLine].
func (s *Split) Look(l SplitLook) *Split { s.look = l; return s.restyle() }

// Tone sets the tone of the divider while it's held or has focus. The default is
// [style.Primary].
func (s *Split) Tone(t style.Tone) *Split { s.tone = t; return s.restyle() }

func (s *Split) restyle() *Split { s.styles.Reset(); return s }

// Styles sets how the split looks, whatever the theme. It replaces the styles that
// [Split.Look] and [Split.Tone] give.
func (s *Split) Styles(st SplitStyles) *Split { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles for the theme and layer the split is drawn on
// (see [bloom.Context.Theme]). It replaces the styles that [Split.Look] and [Split.Tone]
// give. fn runs each time the split is drawn, so cache styles that are slow to make
// until what they're made from changes.
func (s *Split) StylesFunc(fn func(sc style.Scope) SplitStyles) *Split {
	s.styles.Func(fn)
	return s
}

// KeyMap sets the keys the divider handles.
func (s *Split) KeyMap(km SplitKeyMap) *Split { s.keys.Set(km); return s }

// Rebind makes the divider take its keys from lk, such as the user's keymap, by the IDs
// of its [SplitKeyMap].
func (s *Split) Rebind(lk key.Lookup) *Split { s.keys.Use(lk); return s }

// OnChange sets fn to run when the panes change size. Without it, the split sends a
// [SplitMsg].
func (s *Split) OnChange(fn func(SplitMsg) tea.Cmd) *Split { s.onChange = fn; return s }

// FocusFrom makes the divider take focus from f, the model's focus. The divider is
// focused while f has its ID, and the arrows move it then. With [bloom.WithFocus], the
// tab key and a click focus it.
//
// Without FocusFrom, the split keeps its own focus, which only [Split.Focus] and
// [Split.Blur] change. The divider is drawn focused only while the model's focus reaches
// it too (see [bloom.Context.Focus]).
func (s *Split) FocusFrom(f *bloom.Focus) *Split { s.focus = f; return s }

// Focus focuses the divider.
func (s *Split) Focus() tea.Cmd {
	if s.focus != nil {
		s.focus.Set(s.id)
	}
	s.focused = true
	return nil
}

// Blur removes the focus from the divider.
func (s *Split) Blur() {
	if s.focus != nil && s.focus.Is(s.id) {
		s.focus.Clear()
	}
	s.focused = false
}

// Focused reports whether the divider has focus.
func (s *Split) Focused() bool {
	if s.focus != nil {
		return s.focus.Is(s.id)
	}
	return s.focused
}

// Ratio returns the first pane's share of the room, from 0 to 1, as it was chosen. What's
// drawn can differ, where a pane would be smaller than its [Split.Min]. While a pane is
// collapsed, it's the share the pane comes back at.
func (s *Split) Ratio() float64 { return s.at.ratio }

// SetRatio sets the first pane's share of the room at once, such as to what it was when
// the program last ran. It doesn't bring back a collapsed pane, or run [Split.OnChange].
func (s *Split) SetRatio(ratio float64) *Split {
	s.chosen = true
	return s.set(splitAt{share(ratio), s.at.collapsed})
}

// Collapsed returns the pane that's collapsed, or [SplitNone]. A pane that's hidden only
// because there's no room for it isn't collapsed.
func (s *Split) Collapsed() SplitPane { return s.at.collapsed }

// SetCollapsed collapses pane p at once, or neither pane with [SplitNone]. It doesn't run
// [Split.OnChange].
func (s *Split) SetCollapsed(p SplitPane) *Split { return s.set(splitAt{s.at.ratio, p}) }

func (s *Split) set(at splitAt) *Split {
	// A program can set what it was just sent, which mustn't stop the divider on its way
	// there.
	if at != s.at {
		s.glide.Stop()
	}
	s.at = at
	return s
}

// Resize gives the first pane ratio of the room, from 0 to 1, and runs [Split.OnChange].
// It brings back a collapsed pane.
func (s *Split) Resize(ratio float64) tea.Cmd { return s.glideTo(splitAt{ratio: share(ratio)}) }

// Reset goes back to the ratio of [Split.Start], and runs [Split.OnChange]. It brings
// back a collapsed pane.
func (s *Split) Reset() tea.Cmd {
	cmd := s.Resize(s.start)
	s.chosen = false
	return cmd
}

// Collapse collapses pane p, and runs [Split.OnChange]. The other pane then has all of
// the room but the divider, which brings p back at a click.
func (s *Split) Collapse(p SplitPane) tea.Cmd { return s.glideTo(splitAt{s.at.ratio, p}) }

// Expand brings back the pane that's collapsed, at the size it had, and runs
// [Split.OnChange].
func (s *Split) Expand() tea.Cmd { return s.Collapse(SplitNone) }

// Toggle collapses pane p, or brings it back if it's collapsed. Use it for a key of the
// program's own, such as one that hides the sidebar wherever the focus is.
func (s *Split) Toggle(p SplitPane) tea.Cmd {
	if s.at.collapsed == p {
		return s.Expand()
	}
	return s.Collapse(p)
}

// glideTo moves the divider to where at has it, and sends the change.
func (s *Split) glideTo(at splitAt) tea.Cmd {
	if at == s.at {
		return nil
	}
	room, ok := s.room()
	from := s.reached(room)
	s.change(at)
	tr, now := s.styles.Get().Glide, s.now()
	if !ok || !tr.Move {
		s.glide.Stop()
		return s.send(true)
	}
	return tea.Batch(s.glide.Start(from, tr, now), s.send(true))
}

// change goes to at. Collapsing a pane doesn't choose a ratio.
func (s *Split) change(at splitAt) {
	s.chosen = s.chosen || at.ratio != s.at.ratio
	s.at = at
}

func (s *Split) send(done bool) tea.Cmd {
	msg := SplitMsg{ID: s.id, Ratio: s.at.ratio, Collapsed: s.at.collapsed, Done: done}
	if s.onChange != nil {
		return s.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// area returns the ID of the node around both panes.
func (s *Split) area() bloom.ID { return s.id.Sub("area") }

// room returns how many cells the panes share on screen, which leaves out the divider. It
// reports false if there's no divider, because both panes don't fit or nothing has been
// drawn.
func (s *Split) room() (int, bool) {
	if s.frame == nil {
		return 0, false
	}
	r, ok := s.frame().Rect(s.area())
	room := r.Dx() - 1
	if s.stacked {
		room = r.Dy() - 1
	}
	return room, ok && s.divides(room)
}

// divides reports whether there's a divider with room cells for the panes.
func (s *Split) divides(room int) bool {
	return room > 0 && (s.at.collapsed != SplitNone || s.both(room))
}

// both reports whether both panes fit in room cells.
func (s *Split) both(room int) bool { return s.least[0]+s.least[1] <= room }

// size returns how many of room cells the first pane has.
func (s *Split) size(room int) int {
	switch s.at.collapsed {
	case SplitFirst:
		return 0
	case SplitSecond:
		return room
	case SplitNone:
	}
	return s.fit(cellsOf(s.at.ratio, room), room)
}

// fit limits n cells for the first pane to what the smallest sizes of both leave.
func (s *Split) fit(n, room int) int { return max(min(n, room-s.least[1]), s.least[0]) }

// reached returns how many of room cells the first pane has now, as it glides.
func (s *Split) reached(room int) float64 {
	to, now := float64(s.size(room)), s.now()
	if !s.glide.Moving(now) {
		return to // without a copy of the styles, in each frame at rest
	}
	return s.glide.At(to, s.styles.Get().Glide, now)
}

// drawn returns how many of room cells the first pane is drawn with.
func (s *Split) drawn(room int) int {
	return min(max(int(math.Round(s.reached(room))), 0), room)
}

// edge returns what the divider resizes, which is the first pane.
func (s *Split) edge() handle.Edge {
	return handle.Edge{
		Down: s.stacked,
		Size: func() int { room, _ := s.room(); return s.drawn(room) },
		Drag: s.drag, Cancel: s.cancelDrag,
		Reset: s.Reset,
		Step:  s.step,
	}
}

// step returns what moves the divider by cells for a key, or nil if it can't move that
// way. While a pane is collapsed, a key toward it does nothing, and one away from it
// brings it back.
func (s *Split) step(by int) func() tea.Cmd {
	room, ok := s.room()
	if !ok {
		return nil
	}
	if c := s.at.collapsed; c != SplitNone {
		switch {
		case (c == SplitFirst) != (by > 0):
			return nil
		case max(by, -by) < handle.All, !s.both(room):
			return s.Expand
		}
	}
	at := s.size(room)
	to := s.fit(at+by, room)
	if to == at {
		return nil
	}
	return func() tea.Cmd { return s.Resize(float64(to) / float64(room)) }
}

// splitDrag is a drag of the divider.
type splitDrag struct {
	on, sent bool
	was      splitAt // before it began
	chosen   bool    // before it began
	// tugged is the pane that was collapsed as it began, until the pointer reaches the
	// divider of the pane that it brought back.
	tugged SplitPane
}

// drag gives the first pane n cells, or collapses the pane that n is well past the
// smallest size of. A pane that was collapsed as the drag began comes back at the size it
// had, and the divider follows the pointer from there.
func (s *Split) drag(n int, done bool) tea.Cmd {
	d := &s.dragged
	if !d.on {
		*d = splitDrag{on: true, was: s.at, chosen: s.chosen, tugged: s.at.collapsed}
		s.glide.Stop()
	}
	if room, ok := s.room(); ok {
		at := s.dragTo(n, room)
		if at != s.at {
			s.change(at)
			d.sent = true
			if !s.divides(room) {
				// The pane that it brought back needs all of the room, so there's no
				// divider left to drag.
				done = true
			}
			if !done {
				return s.send(false)
			}
		}
	}
	if !done {
		return nil
	}
	sent := d.sent
	*d = splitDrag{}
	if !sent {
		return nil
	}
	return s.send(true)
}

// cancelDrag moves the divider back to where it was before the drag.
func (s *Split) cancelDrag() tea.Cmd {
	d := s.dragged
	s.dragged = splitDrag{}
	if !d.on {
		return nil
	}
	var cmd tea.Cmd
	switch {
	case s.at != d.was:
		cmd = s.glideTo(d.was)
	case d.sent: // the pointer had taken it back there already
		cmd = s.send(true)
	}
	s.chosen = d.chosen
	return cmd
}

func (s *Split) dragTo(n, room int) splitAt {
	d := &s.dragged
	if p := s.past(n, room); p != SplitNone {
		return splitAt{d.was.ratio, p}
	}
	if !s.both(room) {
		return splitAt{ratio: d.was.ratio}
	}
	if d.tugged != SplitNone {
		old := s.fit(cellsOf(d.was.ratio, room), room)
		if (d.tugged == SplitFirst) == (n < old) && n != old {
			return splitAt{ratio: d.was.ratio}
		}
		d.tugged = SplitNone
	}
	to := s.fit(n, room)
	if s.at.collapsed == SplitNone && to == s.size(room) {
		return s.at // as it was chosen, which can differ from what fits
	}
	return splitAt{ratio: float64(to) / float64(room)}
}

// past returns the pane that n cells for the first one leave less than half its smallest
// size, if the drag can collapse it.
func (s *Split) past(n, room int) SplitPane {
	for i, size := range [2]int{n, room - n} {
		p := SplitFirst + SplitPane(i)
		if (s.collapsible[i] || s.dragged.tugged == p) && 2*size < max(s.least[i], 1) {
			return p
		}
	}
	return SplitNone
}

// cellsOf returns how many of room cells ratio is.
func cellsOf(ratio float64, room int) int { return int(math.Round(ratio * float64(room))) }

// collapses returns the pane that [SplitKeyMap.Collapse] collapses. It's the smaller one
// if the user can collapse either.
func (s *Split) collapses() SplitPane {
	room, ok := s.room()
	first, second := s.collapsible[0], s.collapsible[1]
	switch {
	case !ok:
		return SplitNone
	case first && second && s.size(room) > room/2, second && !first:
		return SplitSecond
	case first:
		return SplitFirst
	}
	return SplitNone
}

// handlers returns the divider's bindings.
func (s *Split) handlers() []key.Handler {
	km := s.keys.Get()
	hs := s.edge().Keys(handle.Keys{
		Left: km.Left, Right: km.Right, Up: km.Up, Down: km.Down,
		Back: km.BigLess, Forward: km.BigMore, Min: km.Min, Max: km.Max, Reset: km.Reset,
	})
	if s.at.collapsed != SplitNone {
		return append(hs, key.Do(km.Expand, s.Expand))
	}
	return append(hs, key.Do(km.Collapse, func() tea.Cmd { return s.Collapse(s.collapses()) }).
		When(func() bool { return s.collapses() != SplitNone }))
}

// HandleKey runs the divider's binding for k with [key.Run], if it has focus and there is
// one, and reports whether it used k.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], the Root gives
// keys to the bindings on the divider's node.
func (s *Split) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !s.Focused() {
		return nil, false
	}
	return key.Run(k, s.handlers()...)
}
