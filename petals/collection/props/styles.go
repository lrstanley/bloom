// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Look is how an inspector draws each setting.
type Look uint8

const (
	// Lines puts a setting on one line: its label, its key, and its control. The description
	// of the one under the cursor shows at the bottom.
	Lines Look = iota
	// Detailed puts the description under the label, and the control at the right edge.
	Detailed
	// Cards is like Detailed, with a box around each group of settings and a line between
	// them.
	Cards
	// Grid lines up the labels and the controls in two columns with a line between them,
	// with no space around the groups.
	Grid
)

var lookNames = [...]string{"lines", "detailed", "cards", "grid"}

// String returns the look's name, such as "cards".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, in order.
func Looks() []Look { return []Look{Lines, Detailed, Cards, Grid} }

// modifiedTone is the tone of what's set.
const modifiedTone = style.Warning

// Styles holds how a [Model] looks. Make them from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Look is how the parts of a setting are laid out.
	Look Look

	// Hover is the fill of a row under the pointer. Cursor is the fill of the cursor's row,
	// and CursorHover its fill under the pointer. CursorBlurred is its fill while the keys
	// are elsewhere.
	//
	// A fill in reverse video is only under the label, because a control on it would be
	// hard to make out.
	Hover, Cursor, CursorHover, CursorBlurred lipgloss.Style
	// Text styles what's on a row, and CursorText what's on the cursor's row while it has
	// the keys. They're drawn onto the row's fill (see [style.Onto]).
	Text, CursorText Text

	// Lead goes at the left edge of the cursor's row, on each of its lines, in LeadStyle,
	// or in LeadBlurred while the keys are elsewhere.
	Lead                   string
	LeadStyle, LeadBlurred lipgloss.Style

	// These marks go before a label. Modified is for a setting that's set to another value
	// than its default, and Same for one that's set to its default. Overridden is for one
	// whose value comes from somewhere else in this run, and Failed for one that couldn't
	// be saved.
	Modified, Same, Overridden, Failed string
	// Reset goes before the default of a setting that's set, and resets it when clicked.
	Reset string
	// Invalid goes before an error, and Lock before why a setting can't be changed.
	Invalid, Lock string

	// Gap is how many blank lines go between settings, and GroupGap how many go before
	// a category and a heading.
	Gap, GroupGap int
	// ControlWidth is how many cells a control gets that takes as many as there are, such
	// as a text input.
	ControlWidth int

	// Header styles the row of a category, which has Unfolded or Folded before its title.
	// Count styles how many of its settings are set.
	Header           lipgloss.Style
	HeaderText       lipgloss.Style
	Unfolded, Folded string
	FoldStyle, Count lipgloss.Style
	// Heading styles the title of a group. Rule fills the rest of its line, in RuleStyle.
	// Empty draws none.
	Heading   lipgloss.Style
	Rule      string
	RuleStyle lipgloss.Style

	// Card is the border around a group of settings in the [Cards] look, and CardStyle its
	// color. Column is the line between the labels and the controls in the [Grid] look, in
	// ColumnStyle.
	Card        lipgloss.Border
	CardStyle   lipgloss.Style
	Column      string
	ColumnStyle lipgloss.Style

	// Search is the styles of the search, and Info of what goes after it: how many settings
	// are set. InfoOn styles that while only those show, and InfoHover under the pointer.
	Search                  input.Styles
	Info, InfoOn, InfoHover lipgloss.Style
	// Notes styles what shows for a moment once something was done, by tone in the order of
	// [style.Tones].
	Notes []lipgloss.Style

	// Pages is the styles of the list of categories in the [Split] arrangement, and
	// PageCount of the number in it. PageLine is the line between it and the settings, in
	// PageLineStyle. Tabs is the styles of the categories in the [Tabbed] arrangement.
	Pages         collection.Styles
	PageCount     lipgloss.Style
	PageLine      string
	PageLineStyle lipgloss.Style
	Tabs          nav.TabsStyles

	// The footer describes what's under the cursor. Its title is in FooterTitle, and the
	// description in FooterText on up to FooterLines lines. FooterRule goes over it.
	FooterTitle, FooterText, FooterKey lipgloss.Style
	FooterRule                         lipgloss.Style
	FooterLines                        int

	// Frame is the box around the inspector, and FrameFocused the box while it has focus.
	// Title is the style of its title.
	Frame, FrameFocused, Title lipgloss.Style
	// Empty styles the text that shows when there are no settings.
	Empty lipgloss.Style

	// Scrollbar is how the scrollbar looks, and ScrollbarHover how it looks under the
	// pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// Text holds the styles of what's on a row.
