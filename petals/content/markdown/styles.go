// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/content/code/syntax"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Look is how much color a document has.
type Look uint8

const (
	// Rich has headings, bullets and links in the colors of the theme.
	Rich Look = iota
	// Plain sets headings and links apart with bold and underlined text alone.
	Plain
)

// Styles is how a [View] looks. Get one from [DefaultStyles] or [StylesFor].
//
// A list of styles or glyphs is for each level: of a heading, or of how deep a list is in
// others. Levels past its end have the last of it.
type Styles struct {
	// Frame is the box around the view, and FrameFocused the box while it has focus. By
	// default there is none. The title goes on its top border and the scrollbar on its
	// right one, if it has those.
	Frame, FrameFocused lipgloss.Style
	Title, Info         lipgloss.Style

	// Text is the style of the text, and of what's behind it.
	Text lipgloss.Style

	// Headings are the styles of the headings. HeadingMarks go before them, in
	// HeadingMark, and HeadingRules are repeated on a line under them, in HeadingRule. Both
	// can be empty.
	Headings                 []lipgloss.Style
	HeadingMarks             []string
	HeadingRules             []string
	HeadingMark, HeadingRule lipgloss.Style

	// Strong, Emphasis, Strike and Underline are the styles of parts of the text. Code is
	// that of code in it, with CodeMark on either side, and Key that of a key to press.
	Strong, Emphasis, Strike, Underline, Code, Key lipgloss.Style
	CodeMark                                       string
	// Image is the style of what stands for an image: ImageMark and what it shows.
	Image     lipgloss.Style
	ImageMark string

	// Link is the style of links, LinkHover that of one under the pointer, and LinkCurrent
	// that of the one that the keys went to.
	Link, LinkHover, LinkCurrent lipgloss.Style

	// Bullets go before the items of a list, in Bullet, and Number is the style of the
	// numbers. TaskOpen and TaskDone go before tasks, in Open and Done.
	Bullets                    []string
	Bullet, Number, Open, Done lipgloss.Style
	TaskOpen, TaskDone         string

	// Quote is the style of a quote, whose lines have QuoteBar before them, in QuoteLine.
	// Notes are the styles of the bar and the heading of a note, by tone, and NoteMarks go
	// before that heading.
	Quote, QuoteLine lipgloss.Style
	QuoteBar         string
	Notes            []lipgloss.Style
	NoteMarks        []string

	// CodeBlock is the box around a block of code, and Syntax the styles of its keywords,
	// strings and so on. CodeLabel is the style of the language's name, and CodeCurrent
	// that for the block that the keys went to.
	CodeBlock              lipgloss.Style
	Syntax                 syntax.Styles
	CodeLabel, CodeCurrent lipgloss.Style
	// Copy is the button that copies the code, CopyHover replaces it under the pointer, and
	// Copied is what's in its place for a moment then.
	Copy, CopyHover, Copied lipgloss.Style
	CopyText, CopiedText    string

	// Table is how tables look. Its parts for a cursor aren't used.
	Table table.Styles

	// Divider is repeated on a line across the document, in DividerLine.
	Divider     string
	DividerLine lipgloss.Style

	// Match is what the matches of a search are drawn in, and MatchCurrent the one that was
	// gone to.
	Match, MatchCurrent lipgloss.Style

	// Find is behind the find bar. FindSign goes before its field, in FindLabel. FindOption
	// is the style of its buttons, and FindOptionOn that of an option that's on. FindCount
	// is that of the number of matches, and FindError that of the text when there are none.
	Find, FindLabel, FindOption, FindOptionOn, FindCount, FindError lipgloss.Style
	FindSign                                                        string

	// Foot is the style of the line under the text (see [View.Foot]).
	Foot lipgloss.Style

	// Sidebar is the style of the line between the sidebar and the text, and Drawer the box
	// around the contents when they're over the text.
	Sidebar, Drawer lipgloss.Style

	// Scrollbar is the scrollbar, and ScrollbarHover replaces it under the pointer. If its
	// thumb has no color, it takes that of the border it's on.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// DefaultStyles returns the styles of a view in the [Rich] look, for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Rich) }

// StylesFor returns the styles of a view in look l, for drawing on sc.
func StylesFor(sc style.Scope, l Look) Styles {
	plain := lipgloss.NewStyle()
	depth := sc.Theme().Depth()
	inset := sc.On(style.Inset)
	primary, secondary := sc.ToneText(style.Primary), sc.ToneText(style.Secondary)
	st := Styles{
		Frame: plain, FrameFocused: plain,
		Title: sc.Heading(), Info: sc.Subtle(), Text: sc.Text(),
		Headings: []lipgloss.Style{
			primary.Bold(true), primary.Bold(true), secondary.Bold(true), sc.Text().Bold(true), sc.Muted().Bold(true),
		},
		HeadingMarks: []string{"", "## ", "### ", "#### ", "##### ", "###### "},
		HeadingRules: []string{"━", ""},
		HeadingMark:  sc.Subtle(), HeadingRule: sc.LineStrong(),
		Strong: plain.Bold(true), Emphasis: plain.Italic(true), Strike: plain.Strikethrough(true), Underline: plain.Underline(true),
		Code: inset.Filled(inset.ToneText(style.Secondary)), Key: inset.Filled(inset.Text()).Bold(true),
		Image: sc.Muted().Italic(true), ImageMark: "▣ ",
		Link: sc.ToneText(style.Info).Underline(true), LinkHover: primary.Underline(true).Bold(true),
		LinkCurrent: sc.Tone(style.Primary, style.Soft, style.Idle).Underline(true).Bold(true),
		Bullets:     []string{"•", "◦", "▪"}, Bullet: primary, Number: primary,
		TaskOpen: "☐", TaskDone: "☑", Open: sc.Muted(), Done: sc.ToneText(style.Success),
		Quote: sc.Muted().Italic(true), QuoteBar: "▎", QuoteLine: sc.LineStrong(),
		CodeBlock: inset.Fill().Padding(0, 1), Syntax: syntax.StylesFor(inset),
		CodeLabel: inset.Subtle(), CodeCurrent: inset.ToneText(style.Primary).Bold(true),
		Copy: inset.Muted(), CopyHover: inset.ToneText(style.Primary).Underline(true), Copied: inset.ToneText(style.Success),
		CopyText: "copy", CopiedText: "copied",
		Table:   tableStyles(sc),
		Divider: "─", DividerLine: sc.LineStrong(),
		Match:        sc.Tone(style.Warning, style.Soft, style.Idle),
		MatchCurrent: sc.Tone(style.Warning, style.Solid, style.Idle),
		Find:         sc.Text(), FindLabel: primary, FindSign: "/",
		FindOption: sc.Subtle(), FindOptionOn: sc.Tone(style.Primary, style.Soft, style.Idle).Bold(true),
		FindCount: sc.Muted(), FindError: sc.ToneText(style.Danger), Foot: sc.Muted(),
		Sidebar: sc.Line(), Drawer: sc.On(style.Overlay).Box(style.Idle),
		Scrollbar:      bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: primary},
	}
	glyphs := map[style.Tone]string{
		style.Neutral: "● ", style.Primary: "◆ ", style.Secondary: "◇ ", style.Info: "ℹ ", style.Success: "✦ ", style.Warning: "▲ ", style.Danger: "✖ ",
	}
	for _, t := range style.Tones() {
		st.Notes = append(st.Notes, sc.ToneText(t).Bold(true))
		st.NoteMarks = append(st.NoteMarks, glyphs[t])
	}

	if l == Plain {
		text := sc.Text()
		st.Headings = []lipgloss.Style{text.Bold(true).Underline(true), text.Bold(true).Underline(true), text.Bold(true)}
		st.HeadingMarks, st.HeadingRules = nil, nil
		st.Link, st.LinkHover = plain.Underline(true), plain.Underline(true).Bold(true)
		st.Bullet, st.Number, st.Done = text, text, text
		st.Code = inset.Filled(inset.Text())
	}
	if !style.HasColor(st.CodeBlock.GetBackground()) {
		// Nothing is behind the code, so a line sets it apart from the text.
		st.CodeBlock = st.CodeBlock.Padding(0, 0, 0, 1).Border(lipgloss.Border{Left: "┆"}, false, false, false, true).
			BorderForeground(sc.Line().GetForeground())
	}
	if depth == style.DepthNone {
		st.Code, st.CodeMark = plain, "`"
		st.Key = plain.Reverse(true)
		st.Match, st.MatchCurrent = plain.Underline(true), plain.Reverse(true)
		st.LinkCurrent, st.FindOptionOn = plain.Reverse(true), plain.Reverse(true)
		st.CodeCurrent = plain.Reverse(true)
	}
	return st
}

