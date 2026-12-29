// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// maxWhole is the largest number up to which a float64 holds every whole
// number. It bounds a [Number] that has no bounds of its own.
const maxWhole = 1<<53 - 1

// A button that's held down steps again after holdDelay, and then every
// holdEvery.
const (
	holdDelay = 400 * time.Millisecond
	holdEvery = 60 * time.Millisecond
)

// NumberChangeMsg reports that the user changed a [Number]. The input sends
// it when [Number.OnChange] isn't set.
type NumberChangeMsg struct {
	// ID is the input's ID.
	ID    bloom.ID
	Value float64
}

// NumberSubmitMsg reports that a valid number was submitted. The input sends
// it when [Number.OnSubmit] isn't set.
type NumberSubmitMsg struct {
	// ID is the input's ID.
	ID    bloom.ID
	Value float64
}

// holdMsg is the timer of a held button. seq is the hold it belongs to.
type holdMsg struct {
	n   *Number
	seq int
}

// Number is an input for a number, which can be typed, or stepped with keys,
// buttons, the wheel or a drag. Make one with [NewNumber].
type Number struct {
	field

	keys   key.Keys[NumberKeyMap]
	styles styled.Styles[NumberStyles]

	stepper Stepper
	suffix  string
	group   string // goes between thousands
	width   int
	track   int

	v       float64 // as it was set; Value fits it to the bounds and the precision
	lo, hi  float64
	by, big float64 // big is 0 for ten times by
	places  int     // how many digits go after the decimal point
	exact   bool    // Precision set places, rather than Step
	valid   func(v float64) error
	onStep  func(NumberChangeMsg) tea.Cmd
	onEnter func(NumberSubmitMsg) tea.Cmd

	// While draft is set and the focus hasn't moved since session, the text is
	// being edited, and the editor holds what's typed. Otherwise the editor
	// holds the value with all of it selected, so that typing replaces it.
	// before is the value from before the edit.
	draft   bool
	session bloom.FocusSession
	before  float64

	hold    float64 // what the held button adds with each step; 0 if none is held
	holdSeq int
	holdOff bool // the pointer has left the held button

	scrubAt float64 // the value a drag across the number is at, which can be past the bounds
	scrubX  int
}

// NewNumber returns an input for a whole number, with the default styles and
// keys. It's at 0, steps by 1, and has no bounds. It starts focused.
func NewNumber() *Number {
	m := &Number{
		field: newField("number", textedit.New()),
		keys:  key.NewKeys(DefaultNumberKeyMap()),
		lo:    -maxWhole,
		hi:    maxWhole,
		by:    1,
	}
	m.styles = styled.New(func(sc style.Scope) NumberStyles { return NumberStylesFor(sc, m.look, m.stepper) })
	m.ed.Restrict(isNumeric).Accept(partial.MatchString).KeyMap(m.keys.Get().Edit)
	m.validate = func(string) error {
		if m.valid == nil {
			return nil
		}
		return m.valid(m.Value())
	}
	// What's typed is rewritten when the edit ends, which mustn't drop the
	// error of a number that's still the same.
	m.errKey = func() string { return m.text(m.Value()) }
	m.rest()
	return m
}

// SetID sets the input's ID, replacing the one [NewNumber] made. Use it to
// give the input an ID that the program can focus with [bloom.Focus].
func (m *Number) SetID(id bloom.ID) *Number { m.id = id; return m }

// Editor returns the model of the text being edited. Use it to move the
// caret, to select, and to set how cutting and pasting reach the clipboard.
func (m *Number) Editor() *textedit.Model { return m.ed }

// Look sets how the input's field is framed. The default is [Inset].
func (m *Number) Look(l Look) *Number { m.look = l; m.styles.Reset(); return m }

// Stepper sets which buttons step the number, and where they go. The default
// is [Sides].
func (m *Number) Stepper(s Stepper) *Number { m.stepper = s; m.styles.Reset(); return m }

