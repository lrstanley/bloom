// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Look is how an explorer marks the row under its cursor.
type Look = collection.Look

const (
	// Bar shades the cursor's row softly, with a bar at its left edge.
	Bar = collection.Bar
	// Inverted fills the cursor's row solidly in the primary tone.
	Inverted = collection.Inverted
	// Arrow points at the cursor's row, without shading it.
	Arrow = collection.Arrow
)

// Syntax is how an explorer writes the values.
type Syntax uint8

const (
	// JSON writes them as JSON, with braces and brackets, quotes and commas.
	JSON Syntax = iota
	// YAML writes them as YAML, where the indent alone shows what's inside
	// what. Strings have quotes only where they could be read as something
	// else.
	YAML
)

var syntaxNames = [...]string{"json", "yaml"}

// String returns the syntax's name, such as "yaml".
func (s Syntax) String() string {
	if int(s) < len(syntaxNames) {
		return syntaxNames[s]
	}
	return "syntax(" + strconv.Itoa(int(s)) + ")"
}

// Tokens are the styles of the parts of a value.
type Tokens struct {
	// Key is the style of a key.
	Key lipgloss.Style
	// These are the styles of the values, by [Kind].
	String, Number, Bool, Null lipgloss.Style
	// Punct is the style of what's between them: the quotes, braces, commas
	// and dashes.
	Punct lipgloss.Style
	// Count is the style of how many values are in an array or object, and
	// Note of a [Node]'s Note.
	Count, Note lipgloss.Style
	// Match is the style of the text that the filter found.
	Match lipgloss.Style
	// Ancestor is the style of a key that shows only because the filter found
	// something inside its value.
	Ancestor lipgloss.Style
}

// onto returns t with each of its styles drawn onto fill (see [style.Onto]).
func (t Tokens) onto(fill lipgloss.Style) Tokens {
	for _, st := range []*lipgloss.Style{
		&t.Key, &t.String, &t.Number, &t.Bool, &t.Null, &t.Punct, &t.Count, &t.Note, &t.Match, &t.Ancestor,
	} {
		*st = style.Onto(*st, fill)
	}
	return t
}

// marks returns how the filter's query q is drawn. The parts of an expression look
// as they do in the rows, and a query that's text to find has no marks.
func (t Tokens) marks(_ int, q string) []bloom.Mark {
	if !isExpr(strings.TrimSpace(q)) {
		return nil
	}
	var out []bloom.Mark
	p := parser{src: q}
	for p.next(); p.tok != tokEnd; p.next() {
		sty := t.Punct
		switch p.tok {
		case tokField:
			sty = t.Key
		case tokString:
			sty = t.String
		case tokNumber:
			sty = t.Number
		case tokName:
			switch p.text {
			case yes.Value, no.Value:
				sty = t.Bool
			case nullText:
				sty = t.Null
			default: // a function, or a word such as "and"
				continue
			}
		case tokOp, tokEnd:
		}
		out = append(out, bloom.Mark{Start: p.at, End: p.pos, Style: sty})
	}
	if p.err != nil && q[p.at] == '"' { // a string that's still being typed
		out = append(out, bloom.Mark{Start: p.at, End: len(q), Style: t.String})
	}
	return out
}

// Styles is how an explorer looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Rows is how the rows look: their fills, the cursor's lead, the indent,
	// the arrows and the scrollbar. Of its Guide, only the Pipe is drawn, at
	// each level of the indent. Its text styles aren't used, because Tokens
	// has those.
	Rows collection.Styles
	// Tokens are the styles of the values, and of the expression in the filter.
	// CursorTokens replaces them on the
	// cursor's row while the explorer has focus. Both are drawn onto the row's
	// fill.
	Tokens, CursorTokens Tokens

	// Filter is how the filter's line looks. FilterErr is the style of what's
	// wrong with its expression, at the end of the line.
	Filter    input.Styles
	FilterErr lipgloss.Style

	// Path is how the path under the rows looks, and PathLabel the text before
	// it. PathHint is the style of the keys that copy, after it, and Copied of
	// the text that says something was copied.
	Path                        nav.BreadcrumbsStyles
	PathLabel, PathHint, Copied lipgloss.Style

	// Frame is the box around the explorer, and FrameFocused is the box while
	// the explorer has focus. By default there is none.
	//
	// If the box has a top border, the title and the info go on it. Otherwise
	// they go on a line above the rows. If the box has a right border, the
	// scrollbar goes on it. A thumb there with no color of its own takes the
	// border's color.
	Frame, FrameFocused lipgloss.Style
	// Title is the style of the title, and Info of the text at the other end
	// of its line.
	Title, Info lipgloss.Style

	// Empty is the style of the text that says there are no documents, or that
	// the filter found nothing. Query is the style of the filter's query in
	// that text. Hint is the style of the line under it, which says what to do
	// about it.
	Empty, Query, Hint lipgloss.Style
}

