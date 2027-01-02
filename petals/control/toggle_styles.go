// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"strconv"

	"bloomfx.dev/petals/feedback"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ToggleLook is how a [Toggle] shows its value: as a checkbox, which is a
// mark before the label, or as a switch, which is a knob that slides along
// a rail.
type ToggleLook uint8

const (
	// Brackets is a checkbox in plain text: "[x]" for checked, "[ ]" for
	// unchecked and "[-]" for mixed.
	Brackets ToggleLook = iota
	// Glyphs is a checkbox drawn with single characters: "☑", "☐" and "⊟".
	Glyphs
	// Rail is a switch drawn as a dot on a line. While it's on, it's "━━━●",
	// with a filled dot on a heavy line, in the tone. While it's off, it's
	// "○───", with a hollow dot on a thin quiet line. Its value shows
	// without color in three ways: where the dot is, whether the dot is
	// filled, and how heavy the line is.
	Rail
	// HeavyRail is a switch drawn as a dot on a heavy line, "━━━●". It's in
	// the tone while it's on, and quiet while it's off.
	HeavyRail
	// Dots is a switch drawn as a dot on a dotted line, "···●". It's in the
	// tone while it's on, and quiet while it's off.
	Dots
	// Square is a switch drawn as a square that slides between brackets,
	// "[  ■]". It's in the tone while it's on.
	Square
	// Round is a switch drawn as a dot that slides between parentheses,
	// "(  ●)". It's in the tone while it's on.
	Round
	// OnOff is a switch drawn as a word on a soft fill, called the well.
	// While it's on, "ON" is at the right, on the tone's fill. While it's
	// off, "OFF" is at the left.
	OnOff
	// Pill is a switch drawn as a dot that slides across a fill with round
	// ends. The fill is the tone's while it's on, and a soft one while it's
	// off. The ends are the powerline glyphs U+E0B6 and U+E0B4. Terminals
	// such as kitty, WezTerm, foot and Ghostty draw them themselves. Others
	// need a font that has them, or other ends in [ToggleStyles], such as
	// "▐" and "▌".
	Pill
)

