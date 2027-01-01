// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Look is how a [Sidebar] marks the current page.
type Look uint8

const (
	// Bar puts the current page on a soft fill, with a bar before it.
	Bar Look = iota
	// Filled puts the current page on a solid fill.
	Filled
	// Soft puts the current page on a soft fill, without a bar.
	Soft
	// Plain has a thin bar before the current page, and its label in the tone, without a
	// fill.
	Plain
)

var lookNames = [...]string{"bar", "filled", "soft", "plain"}

// String returns the look's name, such as "bar".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Bar] to [Plain].
func Looks() []Look { return []Look{Bar, Filled, Soft, Plain} }

// Frame is what sets a [Sidebar] apart from the page.
type Frame uint8

const (
	// Divided is a line between the sidebar and the page.
	Divided Frame = iota
	// Panel is a fill of another shade. Where shades can't show, such as with 16 colors,
	// it's a line.
	Panel
	// Boxed is a border around the sidebar, with the title on it.
	Boxed
	// Bare is nothing, for a page that has a border or a fill of its own.
	Bare
)

var frameNames = [...]string{"divided", "panel", "boxed", "bare"}

// String returns the frame's name, such as "panel".
func (f Frame) String() string {
	if int(f) < len(frameNames) {
		return frameNames[f]
	}
	return "frame(" + strconv.Itoa(int(f)) + ")"
}

// Frames returns every frame, from [Divided] to [Bare].
func Frames() []Frame { return []Frame{Divided, Panel, Boxed, Bare} }

// RowLook is how an item looks in one state.
type RowLook struct {
	// Row is the fill of the row. Its padding isn't used.
	Row lipgloss.Style
	// Icon, Label and Hint draw the item's icon, its label with the mark of a branch, and
	// its key.
	Icon, Label, Hint lipgloss.Style
	// PlainBadge draws the badge in Label rather than in its tone. It's for a fill that
	// the tone would be hard to read on.
	PlainBadge bool
}

// Styles is how a [Sidebar] looks. Make them with [StylesFor], from a [Look], a [Frame]
// and a tone.
type Styles struct {
	// Box is the fill and the border around the sidebar. Its margins aren't used. If it
	// has a border at the top, the title is on that. In [Sidebar.Beside], Edge is in
	// place of its right side. Layer is what Box is filled with.
	Box   lipgloss.Style
	Layer style.Layer

	// Idle is an item at rest, Hover one under the pointer, Focus the one that the keys
	// are on, and Disabled one that can't be gone to. Active is the current page, and
	// ActiveFocus is the same while the keys are on it.
	Idle, Hover, Focus, Active, ActiveFocus, Disabled RowLook

	// Bar goes before the current page, in BarStyle. It's one cell wide. Empty draws
	// nothing.
	Bar      string
	BarStyle lipgloss.Style

	// Title draws the top of the sidebar, and Section the header of a section. The rail
	// has Break in place of the gap between two sections, in BreakStyle.
	Title, Section lipgloss.Style
	Break          string
	BreakStyle     lipgloss.Style
	// SectionActive is the header of a closed section that the current page is in. One that
	// folds is in SectionHover under the pointer, and in SectionFocus while the keys are on
	// it.
	SectionActive, SectionHover, SectionFocus lipgloss.Style

	// More goes before how many more items a section has, and Less before what hides them
	// again. Rest stands for them in the rail. Their rows look as those of the items do.
	More, Less, Rest string
	// Note draws a [Note], and what shows when nothing matches the filter.
	Note lipgloss.Style
	// Action draws an [Action] in the neutral tone, and ActionHover any under the pointer.
	Action, ActionHover lipgloss.Style
	// Filter is how the line of the filter looks, and Match draws the letters it matched.
	Filter input.Styles
	Match  lipgloss.Style

	// Opened goes after the label of a branch or a section that's open, and Closed after
	// that of one that isn't. Guide is the line down the items in a branch, in GuideStyle.
	Opened, Closed string
	Guide          string
	GuideStyle     lipgloss.Style

	// Badges are the styles of a badge, indexed by its [Item.Tone], in the order of
	// [style.Tones]. Dot stands for a badge that the rail has no room for, and for one that's
	// hidden, such as in a closed branch.
	Badges []lipgloss.Style
	Dot    string

	// Scrollbar shows how far the items have scrolled. ScrollbarHover is the same under
	// the pointer. Over it is Up if the current page or a loud badge is out of sight above,
	// and under it Down if one is below.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
	Up, Down                  string

	// Edge is the line between the sidebar and the page. Its Glide is how the sidebar
	// folds to the rail. Its glyphs are those for panes side by side, and it shows First
	// while it's the edge of the rail. With HideEdge, it shows only while the pointer is
	// on it, or it's held.
	Edge     nav.SplitStyles
	HideEdge bool

	// Fold is how a branch opens and closes. Show is how the sidebar comes in over the
	// page where there's no room beside it, and Hide how it goes. The zero values do
	// that at once.
	Fold, Show, Hide style.Transition
}

// DefaultStyles returns the styles of [Bar] and [Divided] in the [style.Primary] tone, for
// drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Bar, Divided, style.Primary) }

