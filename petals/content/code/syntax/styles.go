// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package syntax

import (
	"image/color"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles are how each [Kind] is drawn, by kind. Those past its end, and those that
// set nothing, are drawn like the text around them.
//
// They can come from anywhere, such as a style of chroma. A petal makes sure that
// they can be read on what they're drawn on.
type Styles []lipgloss.Style

// Of returns the style of k.
func (s Styles) Of(k Kind) lipgloss.Style {
	if int(k) < len(s) {
		return s[k]
	}
	return lipgloss.Style{}
}

// Contrast is how much contrast code has with its background at least, as WCAG
// asks of text.
const Contrast = 4.5

// On returns the styles with their colors changed, where they need it, so that they
// can be read on bg (see [style.Readable]).
func (s Styles) On(bg color.Color) Styles {
	out := make(Styles, len(s))
	for i := range s {
		st := s[i]
		if fg := st.GetForeground(); style.HasColor(fg) {
			st = st.Foreground(style.Readable(fg, bg, Contrast))
		}
		out[i] = st
	}
	return out
}

// StylesFor returns the styles of code in the colors of the theme, for drawing on
// sc. Without colors, comments are faint, keywords are bold, and strings are as the
// text is.
func StylesFor(sc style.Scope) Styles {
	s := make(Styles, kinds)
	tone := func(t style.Tone, ks ...Kind) {
		for _, k := range ks {
			s[k] = sc.ToneText(t)
		}
	}
	tone(style.Primary, Keyword, Tag, Heading, Link)
	tone(style.Secondary, Type, Escape)
	tone(style.Info, Function, Attribute)
	tone(style.Success, String, Inserted)
	tone(style.Warning, Number, Constant)
	tone(style.Danger, Deleted, Invalid)
	s[Comment] = sc.Muted().Italic(true)
	s[Operator], s[Punctuation] = sc.Muted(), sc.Muted()
	s[Heading] = s[Heading].Bold(true)
	s[Strong] = lipgloss.NewStyle().Bold(true)
	s[Emphasis] = lipgloss.NewStyle().Italic(true)
	s[Link] = s[Link].Underline(true)
	s[Invalid] = s[Invalid].Underline(true)
	if sc.Theme().Depth() == style.DepthNone {
		plain := lipgloss.NewStyle()
		for k := range s {
			s[k] = plain
		}
		s[Comment] = plain.Faint(true)
		s[Keyword], s[Tag] = plain.Bold(true), plain.Bold(true)
		s[Heading] = plain.Bold(true).Underline(true)
		s[Strong], s[Emphasis] = plain.Bold(true), plain.Italic(true)
		s[Link], s[Invalid] = plain.Underline(true), plain.Underline(true)
	}
	return s
}
