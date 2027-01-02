// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// MoveMsg is sent when the user moves the cursor to another span, unless [Model.OnMove] is set.
type MoveMsg struct {
	Call

	// ID is the ID of the chart.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens a span that they zoomed to already, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Call

	// ID is the ID of the chart.
	ID bloom.ID
}

// Model shows the spans of a trace. Make one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	tones  []style.Tone

	noOverview, unread bool
	empty              string
	more               []key.Handler

	graph *graph
	scene *scene
	// shut has the names of the lanes that are folded, and closed the keys of the spans.
	shut, closed map[string]bool

	cam     camera.Camera
	sel     int32 // the span under the cursor, or -1
	top     int   // the first row in sight
	follow  bool  // the cursor's row is kept in sight
	places  []camera.View
	ranked  int // the place of the call that the keys last went to among the slowest
	held    drag
	track   camera.Track
	pointer pointer

	focus   *bloom.Focus
	focused bool

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd

	now     func() time.Time
	paint   painter
	profile profile
}

// New returns a chart of spans, in any order, with the cursor on the first.
func New(spans ...Span) *Model {
	m := &Model{
		id: bloom.NewID("trace"), keys: key.NewKeys(DefaultKeyMap()), empty: "No spans",
		shut: map[string]bool{}, closed: map[string]bool{}, sel: -1, now: time.Now,
	}
	m.paint.m = m
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.tones...) })
	return m.SetSpans(spans...)
}

// ID returns the chart's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the chart's ID, in place of the one it was made with. Use it to give the chart an
// ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// SetSpans replaces the spans. The cursor stays with its key, and what's in sight stays too,
// unless that was all of the trace. For another trace, call [Model.Reset] after it.
func (m *Model) SetSpans(spans ...Span) *Model {
	was := ""
	if m.sel >= 0 {
		was = m.graph.spans[m.sel].Key
	}
	all := m.scene == nil || m.cam.Goal().Near(m.cam.Whole())
	m.graph = newGraph(spans, m.paint.Method)
	m.sel = -1
	if i, ok := m.graph.index[was]; ok {
		m.sel = i
	} else if len(spans) > 0 {
		m.sel = 0
	}
	m.pointer = pointer{}
	m.arrange()
	if all {
		m.cam.Set(m.cam.Whole())
	}
	return m
}

// Reset brings all of the trace into sight, with the cursor on the first span.
func (m *Model) Reset() *Model {
	clear(m.shut)
	clear(m.closed)
	m.held = drag{}
	m.places, m.top, m.sel = nil, 0, min(0, int32(len(m.graph.spans))-1) //nolint:gosec // it's a count of spans
	m.arrange()
	m.cam.Set(m.cam.Whole())
	return m
}

// arrange lays out the spans again.
func (m *Model) arrange() {
	look := m.look
	if m.scene != nil {
		look = m.scene.look // it can be that of the styles
	}
	m.arrangeAs(look)
}

func (m *Model) arrangeAs(look Look) {
	was := m.scene
	m.scene = arrange(m.graph, look, func(i int32) bool {
		if look == Waterfall {
			return m.closed[m.graph.spans[i].Key] && m.graph.spans[i].Key != ""
		}
		return m.shut[m.graph.lanes[i]]
	})
	m.profile = profile{}
	m.cam.Limit(m.scene.whole, m.scene.least)
	if was != nil && (was.look == Flame) != (look == Flame) {
		// It's along another axis.
		m.places = nil
		m.cam.Set(m.cam.Whole())
	}
}

// Look sets how the spans are arranged. The default is [Lanes].
func (m *Model) Look(l Look) *Model {
	m.look = l
	m.styles.Reset()
	m.arrangeAs(l)
	m.top, m.follow = 0, true
	return m
}

// Tones sets the tones of the lanes, in order. If there are more lanes, they start over, so with
// one, all of the chart is in it. Without any, the lanes are in the tones that are the easiest to
// tell apart.
func (m *Model) Tones(ts ...style.Tone) *Model { m.tones = ts; m.styles.Reset(); return m }

// Overview sets whether all of the trace is below the chart, with what's in sight of it. It's on
// by default.
func (m *Model) Overview(show bool) *Model { m.noOverview = !show; return m }

// Readout sets whether what there is to know about the span under the pointer or the cursor is
// written below the chart. It's on by default. To write it elsewhere, use [Model.Cursor].
func (m *Model) Readout(show bool) *Model { m.unread = !show; return m }

// EmptyText sets what the chart says without spans. The default is "No spans".
func (m *Model) EmptyText(s string) *Model { m.empty = s; return m }

// Styles sets how the chart looks, whatever the theme. It replaces the styles of its [Model.Look]
// and [Model.Tones].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the chart's styles, in place of those of its [Model.Look] and
// [Model.Tones]. The scope passed to fn is for the theme and the layer the chart is drawn on
// (see [bloom.Context.Theme]).
//
// fn runs each time the chart is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the chart handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the chart look up the keys of its [KeyMap] by ID in lk, for example in the user's
// keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// Keys adds the program's own bindings to the chart's node. They work while the chart has focus.
func (m *Model) Keys(hs ...key.Handler) *Model { m.more = hs; return m }

// OnMove sets fn to run when the user moves the cursor to another span, for example to show all
// about it. Without it, the chart sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens a span that they zoomed to already. Without it,
// the chart sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// Cursor returns the span under the cursor. It reports false if there are no spans.
func (m *Model) Cursor() (Call, bool) {
	if m.sel < 0 {
		return Call{}, false
	}
	return m.scene.call(m.scene.boxOf[m.sel]), true
}

// SetCursor moves the cursor to the span with key k, and brings it into sight. The command that it
// returns draws the frames of that. It doesn't send a [MoveMsg]. If there's no such span, the
// cursor stays.
func (m *Model) SetCursor(k string) tea.Cmd {
	i, ok := m.graph.index[k]
	if !ok {
		return nil
	}
	m.point(i)
	return m.reveal()
}

// Sight returns the time that's in sight, or that will be once the chart is there. With [Flame],
// it's a part of the total.
func (m *Model) Sight() (from, to time.Duration) {
	v := m.cam.Goal()
	return time.Duration(v.Lo), time.Duration(v.Hi())
}

// Show brings the time between from and to into sight, or as much of it as there is. The command
// that it returns draws the frames of the way there.
func (m *Model) Show(from, to time.Duration) tea.Cmd {
	return m.fly(camera.View{Lo: float64(from), Size: float64(to - from)})
}

// Fold folds the lane with a name into one row, which shows how busy it is, or unfolds it. The
// user can do so too, with a click on its name.
func (m *Model) Fold(lane string, fold bool) *Model {
	if fold {
		m.shut[safe.Line(lane)] = true
	} else {
		delete(m.shut, safe.Line(lane))
	}
	m.arrange()
	return m
}

// FocusFrom makes the chart take its focus from f, the model's focus. The chart is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the chart keeps its own focus, which [Model.Focus], [Model.Blur] and a
// click change. If a node around it can take the model's focus, the chart is then drawn
// focused only while the nearest such node has that focus (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the chart.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the chart.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the chart has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// HandleKey handles key press k with the chart's keys, as [key.Run] does, and reports whether it
// used it. It's for a program that routes keys itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