// tableStyles returns those of a table that has nothing to choose in it.
func tableStyles(sc style.Scope) table.Styles {
	st := table.DefaultStyles(sc)
	st.RuleStyle, st.Header = sc.LineStrong(), sc.Text().Bold(true)
	return st
}

// level returns what's for level i of list, from 0, which is the last for those past it.
func level[T any](list []T, i int) (out T) {
	if len(list) > 0 {
		out = list[min(i, len(list)-1)]
	}
	return out
}

// size is what of the styles changes how tall a block is, and how the terminal measures text.
type size struct {
	method           ansi.Method
	marks, rules     string
	code, image      string
	codeW, codeH     int
	copy             int
	notes            string
	cellPad, tabRule int
	tabLine          string
}

func (s *Styles) size(method ansi.Method) size {
	z := size{
		method: method,
		code:   s.CodeMark, image: s.ImageMark, copy: max(method.StringWidth(s.CopyText), method.StringWidth(s.CopiedText)),
		codeW: s.CodeBlock.GetHorizontalFrameSize(), codeH: s.CodeBlock.GetVerticalFrameSize(),
		cellPad: s.Table.Pad, tabRule: len(s.Table.Rule), tabLine: s.Table.Separator,
	}
	for _, m := range s.HeadingMarks {
		z.marks += m + "\n"
	}
	for _, r := range s.HeadingRules {
		z.rules += r + "\n"
	}
	for _, m := range s.NoteMarks {
		z.notes += m + "\n"
	}
	return z
}
