// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// BreadcrumbsLook is what goes between the crumbs of a [Breadcrumbs].
type BreadcrumbsLook uint8

const (
	// CrumbChevron puts a "›" between the crumbs.
	CrumbChevron BreadcrumbsLook = iota
	// CrumbSlash puts a "/" between the crumbs, as in a path.
	CrumbSlash
	// CrumbAngle puts a "❯" between the crumbs, a heavier chevron as in many
	// shell prompts.
	CrumbAngle
)

// String returns the look's name, such as "chevron".
func (l BreadcrumbsLook) String() string {
	switch l {
	case CrumbChevron:
		return "chevron"
	case CrumbSlash:
		return "slash"
	case CrumbAngle:
		return "angle"
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// BreadcrumbsLooks returns every look, from [CrumbChevron] to [CrumbAngle].
func BreadcrumbsLooks() []BreadcrumbsLook {
	return []BreadcrumbsLook{CrumbChevron, CrumbSlash, CrumbAngle}
}

// BreadcrumbsStyles is how [Breadcrumbs] look. Make them with
// [BreadcrumbsStylesFor], from a [BreadcrumbsLook] and a tone.
type BreadcrumbsStyles struct {
	// Idle is a crumb at rest, Hover is one under the pointer, Focused is the
	// one with the keyboard's focus, and Disabled is one that can't be gone
	// to. Open is a crumb whose menu is open.
	//
	// Their horizontal padding is part of the crumb, so a click on it counts,
	// and it's the space around the separators. It must be the same in all of
	// them, so that no crumb moves.
	Idle, Hover, Focused, Disabled, Open lipgloss.Style
	// Current is the last crumb, where the user is. CurrentHover and
	// CurrentFocused are for when a click on it opens its siblings.
	Current, CurrentHover, CurrentFocused lipgloss.Style

	// Sep goes between two crumbs, such as "›", in SepStyle.
	Sep      string
	SepStyle lipgloss.Style

	// Down goes after a crumb with siblings, such as "▾". A click on it lists
	// them. It's drawn in DownStyle, or in DownHover under the pointer.
	Down                 string
	DownStyle, DownHover lipgloss.Style

	// More takes the place of the crumbs that don't fit, such as "…". It's
	// drawn in Fold at rest, and otherwise as a crumb is.
	More string
	Fold lipgloss.Style
}

// DefaultBreadcrumbsStyles returns the styles of [CrumbChevron] breadcrumbs in
// the [style.Primary] tone, for drawing on sc.
func DefaultBreadcrumbsStyles(sc style.Scope) BreadcrumbsStyles {
	return BreadcrumbsStylesFor(sc, CrumbChevron, style.Primary)
}

// BreadcrumbsStylesFor returns the styles of breadcrumbs with the given look,
// in tone t, for drawing on sc.
//
// Crumbs are muted, and the current one is bold. Under the pointer, a crumb is
// a link in the tone. With the focus, it is also bold and on the tone's soft
// fill. Neither state is therefore shown by color alone.
func BreadcrumbsStylesFor(sc style.Scope, look BreadcrumbsLook, t style.Tone) BreadcrumbsStyles {
	pad := func(st lipgloss.Style) lipgloss.Style { return st.Padding(0, 1) }
	focused := pad(sc.Tone(t, style.Soft, style.Focus))
	s := BreadcrumbsStyles{
		Idle:           pad(sc.Muted()),
		Hover:          pad(sc.Tone(t, style.Link, style.Idle)),
		Focused:        focused,
		Disabled:       pad(sc.Subtle()),
		Open:           pad(sc.Tone(style.Neutral, style.Ghost, style.Active)),
		Current:        pad(sc.Heading()),
		CurrentHover:   pad(sc.Tone(t, style.Link, style.Hover)),
		CurrentFocused: focused,
		Sep:            "›",
		SepStyle:       sc.Subtle(),
		Down:           "▾",
		DownStyle:      sc.Subtle(),
		DownHover:      sc.ToneText(t),
		More:           "…",
		Fold:           pad(sc.Tone(style.Neutral, style.Soft, style.Idle)),
	}
	switch look {
	case CrumbChevron:
	case CrumbSlash:
		s.Sep = "/"
	case CrumbAngle:
		s.Sep = "❯"
	}
	return s
}

// crumbState is the state a crumb is drawn in.
type crumbState struct {
	current, disabled, open, focused, hovered bool
}

// look returns the style of a crumb in state cs.
func (s *BreadcrumbsStyles) look(cs crumbState) lipgloss.Style {
	switch {
	case cs.open:
		return s.Open
	case cs.current && cs.focused:
		return s.CurrentFocused
	case cs.focused:
		return s.Focused
	case cs.current && cs.hovered:
		return s.CurrentHover
	case cs.current:
		return s.Current
	case cs.hovered:
		return s.Hover
	case cs.disabled:
		return s.Disabled
	}
	return s.Idle
}

// downWidth returns the width of the "▾" of a crumb, with the padding after it.
func (s *BreadcrumbsStyles) downWidth(method ansi.Method) int {
	return method.StringWidth(s.Down) + s.Idle.GetPaddingRight()
}
