// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// The size of the square unless [Picker.Size] sets another, in cells.
const (
	defaultWidth  = 31
	defaultHeight = 9
)

// ChangeMsg reports that the user changed the color of a [Picker] or a [Field].
// It's sent when OnChange isn't set.
type ChangeMsg struct {
	// ID is the ID of the picker or the field.
	ID bloom.ID
	// Color is the color. OK is false if there's none, because a field was
	// emptied, or is filled in only in part.
	Color RGB
	OK    bool
	// Done is false while the color is being dragged. When the drag ends, one more
	// message has the same color and Done set. Every other change has it set. For
	// work that is too slow to do for each color along the way, wait for Done. A drag
	// that's canceled, such as with esc, ends with the color from before it.
	Done bool
}

// PickMsg reports that the user settled on the color of a [Picker], with enter or
// a click on a swatch of a [Grid]. The picker sends it when [Picker.OnPick] isn't
// set.
type PickMsg struct {
	// ID is the picker's ID.
	ID    bloom.ID
	Color RGB
}

// Picker picks a color. It has what its [Look] picks with, and beside that the
// parts of [Picker.Parts], which stay in sync. Make one with [NewPicker].
type Picker struct {
	id        bloom.ID
	look      Look
	parts     uint8 // a bit for each Part
	w, h      int   // the size of the square, or 0 for the default
	cols      int   // how many swatches there are to a row, or 0 for as many as fit
	drawnCols int   // how many the last layout had

	palette  []RGB // nil for the look's own
	recent   *Recent
	on       *RGB // the background that Readable compares with, or nil for the page's
	disabled bool

	at hsv

	inputs [3]entry // hex, rgb and hsl

	focus *bloom.Focus
	seen  bloom.FocusSession // the focus as of the last Update

	cursor   int // the swatch that the cursor is on, in the focus session cursorIn
	cursorIn bloom.FocusSession

	drag   drag
	planes map[bloom.ID]*plane // the colors drawn last, by the part they're in

	styles styled.Styles[PickerStyles]
	drawn  PickerStyles // the styles of the layout drawn last
	keys   key.Keys[PickerKeyMap]

	onChange func(ChangeMsg) tea.Cmd
	onPick   func(PickMsg) tea.Cmd
	canceled func() tea.Cmd // set by a [Field], for a canceled drag, in place of onChange
}

// drag is a drag in the square or a strip.
type drag struct {
	on    bool
	x, y  int  // the cell the pointer is in
	moved bool // it changed the color
	was   hsv  // the color before it
}

// NewPicker returns a picker of the [Square] look with every [Part], and the
// default styles and keys. It starts on red.
func NewPicker() *Picker {
	m := &Picker{parts: allParts, at: hsv{0, 1, 1}, planes: map[bloom.ID]*plane{}, keys: key.NewKeys(DefaultPickerKeyMap())}
	m.styles = styled.New(DefaultPickerStyles)
	m.drawn = m.styles.Get()
	field := func(mask input.Mask, read func(in *input.Masked) hsv) *input.Masked {
		in := input.NewMasked(mask)
		return in.StylesFunc(func(style.Scope) input.Styles { return m.drawn.Input }).
			OnChange(func(input.ChangeMsg) tea.Cmd {
				if in.Value() == "" || in.Err() != nil {
					return nil
				}
				return m.move(read(in), true)
			}).
			OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.pick() })
	}
	m.inputs = [...]entry{
		{
			name: "hex", text: func() string { return m.Value().String() },
			field: field(input.HexColorMask(), func(in *input.Masked) hsv {
				c, _ := Parse(in.Value()) // the mask has only whole colors
				return c.hsv(m.at)
			}),
		},
		{
			name: "rgb", text: func() string { c := m.Value(); return fmt.Sprintf("%d %d %d", c.R, c.G, c.B) },
			field: field(numbers(number("red", 255, " "), number("green", 255, " "), number("blue", 255, "")),
				func(in *input.Masked) hsv {
					n := ints(in)
					return RGB{uint8(n[0]), uint8(n[1]), uint8(n[2])}.hsv(m.at) //nolint:gosec // the mask keeps them to 255
				}),
		},
		{
			name: "hsl", text: func() string {
				s, l := m.at.hsl()
				return fmt.Sprintf("%.0f %.0f%% %.0f%%", m.at.h, 100*s, 100*l)
			},
			field: field(numbers(number("hue", 360, " "), number("saturation", 100, "% "), number("lightness", 100, "%")),
				func(in *input.Masked) hsv {
					n := ints(in)
					return fromHSL(float64(n[0]), float64(n[1])/100, float64(n[2])/100)
				}),
		},
	}
	m.SetID(bloom.NewID("colorpicker")).FocusFrom(&bloom.Focus{})
	m.sync()
	return m
}

