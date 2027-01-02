// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"math"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Point is a place on a ridge.
type Point struct {
	Ridge

	// Index says which of the ridge's values it is, X where that is on the axis, and Value
	// how high it is.
	Index    int
	X, Value float64
	// Highlighted is how much of the ridge is in the part of [Model.Highlight], from 0 to 1.
	Highlighted float64
}

// MoveMsg is sent when the user moves to another value with a key or a click, unless
// [Model.OnMove] is set.
type MoveMsg struct {
	Point

	// ID is the ID of the chart.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens a ridge, with a click or with enter, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Point

	// ID is the ID of the chart.
	ID bloom.ID
}

// Model shows ridges one behind the other. Make one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	marker chart.Marker
	tone   style.Tone
	ramp   func(style.Scope) chart.Ramp

	entries []entry
	next    int         // the seq of the next one
	newest  int         // the seq of the one at the front when they were last replaced
	peak    float64     // the highest value, or most
	labels  int         // how wide the labels are
	method  ansi.Method // how the terminal measures text, as of the last layout
	spread  float64     // how many more places there were before To

	axis      chart.Scale
	fit       chart.Scale // axis with a range
	keep      int
	pace      time.Duration
	most      float64
	normal    bool
	overlap   float64
	tilted    bool
	coloring  Coloring
	highlight highlight
	unlabeled bool
	unaxed    bool
	format    func(float64) string
	empty     string
	tip       func(Point) bloom.Child

	aim aim
	was int // the seq of the ridge that was at the front before, or -1

	// slide is how far the ridges still have to go back, glide how far those of To are, and
	// grow the value that's as high as they get. rise is how far they came up, turn how far
	// the view is tilted, and front how far the pointed ridge is at the front. dim is how far
	// the others make way for it.
	slide, glide, grow, rise, turn, front, dim redraw.Glide

	focus   *bloom.Focus
	focused bool

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd

	now   func() time.Time
	drawn dims
	buf   buffers
}

// highlight is a part of the axis that stands out.
type highlight struct {
	on       bool
	from, to float64
	tone     style.Tone
}

// aim is the place that's pointed at.
type aim struct {
	by  aimer
	seq int
	at  float64 // along the axis, from 0 to 1
}

// aimer is what points.
type aimer uint8

const (
	aimNone aimer = iota
	aimPointer
	aimKeys
)

// New returns a chart of ridges, from the back to the front. Each has values for the same
// places on the axis, which [Model.Axis] sets.
func New(ridges ...Ridge) *Model {
	m := &Model{
		id: bloom.NewID("ridge"), keys: key.NewKeys(DefaultKeyMap()), axis: chart.Linear(), overlap: defaultOverlap,
		format: feedback.Number, empty: "No data", was: -1, tone: style.Primary, now: time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles {
		st := StylesFor(sc, m.look, m.marker, m.tone)
		if m.ramp != nil {
			st.Ramp = m.ramp(sc)
		}
		return st
	})
	return m.SetRidges(ridges...)
}

// ID returns the chart's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the chart's ID, in place of the one it was made with. Use it to give the chart
// an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// Axis sets what the values of the ridges are spread along. The scale should have a
// [chart.Scale.Range], such as the one from [chart.Histogram.Scale]. Without one, it goes
// from 0 to how many values there are. For latencies, a log scale gives both the usual ones
// and the slowest room:
//
//	m.Axis(chart.Log().Range(1, 5000).Format(func(v float64) string { return fmt.Sprintf("%.0fms", v) }))
func (m *Model) Axis(s chart.Scale) *Model { m.axis = s; m.measure(); return m }

// ShowAxis sets whether the values of the axis are under the front ridge. They are by
// default, if there's room.
func (m *Model) ShowAxis(show bool) *Model { m.unaxed = !show; return m }

// ShowLabels sets whether the labels of the ridges are at their sides. They are by default.
// If not all of them fit, some are left out. The box of [Model.Tip] has them either way.
func (m *Model) ShowLabels(show bool) *Model { m.unlabeled = !show; return m }

