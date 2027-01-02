// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"image/color"
	"math"

	"charm.land/lipgloss/v2"
)

// Swatch is a color and the attributes that go with it. The attributes stand
// in for the color where the terminal can't draw it. Examples are underline
// for a hover shade with 16 colors, and reverse for a fill with no colors. A
// nil Color is the terminal's own default.
type Swatch struct {
	Color color.Color
	Attr  Attr
}

// or returns s, or fallback if s is unset. A swatch can be unset in a
// palette that was written by hand before that swatch was added
// to [Palette].
func (s Swatch) or(fallback Swatch) Swatch {
	if s.Color == nil && s.Attr == 0 {
		return fallback
	}
	return s
}

// fg returns st with the swatch's color as the text color, and
// its attributes.
func (s Swatch) fg(st lipgloss.Style) lipgloss.Style {
	if s.Color != nil {
		st = st.Foreground(s.Color)
	}
	return s.Attr.apply(st)
}

// bg returns st with the swatch's color as the background, and
// its attributes.
func (s Swatch) bg(st lipgloss.Style) lipgloss.Style {
	if s.Color != nil {
		st = st.Background(s.Color)
	}
	return s.Attr.apply(st)
}

// apply adds the attributes in a to st. The other attributes are left unset
// rather than turned off, so a style that is given a parent with
// [lipgloss.Style.Inherit] still takes them from it.
func (a Attr) apply(st lipgloss.Style) lipgloss.Style {
	if a&Bold != 0 {
		st = st.Bold(true)
	}
	if a&Faint != 0 {
		st = st.Faint(true)
	}
	if a&Italic != 0 {
		st = st.Italic(true)
	}
	if a&Underline != 0 {
		st = st.Underline(true)
	}
	if a&Reverse != 0 {
		st = st.Reverse(true)
	}
	if a&Strikethrough != 0 {
		st = st.Strikethrough(true)
	}
	return st
}

// ToneSet is how one tone is drawn on one [Ground].
//
// Each role tag has the swatch's name in bubbletint's roles. In a tag, "$"
// stands for the tone that the set belongs to. See [Palette].
type ToneSet struct {
	// Text is the tone as text and marks, kept readable on the ground.
	Text Swatch `role:"$"`
	// Fill is the tone as a solid fill. It is the same on every ground.
	Fill Swatch `role:"ground@$"`
	// FillHover and FillActive are the fill when hovered and pressed.
	FillHover  Swatch `role:"$:hover"`
	FillActive Swatch `role:"$:pressed"`
	// OnFill is the text on the fill. OnFillHover and OnFillActive are the
	// text when the fill is hovered and pressed.
	//
	// A fill can be the terminal's own color in reverse video. The color is
	// then in the swatch for the text, and hovering or pressing changes it
	// to the color's other brightness.
	OnFill       Swatch `role:"fg@$"`
	OnFillHover  Swatch `role:"fg@$:hover"`
	OnFillActive Swatch `role:"fg@$:pressed"`
	// Soft is the tone mixed into the ground, as a fill.
	Soft Swatch `role:"$-soft"`
	// SoftHover and SoftActive are the soft fill when hovered and pressed.
	SoftHover  Swatch `role:"$-soft:hover"`
	SoftActive Swatch `role:"$-soft:pressed"`
	// OnSoft is the tone as text on its soft fill.
	OnSoft Swatch `role:"$@$-soft"`
}