// Styles sets how the input looks, whatever the theme. It replaces the
// styles made from [Number.Look] and [Number.Stepper].
func (m *Number) Styles(s NumberStyles) *Number { m.styles.Set(s); return m }

// StylesFunc sets fn to return the input's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]). They replace the styles
// made from [Number.Look] and [Number.Stepper].
//
// fn runs each time the input is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Number) StylesFunc(fn func(sc style.Scope) NumberStyles) *Number {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the input handles.
func (m *Number) KeyMap(km NumberKeyMap) *Number {
	m.keys.Set(km)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// Rebind has the input look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Number) Rebind(lk key.Lookup) *Number {
	m.keys.Use(lk)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// km returns the keys in effect. If the key lookup changed them, it first
// passes the editing keys on to the editor.
func (m *Number) km() *NumberKeyMap {
	if m.keys.Sync() {
		m.ed.KeyMap(m.keys.Get().Edit)
	}
	return m.keys.Get()
}

// Label sets the input's label. It goes on the top edge of a field with a
// top border, as in the [Boxed] look, and otherwise before the field.
func (m *Number) Label(s string) *Number { m.label = s; return m }

// Suffix sets the text after the number, for example a unit such as "ms".
func (m *Number) Suffix(s string) *Number { m.suffix = s; return m }

// Width sets how many cells wide the number is, without the frame, the
// buttons and the suffix around it. With zero, the default, it fits the
// widest number between the bounds. Without two bounds, it's at least eight
// cells, or as wide as the number in the [Inline] look. In a wider one, the
// number and its suffix go where [NumberStyles].Align puts them, which is the
// center when there's a button on each side.
//
// In less room, the track goes first, then the suffix, then the buttons.
func (m *Number) Width(cells int) *Number { m.width = max(cells, 0); return m }

// Track puts a track of the given width after the field, which shows how far
// the number is from the smallest to the largest. A drag along the track, or
// a click on it, sets the number. It shows only with both [Number.Min] and
// [Number.Max] set. Zero, the default, shows none.
func (m *Number) Track(cells int) *Number { m.track = max(cells, 0); return m }

// Thousands sets what goes between the thousands of the number while it
// isn't being edited, for example "," for 1,250. The default is nothing,
// which suits numbers that aren't amounts, such as a port or a year.
func (m *Number) Thousands(sep string) *Number { m.group = sep; return m }

// Min sets the smallest number the input takes. A smaller one becomes it.
func (m *Number) Min(v float64) *Number { return m.with(func() { m.lo = max(v, -maxWhole) }) }

// Max sets the largest number the input takes. A larger one becomes it.
func (m *Number) Max(v float64) *Number { return m.with(func() { m.hi = min(v, maxWhole) }) }

// Step sets how much a step adds or takes away. The default is 1.
func (m *Number) Step(by float64) *Number {
	return m.with(func() {
		if by = math.Abs(by); by > 0 && by <= maxWhole {
			m.by = by
			if !m.exact {
				_, frac, _ := strings.Cut(strconv.FormatFloat(by, 'f', -1, 64), ".")
				m.places = min(len(frac), 15)
			}
		}
	})
}

// BigStep sets how much a big step adds or takes away, such as shift+up. The
// default is ten times [Number.Step].
func (m *Number) BigStep(by float64) *Number { m.big = math.Abs(by); return m }

// Precision sets how many digits go after the decimal point. Numbers are
// rounded to it, including one that's typed with more. By default there are as
// many as [Number.Step] has, so a step of 0.05 makes it 2. The bounds shouldn't
// have more digits than that, because a number at a bound isn't rounded.
func (m *Number) Precision(digits int) *Number {
	return m.with(func() { m.places, m.exact = min(max(digits, 0), 15), true })
}

// with runs set, which changes what the value is fitted to, and then shows
// the value again.
func (m *Number) with(set func()) *Number {
	set()
	if !m.draft {
		m.rest()
	}
	m.check()
	return m
}

// Validate sets fn to check the number as it changes, for what the bounds
// can't say, for example that it's a power of two. Its error first shows
// under the field when the focus leaves after a change, or when the number is
// submitted. From then on it's kept up to date.
//
// fn runs with each change, so it should be quick. For checks that take time,
// use [Number.SetErr].
func (m *Number) Validate(fn func(v float64) error) *Number {
	m.valid = fn
	m.check()
	return m
}

// SetErr sets the number's error and shows it. Use it for the result of a
// check that takes time. The error lasts until the number next changes, or
// until [Number.SetValue] sets it.
func (m *Number) SetErr(err error) *Number { m.setErr(err); return m }

// Disabled sets whether the input is disabled. A disabled input can't be
// focused or changed.
func (m *Number) Disabled(disabled bool) *Number {
	m.disable(disabled)
	if disabled {
		m.hold = 0
		m.rest()
	}
	return m
}

// OnChange sets fn to run each time the user changes the number. Without it,
// the input sends a [NumberChangeMsg].
func (m *Number) OnChange(fn func(NumberChangeMsg) tea.Cmd) *Number { m.onStep = fn; return m }

// OnSubmit sets fn to run when the [NumberKeyMap] Submit key is pressed and
// the number is valid. Without it, the input sends a [NumberSubmitMsg].
func (m *Number) OnSubmit(fn func(NumberSubmitMsg) tea.Cmd) *Number { m.onEnter = fn; return m }

// Keys sets the program's own handlers on the input's node, after the
// input's own. They get only keys that the input doesn't use, and only while
// it has focus. Calling Keys again replaces them.
func (m *Number) Keys(hs ...key.Handler) *Number { m.extra = hs; return m }

// FocusFrom has the input take its focus from f, the model's focus, as
// [Text.FocusFrom] does.
func (m *Number) FocusFrom(f *bloom.Focus) *Number { m.focus = f; return m }

// Blur takes the focus from the input.
func (m *Number) Blur() {
	m.field.Blur()
	m.rest()
}

// Value returns the number. It's always within the bounds and rounded to the
// precision, even while something else is being typed.
func (m *Number) Value() float64 { return m.fit(m.v) }

// SetValue sets the number, and ends any edit of it. It doesn't send a
// [NumberChangeMsg]. Setting the number that the input already has leaves
// what's being typed alone, so a program can set it from its own state after
// each change.
func (m *Number) SetValue(v float64) *Number {
	if math.IsNaN(v) {
		return m
	}
	same := m.fit(v) == m.Value()
	m.v = v
	if !same || !m.drafting() {
		m.rest()
	}
	m.errFor = nil // setting a value drops SetErr's error, even if the value is the same
	m.check()
	return m
}

// fit rounds v to the precision and brings it within the bounds.
func (m *Number) fit(v float64) float64 {
	v = max(min(v, m.hi), m.lo)
	if m.places == 0 {
		return max(min(math.Round(v), m.hi), m.lo) + 0 // adding 0 turns -0 into 0
	}
	// Round in decimal, as the number is shown. Multiplying by a power of ten
	// would add an error of its own.
	r, _ := strconv.ParseFloat(m.text(v), 64) // text always makes a number
	return max(min(r, m.hi), m.lo) + 0
}

// text returns v as it's typed, without separators.
func (m *Number) text(v float64) string { return strconv.FormatFloat(v, 'f', m.places, 64) }

// grouped returns s, which text made, with separators between its thousands.
func (m *Number) grouped(s string) string {
	if m.group == "" {
		return s
	}
	digits := strings.TrimPrefix(s, "-")
	whole, frac, point := strings.Cut(digits, ".")
	var b strings.Builder
	b.WriteString(s[:len(s)-len(digits)])
	for i := range len(whole) {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(m.group)
		}
		b.WriteByte(whole[i])
	}
	if point {
		b.WriteString("." + frac)
	}
	return b.String()
}

