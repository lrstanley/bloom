// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Scope holds a theme's styles for drawing on one layer. With it, text is
// readable on a dialog, and a button stands out from a menu. Get a Scope
// with [Scope.On]. A [Theme] is itself the scope of its background.
//
// Text styles set no background, so text keeps the fill of whatever it is
// drawn on. In bloom, for example, a box's fill shows under its children.
type Scope struct {
	t *Theme
	l Layer
}

// Theme returns the scope's theme.
func (s Scope) Theme() *Theme { return s.t }

// Layer returns the layer the scope draws on.
func (s Scope) Layer() Layer { return s.l }

// On returns the scope for drawing on layer l, in the same theme.
func (s Scope) On(l Layer) Scope { return Scope{t: s.t, l: l} }

func (s Scope) g() *Ground { return s.t.p.On(s.l) }

// Fill returns the style of the layer itself, with its fill and text color.
// For [Background], the fill is the terminal's own unless the palette
// paints it.
func (s Scope) Fill() lipgloss.Style {
	g := s.g()
	return g.Text.fg(g.Fill.bg(lipgloss.NewStyle()))
}

// Text returns the style of body text.
func (s Scope) Text() lipgloss.Style { return s.g().Text.fg(lipgloss.NewStyle()) }

// Muted returns the style of secondary text that is still readable as
// body text.
func (s Scope) Muted() lipgloss.Style { return s.g().Muted.fg(lipgloss.NewStyle()) }

// Subtle returns the style of hints, placeholders and disabled text.
func (s Scope) Subtle() lipgloss.Style { return s.g().Subtle.fg(lipgloss.NewStyle()) }

// Heading returns the style of a title, which is bold body text.
func (s Scope) Heading() lipgloss.Style { return s.Text().Bold(true) }

// Line returns the style of an outline or divider that is drawn as text,
// such as a horizontal rule. For the border of a box, see [Scope.Box].
func (s Scope) Line() lipgloss.Style { return s.g().Line.fg(lipgloss.NewStyle()) }

// LineStrong returns the style of an emphasized line or a scrollbar's thumb.
func (s Scope) LineStrong() lipgloss.Style { return s.g().LineStrong.fg(lipgloss.NewStyle()) }

// ToneText returns the style of text and marks in tone t, such as an error
// message or a check mark for success. For [Neutral], it is muted text.
func (s Scope) ToneText(t Tone) lipgloss.Style {
	if t == Neutral {
		return s.Muted()
	}
	return s.g().Tone(t).Text.fg(lipgloss.NewStyle())
}

// Shaded reports whether the layer's shade alone sets it apart from the
// background. That is false for the background itself, with flat surfaces,
// and at depths that can't show shades, such as 16 colors. A widget that
// needs the layer set apart then draws a line, as [Scope.Box] does.
func (s Scope) Shaded() bool {
	if s.l == Background {
		return false
	}
	return !same(s.g().Fill.Color, s.t.p.Background.Fill.Color)
}

// SoftShaded reports whether the soft fill of tone t, in state st, differs
// from the layer's own fill. That is false at depths that can't show shades,
// such as 16 colors or none. Something that relies on the fill to be
// recognized, such as a keycap or a tag, then needs to be marked in
// another way.
func (s Scope) SoftShaded(t Tone, st State) bool {
	bg := s.Tone(t, Soft, st).GetBackground()
	if !HasColor(bg) {
		return false
	}
	return !same(bg, s.g().Fill.Color)
}

// Box returns the style of a box with the layer's fill, such as a panel or a
// dialog. The widget adds its own padding.
//
// The box always has a border, so it is the same size at any depth. If the
// layer's shade sets the box apart, the border is hidden. Otherwise the
// border is in the primary tone while focused, in the danger tone while
// invalid, and in the color of a normal line in any other state.
func (s Scope) Box(st State) lipgloss.Style {
	if s.Shaded() {
		g := s.g()
		return s.Fill().Border(lipgloss.HiddenBorder()).BorderBackground(g.Fill.Color)
	}
	return s.Frame(Neutral, st)
}