// Ground is every color that is drawn on one layer. It holds the layer's own
// fill and its states, text and lines, a neutral control, an inset area, and
// every tone. Each is derived for the layer. Muted text on a dialog is
// therefore readable on the dialog, and a danger button on a menu stands out
// from the menu.
type Ground struct {
	// Fill is the layer itself.
	Fill Swatch `role:"ground"`
	// Hover, Active and Selected are the layer's fill when hovered, pressed,
	// and selected. They are used, for example, for the rows of a list on
	// the layer.
	Hover    Swatch `role:"ground:hover"`
	Active   Swatch `role:"ground:pressed"`
	Selected Swatch `role:"ground:selected"`
	// SelectedHover is the fill of a selected row under the pointer. If it
	// is unset, Selected is used.
	SelectedHover Swatch `role:"ground:selected:hover"`

	// Text is body text. Muted is secondary text that is still readable as
	// body text. Subtle is hints, placeholders and disabled text.
	Text   Swatch `role:"fg"`
	Muted  Swatch `role:"muted"`
	Subtle Swatch `role:"subtle"`
	// Line is an outline or divider. LineStrong is an emphasized one, or the
	// thumb of a scrollbar.
	Line       Swatch `role:"border"`
	LineStrong Swatch `role:"border-strong"`

	// Control is a neutral button or chip, one step off the layer.
	// ControlHover and ControlActive are the control when hovered and
	// pressed. OnControl, OnControlHover and OnControlActive are its text in
	// each of those states.
	Control         Swatch `role:"control"`
	ControlHover    Swatch `role:"control:hover"`
	ControlActive   Swatch `role:"control:pressed"`
	OnControl       Swatch `role:"fg@control"`
	OnControlHover  Swatch `role:"fg@control:hover"`
	OnControlActive Swatch `role:"fg@control:pressed"`

	// Inset is an area sunk into the layer, such as an input. InsetFocus is
	// the inset of an input that has focus. If it is unset, Inset is used.
	// OnInset is the text in the inset, and OnInsetDanger is the text of an
	// invalid value.
	Inset         Swatch `role:"sunken"`
	InsetFocus    Swatch `role:"sunken:selected"`
	OnInset       Swatch `role:"fg@sunken"`
	OnInsetDanger Swatch `role:"danger@sunken"`

	// The tones, as they are drawn on the layer.
	Neutral   ToneSet `role:"neutral"`
	Primary   ToneSet `role:"accent"`
	Secondary ToneSet `role:"accent2"`
	Info      ToneSet `role:"info"`
	Success   ToneSet `role:"success"`
	Warning   ToneSet `role:"warning"`
	Danger    ToneSet `role:"danger"`
}

// Tone returns the set for tone t. An unknown tone gives [Neutral].
func (g *Ground) Tone(t Tone) *ToneSet {
	switch t {
	case Primary:
		return &g.Primary
	case Secondary:
		return &g.Secondary
	case Info:
		return &g.Info
	case Success:
		return &g.Success
	case Warning:
		return &g.Warning
	case Danger:
		return &g.Danger
	case Neutral:
	}
	return &g.Neutral
}

// Palette is every color that a theme draws with, on every layer. [Derive]
// builds one. Any other source of colors can fill one in too, such as a
// bubbletint tint, a brand's colors, or a palette written by hand. Palette
// is a plain struct, so nothing from this package is needed to make one.
//
// A palette is already fitted to the terminal. At [Depth16], its colors are
// the terminal's 16. At [DepthNone], they are nil, and attributes take their
// place. [New] makes a [Theme] from a palette.
//
// # Role tags
//
// Each swatch's role tag has its name in bubbletint's roles. A source that
// knows those roles can therefore fill in a palette by reflection, and
// neither package has to import the other. [From] makes a theme from such a
// source. The tags work like this:
//
//   - A tag of the form "@ground" on a struct field means that everything in
//     the struct is drawn on that ground. For example, the Raised field has
//     "@raised", so its swatches are drawn on a dialog.
//   - A tag of the form "name" on a struct field replaces "$" in the tags of
//     everything in the struct. For example, "$-soft" in the Danger field
//     is "danger-soft".
//   - A swatch's tag is a role, with any states after colons. It can end in
//     "@" and the fill that the swatch is drawn on. For example, "fg@danger"
//     is body text on a danger fill, and "accent:hover" is the accent's fill
//     when hovered. "ground" is the ground itself.
//
// A field with the tag "-" is skipped.
type Palette struct {
	// Depth is the depth that the palette was fitted to.
	Depth Depth `role:"-"`
	// Dark is whether the background is dark.
	Dark bool `role:"-"`
	// Page is the color of the page's background where Background has no
	// fill, because the terminal draws it. It is nil if the color is
	// unknown. [WithTint] mixes into it.
	Page color.Color `role:"-"`

	Background  Ground `role:"@bg"`
	Surface     Ground `role:"@surface"`
	Raised      Ground `role:"@raised"`
	Overlay     Ground `role:"@overlay"`
	Inset       Ground `role:"@sunken"`
	SelectedRow Ground `role:"@bg:selected"`
}

