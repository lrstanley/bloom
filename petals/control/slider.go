// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"math"
	"slices"

	"bloomfx.dev/petals/internal/decimal"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The thumbs of a [Slider]. A slider for one value has only the end.
const (
	thumbFrom = iota
	thumbTo
)

// SliderMsg is sent when the user changes a slider that has no
// [Slider.OnChange].
type SliderMsg struct {
	// ID is the ID of the slider.
	ID bloom.ID
	// Value is the slider's value, or the end of its range.
	Value float64
	// From is the start of the range. For a slider made with [NewSlider],
	// it's the smallest value.
	From float64
	// Done is false while a thumb is being dragged. When the drag ends, one
	// more message has the same values and Done set. Every other change has
	// it set. For work that is too slow to do for each value along the way,
	// wait for Done. A drag that's canceled, such as with esc, ends with the
	// values from before it.
	Done bool
}

// grab is a drag of a thumb.
type grab struct {
	on    bool
	thumb int        // -1 until the drag shows which of two thumbs in one cell it's for
	at, x int        // the cells the drag started in and is in
	was   [2]float64 // the values of the thumbs before the drag
	moved bool       // it changed the value
}

// Slider picks a value, or a range of values, along a track. Make one with
// [NewSlider] or [NewRange].
type Slider struct {
	id     bloom.ID
	label  string
	styles styled.Styles[SliderStyles]
	look   SliderLook
	tones  []style.Tone
	keys   key.Keys[SliderKeyMap]

	ranged     bool
	vertical   bool
	showValue  bool
	disabled   bool
	length     int
	labelWidth int

	lo, hi  float64
	by, big float64    // big is 0 for a tenth of the way from lo to hi
	at      [2]float64 // the value of each thumb as it was set; value fits it to the bounds and steps
	ticks   []float64
	tickBy  float64
	format  func(v float64) string

	focus   *bloom.Focus
	focused bool
	// active is the thumb the keys move, in the focus session activeIn. In
	// any other session, it's the first thumb.
	active   int
	activeIn bloom.FocusSession

	hovered bool
	grab    grab
	glide   [2]anim.Value // where each thumb is drawn, while it's on its way to its value
	clock   []anim.Option // replaces the clock of glide in tests
	method  ansi.Method   // how the terminal measures text, as of the last layout

	onChange func(SliderMsg) tea.Cmd
}

// NewSlider returns a slider for one value, from 0 to 100 in steps of 1,
// with the default styles and keys. It starts at 0.
func NewSlider() *Slider {
	m := &Slider{
		id:    bloom.NewID("slider"),
		tones: []style.Tone{style.Primary},
		keys:  key.NewKeys(DefaultSliderKeyMap()),
		hi:    100,
		by:    1,
	}
	m.styles = styled.New(func(sc style.Scope) SliderStyles { return SliderStylesFor(sc, m.look, m.tones...) })
	return m
}

// NewRange returns a slider with two thumbs, for the start and the end of
// a range. It goes from 0 to 100 in steps of 1, and starts with all of that
// in the range.
func NewRange() *Slider {
	m := NewSlider()
	m.ranged = true
	m.at = [2]float64{math.Inf(-1), math.Inf(1)}
	return m
}

// ID returns the slider's ID. It's the ID of the slider's node in the frame,
// which takes focus.
func (m *Slider) ID() bloom.ID { return m.id }

// SetID sets the slider's ID, in place of the one it was made with. Use it
// to give the slider an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Slider) SetID(id bloom.ID) *Slider { m.id = id; return m }

// Label sets the slider's label, which goes before the track, or under
// a [Slider.Vertical] one. Empty shows none.
func (m *Slider) Label(s string) *Slider { m.label = s; return m }

// LabelWidth sets how many cells wide the label is, if it's narrower than
// that, so that the tracks of sliders in a list line up. It has no effect on
// a [Slider.Vertical] one.
func (m *Slider) LabelWidth(cells int) *Slider { m.labelWidth = cells; return m }

