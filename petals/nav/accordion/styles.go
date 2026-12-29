// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Look is how an [Accordion] sets its sections apart.
type Look uint8

const (
	// Ruled has a line between the sections.
	Ruled Look = iota
	// Boxed has a line around the sections and between them.
	Boxed
	// Titled has a line around the sections, with each header on the line above its
	// section, so a closed one is only that line.
	Titled
	// Divided has each header on a line across, with its section under it. It's
	// [Titled] without the sides.
	Divided
	// Flush has the sections under each other, with nothing between them.
	Flush
	// Nested is for an accordion in a section of another one. It has a line down its
	// left side, and headers that stand out less.
	Nested
)

var lookNames = [...]string{"ruled", "boxed", "titled", "divided", "flush", "nested"}

// String returns the look's name, such as "ruled".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Ruled] to [Nested].
func Looks() []Look { return []Look{Ruled, Boxed, Titled, Divided, Flush, Nested} }

// Boxes is how the sections of a [Boxed] or [Titled] [Accordion] share their boxes.
type Boxes uint8

const (
	// Joined has one box around all of the sections, with lines across it between them.
	Joined Boxes = iota
	// Stacked has a box for each section, which covers the bottom of the one above, like
	// a pile of cards. It takes no more room than Joined.
	Stacked
	// Split has a box for each section, one under the other.
	Split
)

var boxesNames = [...]string{"joined", "stacked", "split"}

// String returns the name, such as "joined".
func (b Boxes) String() string {
	if int(b) < len(boxesNames) {
		return boxesNames[b]
	}
	return "boxes(" + strconv.Itoa(int(b)) + ")"
}

// HeaderLook is how a header looks in one state.
type HeaderLook struct {
	// Row is what the header is drawn in: its fill and its horizontal padding. In a
	// [Titled] or [Divided] accordion it's behind only the mark and the title.
	Row lipgloss.Style
	// Mark draws [Styles.Opened] or [Styles.Closed], and Title the title.
	Mark, Title lipgloss.Style
}

// Styles is how an [Accordion] looks. Make them with [StylesFor], from a [Look] and a
// tone.
type Styles struct {
	// Look is how the sections are laid out.
	Look Look
	// Box is the box around the sections. The line between two of them is the top of its
	// border, joined to the sides with the border's MiddleLeft and MiddleRight, unless
	// the accordion's [Boxes] are apart. A side without a border has no line. For [Ruled]
	// it has only the top, which the first section goes without.
	Box lipgloss.Style

	// Idle is a header at rest, Hover one under the pointer, Focus the one with the
	// keyboard's focus, and Disabled one that can't be opened or closed.
	Idle, Hover, Focus, Disabled HeaderLook
	// Opened goes before the title of a section that's open, such as "▾", and Closed
	// before that of one that isn't, such as "▸".
	Opened, Closed string

	// Body is drawn around what's in a section. Its padding sets that in.
	Body lipgloss.Style

	// Motion is how a section unfolds when it's opened, and folds when it's closed. If
	// it doesn't allow moving, what's in it only fades. The zero value shows and hides
	// it at once.
	Motion style.Transition
}

// DefaultStyles returns the styles of a [Ruled] accordion in the [style.Primary] tone,
// for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Ruled, style.Primary) }

// StylesFor returns the styles of an accordion with the given look, for drawing on sc.
// The header with the focus is on the soft fill of tone t, if colors can show that, and
// its title is underlined. It moves as the theme's [style.MotionChange] does.
func StylesFor(sc style.Scope, look Look, t style.Tone) Styles {
	plain := lipgloss.NewStyle()
	title, mark := sc.Heading(), sc.Text()
	if look == Nested {
		title, mark = sc.Text(), sc.Muted()
	}
	s := Styles{
		Look:   look,
		Opened: "▾",
		Closed: "▸",
		Motion: sc.Theme().Motion(style.MotionChange),

		Idle:     HeaderLook{Row: plain, Mark: mark, Title: title},
		Hover:    HeaderLook{Row: sc.Row(style.Hover), Mark: sc.ToneText(t), Title: title},
		Focus:    HeaderLook{Row: plain, Mark: sc.ToneText(t), Title: style.Focused(title)},
		Disabled: HeaderLook{Row: plain, Mark: sc.Subtle(), Title: sc.Subtle()},
	}
	if sc.SoftShaded(t, style.Idle) {
		s.Focus.Row = plain.Background(sc.Tone(t, style.Soft, style.Idle).GetBackground())
	}
	for _, l := range []*HeaderLook{&s.Idle, &s.Hover, &s.Focus, &s.Disabled} {
		l.Row = l.Row.Padding(0, 1)
	}

	// What's in a section lines up with its title, after the padding, the mark and a
	// space. In a titled one, the lines set it in already.
	s.Body = plain.Padding(0, 1, 0, 3)
	box := sc.Frame(style.Neutral, style.Idle)
	line := func(b lipgloss.Border, top, left bool) lipgloss.Style {
		return box.Border(b, top, false, false, left)
	}
	switch look {
	case Ruled:
		s.Box = line(sc.Theme().Border(), true, false)
	case Boxed:
		s.Box = box
	case Titled:
		s.Box = box
		s.Body = plain.Padding(0, 1)
	case Divided:
		s.Box = line(sc.Theme().Border(), true, false)
		s.Body = plain.Padding(0, 2) // in line with the marks
	case Nested:
		s.Box = line(sc.Theme().Border(), false, true)
	case Flush:
		s.Box = plain
	}
	return s
}

// header returns the look of a header in a state.
func (s *Styles) header(disabled, focused, hovered bool) *HeaderLook {
	switch {
	case disabled:
		return &s.Disabled
	case focused:
		return &s.Focus
	case hovered:
		return &s.Hover
	}
	return &s.Idle
}

// onLine reports whether the headers are on the lines above their sections.
func (s *Styles) onLine() bool {
	return (s.Look == Titled || s.Look == Divided) && s.Box.GetBorderTopSize() > 0
}

// box returns the box of a section, which may be the first or the last. Unless they're
// [Split], only the last has its bottom, as the top of the next one is over it. If
// they're [Joined], only the first has its top corners.
func (s *Styles) box(boxes Boxes, first, last bool) lipgloss.Style {
	if s.Box.GetBorderBottomSize() == 0 {
		boxes = Joined // there are no boxes, only lines
	}
	if boxes == Split {
		first, last = true, true
	}
	border := s.Box.GetBorderStyle()
	if !first && boxes == Joined {
		border.TopLeft, border.TopRight = border.MiddleLeft, border.MiddleRight
	}
	top := s.Box.GetBorderTopSize() > 0 && (!first || s.Look != Ruled)
	return s.Box.Border(border, top, s.Box.GetBorderRightSize() > 0,
		last && s.Box.GetBorderBottomSize() > 0, s.Box.GetBorderLeftSize() > 0)
}