// On returns the ground for layer l. An unknown layer gives [Background].
func (p *Palette) On(l Layer) *Ground {
	switch l {
	case Surface:
		return &p.Surface
	case Raised:
		return &p.Raised
	case Overlay:
		return &p.Overlay
	case Inset:
		return &p.Inset
	case SelectedRow:
		return &p.SelectedRow
	case Background:
	}
	return &p.Background
}

// swatches returns a pointer to every swatch in g. It is used to change all
// of them, for example to fit them to a depth.
func (g *Ground) swatches() []*Swatch {
	out := []*Swatch{
		&g.Fill, &g.Hover, &g.Active, &g.Selected, &g.SelectedHover,
		&g.Text, &g.Muted, &g.Subtle, &g.Line, &g.LineStrong,
		&g.Control, &g.ControlHover, &g.ControlActive, &g.OnControl, &g.OnControlHover, &g.OnControlActive,
		&g.Inset, &g.InsetFocus, &g.OnInset, &g.OnInsetDanger,
	}
	for _, t := range Tones() {
		ts := g.Tone(t)
		out = append(out, &ts.Text, &ts.Fill, &ts.FillHover, &ts.FillActive, &ts.OnFill, &ts.OnFillHover, &ts.OnFillActive,
			&ts.Soft, &ts.SoftHover, &ts.SoftActive, &ts.OnSoft)
	}
	return out
}

// ink is something drawn on a fill of a [Ground], and the contrast it must have
// with that fill.
type ink struct {
	*Swatch

	on    *Swatch
	floor float64
}

// under returns the color that i is drawn on, or nil if it isn't known. page is
// the palette's Page, which shows where the fill is the terminal's own.
func (i ink) under(page color.Color) color.Color {
	if i.on.Color == nil {
		return page
	}
	return i.on.Color
}

// contrast returns the contrast of i with what it is drawn on. It is infinite if
// either color isn't known, or is up to the terminal.
func (i ink) contrast(page color.Color) float64 {
	under := i.under(page)
	if !mixable(i.Color) || !mixable(under) {
		return math.Inf(1)
	}
	return rgbOf(i.Color).contrast(rgbOf(under))
}

// inks returns everything in g that is drawn on one of its fills, with the
// minimum contrasts that [Derive] keeps.
func (g *Ground) inks() []ink {
	out := []ink{
		{&g.Text, &g.Fill, minFg},
		{&g.Muted, &g.Fill, minText},
		{&g.Subtle, &g.Fill, minSubtle},
		{&g.Line, &g.Fill, minLine},
		{&g.OnControl, &g.Control, minFg},
		{&g.OnControlHover, &g.ControlHover, minFg},
		{&g.OnControlActive, &g.ControlActive, minFg},
		{&g.OnInset, &g.Inset, minFg},
		{&g.OnInsetDanger, &g.Inset, minColor},
	}
	for _, t := range Tones() {
		ts := g.Tone(t)
		out = append(out,
			ink{&ts.Text, &g.Fill, minColor},
			ink{&ts.OnFill, &ts.Fill, minColor},
			ink{&ts.OnFillHover, &ts.FillHover, minColor},
			ink{&ts.OnFillActive, &ts.FillActive, minColor},
			ink{&ts.OnSoft, &ts.Soft, minColor},
		)
	}
	return out
}

// inks returns those of every layer.
func (p *Palette) inks() (out []ink) {
	for _, l := range Layers() {
		out = append(out, p.On(l).inks()...)
	}
	return out
}

// each calls fn with every swatch in p.
func (p *Palette) each(fn func(*Swatch)) {
	for _, l := range Layers() {
		for _, s := range p.On(l).swatches() {
			fn(s)
		}
	}
}