// ShowValue sets whether the value shows after the track, or above
// a [Slider.Vertical] one. The default is not to.
func (m *Slider) ShowValue(show bool) *Slider { m.showValue = show; return m }

// Format sets fn to write a value, for example as "52%" or "off". It's used
// for the value beside the track, for the bubble over a thumb that's
// dragged, and for the labels of the ticks. By default, a value has as many
// decimals as the steps need.
func (m *Slider) Format(fn func(v float64) string) *Slider { m.format = fn; return m }

// Vertical sets whether the track goes up the screen, with the largest value
// at the top, for example for the channels of a mixer.
func (m *Slider) Vertical(vertical bool) *Slider { m.vertical = vertical; return m }

// Length sets how many cells long the track is. With zero, the default, it
// fills the room there is. Set it for a [Slider.Vertical] one in a page that
// scrolls, where the track would take the room of what's below it.
func (m *Slider) Length(cells int) *Slider { m.length = max(cells, 0); return m }

// Look sets how the track is drawn. The default is [LineTrack].
func (m *Slider) Look(l SliderLook) *Slider { m.look = l; return m.restyle() }

// Tone sets the tone the slider is drawn in. The default is [style.Primary].
// With more than one tone, the track is a gradient of them from the smallest
// value to the largest, for example from [style.Info] to [style.Danger] for
// cold to hot. Each place on the track keeps its color.
func (m *Slider) Tone(tones ...style.Tone) *Slider {
	m.tones = slices.Clone(tones)
	return m.restyle()
}

func (m *Slider) restyle() *Slider { m.styles.Reset(); return m }

// Styles sets how the slider looks, whatever the theme. It replaces the
// styles of its [Slider.Look] and [Slider.Tone].
func (m *Slider) Styles(s SliderStyles) *Slider { m.styles.Set(s); return m }

// StylesFunc sets fn to return the slider's styles, in place of those of its
// [Slider.Look] and [Slider.Tone]. The scope passed to fn is for the theme
// and the layer the slider is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the slider is drawn. If the styles are slow to make,
// keep them until what they're made from changes.
func (m *Slider) StylesFunc(fn func(sc style.Scope) SliderStyles) *Slider {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the slider handles while it has focus.
func (m *Slider) KeyMap(km SliderKeyMap) *Slider { m.keys.Set(km); return m }

// Rebind makes the slider look up the keys of its [SliderKeyMap] by ID in
// lk, for example in the user's keymap.
func (m *Slider) Rebind(lk key.Lookup) *Slider { m.keys.Use(lk); return m }

// Min sets the smallest value. The default is 0.
func (m *Slider) Min(v float64) *Slider { m.lo = v; return m }

// Max sets the largest value. The default is 100.
func (m *Slider) Max(v float64) *Slider { m.hi = v; return m }

// Step sets how far apart the values are that the slider can have, counted
// from the smallest. The largest can always be reached, even if it isn't
// a whole number of steps away. The default is 1.
func (m *Slider) Step(by float64) *Slider {
	if by = math.Abs(by); by > 0 && !math.IsInf(by, 0) {
		m.by = by
	}
	return m
}

// BigStep sets how far pgup and pgdown go. The default is a tenth of the way
// from the smallest value to the largest.
func (m *Slider) BigStep(by float64) *Slider { m.big = math.Abs(by); return m }

// Ticks puts a tick at each of values, with its label from [Slider.Format].
// The ticks are under the track, or to the right of a [Slider.Vertical] one.
// Under a track with no room for every label, only every second one shows, or
// every third, and so on. A click on a tick sets the slider to it.
func (m *Slider) Ticks(values ...float64) *Slider {
	m.ticks, m.tickBy = slices.Clone(values), 0
	return m
}

// TickEvery puts a tick at the smallest value and at every step of by after
// it, as [Slider.Ticks] does. Zero shows none.
func (m *Slider) TickEvery(by float64) *Slider {
	m.ticks, m.tickBy = nil, math.Abs(by)
	return m
}

// Disabled stops the slider from being changed or taking focus, and dims it.
func (m *Slider) Disabled(disabled bool) *Slider {
	m.disabled = disabled
	if disabled {
		m.hovered, m.grab = false, grab{}
		m.Blur()
	}
	return m
}

// IsDisabled reports whether the slider is disabled.
func (m *Slider) IsDisabled() bool { return m.disabled }

// OnChange sets fn to run each time the user changes the slider. Without it,
// the slider sends a [SliderMsg].
func (m *Slider) OnChange(fn func(SliderMsg) tea.Cmd) *Slider { m.onChange = fn; return m }

// FocusFrom makes the slider take its focus from f, the model's focus. The
// slider is then focused while f has its ID, and with [bloom.WithFocus], tab
// and a click can focus it.
//
// Without FocusFrom, the slider keeps its own focus, which [Slider.Focus],
// [Slider.Blur] and a click change. If a node around the slider can take the
// model's focus, the slider is then drawn focused only while the nearest
// such node has that focus (see [bloom.Context.Focus]).
func (m *Slider) FocusFrom(f *bloom.Focus) *Slider { m.focus = f; return m }

// Focus focuses the slider, unless it's disabled.
func (m *Slider) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	if !m.focused {
		m.focused, m.active = true, thumbFrom
	}
	return nil
}

