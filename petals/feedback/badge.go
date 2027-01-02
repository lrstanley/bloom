// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/styled"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// maxCount is the most that a count shows by default.
const maxCount = 99

// Badge is a short label on a fill, such as a status, a version or a count.
// Make one with [NewBadge], or with [NewCount] for a count.
//
// A badge takes no keys, focus or messages, so a program can make one each
// time it's drawn, or keep it in the model.
type Badge struct {
	text    string
	count   int
	limit   int
	counts  bool // it shows count rather than text
	tip     string
	tone    style.Tone
	variant style.Variant
	styles  styled.Styles[BadgeStyles]
}

// NewBadge returns a badge that shows text, in the [style.Neutral] tone and
// the [style.Soft] variant.
func NewBadge(text string) *Badge {
	b := &Badge{text: text, limit: maxCount, variant: style.Soft}
	b.styles = styled.New(func(sc style.Scope) BadgeStyles { return BadgeStylesFor(sc, b.tone, b.variant) })
	return b
}

// NewCount returns a badge that shows n, such as how many messages are
// unread. Above 99 it shows "99+", with n in its tooltip. [Badge.Max] sets
// another limit.
func NewCount(n int) *Badge { return NewBadge("").Count(n) }

// Capped returns n as text, or limit with a "+" after it if n is more, such
// as "99+". Use it where a count goes in a string rather than in a [Badge],
// for example on a tab.
func Capped(n, limit int) string {
	if n > limit {
		return strconv.Itoa(limit) + "+"
	}
	return strconv.Itoa(n)
}

// Label sets the text that the badge shows.
func (b *Badge) Label(s string) *Badge { b.text, b.counts = s, false; return b }

// Count makes the badge show n, up to the limit of [Badge.Max].
func (b *Badge) Count(n int) *Badge { b.count, b.counts = n, true; return b }

// Max sets the most that a count shows. Above it, the badge shows limit with
// a "+" after it. The default is 99.
func (b *Badge) Max(limit int) *Badge { b.limit = limit; return b }

// Tone sets the tone of the badge. The default is [style.Neutral].
func (b *Badge) Tone(t style.Tone) *Badge { b.tone = t; return b.restyle() }

// Variant sets how much the badge stands out. The default is [style.Soft].
func (b *Badge) Variant(v style.Variant) *Badge { b.variant = v; return b.restyle() }

func (b *Badge) restyle() *Badge { b.styles.Reset(); return b }

// Tooltip sets the badge's tooltip. Without one, a badge whose text is cut or
// whose count is capped shows all of it there.
func (b *Badge) Tooltip(s string) *Badge { b.tip = s; return b }

// Styles sets how the badge looks, whatever the theme. It replaces the styles
// of its [Badge.Tone] and [Badge.Variant].
func (b *Badge) Styles(s BadgeStyles) *Badge { b.styles.Set(s); return b }

// StylesFunc sets fn to return the badge's styles, in place of those of its
// [Badge.Tone] and [Badge.Variant]. fn runs each time the badge is drawn, with
// the scope of the theme and layer it's drawn on (see [bloom.Context.Theme]).
func (b *Badge) StylesFunc(fn func(sc style.Scope) BadgeStyles) *Badge {
	b.styles.Func(fn)
	return b
}

// Layout implements [bloom.Child]. The badge is one line at its natural size.
// If its text doesn't fit, it's cut with "…", and all of it is in a tooltip.
func (b *Badge) Layout(ctx bloom.Context) bloom.Child {
	text, tip := b.text, b.tip
	if b.counts {
		text = Capped(b.count, b.limit)
		if tip == "" && b.count > b.limit {
			tip = strconv.Itoa(b.count)
		}
	}
	row := bloom.Row(b.styles.Ref(ctx).parts(text, ctx.WidthMethod())...)
	if tip != "" {
		row = row.Tooltip(tip).NoTooltip() // in place of the cut text
	}
	return natural(row)
}