// isNumeric reports whether r can be in a number's text. Any number can be
// typed, whatever the bounds and the precision, and the value is then fitted
// to them. If characters were dropped instead, typing 2.5 in an input for
// whole numbers would make it 25.
func isNumeric(r rune) bool { return IsDigit(r) || r == '.' || r == '-' }

// partial matches a number, and the start of one.
var partial = regexp.MustCompile(`^-?\d{0,16}(\.\d{0,16})?$`)

// numbers finds a number in text that's pasted, once it has no separators.
var numbers = regexp.MustCompile(`-?(\d+(\.\d*)?|\.\d+)([eE][-+]?\d+)?`)

// pasted returns the number in s, such as 1250 for "$1,250 per month", as it's
// typed. If there's none, it returns "".
func (m *Number) pasted(s string) string {
	seps := []string{"−", "-", ",", "", "_", "", "'", ""}
	if m.group != "" {
		seps = append([]string{m.group, ""}, seps...)
	}
	s = numbers.FindString(strings.NewReplacer(seps...).Replace(ansi.Strip(s)))
	if !strings.ContainsAny(s, "eE") {
		return s
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// drafting reports whether the text is being edited. That ends when the focus
// moves, which nothing tells the input about.
func (m *Number) drafting() bool {
	if m.focus != nil {
		return m.draft && m.focus.Holds(m.session)
	}
	return m.draft && m.focused
}

// rest ends an edit, and puts the value in the editor with all of it
// selected.
func (m *Number) rest() {
	m.draft = false
	m.ed.Reset(m.text(m.Value()))
	m.ed.SelectAll()
}

// settle ends an edit that the focus has left.
func (m *Number) settle() {
	if !m.drafting() {
		m.rest()
	}
}

// begin starts an edit, if none has started.
func (m *Number) begin() {
	if m.draft {
		return
	}
	m.draft, m.before, m.pos = true, m.Value(), bloom.ViewportPos{}
	if m.focus != nil {
		m.session = m.focus.Session()
	}
}

// set ends any edit, changes the number for the user, and reports the change.
func (m *Number) set(v float64) tea.Cmd {
	was := m.Value()
	m.v = m.fit(v)
	m.rest()
	return m.report(was)
}

// report reports a change that the user made, if the number is no longer was.
func (m *Number) report(was float64) tea.Cmd {
	if m.v == was {
		return nil
	}
	m.touched()
	msg := NumberChangeMsg{ID: m.id, Value: m.v}
	if m.onStep != nil {
		return m.onStep(msg)
	}
	return func() tea.Msg { return msg }
}

// typed sets the number to what's typed. While that isn't a number, for
// example because it's empty, the number is what it was before the edit.
func (m *Number) typed() tea.Cmd {
	v, err := strconv.ParseFloat(m.ed.Value(), 64)
	if err != nil {
		v = m.before
	}
	was := m.Value()
	m.v = m.fit(v)
	return m.report(was)
}

// step ends any edit, and adds by to the number.
func (m *Number) step(by float64) tea.Cmd { return m.set(m.Value() + by) }

// StepBy adds n steps to the number as the user does, or takes them away if n
// is negative, and reports the change.
func (m *Number) StepBy(n int) tea.Cmd {
	if m.disabled {
		return nil
	}
	return m.step(float64(n) * m.by)
}

func (m *Number) bigStep() float64 {
	if m.big > 0 {
		return m.big
	}
	return 10 * m.by
}

// stuck reports whether a step in the direction of by would change nothing,
// because the number is already at that bound.
func (m *Number) stuck(by float64) bool {
	v := m.Value()
	return by > 0 && v >= m.fit(m.hi) || by < 0 && v <= m.fit(m.lo)
}

func (m *Number) submit() tea.Cmd {
	m.rest()
	if m.Check() != nil {
		return nil
	}
	msg := NumberSubmitMsg{ID: m.id, Value: m.Value()}
	if m.onEnter != nil {
		return m.onEnter(msg)
	}
	return func() tea.Msg { return msg }
}

// cancel ends an edit, and brings back the number from before it.
func (m *Number) cancel() tea.Cmd { return m.set(m.before) }

// Update handles a message, and reports whether it used msg. f is the frame
// on screen, which tells how the input was drawn. Pass it every message.
//
// It handles the timer of a button that's held down. While the input has
// focus, it also handles text pasted by the terminal, and the clipboard's
// text that the paste key asked for. It ignores key presses, which reach the
// input's node through [bloom.Root.Update] or [Number.HandleKey].
func (m *Number) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if msg, ok := msg.(holdMsg); ok && msg.n == m {
		return m.held(msg), true
	}
	if !m.Focused() {
		return nil, false
	}
	switch p := msg.(type) {
	case tea.PasteMsg:
		p.Content = m.pasted(p.Content)
		msg = p
	case tea.ClipboardMsg:
		p.Content = m.pasted(p.Content)
		msg = p
	default:
		return nil, false
	}
	m.settle()
	before := m.ed.Version()
	cmd, used := m.ed.Update(msg)
	if !used || m.ed.Version() == before {
		return cmd, used
	}
	return tea.Batch(cmd, m.after(func() *bloom.Frame { return f })(true)), true
}

// HandleKey handles key press k while the input has focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a program
// that routes keys itself instead of with [bloom.Root.Update]. It leaves keys
// it doesn't use to the caller.
func (m *Number) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f }, m.styles.Get().Stepper == Arrows)...)
}