// Frame returns the style of a box whose border shows at every depth, in
// tone t. Use it for a dialog that warns, a toast that confirms, or a window
// with its title on the border. For a border that shows only where the shade
// can't set the box apart, use [Scope.Box].
//
// The border of a [Neutral] frame is in the color of a normal line, or in
// the primary tone while focused. While invalid, the border is in the danger
// tone, whatever t is.
func (s Scope) Frame(t Tone, st State) lipgloss.Style {
	g := s.g()
	line := g.Tone(t).Text.Color
	switch {
	case st.Has(Invalid):
		line = g.Danger.Text.Color
	case t == Neutral && st.Has(Focus):
		line = g.Primary.Text.Color
	case t == Neutral:
		line = g.Line.Color
	}
	box := s.Fill().Border(s.t.set.border)
	if line != nil {
		box = box.BorderForeground(line)
	}
	if g.Fill.Color != nil {
		box = box.BorderBackground(g.Fill.Color)
	}
	return box
}

// Filled returns the text style st with the layer's fill as its background.
// Use it for text that must paint its own cells, such as muted text rendered
// as a separate string. Text styles set no background, and such a string has
// no fill under it to keep. The colors and attributes that st sets
// take precedence.
func (s Scope) Filled(st lipgloss.Style) lipgloss.Style { return Onto(st, s.Fill()) }

// Onto returns the text style st for drawing on fill, which is the style of
// a field or a selected row, for example. The result has the colors and
// attributes that st sets. Everything else comes from fill, including its
// background, but not its padding and margins, which
// [lipgloss.Style.Inherit] leaves out.
//
// For a placeholder in a field, use Onto(sc.Subtle(), sc.Field(st)). The
// other order would keep the field's own text color.
func Onto(st, fill lipgloss.Style) lipgloss.Style { return st.Inherit(fill) }

// HasColor reports whether c is an actual color. It is false for nil and for
// [lipgloss.NoColor]. A style returns those if it has no background, or if
// its role has no color at the theme's depth. A widget that draws a fill can
// check this and use reverse video instead, so that the fill shows at
// any depth.
func HasColor(c color.Color) bool {
	if c == nil {
		return false
	}
	_, none := c.(lipgloss.NoColor)
	return !none
}

// Row returns the fill of a list's row in state st. Set [Focus] in st if the
// list has focus:
//
//   - In a list with focus, a selected row has the selected shade, which
//     changes when the row is hovered.
//   - In a list without focus, a selected row has the hover shade, or the
//     pressed shade when it is hovered or pressed.
//   - Other rows have the hover shade when hovered and the pressed shade
//     when pressed.
//   - A disabled row has no fill.
//
// Text on a selected row is drawn with the scope of [SelectedRow].
func (s Scope) Row(st State) lipgloss.Style {
	g := s.g()
	base := lipgloss.NewStyle()
	switch {
	case st.Has(Disabled):
		return base
	case st.Has(Selected) && st.Has(Focus) && st.Has(Hover):
		return legible(g.SelectedHover.or(g.Selected).bg(base))
	case st.Has(Selected) && st.Has(Focus):
		return legible(g.Selected.bg(base))
	case st.Has(Active), st.Has(Selected) && st.Has(Hover):
		return legible(g.Active.bg(base))
	case st.Has(Selected), st.Has(Hover):
		return legible(g.Hover.bg(base))
	}
	return base
}

// Field returns the style of a text input in state st. The input is inset
// into the layer, with its text on the inset. If the inset doesn't differ
// from the layer, the text is underlined, so that the field can still
// be recognized.
//
// The states show as:
//
//   - [Focus]: the inset takes its focus shade. Where shades can't show, the
//     text is bold, or reversed with no colors. Focus is therefore visible
//     without a border.
//   - [Invalid]: the text is in the danger tone.
//   - [Disabled]: the field isn't inset, and its text is subtle.
//
// Unless the field is disabled, the style also sets a border color, for a
// field that draws a border. It is the color of a normal line, the primary
// tone with Focus, or the danger tone with Invalid. For a placeholder,
// see [Onto].
func (s Scope) Field(st State) lipgloss.Style {
	g := s.g()
	field := lipgloss.NewStyle()
	if st.Has(Disabled) {
		return g.Subtle.fg(field)
	}
	text, line, well := g.OnInset, g.Line, g.Inset
	if st.Has(Focus) {
		line, well = g.Primary.Text, g.InsetFocus.or(g.Inset)
	}
	if st.Has(Invalid) {
		text, line = g.OnInsetDanger, g.Danger.Text
	}
	field = text.fg(well.bg(field))
	if same(g.Inset.Color, g.Fill.Color) {
		field = field.Underline(true)
	}
	if line.Color != nil {
		field = field.BorderForeground(line.Color)
	}
	return legible(field)
}