// Keep sets how many ridges there's a place for, so that with [Model.Push], the oldest make
// way for new ones. With 0, which is the default, all of them are kept, and they get closer
// together as more come in. Any that there's no room for don't show.
func (m *Model) Keep(n int) *Model { m.keep = max(n, 0); m.drop(0); m.measure(); return m }

// Pace sets how often new ridges come in. They then move back at an even speed all the time,
// like a landscape passing by, rather than in quick steps. It's best a little less than the
// real time between two [Model.Push]es. 0, the default, is for quick steps.
func (m *Model) Pace(d time.Duration) *Model { m.pace = max(d, 0); return m }

// Look sets what the ridges are drawn with. The default is [Lines].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Marker sets how the dots of [Lines] and [Filled] are drawn. The default is
// [chart.Braille]. [chart.Octant], [chart.Sextant] and [chart.Quadrant] have solid lines.
func (m *Model) Marker(mk chart.Marker) *Model { m.marker = mk; m.styles.Reset(); return m }

// Tone sets the color of the ridges. The default is [style.Primary].
func (m *Model) Tone(t style.Tone) *Model { m.tone = t; m.styles.Reset(); return m }

// Color sets what the colors say. The default is [ByDepth].
func (m *Model) Color(c Coloring) *Model { m.coloring = c; return m }

// Ramp sets fn to return the colors of [ByHeight] and [ByValue], such as [chart.Heat]. The
// default goes from the primary tone through the danger one to the warning tone.
func (m *Model) Ramp(fn func(sc style.Scope) chart.Ramp) *Model {
	m.ramp = fn
	m.styles.Reset()
	return m
}

// Highlight has the part of each ridge from one value on the axis to another stand out in
// tone t, where it isn't flat. Use [math.Inf] for a part without an end, such as everything
// slower than a limit:
//
//	m.Highlight(0.5, math.Inf(1), style.Warning)
//
// The box of [Model.Tip] says how much of a ridge is in it.
func (m *Model) Highlight(from, to float64, t style.Tone) *Model {
	m.highlight = highlight{on: true, from: min(from, to), to: max(from, to), tone: t}
	m.measure()
	return m
}

// NoHighlight takes back [Model.Highlight].
func (m *Model) NoHighlight() *Model { m.highlight = highlight{}; m.measure(); return m }

// defaultOverlap is how high the highest ridge is at first, in distances between two.
const defaultOverlap = 3

// Overlap sets how high the highest ridge is, as a multiple of how far two are apart. With 1,
// no ridge reaches the one behind it. More makes the peaks higher, and hides more. The
// default is 3.
func (m *Model) Overlap(f float64) *Model {
	if f > 0 && !math.IsInf(f, 1) {
		m.overlap = f
	}
	return m
}

// Max sets the value that's as high as ridges get. Higher ones are cut off there. With 0,
// which is the default, that's the highest value of all of them.
func (m *Model) Max(v float64) *Model { m.most = max(v, 0); m.measure(); return m }

// Normalize makes all ridges equally high, each by its own highest value. That compares their
// shapes, whatever there is of each.
func (m *Model) Normalize(on bool) *Model { m.normal = on; m.measure(); return m }

// Perspective has the ridges become narrower, lower and closer together towards the back, as
// in a landscape. Otherwise they're evenly spaced, which is the easiest to read.
// [Model.TiltTo] moves from one to the other.
func (m *Model) Perspective(on bool) *Model { m.tilted = on; m.turn.Stop(); return m }

// InPerspective reports whether the ridges are in [Model.Perspective].
func (m *Model) InPerspective() bool { return m.tilted }

// TiltTo is [Model.Perspective], but the view tilts over to it. Run the command that it
// returns, which draws the frames of that.
func (m *Model) TiltTo(on bool) tea.Cmd {
	st := m.styles.Get()
	now, tr := m.now(), st.Tilt
	from := m.tilt(&st, now)
	if m.tilted == on {
		return nil
	}
	m.tilted = on
	if !moves(tr) {
		m.turn.Stop()
		return nil
	}
	return m.turn.Start(from, tr, now)
}

// tilt returns how far the view is tilted, from 0 to 1.
func (m *Model) tilt(st *Styles, now time.Time) float64 {
	to := 0.0
	if m.tilted {
		to = 1
	}
	return m.turn.At(to, st.Tilt, now)
}