// handlers returns the input's bindings, for its node. frame returns the
// frame on screen, which is used to keep the caret in sight. arrows is whether
// the stepper is [Arrows].
func (m *Number) handlers(frame func() *bloom.Frame, arrows bool) []key.Handler {
	km := m.km()
	after := m.after(frame)
	resting := func() bool { return !m.drafting() }
	do := func(b key.Binding, dir float64, big bool) key.Handler {
		return key.Do(b, func() tea.Cmd {
			if big {
				return m.step(dir * m.bigStep())
			}
			return m.step(dir * m.by)
		})
	}

	hs := []key.Handler{
		// With arrows, letters are left to the nodes around the input, such as
		// a list that moves with j and k.
		key.Captures(key.CaptureText).When(func() bool { return !arrows || m.drafting() }),
		// Before the bindings below, so that whether each is active depends on
		// the number, and not on an edit the focus has left.
		key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) { m.settle(); return nil, false }),
		key.Do(km.Submit, m.submit),
		key.Do(km.Cancel, m.cancel).When(m.drafting),
	}
	if arrows {
		// Once a number is being typed, left and right move the caret.
		hs = append(hs,
			do(km.Left, -1, false).When(resting), do(km.Right, 1, false).When(resting),
			do(km.BigLeft, -1, true).When(resting), do(km.BigRight, 1, true).When(resting),
		)
	} else {
		hs = append(hs,
			do(km.Up, 1, false), do(km.Down, -1, false),
			do(km.BigUp, 1, true), do(km.BigDown, -1, true),
		)
	}
	hs = append(hs, key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
		switch {
		case !key.IsText(msg):
			return nil, false
		case !strings.ContainsFunc(msg.Text, isNumeric):
			return nil, !arrows || m.drafting()
		case !m.ed.Insert(msg.Text):
			return nil, true
		}
		return after(true), true
	}))
	for _, h := range m.ed.Handlers(after) {
		b, ok := h.Binding()
		if !ok {
			continue // typing, which is handled above
		}
		// Help and other things that run a binding by its ID skip the Func
		// that calls settle, so call it here too.
		hs = append(hs, key.Do(b, func() tea.Cmd {
			m.settle()
			cmd, _ := h.Run()
			return cmd
		}).When(h.Active))
	}
	return append(hs, m.extra...)
}