// Tone returns the style of a part in tone t, drawn as variant v, in state
// st. It is the central method of this package. Buttons, badges, tabs and
// alerts all use it, so that a palette restyles all of them at once.
//
//	save := t.Tone(style.Primary, style.Solid, style.Idle)
//	saveHover := t.Tone(style.Primary, style.Solid, style.Hover)
//	remove := t.On(style.Raised).Tone(style.Danger, style.Soft, style.Focus)
//
// The states show as:
//
//   - [Hover] and [Active]: a solid or soft fill takes a step toward the
//     text. An outline or ghost takes the layer's hover or pressed shade. A
//     link turns bold.
//   - [Selected]: the same as Active, except that an outline or ghost takes
//     the layer's selected shade.
//   - [Focus]: the text is underlined, or marked in another way if it
//     already is (see [Focused]), so focus shows on top of any other state.
//     An outline is also bold, and the border of a neutral outline takes the
//     primary tone.
//   - [Disabled]: the text is subtle. A solid or soft variant has the soft
//     fill. Disabled wins over the other states.
//   - [Invalid]: the tone is [Danger], whatever t is.
//
// Below 256 colors, a solid fill is the terminal's own color in reverse
// video. It takes the color's other brightness when hovered. Where a fill
// can't change, the palette's attributes show the state instead: a hovered
// part is underlined, and a pressed one is also bold.
//
// A reversed style is italic instead of underlined, because Lip Gloss
// doesn't reverse the spaces of underlined text.
//
// An outline sets the color of its border. The widget decides whether to
// draw the border, with [lipgloss.Style.Border].
func (s Scope) Tone(t Tone, v Variant, st State) lipgloss.Style {
	if st.Has(Invalid) {
		t = Danger
	}
	var out lipgloss.Style
	switch {
	case st.Has(Disabled):
		return legible(s.disabled(t, v))
	case v == Solid:
		out = s.solid(t, st)
	case v == Soft:
		out = s.soft(t, st)
	case v == Outline, v == Ghost:
		out = s.lined(t, v, st)
	case v == Link:
		out = s.link(t, st)
	}
	out = legible(out)
	if st.Has(Focus) {
		out = Focused(out)
	}
	return out
}

// Focused returns st marked as having the keyboard's focus, in the way that
// [Scope.Tone] does. Use it in a widget that builds a focused part from its
// own styles, such as a label on a fill, so that focus looks the same in
// every widget.
//
// The mark depends on what st already has:
//
//   - A style that isn't underlined or reversed is underlined.
//   - A style that is underlined or reversed is made italic.
//   - A style that is italic as well swaps the two: reverse video becomes an
//     underline, and an underline becomes reverse video.
//
// The swap keeps a state that is shown only by reverse video, such as a
// selection with no color, from looking like the idle state. The result is
// never both reversed and underlined.
func Focused(st lipgloss.Style) lipgloss.Style {
	st = legible(st)
	switch {
	case !st.GetUnderline() && !st.GetReverse():
		return st.Underline(true)
	case !st.GetItalic():
		return st.Italic(true)
	}
	rev := st.GetReverse()
	return st.Reverse(!rev).Underline(rev)
}

// legible returns st, with the underline replaced by italic if st is in
// reverse video. Lip Gloss draws the spaces of underlined text without
// reverse video. That leaves holes in a reversed fill, for example in a
// button's padding.
//
// TODO: delete legible, and let [Focused] underline reversed styles, once a
// Lip Gloss release includes https://github.com/charmbracelet/lipgloss/pull/795,
// which keeps reverse video on underlined spaces.
func legible(st lipgloss.Style) lipgloss.Style {
	if st.GetReverse() && st.GetUnderline() {
		return st.Underline(false).Italic(true)
	}
	return st
}

