// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"math"

	"bloomfx.dev/petals/internal/decimal"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// RatingMsg is sent when the user changes a rating that has no
// [Rating.OnChange].
type RatingMsg struct {
	// ID is the ID of the rating.
	ID bloom.ID
	// Value is the new score, or 0 if the user cleared it.
	Value float64
}

// Rating is a score shown as a row of symbols, such as stars. The user picks
// one, or it only shows one, for example an average. Make one with
// [NewRating].
type Rating struct {
	id     bloom.ID
	styles styled.Styles[RatingStyles]
	look   RatingLook
	tone   style.Tone
	toned  bool // tone was set, in place of the look's own
	keys   key.Keys[RatingKeyMap]

	most      int
	half      bool
	readOnly  bool
	disabled  bool
	showValue bool
	count     int // negative shows none
	format    func(v float64) string

	at float64 // the score as it was set; Value fits it to the bounds and steps

	focus   *bloom.Focus
	focused bool
	hover   float64     // the score that a click would give, or 0 for none
	method  ansi.Method // how the terminal measures text, as of the last layout

	onChange func(RatingMsg) tea.Cmd
}

// NewRating returns a rating out of 5 stars, in whole steps, with the default
// styles and keys. It starts at 0, which means that there's no score yet.
func NewRating() *Rating {
	m := &Rating{
		id:    bloom.NewID("rating"),
		keys:  key.NewKeys(DefaultRatingKeyMap()),
		most:  5,
		count: -1,
	}
	m.styles = styled.New(func(sc style.Scope) RatingStyles {
		tone := m.look.Tone()
		if m.toned {
			tone = m.tone
		}
		return RatingStylesFor(sc, m.look, tone)
	})
	return m
}

// ID returns the rating's ID. It's the ID of the rating's node in the frame,
// which takes focus.
func (m *Rating) ID() bloom.ID { return m.id }

// SetID sets the rating's ID, in place of the one it was made with. Use it
// to give the rating an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Rating) SetID(id bloom.ID) *Rating { m.id = id; return m }

// Max sets how many symbols there are, which is also the highest score. The
// default is 5, and the least is 1.
func (m *Rating) Max(n int) *Rating { m.most = max(n, 1); return m }

// Half sets whether the user can pick half a symbol. The symbols are then
// a cell apart, unless they're wider than a cell, so that the pointer has
// a place for each half. A [Rating.ReadOnly] one shows halves without it.
func (m *Rating) Half(half bool) *Rating { m.half = half; return m }

// ReadOnly sets whether the rating only shows a score, for example an
// average. It then takes no focus, keys or clicks, but isn't dimmed. The
// score can be any number up to [Rating.Max], and is drawn to the nearest
// half.
//
// In a form, put a read-only rating in the form's content rather than in
// a field, because a field has to take the focus.
func (m *Rating) ReadOnly(readOnly bool) *Rating {
	m.readOnly = readOnly
	if readOnly {
		m.release()
	}
	return m
}

// ShowValue sets whether the score shows after the symbols. While the
// pointer is over them, that's the score a click would give. The default is
// not to.
func (m *Rating) ShowValue(show bool) *Rating { m.showValue = show; return m }

// Format sets fn to write a score, for [Rating.ShowValue], for example as
// "3 of 5" or "good". It's given 0 while there's no score. By default,
// a score has one decimal if it's [Rating.ReadOnly] or has [Rating.Half]
// steps, and none otherwise.
func (m *Rating) Format(fn func(v float64) string) *Rating { m.format = fn; return m }

// Count shows how many scores an average is of, after the rest, as
// "(1,284)". A negative n shows none, which is the default.
func (m *Rating) Count(n int) *Rating { m.count = n; return m }

// Look sets which symbols the rating is drawn with. The default is [RatingStars].
// For symbols of your own, set [RatingStyles.Glyphs].
func (m *Rating) Look(l RatingLook) *Rating { m.look = l; return m.restyle() }

// Tone sets the tone of the filled symbols. The default is the
// [RatingLook.Tone] of the rating's look.
func (m *Rating) Tone(t style.Tone) *Rating {
	m.tone, m.toned = t, true
	return m.restyle()
}

func (m *Rating) restyle() *Rating { m.styles.Reset(); return m }

// Styles sets how the rating looks, whatever the theme. It replaces the
// styles of its [Rating.Look] and [Rating.Tone].
func (m *Rating) Styles(s RatingStyles) *Rating { m.styles.Set(s); return m }

