// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// Look is how the items of a toolbar are drawn and joined.
type Look uint8

const (
	// Outline joins the items in one box, three rows tall, with a line
	// between them. An item that is on is filled in the tone.
	Outline Look = iota
	// Solid joins the items on one fill, a row tall. Actions are filled in the
	// tone. Items that can be on have a neutral fill, and take the tone while
	// they are.
	Solid
	// Icons shows only the items' icons, with the labels in their tooltips. An
	// item without an icon shows its label. An item has a fill only while it's
	// on, or under the pointer.
	Icons
)

var lookNames = [...]string{"outline", "solid", "icons"}

// String returns the look's name, such as "outline".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Outline] to [Icons].
func Looks() []Look { return []Look{Outline, Solid, Icons} }

// Styles is how a toolbar looks. Make them from a scope with [DefaultStyles]
// or [StylesFor].
type Styles struct {
	// Look is how the items are joined, and whether they show their labels.
	Look Look

	// These are how the items look, in each state of a button. The keys are
	// only in the tooltips, so the styles of keys aren't used.
	//
	//   - Tool: an action, and the » that opens the items that don't fit.
	//   - Danger: an action that is [Item.Danger].
	//   - Off and On: a [menu.Check] or [menu.Radio] item.
	//   - Arrow: the ▾ beside an [Item.Split] item.
	//
	// An item whose menu is open looks pressed.
	Tool, Danger, Off, On, Arrow control.ButtonStyles

	// Down is the mark of an item that opens a menu, and More opens the items
	// that don't fit.
	Down, More string

	// Sep goes between two items, drawn in SepStyle.
	//
	//   - In the [Outline] look, the Border's own line does.
	//   - In the [Solid] look, it's drawn on the items' fill. Where two fills
	//     differ, the edge where they meet stands in for it. An empty Sep
	//     leaves out both.
	//   - In the [Icons] look, it goes only where there's a [Separator], and
	//     before More.
	Sep      string
	SepStyle lipgloss.Style
	// JoinArrow leaves out the Sep before a split item's Arrow, because the
	// arrow's fill sets it apart.
	JoinArrow bool

	// Border is the box of the [Outline] look, drawn in SepStyle.
	Border lipgloss.Border
	// Gap is the space between two groups in the [Outline] and [Solid] looks.
	Gap int
}

// DefaultStyles returns the styles of the [Outline] look on sc, in the
// [style.Primary] tone.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Outline, style.Primary) }

// StylesFor returns the styles of a toolbar on sc in look l. Tone t is for the
// items that are on, and for the actions of the [Solid] look.
//
// Where the terminal can't show a soft fill, as with 16 colors, an item that is
// on has a solid one, and is in reverse video with no color.
func StylesFor(sc style.Scope, l Look, t style.Tone) Styles {
	quiet := control.ButtonStylesFor(sc, style.Neutral, style.Ghost)
	s := Styles{
		Look:     l,
		Tool:     quiet,
		Danger:   control.ButtonStylesFor(sc, style.Danger, style.Ghost),
		Off:      quiet,
		On:       control.ButtonStylesFor(sc, t, style.Solid),
		Arrow:    quiet,
		Down:     "▾",
		More:     "»",
		Sep:      "│",
		SepStyle: sc.Line(),
		Border:   sc.Theme().Border(),
		Gap:      1,
	}
	switch l {
	case Outline:
	case Solid:
		s.solid(sc, t)
	case Icons:
		s.Sep = " │ "
		if sc.SoftShaded(t, style.Selected) {
			s.On = control.ButtonStylesFor(sc, t, style.Soft)
			s.On.Idle.Face = sc.Tone(t, style.Soft, style.Selected).Padding(0, 1)
			s.On.Focused.Face = sc.Tone(t, style.Soft, style.Selected|style.Focus).Padding(0, 1)
		}
		// The arrow is close to the icon it belongs to.
		each(&s.Arrow, func(lk *control.ButtonLook) { lk.Face = lk.Face.PaddingLeft(0) })
	}
	return s
}