// entry is an input, and what it shows of the color.
type entry struct {
	name  string // its label, and the end of its ID
	field *input.Masked
	text  func() string
}

// number returns a number up to high, with after behind it.
func number(name string, high int, after string) input.Segment {
	return input.Segment{Name: name, Slots: input.SlotDigit, Width: 3, MinWidth: 1, High: high, After: after}
}

func numbers(s ...input.Segment) input.Mask { return input.Mask{Segments: s} }

// ints returns the three numbers of in, which has them all.
func ints(in *input.Masked) (n [3]int) {
	for i, s := range in.Segments() {
		n[i], _ = strconv.Atoi(s) // the mask has only digits
	}
	return n
}

// ID returns the picker's ID, which is the ID of its node in the frame. The parts
// of the picker take the focus, each with an ID of its own under it.
func (m *Picker) ID() bloom.ID { return m.id }

// SetID sets the picker's ID, replacing the one [NewPicker] made.
func (m *Picker) SetID(id bloom.ID) *Picker {
	m.id = id
	for _, e := range m.inputs {
		e.field.SetID(id.Sub(e.name))
	}
	return m
}

// Look sets what the picker picks with. The default is [Square].
func (m *Picker) Look(l Look) *Picker { m.look = l; return m }

// Parts sets which parts show beside what the [Look] picks with. By default, all
// of them do. With none, only the look's own does. A [Grid] always has its
// swatches.
func (m *Picker) Parts(parts ...Part) *Picker {
	m.parts = 0
	for _, p := range parts {
		m.parts |= 1 << p
	}
	return m
}

func (m *Picker) has(p Part) bool { return m.parts&(1<<p) != 0 }

// Size sets the size of the square in cells, each of which has two colors, one
// over the other. The strips, and swatches without [Picker.Columns], are as wide.
// The default is 31×9. Where there's less room, the square is smaller.
func (m *Picker) Size(w, h int) *Picker { m.w, m.h = max(w, 0), max(h, 0); return m }

// Palette sets the swatches. By default, they're the colors of the theme's tones,
// if it has any, or every hue in several shades in a [Grid]. An empty palette
// leaves only the recent colors.
func (m *Picker) Palette(cs ...RGB) *Picker {
	m.palette = append(make([]RGB, 0, len(cs)), cs...)
	return m
}

// Columns sets how many swatches there are to a row. With zero, the default, it's
// as many as fit in the width of [Picker.Size].
func (m *Picker) Columns(n int) *Picker { m.cols = max(n, 0); return m }

// Recent sets the colors picked last, which show as swatches under the palette.
// Each color that's picked is added, or that the user closes the popover of
// a [Field] with. By default there are none.
func (m *Picker) Recent(r *Recent) *Picker { m.recent = r; return m }

// Against sets the background that the contrast is measured against. By default,
// it's that of the theme's page. If the theme doesn't know the color of its page,
// as with the terminal's 16 colors, no contrast shows without Against.
func (m *Picker) Against(bg RGB) *Picker { m.on = &bg; return m }