// StylesFunc sets fn to return the rating's styles, in place of those of its
// [Rating.Look] and [Rating.Tone]. The scope passed to fn is for the theme
// and the layer the rating is drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the rating is drawn. If the styles are slow to make,
// keep them until what they're made from changes.
func (m *Rating) StylesFunc(fn func(sc style.Scope) RatingStyles) *Rating {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the rating handles while it has focus.
func (m *Rating) KeyMap(km RatingKeyMap) *Rating { m.keys.Set(km); return m }

// Rebind makes the rating look up the keys of its [RatingKeyMap] by ID in
// lk, for example in the user's keymap.
func (m *Rating) Rebind(lk key.Lookup) *Rating { m.keys.Use(lk); return m }

// Disabled stops the rating from being changed or taking focus, and dims it.
func (m *Rating) Disabled(disabled bool) *Rating {
	m.disabled = disabled
	if disabled {
		m.release()
	}
	return m
}

// IsDisabled reports whether the rating is disabled.
func (m *Rating) IsDisabled() bool { return m.disabled }

// changeable reports whether the user can change the rating.
func (m *Rating) changeable() bool { return !m.disabled && !m.readOnly }

// release lets go of the pointer and the focus, for when the rating stops
// taking input.
func (m *Rating) release() {
	m.hover = 0
	m.Blur()
}

// OnChange sets fn to run each time the user changes the rating. Without it,
// the rating sends a [RatingMsg].
func (m *Rating) OnChange(fn func(RatingMsg) tea.Cmd) *Rating { m.onChange = fn; return m }

// FocusFrom makes the rating take its focus from f, the model's focus. The
// rating is then focused while f has its ID, and with [bloom.WithFocus], tab
// and a click can focus it.
//
// Without FocusFrom, the rating keeps its own focus, which [Rating.Focus],
// [Rating.Blur] and a click change. If a node around the rating can take the
// model's focus, the rating is then drawn focused only while the nearest
// such node has that focus (see [bloom.Context.Focus]).
func (m *Rating) FocusFrom(f *bloom.Focus) *Rating { m.focus = f; return m }

// Focus focuses the rating, unless it's disabled or read-only.
func (m *Rating) Focus() tea.Cmd {
	if !m.changeable() {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the rating.
func (m *Rating) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the rating has focus.
func (m *Rating) Focused() bool {
	if !m.changeable() {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Value returns the score, from 0 for none to [Rating.Max]. It's on a step,
// unless the rating is [Rating.ReadOnly].
func (m *Rating) Value() float64 {
	if m.readOnly {
		return min(max(m.at, 0), float64(m.most))
	}
	return m.fit(m.at)
}

// SetValue sets the score, or none with 0. It doesn't run [Rating.OnChange].
func (m *Rating) SetValue(v float64) *Rating {
	if !math.IsNaN(v) {
		m.at = v
	}
	return m
}

// step returns how far apart the scores are that the user can pick.
func (m *Rating) step() float64 {
	if m.half {
		return 0.5
	}
	return 1
}

// fit brings v within the bounds, and onto the nearest step.
func (m *Rating) fit(v float64) float64 {
	v = min(max(v, 0), float64(m.most))
	return math.Round(v/m.step()) * m.step()
}

// Rate sets the score to v as the user does, and sends the change. It does
// nothing if the rating is disabled or read-only.
func (m *Rating) Rate(v float64) tea.Cmd {
	if !m.changeable() || math.IsNaN(v) {
		return nil
	}
	m.hover = 0 // show the score itself, until the pointer moves again
	was := m.Value()
	if m.at = m.fit(v); m.at == was {
		return nil
	}
	msg := RatingMsg{ID: m.id, Value: m.at}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// StepBy adds n steps to the score as the user does, or takes them away if n is negative, and
// sends the change. A step is one symbol, or half of one with [Rating.Half].
func (m *Rating) StepBy(n int) tea.Cmd { return m.Rate(m.Value() + float64(n)*m.step()) }

// text returns v as it's shown.
func (m *Rating) text(v float64) string {
	if m.format != nil {
		return m.format(v)
	}
	places := 0
	if m.half || m.readOnly {
		places = 1
	}
	return decimal.Text(v, places)
}

// HandleKey handles the keys of the rating's [RatingKeyMap] while it has
// focus, as [key.Run] does. It reports whether it used k, so that the owner
// can handle the keys it didn't use. It's for a program that routes keys
// itself rather than with [bloom.Root.Update].
func (m *Rating) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}

// handlers returns the rating's key handlers, for while it has focus.
func (m *Rating) handlers() []key.Handler {
	km := m.keys.Get()
	rate := func(b key.Binding, v func() float64) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.Rate(v()) })
	}
	hs := []key.Handler{
		key.Do(km.Less, func() tea.Cmd { return m.StepBy(-1) }),
		key.Do(km.More, func() tea.Cmd { return m.StepBy(1) }),
		rate(km.Clear, func() float64 { return 0 }),
		rate(km.Max, func() float64 { return float64(m.most) }),
	}
	digits := km.Set.Keys[:min(len(km.Set.Keys), m.most)]
	// Help lists the binding once, for all of its keys that have a score.
	all := km.Set.WithKeys(digits...)
	if all.Help == "" && len(digits) > 1 {
		all = all.WithHelp(key.Format(digits[0]) + "-" + key.Format(digits[len(digits)-1]))
	}
	hs = append(hs, key.Show(all))
	for i, k := range digits {
		hs = append(hs, rate(km.Set.WithKeys(k).WithHidden(), func() float64 { return float64(i + 1) }))
	}
	return hs
}

// onWheel steps the rating, while it has focus. Otherwise, scrolling past
// the rating would change it. A step that changes nothing is passed on.
func (m *Rating) onWheel(dx, dy int) tea.Cmd {
	if !m.Focused() {
		return on.Pass
	}
	was := m.Value()
	cmd := m.StepBy(dx - dy)
	if m.Value() == was {
		return on.Pass
	}
	return cmd
}

// onMove previews the score under the pointer.
func (m *Rating) onMove(st *RatingStyles, e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); ok {
		m.hover = m.scoreAt(st, e.X)
	}
	return on.Pass
}

// onClick picks the score under the pointer, or none if that's the score
// there is.
func (m *Rating) onClick(st *RatingStyles, e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true // with the model's focus, the Root moves it on a click
	}
	v := m.scoreAt(st, e.X)
	if v == m.Value() {
		v = 0
	}
	return m.Rate(v)
}