// pressed reports whether st is drawn as pressed, which it is if the part is
// active or selected.
func pressed(st State) bool { return st.Has(Active) || st.Has(Selected) }

// disabled returns the style of a part that can't be used, in tone t and
// variant v. Its text is subtle. Solid and soft variants have the soft fill,
// and an outline has a normal line.
func (s Scope) disabled(t Tone, v Variant) lipgloss.Style {
	g := s.g()
	base := lipgloss.NewStyle()
	switch v {
	case Solid, Soft:
		return g.Subtle.fg(g.Tone(t).Soft.bg(base))
	case Outline:
		out := g.Subtle.fg(base)
		if g.Line.Color != nil {
			out = out.BorderForeground(g.Line.Color)
		}
		return out
	case Ghost, Link:
	}
	return g.Subtle.fg(base)
}

// solid returns the style of a fill in tone t. For [Neutral], it is
// a control.
func (s Scope) solid(t Tone, st State) lipgloss.Style {
	g, ts := s.g(), s.g().Tone(t)
	fill, on := [3]Swatch{ts.Fill, ts.FillHover, ts.FillActive}, [3]Swatch{ts.OnFill, ts.OnFillHover, ts.OnFillActive}
	if t == Neutral {
		fill = [3]Swatch{g.Control, g.ControlHover, g.ControlActive}
		on = [3]Swatch{g.OnControl, g.OnControlHover, g.OnControlActive}
	}
	i := 0
	switch {
	case pressed(st):
		i = 2
	case st.Has(Hover):
		i = 1
	}
	return on[i].fg(fill[i].bg(lipgloss.NewStyle())).Bold(true)
}

// soft returns the style of text in tone t on its soft fill.
func (s Scope) soft(t Tone, st State) lipgloss.Style {
	ts := s.g().Tone(t)
	fill := ts.Soft
	switch {
	case pressed(st):
		fill = ts.SoftActive
	case st.Has(Hover):
		fill = ts.SoftHover
	}
	return ts.OnSoft.fg(fill.bg(lipgloss.NewStyle())).Bold(true)
}

// lined returns the style of an outline or ghost in tone t. Its fill is the
// layer's shade for the state. Only an outline has a border color.
func (s Scope) lined(t Tone, v Variant, st State) lipgloss.Style {
	g, ts := s.g(), s.g().Tone(t)
	text, line := ts.Text, ts.Text
	if t == Neutral {
		text, line = g.Text, g.Line
		if st.Has(Hover) || pressed(st) {
			line = g.LineStrong
		}
	}
	out := text.fg(s.stateFill(lipgloss.NewStyle(), st))
	if v != Outline {
		return out
	}
	if st.Has(Focus) {
		line = pick(t == Neutral, g.Primary.Text, line)
		out = out.Bold(true)
	}
	if line.Color != nil {
		out = out.BorderForeground(line.Color)
	}
	return out
}

// link returns the style of underlined text in tone t. It is bold when
// hovered or pressed.
func (s Scope) link(t Tone, st State) lipgloss.Style {
	text := s.g().Tone(t).Text
	if t == Neutral {
		text = s.g().Text
	}
	// The underline already marks the link. Leave out the attributes that
	// replace the tone's color where there is none, so that the bold for
	// hover shows.
	out := Swatch{Color: text.Color}.fg(lipgloss.NewStyle()).Underline(true)
	if st.Has(Hover) || pressed(st) {
		out = out.Bold(true)
	}
	return out
}

// stateFill returns st with the layer's shade for a selected, pressed or
// hovered part as its background. At rest, it returns st unchanged.
func (s Scope) stateFill(st lipgloss.Style, state State) lipgloss.Style {
	g := s.g()
	switch {
	case state.Has(Selected):
		return g.Selected.bg(st)
	case state.Has(Active):
		return g.Active.bg(st)
	case state.Has(Hover):
		return g.Hover.bg(st)
	}
	return st
}