// Disabled sets whether the picker is disabled. A disabled picker can't be focused
// or changed, and is drawn in grays.
func (m *Picker) Disabled(disabled bool) *Picker {
	if disabled {
		m.Blur()
		m.drag = drag{}
	}
	m.disabled = disabled
	for _, e := range m.inputs {
		e.field.Disabled(disabled)
	}
	return m
}

// IsDisabled reports whether the picker is disabled.
func (m *Picker) IsDisabled() bool { return m.disabled }

// Styles sets how the picker looks, whatever the theme. It replaces
// [DefaultPickerStyles].
func (m *Picker) Styles(s PickerStyles) *Picker { m.styles.Set(s); return m }

// StylesFunc sets fn to return the picker's styles for the theme and the layer
// it's drawn on (see [bloom.Context.Theme]), in place of [DefaultPickerStyles].
//
// fn runs each time the picker is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *Picker) StylesFunc(fn func(sc style.Scope) PickerStyles) *Picker {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the picker handles, beside those of its inputs.
func (m *Picker) KeyMap(km PickerKeyMap) *Picker { m.keys.Set(km); return m }

// Rebind has the picker and its inputs look up their keys in lk by their IDs, for
// example in the user's keymap.
func (m *Picker) Rebind(lk key.Lookup) *Picker {
	m.keys.Use(lk)
	for _, e := range m.inputs {
		e.field.Rebind(lk)
	}
	return m
}

// OnChange sets fn to run when the user changes the color. Without it, the picker
// sends a [ChangeMsg].
func (m *Picker) OnChange(fn func(ChangeMsg) tea.Cmd) *Picker { m.onChange = fn; return m }

// OnPick sets fn to run when the user settles on the color. Without it, the picker
// sends a [PickMsg].
func (m *Picker) OnPick(fn func(PickMsg) tea.Cmd) *Picker { m.onPick = fn; return m }

// FocusFrom has the picker's parts take their focus from f, the model's focus,
// which the program also gives to its Root with [bloom.WithFocus]. Tab then moves
// between the parts. Without it, the picker works only with the mouse.
func (m *Picker) FocusFrom(f *bloom.Focus) *Picker {
	if f == nil {
		f = &bloom.Focus{}
	}
	m.focus, m.seen = f, f.Session()
	for _, e := range m.inputs {
		e.field.FocusFrom(f)
	}
	return m
}

// Focus focuses the first part of the picker, unless one of them has the focus
// already, or the picker is disabled.
func (m *Picker) Focus() tea.Cmd {
	if !m.disabled && !m.Focused() {
		if s := m.stops(); len(s) > 0 {
			m.focus.Set(s[0])
		}
	}
	return nil
}

// Blur takes the focus from the picker.
func (m *Picker) Blur() {
	if m.Focused() {
		m.focus.Clear()
	}
}

// Focused reports whether a part of the picker has the focus.
func (m *Picker) Focused() bool {
	return !m.disabled && slices.Contains(m.stops(), m.focus.Current())
}

// Value returns the color.
func (m *Picker) Value() RGB { return m.at.rgb() }

// SetValue sets the color. It doesn't send a [ChangeMsg].
func (m *Picker) SetValue(c RGB) *Picker {
	if c != m.Value() {
		m.at = c.hsv(m.at)
		m.sync()
	}
	return m
}

// strip is a strip of colors to pick one from.
type strip struct {
	name  string  // its label, and the end of its ID
	high  float64 // its largest value
	big   float64 // a big step
	value func() float64
	to    func(v float64) hsv // returns the picker's color with another value
	ring  bool                // it goes on from its start
}

// strips returns the strips of the picker's look.
func (m *Picker) strips() []strip {
	switch m.look {
	case Square:
		return []strip{{
			name: "hue", high: 360, big: 10, value: func() float64 { return m.at.h }, ring: true,
			to: func(v float64) hsv { return hsv{v, m.at.s, m.at.v} },
		}}
	case Sliders:
		channel := func(name string, of func(c *RGB) *uint8) strip {
			return strip{
				name: name, high: 255, big: 16,
				value: func() float64 { c := m.Value(); return float64(*of(&c)) },
				to: func(v float64) hsv {
					to := m.Value()
					*of(&to) = uint8(math.Round(v))
					return to.hsv(m.at)
				},
			}
		}
		return []strip{
			channel("r", func(c *RGB) *uint8 { return &c.R }),
			channel("g", func(c *RGB) *uint8 { return &c.G }),
			channel("b", func(c *RGB) *uint8 { return &c.B }),
		}
	case Grid:
	}
	return nil
}

