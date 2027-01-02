// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"cmp"
	"math"
	"slices"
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
)

// MoveMsg is sent when the user moves to another country or place with a key or a click,
// unless [Model.OnMove] is set.
type MoveMsg struct {
	Spot

	// ID is the ID of the map.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens a country or a place, with a click or with enter,
// unless [Model.OnActivate] is set.
type ActivateMsg struct {
	Spot

	// ID is the ID of the map.
	ID bloom.ID
}

// Model shows the earth, with countries colored by their values. Make one with [New].
type Model struct {
	id     bloom.ID
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	marker chart.Marker
	tone   style.Tone
	ramp   func(style.Scope) chart.Ramp

	entries []Country // for each of the atlas
	ranked  []int     // those with a value, from the highest to the lowest
	places  []Place
	arcs    []Arc
	pings   []ping
	sent    []sending

	scale     chart.Scale
	fit       chart.Scale // scale with a range
	signed    bool        // some of it is below zero
	format    func(float64) string
	caption   string
	unkeyed   bool
	unlabeled bool
	empty     string
	night     time.Time
	tip       func(Spot) bloom.Child

	view   view
	travel travel
	until  time.Time // when the last frame that was asked for is due
	grab   *grab
	aim    aim

	focus   *bloom.Focus
	focused bool

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd

	now   func() time.Time
	drawn dims
	buf   buffers
}

// aim is what's pointed at.
type aim struct {
	by   aimer
	x, y int // the cell that the pointer is at
	stop stop
}

// aimer is what points.
type aimer uint8

const (
	aimNone aimer = iota
	aimPointer
	aimKeys
	aimProgram
)

// stop is a country or a place, as the index of it. The other is -1.
type stop struct{ land, place int }

var nowhere = stop{-1, -1}

// New returns a flat map of the earth, with values for some of its countries.
func New(countries ...Country) *Model {
	m := &Model{
		id: bloom.NewID("world"), keys: key.NewKeys(DefaultKeyMap()), marker: chart.Quadrant, tone: style.Primary,
		scale: chart.Linear(), format: feedback.Number, empty: "no data", view: view{zoom: 1}, now: time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles {
		st := StylesFor(sc, m.marker, m.tone)
		if m.ramp != nil {
			st.Ramp = m.ramp(sc)
			st.Diverging = st.Ramp
		}
		return st
	})
	return m.SetCountries(countries...)
}

// ID returns the map's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the map's ID, in place of the one it was made with. Use it to give the map an
// ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// SetCountries replaces the values of the countries. What's pointed at stays.
func (m *Model) SetCountries(countries ...Country) *Model {
	a := earth()
	m.entries = make([]Country, len(a.lands))
	m.ranked = m.ranked[:0]
	for _, c := range countries {
		i := a.find(c.Code)
		if i < 0 {
			continue
		}
		c.Code = a.lands[i].Code
		if c.Name = safe.Line(c.Name); c.Name == "" {
			c.Name = a.lands[i].Name
		}
		m.entries[i] = c
	}
	for i := range m.entries {
		if m.entries[i].has() {
			m.ranked = append(m.ranked, i)
		}
	}
	slices.SortStableFunc(m.ranked, func(i, j int) int {
		return cmp.Compare(m.entries[j].Value, m.entries[i].Value) // one that isn't a number is last
	})
	return m.rescale()
}

// SetPlaces replaces the places with a mark.
func (m *Model) SetPlaces(places ...Place) *Model {
	m.places = m.places[:0]
	for _, p := range places {
		if p.finite() {
			p.Lat, p.Lon = min(max(p.Lat, -90), 90), wrap(p.Lon)
			p.Text, p.Detail = safe.Line(p.Text), safe.Line(p.Detail)
			m.places = append(m.places, p)
		}
	}
	if m.aim.stop.place >= len(m.places) {
		m.aim = aim{}
	}
	return m
}

// SetArcs replaces the lines between places.
func (m *Model) SetArcs(arcs ...Arc) *Model {
	m.arcs = slices.DeleteFunc(slices.Clone(arcs), func(a Arc) bool { return !a.From.finite() || !a.To.finite() })
	return m
}

// Scale sets how values become colors. The default is [chart.Linear], from zero to the
// highest value. If a few countries have most of it, [chart.Log] shows the others better:
//
//	m.Scale(chart.Log().Range(1, 1e6))
//
// If some values are below zero, zero has a color of its own in the middle, and those on each
// side of it go away from there, as far on one side as on the other. With a
// [chart.Scale.Range], each side goes to its own end.
func (m *Model) Scale(s chart.Scale) *Model { m.scale = s; return m.rescale() }

func (m *Model) rescale() *Model {
	e := m.scale.Extent()
	lo, hi, ranged := e.Range()
	for _, i := range m.ranked {
		if v := m.entries[i].Value; !math.IsNaN(v) && !math.IsInf(v, 0) && m.entries[i].Tone == style.Neutral {
			lo, hi = min(lo, v), max(hi, v)
			e.Add(v)
		}
	}
	if !ranged && lo < 0 {
		far := max(hi, -lo)
		e.Add(-far, far)
	} else if !ranged {
		e.Add(0)
	}
	m.fit = m.scale.Fit(e)
	lo, _ = m.fit.Domain()
	m.signed = lo < 0
	return m
}

// along returns where a value is among the colors, from 0 to 1.
func (m *Model) along(v float64) float64 {
	at := m.fit.At(v)
	if math.IsNaN(at) { // a log scale has no place for zero or less
		return 0
	}
	at = min(max(at, 0), 1)
	if !m.signed {
		return at
	}
	zero := min(max(m.fit.At(0), 0), 1)
	switch {
	case at < zero:
		return at / zero / 2
	case zero < 1:
		return 0.5 + (at-zero)/(1-zero)/2
	}
	return 0.5
}

// Look sets how the earth is drawn. The default is [Flat]. What's in the middle stays there.
func (m *Model) Look(l Look) *Model { m.look = l; return m }

// Marker sets the dots that the countries are drawn with. The default is [chart.Quadrant].
// [chart.Octant] and [chart.Sextant] are finer, [chart.Braille] draws them as dots, and
// [chart.ASCII] draws everything with that.
func (m *Model) Marker(mk chart.Marker) *Model { m.marker = mk; m.styles.Reset(); return m }

// Tone sets the color of the countries. The default is [style.Primary].
func (m *Model) Tone(t style.Tone) *Model { m.tone = t; m.styles.Reset(); return m }

// Ramp sets fn to return the colors of the countries, from the lowest value to the highest,
// such as [chart.Heat]. By default, they're those of the map's [Model.Tone].
func (m *Model) Ramp(fn func(sc style.Scope) chart.Ramp) *Model {
	m.ramp = fn
	m.styles.Reset()
	return m
}

// Format sets fn to write a value, for example with a unit. The default is
// [feedback.Number].
func (m *Model) Format(fn func(v float64) string) *Model { m.format = fn; return m }

// Legend sets whether the colors are under the map, with the lowest and the highest value.
// They are by default, if there are values, and room for it.
func (m *Model) Legend(show bool) *Model { m.unkeyed = !show; return m }

// Caption sets the text before the legend, such as what the values are.
func (m *Model) Caption(s string) *Model { m.caption = safe.Line(s); return m }

// ShowLabels sets whether the names of places are beside them. They are by default, as far
// as there's room. The box of [Model.Tip] has them either way.
func (m *Model) ShowLabels(show bool) *Model { m.unlabeled = !show; return m }

// Night darkens where the sun is down at a time. Set it again every minute or so to follow
// it. The zero time, which is the default, has the sun shine everywhere.
func (m *Model) Night(at time.Time) *Model { m.night = at; return m }

// Tip sets fn to return what the box beside the country or the place pointed at shows. If fn
// returns nil, there's no box. By default, it has the name and the value.
func (m *Model) Tip(fn func(Spot) bloom.Child) *Model { m.tip = fn; return m }

// EmptyText sets what the box says for a country without data. The default is "no data".
func (m *Model) EmptyText(s string) *Model { m.empty = safe.Line(s); return m }

// Styles sets how the map looks, whatever the theme. It replaces the styles of its
// [Model.Marker], [Model.Tone] and [Model.Ramp].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the map's styles, in place of those of its [Model.Marker],
// [Model.Tone] and [Model.Ramp]. The scope passed to fn is for the theme and the layer the map
// is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the map is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the map handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the map look up the keys of its [KeyMap] by ID in lk, for example in the
// user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// OnMove sets fn to run when the user moves to another country or place with a key or a
// click. Without it, the map sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens a country or a place, for example to show more
// about it. Without it, the map sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// Pointed returns what the pointer or the keys are at, for example to show it elsewhere. It
// reports false if that's nothing, as when the keys moved it and the focus is elsewhere now.
func (m *Model) Pointed() (Spot, bool) {
	s := m.pointed()
	if s == nowhere {
		return Spot{}, false
	}
	return m.spot(s), true
}

func (m *Model) spot(s stop) (out Spot) {
	if s.place >= 0 {
		out.Place, out.AtPlace = m.places[s.place], true
		if id := earth().at(out.Place.Lat, out.Place.Lon); id >= firstLand {
			s.land = int(id) - firstLand
		}
	}
	switch {
	case s.land < 0:
		out.Country.Value = math.NaN()
	case m.entries[s.land].Code != "":
		out.Country = m.entries[s.land]
	default:
		l := &earth().lands[s.land]
		out.Country = Country{Code: l.Code, Name: l.Name, Value: math.NaN()}
	}
	return out
}

// SetCursor points at the country with a code, and brings it into sight, such as the one that
// a list beside the map is at. It shows whether the map has the focus or not, until the user
// points at something else. It sends nothing. A code that the map doesn't know points at
// nothing.
func (m *Model) SetCursor(code string) *Model {
	i := earth().find(code)
	if i < 0 {
		m.aim = aim{}
		return m
	}
	m.aim = aim{by: aimProgram, stop: stop{i, -1}}
	if to, ok := m.sightOf(m.aim.stop); ok {
		_ = m.travelTo(to, style.Transition{}) // which has no frames
	}
	return m
}

// ClearPoint points at nothing anymore.
func (m *Model) ClearPoint() *Model { m.aim = aim{}; return m }

// Zoomed returns what's in the middle, and how many times as large as all of the earth it's
// drawn.
func (m *Model) Zoomed() (center Point, times float64) { return m.view.Point, m.view.zoom }

// ZoomTo puts a place in the middle, and makes the earth so many times as large as it is when
// all of it fits. It's there at once. With 1, a globe turns to the place, and a flat map has
// it in the middle from west to east.
func (m *Model) ZoomTo(center Point, times float64) *Model {
	if !center.finite() || math.IsNaN(times) {
		return m
	}
	_ = m.travelTo(view{center, max(times, 1)}, style.Transition{}) // which has no frames
	return m
}

// FlyTo is [Model.ZoomTo], but the map moves there. Run the command that it returns, which
// draws the frames of that.
func (m *Model) FlyTo(center Point, times float64) tea.Cmd {
	if !center.finite() || math.IsNaN(times) {
		return nil
	}
	return m.flyTo(view{center, max(times, 1)})
}

// Show flies to where the countries with these codes fill the map. Without any that it knows,
// it shows all of the earth. Before the first frame, when it isn't known how large the map is,
// they're only in the middle. Run the command that it returns, which draws the frames of that.
func (m *Model) Show(codes ...string) tea.Cmd {
	a := earth()
	var in []*land
	for _, c := range codes {
		if i := a.find(c); i >= 0 {
			in = append(in, &a.lands[i])
		}
	}
	if len(in) == 0 {
		return m.flyTo(view{zoom: 1})
	}
	// Longitudes are from the first one, as they go around.
	from := in[0].Center.Lon
	south, north, west, east := 90.0, -90.0, 180.0, -180.0
	for _, l := range in {
		south, north = min(south, l.south), max(north, l.north)
		mid := wrap((l.west+l.east)/2 - from)
		half := (l.east - l.west) / 2
		west, east = min(west, mid-half), max(east, mid+half)
	}
	l := m.lensAt(m.now())
	to := view{Point{(south + north) / 2, wrap(from + (west+east)/2)}, 1}
	if whole := l.whole(); whole > 0 {
		const margin = 1.3
		wide := max(east-west, 1) * margin * math.Cos(to.Lat*degree)
		if m.look == Flat {
			wide = max(east-west, 1) * margin * flatSqueeze
		}
		to.zoom = min(float64(l.w)/l.x/wide, float64(l.h)/l.y/(max(north-south, 1)*margin)) / whole
	}
	return m.flyTo(to)
}

// Ping has a ring grow from a place once, for something that happened there. Run the command
// that it returns, which draws the frames of that.
func (m *Model) Ping(at Point, tone style.Tone) tea.Cmd {
	d := m.ping(at, tone, 0)
	switch {
	case d == 0:
		return nil
	case m.pings[len(m.pings)-1].still:
		return redraw.After(d)
	}
	return m.frames(d)
}

// still is how long a ping shows if nothing may move.
const still = time.Second

// frames returns the command that draws the frames of the next while. It leaves out those
// that are on their way already, so that there's one at a time, however much goes on.
func (m *Model) frames(d time.Duration) tea.Cmd {
	now := m.now()
	queued := m.until.Sub(now)
	if d <= queued {
		return nil
	}
	d = max(d, queued+time.Second/60)
	m.until = now.Add(d)
	return redraw.Frames(queued, d)
}

// ping adds a ping, and returns when it's over.
func (m *Model) ping(at Point, tone style.Tone, after time.Duration) time.Duration {
	if !at.finite() {
		return 0
	}
	now, tr := m.now(), m.styles.Get().Ping
	p := ping{at: at, tone: tone, began: now.Add(after), takes: tr.Duration, still: !tr.Enabled() || !tr.Move}
	if p.still {
		p.takes = still
	}
	m.pings = append(slices.DeleteFunc(m.pings, func(p ping) bool { return p.over(now) }), p)
	return after + p.takes
}

// Send has a light go along an arc once, such as for a request, with a [Model.Ping] where it
// gets to. The arc doesn't have to be one of [Model.SetArcs]. Run the command that it returns,
// which draws the frames of that.
func (m *Model) Send(a Arc) tea.Cmd {
	if !a.From.finite() || !a.To.finite() {
		return nil
	}
	now, tr := m.now(), m.styles.Get().Send
	if !tr.Enabled() || !tr.Move {
		return m.Ping(a.To, a.Tone)
	}
	m.sent = append(slices.DeleteFunc(m.sent, func(s sending) bool { return s.over(now) }), sending{a, now, tr.Duration})
	return m.frames(max(tr.Duration, m.ping(a.To, a.Tone, tr.Duration*4/5)))
}

// ping is a ring that grows from a place.
type ping struct {
	at    Point
	tone  style.Tone
	began time.Time
	takes time.Duration
	still bool
}

func (p *ping) over(now time.Time) bool { return !now.Before(p.began.Add(p.takes)) }

// sending is a light that goes along an arc.
type sending struct {
	Arc

	began time.Time
	takes time.Duration
}

func (s *sending) over(now time.Time) bool { return !now.Before(s.began.Add(s.takes)) }

// FocusFrom makes the map take its focus from f, the model's focus. The map is then focused
// while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the map keeps its own focus, which [Model.Focus], [Model.Blur] and a
// click change. If a node around it can take the model's focus, the map is then drawn
// focused only while the nearest such node has that focus (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the map.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the map.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the map has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}