// Blur takes the focus from the slider.
func (m *Slider) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the slider has focus.
func (m *Slider) Focused() bool {
	if m.disabled {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Value returns the slider's value, or the end of its range. It's always
// within the bounds, and on a step.
func (m *Slider) Value() float64 { return m.value(thumbTo) }

// Range returns the start and the end of the slider's range. For a slider
// made with [NewSlider], the range starts at the smallest value.
func (m *Slider) Range() (from, to float64) { return m.value(thumbFrom), m.value(thumbTo) }

// SetValue sets the slider's value, or the end of its range, which can't be
// before the start. It doesn't run [Slider.OnChange], and the thumb moves at
// once.
func (m *Slider) SetValue(v float64) *Slider {
	if m.ranged {
		v = max(v, m.at[thumbFrom])
	}
	return m.SetRange(m.at[thumbFrom], v)
}

// SetRange sets the start and the end of the slider's range, as
// [Slider.SetValue] does. If from is after to, they're swapped. A slider
// made with [NewSlider] uses only to.
func (m *Slider) SetRange(from, to float64) *Slider {
	if math.IsNaN(from) || math.IsNaN(to) {
		return m
	}
	if m.ranged && from > to {
		from, to = to, from
	}
	for i, v := range [2]float64{from, to} {
		was := m.value(i)
		m.at[i] = v
		// A program can set the value it was just sent, which mustn't stop the
		// thumb on its way there.
		if v = m.value(i); v != was {
			m.glide[i].Set(v)
		}
	}
	return m
}

// value returns the value of thumb i.
func (m *Slider) value(i int) float64 {
	if i == thumbFrom && !m.ranged {
		return m.lo
	}
	return m.fit(m.at[i])
}

// places returns how many decimals the slider's values have.
func (m *Slider) places() int {
	return max(decimal.Places(m.by), decimal.Places(m.lo), decimal.Places(m.hi))
}

// fit brings v within the bounds, and onto the nearest step or the largest
// value.
func (m *Slider) fit(v float64) float64 {
	v = max(min(v, m.hi), m.lo)
	r := m.lo + math.Round((v-m.lo)/m.by)*m.by
	if r > m.hi || m.hi-v < math.Abs(v-r) {
		return m.hi
	}
	return max(min(decimal.Round(r, m.places()), m.hi), m.lo)
}

// text returns v as it's shown.
func (m *Slider) text(v float64) string {
	if m.format != nil {
		return m.format(v)
	}
	return decimal.Text(v, m.places())
}

// share returns how far v is from the smallest value to the largest, from 0
// to 1.
func (m *Slider) share(v float64) float64 {
	if m.hi <= m.lo {
		return 0
	}
	return min(max((v-m.lo)/(m.hi-m.lo), 0), 1)
}

// cell returns the cell that v is in on a track n cells long, counted from
// the smallest value.
func (m *Slider) cell(v float64, n int) int {
	return int(math.Round(m.share(v) * float64(max(n-1, 0))))
}

// drawnAt returns how far along the track thumb i is drawn, from 0 to 1.
func (m *Slider) drawnAt(i int) float64 {
	if m.glide[i].Animating() {
		return m.share(m.glide[i].Float())
	}
	return m.share(m.value(i))
}

// thumb returns the thumb that the keys move.
func (m *Slider) thumb() int {
	if !m.ranged {
		return thumbTo
	}
	if m.focus != nil && !m.focus.Holds(m.activeIn) {
		return thumbFrom
	}
	return m.active
}

// activate has the keys move thumb i, until the focus leaves.
func (m *Slider) activate(i int) {
	m.active = i
	if m.focus != nil {
		m.activeIn = m.focus.Session()
	}
}

// move sets thumb i to v for the user, no further than the other thumb. It
// reports whether that changed the value.
func (m *Slider) move(i int, v float64) bool {
	m.activate(i)
	if m.ranged {
		if from, to := m.Range(); i == thumbFrom {
			v = min(v, to)
		} else {
			v = max(v, from)
		}
	}
	was := m.value(i)
	m.at[i] = m.fit(v)
	return m.at[i] != was
}

// jump moves thumb i to v for the user, gliding there, and sends the change.
func (m *Slider) jump(i int, v float64) tea.Cmd {
	from := m.value(i)
	if m.glide[i].Animating() {
		from = m.glide[i].Float()
	}
	if !m.move(i, v) {
		return nil
	}
	tr := m.styles.Get().Slide
	if !tr.Enabled() {
		m.glide[i].Set(m.at[i])
		return m.send(true)
	}
	m.glide[i] = anim.NewValue(from, append(tr.Options(), m.clock...)...)
	return tea.Batch(m.glide[i].To(m.at[i]), m.send(true))
}

func (m *Slider) send(done bool) tea.Cmd {
	from, to := m.Range()
	msg := SliderMsg{ID: m.id, Value: to, From: from, Done: done}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// StepBy moves the slider n steps as the user does, or back if n is
// negative, and sends the change. In a range, it moves the thumb that the
// keys move.
func (m *Slider) StepBy(n int) tea.Cmd {
	if m.disabled {
		return nil
	}
	i := m.thumb()
	// Count from the step next to the value, because the largest value can be
	// between two steps.
	k := (m.value(i) - m.lo) / m.by
	if r := math.Round(k); math.Abs(k-r) < 1e-6 {
		k = r
	}
	if n > 0 {
		k = math.Floor(k)
	} else {
		k = math.Ceil(k)
	}
	return m.jump(i, m.lo+(k+float64(n))*m.by)
}

// bigSteps returns how many steps a big step is.
func (m *Slider) bigSteps() int {
	big := m.big
	if big == 0 {
		big = (m.hi - m.lo) / 10
	}
	return int(max(math.Round(big/m.by), 1))
}

// HandleKey handles the keys of the slider's [SliderKeyMap] while it has
// focus, as [key.Run] does. It reports whether it used k, so that the owner
// can handle the keys it didn't use. It's for a program that routes keys
// itself rather than with [bloom.Root.Update].
func (m *Slider) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}

// Update handles the frames of a thumb as it glides to a value, and reports
// whether it used msg. Pass it every message.
//
// Update ignores key presses. They reach the slider's node with
// [bloom.Root.Update], or through [Slider.HandleKey].
func (m *Slider) Update(msg tea.Msg) (tea.Cmd, bool) {
	if !m.glide[thumbFrom].Animating() && !m.glide[thumbTo].Animating() {
		return nil, false
	}
	cmd := anim.Update(msg, &m.glide[thumbFrom], &m.glide[thumbTo])
	return cmd, cmd != nil
}

// handlers returns the slider's key handlers, for while it has focus.
func (m *Slider) handlers() []key.Handler {
	km := m.keys.Get()
	step := func(b key.Binding, n int) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.StepBy(n) })
	}
	less, more := km.Left, km.Right
	if m.vertical {
		less, more = km.Down, km.Up
	}
	hs := []key.Handler{
		step(less, -1), step(more, 1),
		step(km.BigLess, -m.bigSteps()), step(km.BigMore, m.bigSteps()),
		key.Do(km.Min, func() tea.Cmd { return m.jump(m.thumb(), m.lo) }),
		key.Do(km.Max, func() tea.Cmd { return m.jump(m.thumb(), m.hi) }),
	}
	if m.ranged {
		to := func(b key.Binding, i int) key.Handler {
			return key.Do(b, func() tea.Cmd { m.activate(i); return nil }).
				When(func() bool { return m.thumb() != i })
		}
		hs = append(hs, to(km.Next, thumbTo), to(km.Prev, thumbFrom))
	}
	return hs
}

