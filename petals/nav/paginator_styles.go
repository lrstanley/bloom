// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	"charm.land/lipgloss/v2"
)

// PaginatorLook is how a [Paginator] shows its pages.
type PaginatorLook uint8

const (
	// PaginatorNumbers shows the numbers of the pages around the current one, and
	// of the first and last one, with a "…" for those between.
	PaginatorNumbers PaginatorLook = iota
	// PaginatorDots shows a dot for each page. It's for a few of them. With more than
	// 50, it shows only the count, such as "3 / 120", as [PaginatorCompact] does.
	PaginatorDots
	// PaginatorCompact shows the number of the current page, and how many there
	// are, such as "3 / 12".
	PaginatorCompact
)

var paginatorLookNames = [...]string{"numbers", dotsName, "compact"}

// String returns the look's name, such as "numbers".
func (l PaginatorLook) String() string {
	if int(l) < len(paginatorLookNames) {
		return paginatorLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// PaginatorLooks returns every look, from [PaginatorNumbers] to
// [PaginatorCompact].
func PaginatorLooks() []PaginatorLook {
	return []PaginatorLook{PaginatorNumbers, PaginatorDots, PaginatorCompact}
}

// PaginatorStyles is how a [Paginator] looks. Make them with
// [PaginatorStylesFor], from a [PaginatorLook] and a tone.
//
// The horizontal padding of its styles is part of what they draw, so a click on it
// counts. It must be the same in each state, so that nothing moves.
type PaginatorStyles struct {
	// Look is how the pages are shown.
	Look PaginatorLook

	// Page is the number of a page, or its dot. PageHover is one under the
	// pointer, Current is the page the user is on, and CurrentFocused is that one
	// while the paginator has the keyboard's focus.
	Page, PageHover, Current, CurrentFocused lipgloss.Style
	// More takes the place of the pages left out, such as "…". It's drawn as a page
	// is.
	More string
	// Around is how many pages show on either side of the current one, where
	// there's room.
	Around int
	// Dot is the dot of a page, and DotCurrent that of the current one, for
	// [PaginatorDots].
	Dot, DotCurrent string

	// Prev and Next go before and after the pages, such as "‹" and "›", with
	// PrevLabel and NextLabel beside them where there's room. If Prev or Next is
	// empty, it isn't shown. They're drawn in Step, in StepHover under the pointer,
	// and in StepDisabled where there's no page to go to.
	Prev, PrevLabel, Next, NextLabel string
	Step, StepHover, StepDisabled    lipgloss.Style

	// Of goes between the number of the current page and how many there are, such as
	// "/", for [PaginatorCompact]. Count draws it and how many there are, and
	// CountHover does while the pointer is over them. CountCurrent draws the number
	// of the current page, and CountFocused does while the paginator has the
	// keyboard's focus.
	Of                                            string
	Count, CountHover, CountCurrent, CountFocused lipgloss.Style

	// JumpLabel goes before the field for the number of a page, and JumpOf before how
	// many there are, after it, such as "of". Both are drawn in JumpStyle. Enter is a
	// button that submits the number, such as "⏎", drawn in EnterStyle, or in
	// EnterHover under the pointer. Empty draws none.
	JumpLabel, JumpOf, Enter          string
	JumpStyle, EnterStyle, EnterHover lipgloss.Style
	// Field is the field itself.
	Field input.Styles

	// SizeLabel goes before the select of [Paginator.Sizes], such as "Rows", in
	// SizeStyle. Size is the select.
	SizeLabel string
	SizeStyle lipgloss.Style
	Size      dropdown.SelectStyles

	// Range draws the text of [Paginator.Range].
	Range lipgloss.Style
	// Disabled draws all of a disabled paginator but the select, and the current
	// page in bold.
	Disabled lipgloss.Style
	// Gap is how many cells are between the select, the range and the pages.
	Gap int
}

// DefaultPaginatorStyles returns the styles of [PaginatorNumbers] in the
// [style.Primary] tone, for drawing on sc.
func DefaultPaginatorStyles(sc style.Scope) PaginatorStyles {
	return PaginatorStylesFor(sc, PaginatorNumbers, style.Primary)
}

// PaginatorStylesFor returns the styles of look, with the current page in tone t,
// for drawing on sc.
//
// The number of the current page is bold on the tone's solid fill, or in reverse
// video if the fill has no color. Its dot is filled, and the others are hollow. The
// keyboard's focus underlines it, or makes reverse video italic. Neither is
// therefore shown by color alone. The width of ○ and ● is ambiguous: for a terminal set to draw them two cells wide, as
// for CJK text, set the dots to others.
func PaginatorStylesFor(sc style.Scope, look PaginatorLook, t style.Tone) PaginatorStyles {
	text, muted, subtle := sc.Text(), sc.Muted(), sc.Subtle()
	padded := func(st lipgloss.Style) lipgloss.Style { return st.Padding(0, 1) }
	hover := padded(onFill(sc.Tone(style.Neutral, style.Ghost, style.Hover), TabLook{}, text).Box)
	s := PaginatorStyles{
		Look:      look,
		Page:      padded(muted),
		PageHover: hover,
		Current:   padded(onFill(sc.Tone(t, style.Solid, style.Idle), TabLook{}, text).Box.Bold(true)),
		More:      "…",
		Around:    2,

		Dot:        "○",
		DotCurrent: "●",

		Prev:         "‹",
		Next:         "›",
		Step:         padded(muted),
		StepHover:    hover,
		StepDisabled: padded(subtle),

		Of:           "/",
		Count:        muted,
		CountHover:   text.Underline(true),
		CountCurrent: sc.Heading(),
		CountFocused: style.Focused(sc.Heading()),

		JumpLabel:  "Go to",
		JumpOf:     "of",
		JumpStyle:  muted,
		Enter:      "⏎",
		EnterStyle: padded(sc.Tone(style.Neutral, style.Soft, style.Idle)),
		EnterHover: padded(sc.Tone(style.Neutral, style.Soft, style.Hover)),
		Field:      input.StylesFor(sc, input.Inset),

		SizeLabel: "Rows",
		SizeStyle: muted,
		Size:      dropdown.SelectStylesFor(sc, dropdown.Inset),

		Range:    subtle,
		Disabled: subtle,
		Gap:      3,
	}
	switch look {
	case PaginatorNumbers:
		s.PrevLabel, s.NextLabel = "prev", "next"
	case PaginatorDots:
		s.Page, s.PageHover = subtle.PaddingRight(1), text.Bold(true).PaddingRight(1)
		s.Current = sc.ToneText(t).PaddingRight(1)
		s.Prev, s.Next = "", ""
	case PaginatorCompact:
	}
	s.CurrentFocused = style.Focused(s.Current)
	return s
}