type Text struct {
	// Label styles the label, Match the letters of it that a search found, and Category the
	// title before it in the [Flat] arrangement. Disabled styles the label of a setting that
	// can't be changed.
	Label, Match, Category, Disabled lipgloss.Style
	// Key, Help and Tag style the parts of those names.
	Key, Help, Tag lipgloss.Style
	// Modified styles the mark of a setting that's set, Overridden the mark and the text of
	// one whose value comes from elsewhere, and Failed the mark of one that isn't saved and
	// the text of an error.
	Modified, Overridden, Failed lipgloss.Style
	// Reset styles the button that resets a setting, and ResetHover the button and the mark
	// under the pointer.
	Reset, ResetHover lipgloss.Style
}

// DefaultStyles returns the styles for drawing on sc in the [Lines] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Lines) }

// StylesFor returns the styles for drawing on sc in the given look.
func StylesFor(sc style.Scope, look Look) Styles {
	s := Styles{
		Look: look,

		Hover:         sc.Row(style.Hover),
		Cursor:        sc.Row(style.Selected | style.Focus),
		CursorHover:   sc.Row(style.Selected | style.Focus | style.Hover),
		CursorBlurred: sc.Row(style.Selected),
		Text:          textFor(sc),
		CursorText:    textFor(sc.On(style.SelectedRow)),
		Lead:          "▎",
		LeadStyle:     sc.ToneText(style.Primary),
		LeadBlurred:   sc.Subtle(),

		Modified: "●", Same: "○", Overridden: "◆", Failed: "!",
		Reset:   "↺",
		Invalid: "✗", Lock: "⊘",

		GroupGap:     1,
		ControlWidth: 26,

		Header:     lipgloss.NewStyle(),
		HeaderText: sc.Text().Bold(true),
		Unfolded:   "▾", Folded: "▸",
		FoldStyle: sc.Muted(),
		Count:     sc.ToneText(modifiedTone),
		Heading:   sc.Muted().Bold(true),
		Rule:      "─",
		RuleStyle: sc.Line(),

		Card:        sc.Theme().Border(),
		CardStyle:   sc.Line(),
		Column:      "│",
		ColumnStyle: sc.Line(),

		Search:    input.StylesFor(sc, input.Inset),
		Info:      sc.Muted(),
		InfoOn:    sc.ToneText(modifiedTone).Bold(true),
		InfoHover: sc.Text().Underline(true),

		Pages:         collection.DefaultStyles(sc),
		PageCount:     sc.ToneText(modifiedTone),
		PageLine:      "│",
		PageLineStyle: sc.Line(),
		Tabs:          nav.TabsStylesFor(sc, nav.Underline, style.Primary),

		FooterTitle: sc.Text().Bold(true),
		FooterText:  sc.Muted(),
		FooterKey:   sc.Subtle(),
		FooterRule:  sc.Line(),
		FooterLines: 2,

		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
		Title:        sc.Heading(),
		Empty:        sc.Muted(),

		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
	}
	for _, t := range style.Tones() {
		s.Notes = append(s.Notes, sc.ToneText(t))
	}
	if s.Cursor.GetReverse() {
		// The tones would become the fill in reverse video.
		s.CursorText = plainText()
	}
	switch look {
	case Detailed:
		s.Gap = 1
		s.FooterLines = 0
	case Cards:
		s.FooterLines = 0
		s.Rule = ""
	case Grid:
		s.GroupGap = 0
		s.Header = sc.Theme().On(style.Surface).Fill()
		s.Rule = ""
	case Lines:
	}
	return s
}

// textFor returns the styles of what's on a row that sc draws on.
func textFor(sc style.Scope) Text {
	return Text{
		Label:      sc.Text(),
		Match:      sc.ToneText(style.Primary).Bold(true).Underline(true),
		Category:   sc.Muted(),
		Disabled:   sc.Subtle(),
		Key:        sc.Subtle(),
		Help:       sc.Muted(),
		Tag:        sc.ToneText(style.Info),
		Modified:   sc.ToneText(modifiedTone),
		Overridden: sc.ToneText(style.Info),
		Failed:     sc.ToneText(style.Danger),
		Reset:      sc.Muted(),
		ResetHover: sc.Text().Bold(true),
	}
}

// plainText returns the styles of what's on a row in reverse video.
func plainText() Text {
	p := lipgloss.NewStyle()
	b := p.Bold(true)
	return Text{
		Label: b, Match: b.Underline(true), Category: p, Disabled: p, Key: p, Help: p, Tag: p,
		Modified: p, Overridden: p, Failed: b, Reset: p, ResetHover: b,
	}
}

// onto returns t with each of its styles drawn onto fill.
func (t Text) onto(fill lipgloss.Style) Text {
	for _, st := range []*lipgloss.Style{
		&t.Label, &t.Match, &t.Category, &t.Disabled, &t.Key, &t.Help, &t.Tag,
		&t.Modified, &t.Overridden, &t.Failed, &t.Reset, &t.ResetHover,
	} {
		*st = style.Onto(*st, fill)
	}
	return t
}