// stops returns the IDs of the parts that take the focus, in order.
func (m *Picker) stops() []bloom.ID {
	var out []bloom.ID
	if m.look == Square {
		out = append(out, m.areaID())
	}
	for _, s := range m.strips() {
		out = append(out, m.id.Sub(s.name))
	}
	if m.showsSwatches() {
		out = append(out, m.swatchesID())
	}
	if m.has(Inputs) {
		for _, e := range m.inputs {
			out = append(out, e.field.ID())
		}
	}
	return out
}

// showsSwatches reports whether the picker has swatches to show.
func (m *Picker) showsSwatches() bool {
	return (m.look == Grid || m.has(Swatches)) && len(m.swatches()) > 0
}

func (m *Picker) areaID() bloom.ID     { return m.id.Sub("square") }
func (m *Picker) swatchesID() bloom.ID { return m.id.Sub("swatches") }

// sync has the inputs show the color, except for one that's being typed in.
func (m *Picker) sync() {
	for _, e := range m.inputs {
		if text := e.text(); !e.field.Focused() && e.field.Value() != text {
			e.field.SetValue(text)
			e.field.HideErr()
		}
	}
}

// move changes the color to x for the user, and sends the change if it's another
// color. done is false during a drag.
func (m *Picker) move(x hsv, done bool) tea.Cmd {
	was := m.Value()
	m.at = x
	m.sync()
	if m.Value() == was {
		return nil
	}
	return m.changed(done)
}

func (m *Picker) changed(done bool) tea.Cmd {
	msg := ChangeMsg{ID: m.id, Color: m.Value(), OK: true, Done: done}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// pick settles on the color.
func (m *Picker) pick() tea.Cmd {
	c := m.Value()
	if m.recent != nil {
		m.recent.Add(c)
		if first := len(m.colors()); m.cursor > first {
			m.cursor = first // it was on c, which is the newest now
		}
	}
	msg := PickMsg{ID: m.id, Color: c}
	if m.onPick != nil {
		return m.onPick(msg)
	}
	return func() tea.Msg { return msg }
}

// turn turns the hue by degrees, around the end.
func (m *Picker) turn(by float64) tea.Cmd {
	return m.move(hsv{math.Mod(m.at.h+by+360, 360), m.at.s, m.at.v}, true)
}

// slide changes the saturation and the value by percent.
func (m *Picker) slide(s, v float64) tea.Cmd {
	return m.move(hsv{m.at.h, share(m.at.s + s/100), share(m.at.v + v/100)}, true)
}

// share limits f to between 0 and 1.
func share(f float64) float64 { return min(max(f, 0), 1) }

// step changes the color along strip s.
func (m *Picker) step(s strip, by float64) tea.Cmd {
	v := s.value() + by
	if s.ring {
		v = math.Mod(v+s.high, s.high)
	}
	return m.move(s.to(min(max(v, 0), s.high)), true)
}

// handlers returns the key handlers of the part that has the focus, if it isn't
// an input.
func (m *Picker) handlers() []key.Handler {
	cur := m.focus.Current()
	switch cur {
	case m.areaID():
		return m.areaHandlers()
	case m.swatchesID():
		return m.swatchHandlers()
	}
	for _, s := range m.strips() {
		if cur == m.id.Sub(s.name) {
			return m.stripHandlers(s)
		}
	}
	return nil
}

func (m *Picker) km() *PickerKeyMap {
	m.keys.Sync()
	return m.keys.Get()
}

func (m *Picker) areaHandlers() []key.Handler {
	km := m.km()
	slide := func(b key.Binding, s, v float64) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.slide(s, v) })
	}
	return []key.Handler{
		slide(km.Left, -1, 0), slide(km.Right, 1, 0), slide(km.Up, 0, 1), slide(km.Down, 0, -1),
		slide(km.BigLeft, -10, 0), slide(km.BigRight, 10, 0), slide(km.BigUp, 0, 10), slide(km.BigDown, 0, -10),
		key.Do(km.HueLess, func() tea.Cmd { return m.turn(-5) }),
		key.Do(km.HueMore, func() tea.Cmd { return m.turn(5) }),
		key.Do(km.Pick, m.pick),
	}
}