// Rise has the ridges come up one after the other, from the back to the front, for when they
// first show. Run the command that it returns, which draws the frames of that, for example
// from Init.
func (m *Model) Rise() tea.Cmd {
	tr := m.styles.Get().Rise
	if !moves(tr) {
		return nil
	}
	return m.rise.Start(0, tr, m.now())
}

// Format sets fn to write how high a ridge is, for example with a unit. The default is
// [feedback.Number].
func (m *Model) Format(fn func(v float64) string) *Model { m.format = fn; return m }

// Tip sets fn to return what the box beside the point shows. If fn returns nil, there's no
// box. By default, it has the label of the ridge, the place on the axis, and how high the
// ridge is there.
func (m *Model) Tip(fn func(Point) bloom.Child) *Model { m.tip = fn; return m }

// EmptyText sets what the chart says without ridges. The default is "No data".
func (m *Model) EmptyText(s string) *Model { m.empty = safe.Line(s); return m }

// Styles sets how the chart looks, whatever the theme. It replaces the styles of its
// [Model.Look], [Model.Marker], [Model.Tone] and [Model.Ramp].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the chart's styles, in place of those of its [Model.Look],
// [Model.Marker], [Model.Tone] and [Model.Ramp]. The scope passed to fn is for the theme and
// the layer the chart is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the chart is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the chart handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the chart look up the keys of its [KeyMap] by ID in lk, for example in the
// user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// OnMove sets fn to run when the user moves to another value with a key or a click. Without
// it, the chart sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens a ridge, for example to show what's behind
// it. Without it, the chart sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// Pointed returns the place that the pointer or the keys are at, for example to show it
// elsewhere. It reports false if there's none, as when the keys moved it and the focus is
// elsewhere now.
func (m *Model) Pointed() (Point, bool) {
	i := m.pointed()
	if i < 0 {
		return Point{}, false
	}
	e := &m.entries[i]
	p := Point{Ridge: e.Ridge}
	n := len(e.Values)
	if n == 0 {
		return p, true
	}
	p.Index = min(int(m.aim.at*float64(n)), n-1)
	p.X, p.Value = m.fit.Value((float64(p.Index)+0.5)/float64(n)), e.curve.values[p.Index]
	if e.total > 0 {
		p.Highlighted = e.picked / e.total
	}
	return p, true
}

// pointed returns the index of the ridge at the aim, or -1, also if it doesn't show anymore.
func (m *Model) pointed() int {
	if m.aim.by == aimNone || m.aim.by == aimKeys && !m.Focused() {
		return -1
	}
	if i := m.find(m.aim.seq); i >= m.first() {
		return i
	}
	return -1
}

// find returns the index of the ridge with a seq, or -1.
func (m *Model) find(seq int) int {
	if len(m.entries) == 0 {
		return -1
	}
	if i := seq - m.entries[0].seq; i >= 0 && i < len(m.entries) {
		return i
	}
	return -1
}

// ClearPoint points at nothing anymore.
func (m *Model) ClearPoint() tea.Cmd { return m.aimAt(aim{}) }

// scale returns the scale of the axis, with a range.
func (m *Model) scale() chart.Scale {
	e := m.axis.Extent()
	n := 0
	for i := range m.entries {
		n = max(n, len(m.entries[i].Values))
	}
	if n > 0 {
		e.Add(0, float64(n))
	}
	return m.axis.Fit(e)
}

// marked returns where the highlighted part is along the axis. If there's none, from is
// after to.
func (m *Model) marked() (from, to float64) {
	h := m.highlight
	if !h.on {
		return 2, -1
	}
	at := func(v, end float64) float64 {
		if math.IsInf(v, 0) {
			return end
		}
		if at := m.fit.At(v); !math.IsNaN(at) {
			return at
		}
		return -1 // a log scale has no place for zero or less
	}
	return at(h.from, -1), at(h.to, 2)
}

// FocusFrom makes the chart take its focus from f, the model's focus. The chart is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the chart keeps its own focus, which [Model.Focus], [Model.Blur] and
// a click change. If a node around it can take the model's focus, the chart is then drawn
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