// String returns the look's name, such as "rail".
func (l ToggleLook) String() string {
	switch l {
	case Brackets:
		return "brackets"
	case Glyphs:
		return "glyphs"
	case Rail:
		return "rail"
	case HeavyRail:
		return "heavyrail"
	case Dots:
		return "dots"
	case Square:
		return "square"
	case Round:
		return "round"
	case OnOff:
		return "onoff"
	case Pill:
		return "pill"
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Switch reports whether the look is a switch, rather than a checkbox.
func (l ToggleLook) Switch() bool { return l >= Rail && l <= Pill }

// ToggleLooks returns every look, from [Brackets] to [Pill].
func ToggleLooks() []ToggleLook {
	return []ToggleLook{Brackets, Glyphs, Rail, HeavyRail, Dots, Square, Round, OnOff, Pill}
}

// ToggleStyles holds how a [Toggle] looks, as a checkbox or a switch. Make
// one for a look and a tone with [ToggleStylesFor].
type ToggleStyles struct {
	// Look is how the toggle shows its value.
	Look ToggleLook

	// On, Off and Mixed are what's drawn for each value:
	//
	//   - For a checkbox, they are its marks, for example "[x]", "[ ]" and
	//     "[-]". Narrower marks are padded to the width of the widest.
	//   - For a switch, they are its knob, one cell wide, for example "●",
	//     "○" and "◐".
	//   - For [OnOff], they are its words, for example "ON" and "OFF".
	On, Off, Mixed string

	// Open and Close are the ends of a switch, for example "[" and "]",
	// drawn in Bracket. Empty draws none.
	Open, Close string
	Bracket     lipgloss.Style
	// Caps draws Open and Close in the color of the rail's fill, in place of
	// Bracket, so that they shape the ends of the fill. It's for ends such as
	// the half circles of [Pill].
	Caps bool
	// RailOn and RailOff are the character that fills a switch's rail, for
	// example "━" and "─". Each is one cell wide. RailOn is drawn behind the
	// knob while the switch is on. RailOff is drawn everywhere else.
	RailOn, RailOff string
	// Width is how many cells wide a switch's rail is, including the knob.
	// For [OnOff], it's how many cells the word slides across.
	Width int

	// MarkOn, MarkOff and MarkMixed are the style of a checkbox's mark, or
	// of a switch's rail, for each value. MarkHover replaces MarkOff under
	// the pointer. MarkDisabled replaces all of them if the toggle can't
	// be changed.
	MarkOn, MarkOff, MarkMixed, MarkHover, MarkDisabled lipgloss.Style
	// KnobOn and KnobOff are the style of a switch's knob, or of the word of
	// [OnOff], drawn onto the rail. KnobOff is also used while the switch is
	// mixed. KnobHover replaces KnobOff under the pointer, but only while
	// the switch is off. KnobDisabled replaces all of them if the toggle
	// can't be changed.
	KnobOn, KnobOff, KnobHover, KnobDisabled lipgloss.Style

	// Label is the style of the label, and LabelFocused of the label while
	// the toggle has the keyboard's focus. LabelDisabled is used while the
	// toggle's status keeps it from being changed, and is struck through. A
	// disabled toggle uses it without the strikethrough.
	//
	// Without a label, the focus shows on the mark or the switch:
	// underlined, or italic where it's in reverse video.
	Label, LabelFocused, LabelDisabled lipgloss.Style
	// Detail is the style of the detail under the label, and DetailDisabled
	// of the detail of a toggle that can't be changed.
	Detail, DetailDisabled lipgloss.Style

	// Gap is how many cells there are between the mark and the label.
	Gap int

	// Slide is how a switch's knob moves to its value. By default it's the
	// theme's [style.MotionChange] transition (see [style.Theme.Motion]), if
	// that transition may move. Zero moves the knob at once, and is used
	// when motion is reduced or off.
	Slide style.Transition

	// Marks holds how a [Toggle.Status] marks the toggle: the mark before
	// its label, and whether the toggle is dimmed.
	Marks feedback.Styles
}

// DefaultCheckboxStyles returns the styles of [Brackets] in the
// [style.Primary] tone, on sc.
func DefaultCheckboxStyles(sc style.Scope) ToggleStyles {
	return ToggleStylesFor(sc, Brackets, style.Primary)
}

// DefaultSwitchStyles returns the styles of a [Rail] in the [style.Primary]
// tone, on sc.
func DefaultSwitchStyles(sc style.Scope) ToggleStyles {
	return ToggleStylesFor(sc, Rail, style.Primary)
}

// ToggleStylesFor returns the styles of a toggle drawn as look, on sc, in
// tone t:
//
//   - A checkbox, [Brackets] or [Glyphs], draws its checked and mixed marks
//     in bold in the tone. Its unchecked mark is muted, and takes the tone
//     under the pointer.
//   - A switch with a knob on a rail, [Rail], [HeavyRail], [Dots], [Square]
//     or [Round], draws both in the tone while it's on. Otherwise the rail
//     is in the quiet line's color and the knob is muted, and while it's off
//     the knob takes the tone under the pointer. The switch's ends are in
//     the quiet line's color. None of these looks needs a fill, so each
//     looks the same at any color depth.
//   - [OnOff] is a well of the neutral soft fill. While it's on, "ON" is on
//     the tone's solid fill. While it's off, "OFF" is muted on the well.
//     Where the well doesn't show apart from sc, as with 16 colors, the
//     switch is between brackets instead.
//   - [Pill] is on the tone's solid fill while it's on, and otherwise on the
//     neutral soft fill, with a muted knob. Where the soft fill doesn't show
//     apart from sc, the switch is between parentheses instead of round ends.
//
// A switch's knob slides using the [style.MotionChange] transition. With
// motion reduced or off, it moves at once. Where colors can't show, the mark
// or the position of the knob still tells the values apart.
//
// Neither the focus nor a status that prevents changes is shown by color
// alone. The keyboard's focus underlines the label, as [style.Scope.Tone]
// shows it. A toggle whose status keeps it from being changed is subtle,
// with its label struck through.
func ToggleStylesFor(sc style.Scope, look ToggleLook, t style.Tone) ToggleStyles {
	text, muted, subtle, line := sc.Text(), sc.Muted(), sc.Subtle(), sc.Line()
	tone := sc.ToneText(t)
	s := ToggleStyles{
		Look:           look,
		Label:          text,
		LabelFocused:   style.Focused(text),
		LabelDisabled:  subtle.Strikethrough(true),
		Detail:         muted,
		DetailDisabled: subtle,
		Gap:            1,
		Bracket:        line,
		Marks:          feedback.DefaultStyles(sc),
	}
	if tr := sc.Theme().Motion(style.MotionChange); tr.Move {
		s.Slide = tr
	}

	if !look.Switch() {
		s.MarkOn, s.MarkMixed = tone.Bold(true), tone.Bold(true)
		s.MarkOff, s.MarkHover, s.MarkDisabled = muted, tone, subtle
		s.On, s.Off, s.Mixed = "[x]", "[ ]", "[-]"
		if look == Glyphs {
			s.On, s.Off, s.Mixed = "☑", "☐", "⊟"
		}
		return s
	}

	switch look {
	case OnOff:
		s.onOff(sc, t)
		return s
	case Pill:
		s.pill(sc, t)
		return s
	case Brackets, Glyphs, Rail, HeavyRail, Dots, Square, Round:
	}

	// A knob on a rail is in the tone while the switch is on, and
	// quiet otherwise.
	s.MarkOn, s.MarkOff, s.MarkMixed, s.MarkHover, s.MarkDisabled = tone, line, line, line, subtle
	s.KnobOn, s.KnobOff, s.KnobHover, s.KnobDisabled = tone.Bold(true), muted, tone, subtle
	s.On, s.Off, s.Mixed = "●", "●", "●"
	s.Width = 4
	switch look {
	case Rail:
		s.Off, s.Mixed = "○", "◐"
		s.RailOn, s.RailOff = "━", "─"
	case HeavyRail:
		s.RailOn, s.RailOff = "━", "━"
	case Dots:
		s.RailOn, s.RailOff = "·", "·"
	case Square:
		s.On, s.Off, s.Mixed = "■", "■", "■"
		s.Open, s.Close, s.Width = "[", "]", 3
		s.RailOn, s.RailOff = " ", " "
	case Round:
		s.Open, s.Close, s.Width = "(", ")", 3
		s.RailOn, s.RailOff = " ", " "
	case Brackets, Glyphs, OnOff, Pill:
	}
	return s
}

// onOff sets the styles of an [OnOff] switch, on sc, in tone t.
func (s *ToggleStyles) onOff(sc style.Scope, t style.Tone) {
	s.On, s.Off, s.Mixed = "ON", "OFF", "–"
	s.Width = 1
	s.well(sc, t, "[", "]")
}

// pill sets the styles of a [Pill] switch, on sc, in tone t.
func (s *ToggleStyles) pill(sc style.Scope, t style.Tone) {
	s.On, s.Off, s.Mixed = "●", "●", "●"
	s.RailOn, s.RailOff = " ", " "
	s.Width = 3
	s.Open, s.Close, s.Caps = "\ue0b6", "\ue0b4", true
	s.well(sc, t, "(", ")")
	s.MarkOn = s.KnobOn
}

// well puts a switch in a well of the neutral soft fill on sc, with its knob
// or word on tone t's solid fill while it's on. Where the well wouldn't show,
// the switch goes between open and closing instead.
func (s *ToggleStyles) well(sc style.Scope, t style.Tone, open, closing string) {
	well := sc.Tone(style.Neutral, style.Soft, style.Idle)
	if !sc.SoftShaded(style.Neutral, style.Idle) {
		well = lipgloss.NewStyle()
		s.Open, s.Close, s.Caps = open, closing, false
	}
	s.MarkOn, s.MarkOff, s.MarkMixed, s.MarkHover, s.MarkDisabled = well, well, well, well, well
	s.KnobOn = sc.Tone(t, style.Solid, style.Idle).Bold(true)
	s.KnobOff, s.KnobHover, s.KnobDisabled = sc.Muted(), sc.ToneText(t), sc.Subtle()
}

// wordWidth returns the width of [OnOff]'s word: that of its widest word,
// and one more cell before it.
func (s *ToggleStyles) wordWidth(method ansi.Method) int {
	return max(method.StringWidth(s.On), method.StringWidth(s.Off), method.StringWidth(s.Mixed)) + 1
}

// markWidth returns the width of a checkbox's mark, or of a switch including
// its ends.
func (s *ToggleStyles) markWidth(method ansi.Method) int {
	if !s.Look.Switch() {
		return max(method.StringWidth(s.On), method.StringWidth(s.Off), method.StringWidth(s.Mixed))
	}
	w := method.StringWidth(s.Open) + s.Width + method.StringWidth(s.Close)
	if s.Look == OnOff {
		w += s.wordWidth(method)
	}
	return w
}