// after returns the function to run after a key or a paste does something in
// the editor.
func (m *Number) after(frame func() *bloom.Frame) func(changed bool) tea.Cmd {
	return func(changed bool) tea.Cmd {
		m.begin()
		m.scroll(frame())
		if !changed {
			return nil
		}
		return m.typed()
	}
}

// amount returns how much a step with the mouse adds in direction dir. It's
// a big step with a modifier held. Many terminals keep shift for selecting
// text, so ctrl and alt work too.
func (m *Number) amount(e on.Event, dir float64) float64 {
	if e.Msg != nil && e.Msg.Mouse().Mod&(tea.ModShift|tea.ModCtrl|tea.ModAlt) != 0 {
		return dir * m.bigStep()
	}
	return dir * m.by
}

// press returns the handler of the button that steps in direction dir. It
// steps when the mouse button goes down, and again while it's held there.
func (m *Number) press(dir float64) func(on.Event) tea.Cmd {
	return func(e on.Event) tea.Cmd {
		switch {
		case e.Done:
			m.hold = 0
			return nil
		case m.hold != 0:
			m.holdOff = !e.Inside
			return nil
		}
		m.clicked()
		m.hold, m.holdOff = m.amount(e, dir), false
		m.holdSeq++
		return tea.Batch(m.step(m.hold), m.holdFor(holdDelay))
	}
}