// onWheel steps the slider, while it has focus. Otherwise, scrolling past
// the slider would change it. A step that changes nothing is passed on.
func (m *Slider) onWheel(dx, dy int) tea.Cmd {
	if !m.Focused() {
		return on.Pass
	}
	i := m.thumb()
	was := m.value(i)
	cmd := m.StepBy(dx - dy)
	if cmd == nil && m.value(i) == was {
		return on.Pass
	}
	return cmd
}

// clicked focuses a slider that keeps its own focus. With the model's focus,
// the Root moves the focus on a click.
func (m *Slider) clicked() {
	if m.focus == nil {
		m.focused = true
	}
}

// nearest returns the thumb nearest to cell x of a track n cells long. It
// returns -1 if both are in that cell.
func (m *Slider) nearest(x, n int) int {
	if !m.ranged {
		return thumbTo
	}
	from, to := m.cell(m.value(thumbFrom), n), m.cell(m.value(thumbTo), n)
	switch {
	case from == to && x == from:
		return -1
	case x-from < to-x:
		return thumbFrom
	}
	return thumbTo
}

// onDrag moves a thumb with the pointer. A press on the track moves the
// nearest thumb there. A press on a thumb doesn't move it, because the
// thumb's value is seldom the one its cell stands for.
//
// A drag that's canceled puts the thumb back.
func (m *Slider) onDrag(e on.Event) tea.Cmd {
	if e.Canceled {
		g := m.grab
		m.grab = grab{}
		if !g.moved {
			return nil
		}
		m.at[g.thumb] = g.was[g.thumb]
		m.glide[g.thumb].Set(m.at[g.thumb])
		return m.send(true)
	}
	x, n := e.X, e.W
	if m.vertical {
		x, n = e.H-1-e.Y, e.H
	}
	x = min(max(x, 0), n-1)
	g := &m.grab
	if !g.on {
		m.clicked()
		from, to := m.Range()
		*g = grab{on: true, thumb: m.nearest(x, n), at: x, x: -1, was: [2]float64{from, to}}
	}
	if g.thumb < 0 && x != g.at {
		g.thumb = thumbFrom
		if x > g.at {
			g.thumb = thumbTo
		}
	}
	changed := false
	// While the pointer stays in a cell, leave the value to the program.
	if g.thumb >= 0 && x != g.x {
		v := m.lo + float64(x)/float64(max(n-1, 1))*(m.hi-m.lo)
		if x == g.at && m.cell(g.was[g.thumb], n) == x {
			v = g.was[g.thumb]
		}
		changed = m.move(g.thumb, v)
		m.glide[g.thumb].Set(m.at[g.thumb])
		g.x = x
	}
	g.moved = g.moved || changed
	switch {
	case e.Done:
		moved := g.moved
		*g = grab{}
		if moved {
			return m.send(true)
		}
	case changed:
		return m.send(false)
	}
	return nil
}