func (m *Picker) stripHandlers(s strip) []key.Handler {
	km := m.km()
	return []key.Handler{
		key.Do(km.Left, func() tea.Cmd { return m.step(s, -1) }),
		key.Do(km.Right, func() tea.Cmd { return m.step(s, 1) }),
		key.Do(km.BigLeft, func() tea.Cmd { return m.step(s, -s.big) }),
		key.Do(km.BigRight, func() tea.Cmd { return m.step(s, s.big) }),
		key.Do(km.First, func() tea.Cmd { return m.move(s.to(0), true) }),
		key.Do(km.Last, func() tea.Cmd { return m.move(s.to(s.high), true) }),
		key.Do(km.Pick, m.pick),
	}
}

func (m *Picker) swatchHandlers() []key.Handler {
	km := m.km()
	move := func(b key.Binding, dx, dy int) key.Handler {
		return key.Do(b, func() tea.Cmd { m.moveCursor(dx, dy); return nil })
	}
	all := len(m.swatches())
	return []key.Handler{
		move(km.Left, -1, 0), move(km.Right, 1, 0), move(km.Up, 0, -1), move(km.Down, 0, 1),
		move(km.First, -all, 0), move(km.Last, all, 0),
		key.Do(km.Take, func() tea.Cmd { return m.take(m.swatchAt()) }),
		key.Do(km.Pick, func() tea.Cmd { return tea.Batch(m.take(m.swatchAt()), m.pick()) }),
	}
}

// swatches returns the colors of the palette and then the recent ones.
func (m *Picker) swatches() []RGB {
	out := slices.Clone(m.colors())
	if m.recent != nil {
		out = append(out, m.recent.colors...)
	}
	return out
}

// colors returns the palette.
func (m *Picker) colors() []RGB {
	switch {
	case m.palette != nil:
		return m.palette
	case m.look == Grid:
		return spectrum
	}
	return m.drawn.Swatches
}

// gridColumns is how many hues, with gray, [spectrum] has.
const gridColumns = 10

// spectrum is the palette of a [Grid] without one: a row for each shade, from
// light to dark, with gray first.
var spectrum = func() []RGB {
	var out []RGB
	for _, l := range []float64{0.92, 0.8, 0.68, 0.56, 0.44, 0.32, 0.2} {
		for i := range gridColumns {
			hue, sat := float64(i-1)*360/(gridColumns-1), 0.75
			if i == 0 {
				hue, sat = 0, 0
			}
			out = append(out, fromHSL(hue, sat, l).rgb())
		}
	}
	return out
}()

// columns returns how many swatches there are to a row in w cells.
func (m *Picker) columns(w int) int {
	n := max((w-1)/swatchCells, 1)
	switch {
	case m.cols > 0:
		n = min(n, m.cols)
	case m.look == Grid && m.palette == nil:
		n = min(n, gridColumns)
	}
	return n
}

// swatchAt returns the index of the swatch that the cursor is on. When the
// swatches get the focus, that's the one of the picker's color, if there is one.
func (m *Picker) swatchAt() int {
	all := m.swatches()
	if m.focus.Holds(m.cursorIn) {
		return min(m.cursor, max(len(all)-1, 0))
	}
	return max(slices.Index(all, m.Value()), 0)
}

// span is a row of swatches, from one index up to another.
type span struct{ from, to int }