// DefaultStyles returns the default styles for drawing on sc, which are the [Bar]
// look with guides.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Bar, true) }

// StylesFor returns the styles for drawing on sc with the given look, and with or
// without lines in the indent.
func StylesFor(sc style.Scope, look Look, guides bool) Styles {
	rows := collection.StylesFor(sc, look, collection.Compact)
	if guides {
		rows.Guide.Pipe = collection.GuideLines.Pipe
	}

	tokens := tokensFor(sc)
	cursor := tokensFor(sc.Theme().On(style.SelectedRow))
	switch {
	case look == Arrow:
		cursor = tokens
		cursor.Key = cursor.Key.Bold(true)
	case look == Inverted, rows.CursorText.Text.GetReverse():
		// Only the fill's own text color can be read on a solid fill, and in
		// reverse video a color of its own would fill the cell.
		t := rows.CursorText
		cursor = Tokens{
			Key: t.Text, String: t.Text, Number: t.Text, Bool: t.Text, Null: t.Text.Italic(true),
			Punct: t.Muted, Count: t.Muted, Note: t.Muted, Match: t.Match, Ancestor: t.Text,
		}
	}

	fs := input.StylesFor(sc, input.Inline)
	fs.Prefix = sc.ToneText(style.Primary).Bold(true)
	fs.Suffix = sc.Subtle()
	fs.Placeholder = sc.Subtle()

	return Styles{
		Rows:         rows,
		Tokens:       tokens,
		CursorTokens: cursor,
		Filter:       fs,
		FilterErr:    sc.ToneText(style.Warning),
		Path:         pathStyles(sc),
		PathLabel:    sc.Subtle(),
		PathHint:     sc.Subtle(),
		Copied:       sc.ToneText(style.Success),
		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
		Title:        sc.Heading(),
		Info:         sc.Subtle(),
		Empty:        sc.Muted(),
		Query:        sc.Text().Bold(true),
		Hint:         sc.Subtle(),
	}
}

func tokensFor(sc style.Scope) Tokens {
	return Tokens{
		Key:      sc.ToneText(style.Primary),
		String:   sc.ToneText(style.Success),
		Number:   sc.ToneText(style.Info),
		Bool:     sc.ToneText(style.Warning),
		Null:     sc.Muted().Italic(true),
		Punct:    sc.Subtle(),
		Count:    sc.Subtle(),
		Note:     sc.Muted().Italic(true),
		Match:    sc.Text().Bold(true).Underline(true),
		Ancestor: sc.Muted(),
	}
}

// pathStyles returns the styles of the path, whose parts have no space or
// separator between them, so that it reads as the text that's copied.
func pathStyles(sc style.Scope) nav.BreadcrumbsStyles {
	s := nav.DefaultBreadcrumbsStyles(sc)
	s.Sep = ""
	for _, st := range []*lipgloss.Style{
		&s.Idle, &s.Hover, &s.Focused, &s.Disabled, &s.Open, &s.Current, &s.CurrentHover, &s.CurrentFocused, &s.Fold,
	} {
		*st = st.UnsetPadding()
	}
	return s
}

// boxed returns s with the explorer in a box drawn on sc. The border is brighter
// while the explorer has focus, and the scrollbar takes its color.
func boxed(s Styles, sc style.Scope) Styles {
	s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	s.Rows.Scrollbar.ThumbStyle = s.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	return s
}

// rows returns the styles that the collection draws the rows with. The explorer
// draws the indent and the arrows itself, so the collection leaves no room for
// them.
//
// The collection's own guides stop at the last value inside something, and leave
// out what's inside that. Those are for lines that branch off to each row.
func (s *Styles) rows() collection.Styles {
	rows := s.Rows
	rows.Indent, rows.Expanded, rows.Collapsed, rows.Guide = "", "", "", collection.Guide{}
	return rows
}

// shell returns the styles of s that the shell around the rows is drawn with.
func (s *Styles) shell() shell.Styles {
	return shell.Styles{
		Rows: &s.Rows, Frame: s.Frame, FrameFocused: s.FrameFocused, Title: s.Title, Count: s.Info,
		Empty: s.Empty, Query: s.Query, Hint: s.Hint,
	}
}

// filterStyles returns the styles of the filter's line.
func (m *Model) filterStyles() input.Styles {
	fs := m.drawn.Filter
	if m.FilterErr() != nil {
		fs.Suffix = m.drawn.FilterErr
	}
	return fs
}