// StylesFor returns the styles of a sidebar with the given look and frame, in tone t, for
// drawing on sc. The label of the item that the keys are on is underlined, and the current page is
// bold, so that neither is shown by color alone. If colors can't show the soft fill of
// [Bar] and [Soft], as with 16 of them, the fill is solid.
func StylesFor(sc style.Scope, look Look, frame Frame, t style.Tone) Styles {
	if frame == Panel {
		// One on a panel stands out from that too.
		in := sc.On(style.Surface)
		if sc.Layer() != style.Background {
			in = sc.On(style.Raised)
		}
		if in.Shaded() {
			sc = in
		} else {
			frame = Divided
		}
	}
	plain, text, muted, subtle := lipgloss.NewStyle(), sc.Text(), sc.Muted(), sc.Subtle()
	th := sc.Theme()
	s := Styles{
		Layer: sc.Layer(),

		Idle:     RowLook{Row: plain, Icon: muted, Label: text, Hint: subtle},
		Hover:    RowLook{Row: sc.Row(style.Hover).UnsetPadding(), Icon: text, Label: text, Hint: muted},
		Disabled: RowLook{Row: plain, Icon: subtle, Label: subtle, Hint: subtle},

		Title:      sc.ToneText(t).Bold(true),
		Section:    subtle,
		Break:      "┈",
		BreakStyle: sc.Line(),
		More:       "▾",
		Less:       "▴",
		Rest:       "⋯",
		Note:       subtle,
		Action:     muted,
		Up:         "↑",
		Down:       "↓",
		Opened:     "▾",
		Closed:     "▸",
		Guide:      "│",
		GuideStyle: sc.Line(),
		Dot:        "•",

		Scrollbar:      bloom.ScrollbarStyle{TrackStyle: sc.Line(), ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{TrackStyle: sc.Line(), ThumbStyle: text},
		Edge:           nav.SplitStylesFor(sc, nav.SplitLine, t),

		Fold: th.Motion(style.MotionChange),
		Show: th.Motion(style.MotionPopup),
		Hide: th.Motion(style.MotionClose),
	}
	s.SectionActive = sc.ToneText(t)
	s.SectionHover, s.SectionFocus = text, style.Focused(text)
	s.ActionHover = text.Bold(true)
	s.Match = sc.ToneText(t).Bold(true)
	s.Filter = input.StylesFor(sc, input.Inline)
	s.Filter.Prefix, s.Filter.Placeholder = sc.ToneText(t).Bold(true), subtle
	for _, bt := range style.Tones() {
		s.Badges = append(s.Badges, sc.ToneText(bt))
	}

	switch frame {
	case Panel:
		s.Box, s.HideEdge = sc.Fill(), true
	case Boxed:
		s.Box = sc.Frame(style.Neutral, style.Idle)
		s.Edge.Beside.Line = s.Box.GetBorderStyle().Right
		s.Edge.Idle.Line = plain.Foreground(s.Box.GetBorderRightForeground())
	case Bare:
		s.HideEdge = true
	case Divided:
	}

	// The current page looks as the active tab of a column of tabs does, or as a pill.
	tabs := nav.TabsStylesFor(sc, nav.Vertical, t)
	switch look {
	case Bar:
		s.Bar, s.BarStyle = tabs.IndicatorChar, tabs.Indicator
	case Filled:
		tabs = nav.TabsStylesFor(sc, nav.Pill, t)
	case Plain:
		s.Bar, s.BarStyle = "▎", tabs.Indicator
		tabs = nav.TabsStylesFor(sc, nav.Underline, t)
	case Soft:
	}
	active := tabs.Active
	s.Active = RowLook{
		Row: active.Box.UnsetPadding(), Icon: active.Label, Label: active.Label, Hint: muted,
		PlainBadge: active.PlainBadge,
	}
	if active.PlainBadge {
		s.Active.Hint = plain
	}

	s.Focus, s.ActiveFocus = s.Hover, s.Active
	s.ActiveFocus.Icon, s.ActiveFocus.Label = style.Focused(s.Active.Icon), style.Focused(s.Active.Label)
	// The row under the pointer can be underlined, where no fill shows, so the focus has to
	// stand out from that.
	s.Focus.Icon = style.Focused(s.Hover.Icon.Inherit(s.Hover.Row))
	s.Focus.Label = style.Focused(s.Hover.Label.Inherit(s.Hover.Row))
	return s
}

// row returns the look of an item in a state.
func (s *Styles) row(disabled, active, focused, hovered bool) *RowLook {
	switch {
	case active && focused:
		return &s.ActiveFocus
	case active:
		return &s.Active
	case disabled:
		return &s.Disabled
	case focused:
		return &s.Focus
	case hovered:
		return &s.Hover
	}
	return &s.Idle
}

// badge returns the style of a badge in tone t.
func (s *Styles) badge(t style.Tone, lk *RowLook) lipgloss.Style {
	if lk.PlainBadge || int(t) >= len(s.Badges) {
		return lk.Label.UnsetUnderline()
	}
	return s.Badges[t]
}