// swatchSpans returns the rows of cols swatches. Those after the palette, which
// are the recent colors, start a row of their own.
func swatchSpans(palette, all, cols int) []span {
	var out []span
	from := 0
	for _, end := range [...]int{palette, all} {
		for from < end {
			to := min(from+cols, end)
			out, from = append(out, span{from, to}), to
		}
	}
	return out
}

// moveCursor moves the cursor by dx swatches, or by dy rows.
func (m *Picker) moveCursor(dx, dy int) {
	all := len(m.swatches())
	if all == 0 {
		return
	}
	at := min(max(m.swatchAt()+dx, 0), all-1)
	rows := swatchSpans(len(m.colors()), all, max(m.drawnCols, 1))
	row := slices.IndexFunc(rows, func(r span) bool { return at < r.to })
	if to := row + dy; to >= 0 && to < len(rows) {
		at = min(rows[to].from+at-rows[row].from, rows[to].to-1)
	}
	m.cursor, m.cursorIn = at, m.focus.Session()
}

// take changes the color to that of swatch i.
func (m *Picker) take(i int) tea.Cmd {
	all := m.swatches()
	if i < 0 || i >= len(all) {
		return nil
	}
	m.cursor, m.cursorIn = i, m.focus.Session()
	return m.move(all[i].hsv(m.at), true)
}

// clicked takes the swatch that was clicked. In a [Grid], that also picks it,
// because there's nothing else to adjust.
func (m *Picker) clicked(i int) tea.Cmd {
	cmd := m.take(i)
	if m.look == Grid {
		return tea.Batch(cmd, m.pick())
	}
	return cmd
}

// onDrag returns the handler that has to run when the pointer is dragged to another
// cell. to returns the color of a cell. at returns the cell of the picker's color,
// which isn't changed by a press on it, because it's seldom the exact color of
// the cell. A drag that's canceled brings back the color from before it.
func (m *Picker) onDrag(at func(w, h int) (x, y int), to func(e on.Event) hsv) on.Handler {
	return on.Drag(func(e on.Event) tea.Cmd {
		d := &m.drag
		if e.Canceled {
			if !d.on { // it was disabled meanwhile
				return nil
			}
			moved := d.moved
			m.at = d.was // also if only the hue of a gray moved
			*d = drag{}
			m.sync()
			switch {
			case !moved:
				return nil
			case m.canceled != nil:
				return m.canceled()
			}
			return m.changed(true)
		}
		e.X, e.Y = min(max(e.X, 0), e.W-1), min(max(e.Y, 0), e.H-1)
		var cmd tea.Cmd
		if !d.on {
			x, y := at(e.W, e.H)
			*d = drag{on: true, x: x, y: y, was: m.at}
		}
		if e.X != d.x || e.Y != d.y {
			d.x, d.y = e.X, e.Y
			was := m.Value()
			cmd = m.move(to(e), false)
			d.moved = d.moved || m.Value() != was
		}
		if !e.Done {
			return cmd
		}
		moved := d.moved
		*d = drag{}
		if moved {
			return m.changed(true)
		}
		return nil
	})
}

// HandleKey handles key press k while the picker has the focus, and reports whether
// it used it. f is the frame on screen. It's for a program that routes keys itself
// instead of with [bloom.Root.Update].
func (m *Picker) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	for _, e := range m.inputs {
		if e.field.Focused() {
			return e.field.HandleKey(k, f)
		}
	}
	return key.Run(k, m.handlers()...)
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen. Pass it every message, after [bloom.Root.Update] has handled it: it takes
// text that's pasted into an input, and notices when the focus leaves one. It
// ignores key presses, which reach the picker's nodes through Root.Update or
// [Picker.HandleKey].
func (m *Picker) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	for _, e := range m.inputs {
		cmd, ok := e.field.Update(msg, f)
		cmds, used = append(cmds, cmd), used || ok
	}
	if !m.focus.Holds(m.seen) {
		m.sync() // what was typed only in part goes back to the color
		m.seen = m.focus.Session()
	}
	return tea.Batch(cmds...), used
}