// solid sets the styles of the [Solid] look.
func (s *Styles) solid(sc style.Scope, t style.Tone) {
	s.Tool = s.On
	s.Danger = control.ButtonStylesFor(sc, style.Danger, style.Solid)
	// An item that is off must look different from one that is on, also where
	// both fills are drawn in reverse video.
	s.Off = control.ButtonStylesFor(sc, style.Neutral, style.Solid)
	if blend.Same(blend.FillOf(s.Off.Idle.Face), blend.FillOf(s.On.Idle.Face)) {
		s.Off = control.ButtonStylesFor(sc, style.Neutral, style.Soft)
	}
	s.Arrow = s.Tool
	soft := control.ButtonStylesFor(sc, t, style.Soft)
	if blend.Apart(blend.FillOf(soft.Idle.Face), blend.FillOf(s.Tool.Idle.Face)) {
		s.Arrow, s.JoinArrow = soft, true
	}
}

// button returns how to draw the main part of it.
func (s *Styles) button(it *Item) *control.ButtonStyles {
	switch {
	case it.toggles() && it.On:
		return &s.On
	case it.toggles():
		return &s.Off
	case it.Danger:
		return &s.Danger
	}
	return &s.Tool
}

// lid returns the frame that draws the box of the [Outline] look above and
// below a button.
func (s *Styles) lid() lipgloss.Style {
	return lipgloss.NewStyle().Border(s.Border, true, false).
		BorderForeground(s.SepStyle.GetForeground())
}

// each changes every look of st with fn.
func each(st *control.ButtonStyles, fn func(*control.ButtonLook)) {
	for _, lk := range []*control.ButtonLook{
		&st.Idle, &st.Hover, &st.Focused, &st.FocusedHover, &st.Pressed, &st.Disabled, &st.DisabledFocused,
	} {
		fn(lk)
	}
}

// with adds the attributes of a to st, for drawing text. The focus is marked
// again if an attribute can be what marks it, as an underline is.
func with(st *control.ButtonStyles, a style.Attr, text string) {
	// TODO: draw these on spaces too, once a Lip Gloss release includes
	// https://github.com/charmbracelet/lipgloss/pull/795. Until then, they
	// leave holes in a reversed fill.
	const lines = style.Underline | style.Strikethrough
	spaced := strings.Contains(text, " ")
	each(st, func(lk *control.ButtonLook) {
		f, add := lk.Face, a
		if spaced && f.GetReverse() {
			add &^= lines
		}
		lk.Face = f.Bold(f.GetBold() || add&style.Bold != 0).
			Faint(f.GetFaint() || add&style.Faint != 0).
			Italic(f.GetItalic() || add&style.Italic != 0).
			Underline(f.GetUnderline() || add&style.Underline != 0).
			Reverse(f.GetReverse() || add&style.Reverse != 0).
			Strikethrough(f.GetStrikethrough() || add&style.Strikethrough != 0)
	})
	if a&^(style.Bold|style.Faint) == 0 {
		return
	}
	st.Focused.Face = style.Focused(st.Idle.Face)
	st.FocusedHover.Face = style.Focused(st.Hover.Face)
	st.DisabledFocused.Face = style.Focused(st.Disabled.Face)
}

// seam returns the line between two items of the [Solid] look, whose faces are
// a and b. Between two fills of one color it's Sep, on that fill. Between two
// that differ, the edge where they meet is the line, and is drawn in the
// middle of the cell. Without a fill on either side, it's Sep on its own.
func (s *Styles) seam(a, b lipgloss.Style) (string, lipgloss.Style) {
	ca, cb := blend.FillOf(a), blend.FillOf(b)
	// A fill in reverse video can be in the terminal's own text color.
	fa, fb := a.GetReverse() || style.HasColor(ca), b.GetReverse() || style.HasColor(cb)
	edge := lipgloss.NewStyle()
	switch {
	case !fa && !fb:
		return s.Sep, s.SepStyle
	case fa && fb && blend.Same(ca, cb):
		if ink := a.GetForeground(); !a.GetReverse() && blend.Mixable(ca, ink) {
			return s.Sep, edge.Background(ca).Foreground(blend.Mix(ca, ink, 0.4))
		}
		return s.Sep, a.Bold(false).Underline(false).Italic(false).UnsetPadding()
	case fa && (!fb || style.HasColor(ca)):
		if fb && !style.HasColor(cb) { // drawn as the text of a reversed cell
			return "▌", edge.Background(ca).Reverse(true)
		}
		return "▌", edge.Foreground(ca).Background(cb)
	case fa: // a's fill is the terminal's text color
		return "▐", edge.Background(cb).Reverse(true)
	}
	return "▐", edge.Foreground(cb)
}