// natural returns c at its own size in both directions, because rows and
// columns stretch what's in them across their direction.
func natural(c bloom.Child) bloom.Child { return bloom.Column(bloom.Auto(bloom.Row(bloom.Auto(c)))) }

// BadgeStyles is how a [Badge] looks. A [Tag] and an [Avatar] are drawn in
// them too. Make them with [BadgeStylesFor].
type BadgeStyles struct {
	// Face is the badge itself: its fill, its text, and its horizontal
	// padding, which is drawn in the fill.
	Face lipgloss.Style
	// Open and Close go on either side of the face, in Bracket, such as the
	// "[" and "]" of an outline. Empty draws none.
	Open, Close string
	Bracket     lipgloss.Style
}

// DefaultBadgeStyles returns the styles of a [style.Neutral] [style.Soft]
// badge, for drawing on sc.
func DefaultBadgeStyles(sc style.Scope) BadgeStyles {
	return BadgeStylesFor(sc, style.Neutral, style.Soft)
}

// BadgeStylesFor returns the styles of a badge in tone t and variant v, for
// drawing on sc:
//
//	solid     on a fill of the tone
//	soft      on a faint fill of the tone
//	outline   [between brackets]
//	ghost     text in the tone
//	link      underlined text in the tone
//
// Where a fill can't show, as a soft one can't with 16 colors, the badge is
// between brackets instead. It's equally wide either way.
func BadgeStylesFor(sc style.Scope, t style.Tone, v style.Variant) BadgeStyles {
	return badgeStyles(sc, t, v, style.Idle)
}

// badgeStyles returns the styles of a badge in state st.
func badgeStyles(sc style.Scope, t style.Tone, v style.Variant, st style.State) BadgeStyles {
	s := BadgeStyles{Face: sc.Tone(t, v, st)}
	switch {
	case v == style.Ghost, v == style.Link:
	case v != style.Outline && filled(sc, s.Face):
		s.Face = s.Face.Padding(0, 1)
	default:
		s.Open, s.Close = "[", "]"
		s.Bracket = lipgloss.NewStyle().Foreground(sc.Tone(t, style.Outline, st).GetBorderTopForeground())
	}
	return s
}

// filled reports whether the fill of face shows on the layer of sc.
func filled(sc style.Scope, face lipgloss.Style) bool {
	bg := face.GetBackground()
	return face.GetReverse() || style.HasColor(bg) && !blend.Same(bg, sc.Fill().GetBackground())
}

// ink returns the style of what's on the face, without its padding.
func (s *BadgeStyles) ink() lipgloss.Style { return s.Face.UnsetPadding() }

// fixed returns text, already styled, which keeps its width.
func fixed(text string, method ansi.Method) bloom.SlotNode {
	return bloom.Fixed(method.StringWidth(text), bloom.Text(text).NoWrap())
}

// before returns what goes before the text on the face, which is the bracket
// and the padding. after returns what goes after it.
func (s *BadgeStyles) before() string { return s.bracket(s.Open) + s.pad(s.Face.GetPaddingLeft()) }

func (s *BadgeStyles) after() string { return s.pad(s.Face.GetPaddingRight()) + s.bracket(s.Close) }

func (s *BadgeStyles) bracket(b string) string {
	if b == "" {
		return ""
	}
	return s.Bracket.Render(b)
}

// pad returns n cells of the face's fill, without its underline.
func (s *BadgeStyles) pad(n int) string {
	if n <= 0 {
		return ""
	}
	return s.ink().UnsetUnderline().Render(strings.Repeat(" ", n))
}

// label returns text on the face, which is cut if there's too little room.
func (s *BadgeStyles) label(text string) bloom.Child {
	return bloom.Auto(bloom.Text(text).Style(s.ink()).Truncate())
}

// parts returns the face with text on it, and what goes on either side.
func (s *BadgeStyles) parts(text string, method ansi.Method) []bloom.Child {
	return []bloom.Child{fixed(s.before(), method), s.label(text), fixed(s.after(), method)}
}