func (m *Number) holdFor(d time.Duration) tea.Cmd {
	msg := holdMsg{n: m, seq: m.holdSeq}
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// held steps again for a held button.
func (m *Number) held(msg holdMsg) tea.Cmd {
	switch {
	case m.hold == 0 || msg.seq != m.holdSeq:
		return nil
	case m.holdOff:
		return m.holdFor(holdEvery)
	case m.stuck(m.hold):
		return nil
	}
	return tea.Batch(m.step(m.hold), m.holdFor(holdEvery))
}

// scrub steps the number as the pointer is dragged across it, once for each
// cell.
func (m *Number) scrub(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseClickMsg); ok { // the drag starts here
		m.scrubAt, m.scrubX = m.Value(), e.Screen.X
	}
	dx := e.Screen.X - m.scrubX
	m.scrubX = e.Screen.X
	if dx == 0 {
		return nil
	}
	m.clicked()
	m.scrubAt += m.amount(e, float64(dx))
	return m.set(m.scrubAt)
}

// slide sets the number to where the pointer is on the track, on the nearest
// step from the smallest number.
func (m *Number) slide(e on.Event) tea.Cmd {
	if e.Done {
		return nil
	}
	m.clicked()
	at := float64(min(max(e.X, 0), e.W-1)) / float64(max(e.W-1, 1))
	if at >= 1 {
		return m.set(m.hi)
	}
	return m.set(m.lo + math.Round(at*(m.hi-m.lo)/m.by)*m.by)
}

// onWheel steps the number, while the input has focus. Otherwise, scrolling
// past the input would change it.
func (m *Number) onWheel(dx, dy int) tea.Cmd {
	by := float64(dx-dy) * m.by
	if !m.Focused() || m.stuck(by) {
		return on.Pass
	}
	return m.step(by)
}

// edit starts an edit with the caret before the character at column x of the
// number as it's shown.
func (m *Number) edit(x int) {
	m.clicked()
	m.settle()
	m.begin()
	raw := m.ed.Value()
	shown, col := m.grouped(raw), 0
	for i := 0; i < len(shown) && col < len(raw) && x > 0; {
		if m.group != "" && strings.HasPrefix(shown[i:], m.group) && shown[i] != raw[col] {
			i += len(m.group)
			x -= ansi.StringWidth(m.group)
			continue
		}
		i, col, x = i+1, col+1, x-1
	}
	m.ed.SetCursor(bloom.Pos{Col: col}, false)
}
