// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/shell"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Look sets how a table marks the row under its cursor.
type Look = collection.Look

const (
	// Bar shades the cursor's row softly and puts a bar at its left edge.
	Bar = collection.Bar
	// Inverted fills the cursor's row with the solid primary tone.
	Inverted = collection.Inverted
	// Arrow points an arrow at the cursor's row and doesn't shade the row.
	Arrow = collection.Arrow
)

// Density sets how much room a table's rows take.
type Density = collection.Density

const (
	// Compact puts rows directly one under the other.
	Compact = collection.Compact
	// Comfortable puts a blank line between rows, and more room on either side
	// of each value.
	Comfortable = collection.Comfortable
)

// Styles holds how a table looks. Build it from a theme with [DefaultStyles]
// or [StylesFor], change its fields, and pass it to [Model.Styles]. Options
// such as [Model.Zebra], [Model.Ruled], [Model.Borderless] and [Model.Boxed]
// apply on top of it.
type Styles struct {
	// Rows styles the rows: their fills and text, the cursor's lead, the
	// selection's checks, and the scrollbar. It also styles the headings of
	// groups, with Expanded or Collapsed before each. The table draws the lead
	// and the checks in a gutter of its own, left of the cells, so the header
	// and the footer line up with the rows.
	//
	// With [Model.Children], the first column draws its Indent, its Guide, and
	// Expanded or Collapsed before a row's value.
	Rows collection.Styles
	// BoldBranches draws the first value of a row with children in bold.
	BoldBranches bool

	// Stripe is the fill of every other row. It's empty by default, which
	// shades none. The cursor's row and a row under the pointer keep their own
	// fill.
	Stripe lipgloss.Style

	// Pad is how many cells of padding go on either side of each value.
	// Separator goes between columns, in SeparatorStyle. It's empty by default,
	// and a line in a [Model.Ruled] table.
	Pad            int
	Separator      string
	SeparatorStyle lipgloss.Style

	// Header styles a column's title. HeaderSorted styles the title of the
	// column the rows are sorted by, which has SortAsc or SortDesc after it.
	// HeaderHover styles a sortable column's title while the pointer is over
	// it.
	Header, HeaderSorted, HeaderHover lipgloss.Style
	SortAsc, SortDesc                 string
	// Rule is repeated across the table under the header and over the footer,
	// in RuleStyle. RuleCross is drawn where the header's rule meets a
	// Separator, and RuleFoot where the footer's rule does. An empty Rule draws
	// no rules.
	Rule, RuleCross, RuleFoot string
	RuleStyle                 lipgloss.Style
	// Join joins the rules and the lines between columns to the border of a
	// Frame where they meet it, with glyphs that match the border. It's off by
	// default.
	Join bool
	// Handle is drawn on a column's right edge, in HandleStyle, while the
	// pointer is over the edge or drags it to resize the column.
	Handle      string
	HandleStyle lipgloss.Style
	// MoreLeft and MoreRight mark the sides that columns are scrolled off, in
	// MoreStyle.
	MoreLeft, MoreRight string
	MoreStyle           lipgloss.Style

	// Cell is the fill of the cell under a cell cursor while the table has
	// focus, and CellText is the text on it. CellBlurred is the cell's fill
	// while the table doesn't have focus.
	Cell, CellBlurred lipgloss.Style
	CellText          collection.RowText

	// Detail is the box around the details that [Model.Detail] draws under an
	// open row. It spans from under the row's arrow, which is Expanded or
	// Collapsed in Rows, to the table's right edge. By default it has a line
	// down its left, and its content lines up with the text of the first
	// column.
	Detail lipgloss.Style

	// Tone returns the style of a cell's text in a tone set by [Column.Tone].
	// CursorTone does the same for the cursor's row while the table has focus.
	// Each is drawn onto the row's fill.
	Tone, CursorTone func(t style.Tone) lipgloss.Style

	// Footer styles the footer's text. Skeleton styles the bars, made of
	// SkeletonBar, that are drawn in place of the rows while they're read.
	//
	// Shimmer is how long a band of SkeletonShine, in SkeletonShineStyle, takes
	// to sweep across the bars. Zero, the default, draws no band, and
	// [Model.Shimmer] sets it. The band doesn't move while motion is off (see
	// [bloomfx.dev/bloom/anim.SetMotion]).
	Footer, Skeleton, SkeletonShineStyle lipgloss.Style
	SkeletonBar, SkeletonShine           string
	Shimmer                              time.Duration

	// Filter styles the filter's line, and Edit a cell being edited.
	Filter, Edit input.Styles

	// Frame is the box around the table, and FrameFocused the box while the
	// table has focus. By default there is none.
	//
	// If the box has a top border, the title and the number of rows selected go
	// on it. Otherwise they go on a line above the header, which shows only
	// when the table has a title or a multiple selection. If the box has a
	// right border, the scrollbar goes on it.
	Frame, FrameFocused lipgloss.Style
	// Title styles the table's title, and Count the number of rows selected.
	Title, Count lipgloss.Style

	// Empty styles the text that says there are no rows, or that the filter
	// matched none. Query styles the filter's query in that text, and Hint the
	// line under it that says what to do.
	Empty, Query, Hint lipgloss.Style
}

// DefaultStyles returns the default styles for drawing on sc. They have the
// [Bar] look and [Compact] density, with a rule under the header and no
// lines between columns.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Bar, Compact) }

// StylesFor returns the styles for drawing on sc with the given look and
// density.
func StylesFor(sc style.Scope, look Look, density Density) Styles {
	rows := collection.StylesFor(sc, look, density)
	rows.Check, rows.Uncheck, rows.Partial = "■", "□", "▪"
	sel := sc.Theme().On(style.SelectedRow)
	tone, cursor := sc.ToneText, sel.ToneText

	cell := sc.Tone(style.Primary, style.Solid, style.Idle)
	on := lipgloss.NewStyle().Foreground(cell.GetForeground())
	cellText := collection.RowText{
		Text:     on.Bold(true),
		Muted:    on,
		Disabled: on.Faint(true),
		Danger:   on.Bold(true),
		Match:    on.Bold(true).Underline(true),
	}
	if look == Inverted || !style.HasColor(cell.GetForeground()) {
		// The fill can't set the cursor's cell apart from its row here. On an
		// Inverted row the fill is already solid, and without colors a solid cell
		// is the row's own reversed fill. Use weight and an underline instead.
		cell = lipgloss.NewStyle()
		cellText = rows.CursorText
		cellText.Text = cellText.Text.Underline(true)
	}
	switch look {
	case Inverted:
		// Tones aren't readable on the solid fill, so use the fill's own text.
		cursor = func(style.Tone) lipgloss.Style { return rows.CursorText.Muted }
	case Arrow:
		cursor = tone
	case Bar:
	}

	fs := input.StylesFor(sc, input.Inline)
	fs.Prefix = sc.ToneText(style.Primary).Bold(true)
	fs.Suffix = sc.Subtle()
	fs.Placeholder = sc.Subtle()

	s := Styles{
		Rows:               rows,
		BoldBranches:       true,
		Pad:                1,
		SeparatorStyle:     sc.Line(),
		Header:             sc.Muted().Bold(true),
		HeaderSorted:       sc.ToneText(style.Primary).Bold(true),
		HeaderHover:        style.Onto(sc.Text().Bold(true), sc.Row(style.Hover)),
		SortAsc:            "▲",
		SortDesc:           "▼",
		Rule:               "─",
		RuleCross:          "┼",
		RuleFoot:           "┴",
		RuleStyle:          sc.Line(),
		Handle:             "┃",
		HandleStyle:        sc.ToneText(style.Primary),
		MoreLeft:           "◂",
		MoreRight:          "▸",
		MoreStyle:          sc.ToneText(style.Primary).Bold(true),
		Cell:               cell,
		CellBlurred:        sc.Row(style.Selected | style.Hover),
		CellText:           cellText,
		Tone:               tone,
		CursorTone:         cursor,
		Footer:             sc.Muted(),
		Skeleton:           sc.Line(),
		SkeletonBar:        "░",
		SkeletonShine:      "▒",
		SkeletonShineStyle: sc.Muted(),
		Filter:             fs,
		Edit:               input.StylesFor(sc, input.Inline),
		Frame:              lipgloss.NewStyle(),
		FrameFocused:       lipgloss.NewStyle(),
		Title:              sc.Heading(),
		Count:              sc.ToneText(style.Primary),
		Empty:              sc.Muted(),
		Query:              sc.Text().Bold(true),
		Hint:               sc.Subtle(),
	}
	if density == Comfortable {
		s.Pad = 2
	}
	s.Detail = lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(sc.Line().GetForeground()).Padding(0, s.Pad, 0, max(s.arrowWidth(ansi.GraphemeWidth)-1, 0)+s.Pad)
	return s
}

// shimmerEvery is how long the shine of [Model.Shimmer] takes to sweep
// across the table.
const shimmerEvery = 1600 * time.Millisecond

// finish returns s with the look options applied, for drawing on sc.
func (l *looks) finish(s Styles, sc style.Scope) Styles {
	if l.zebra {
		s.Stripe = stripe(sc)
	}
	if l.ruled {
		s.Separator = "│"
	}
	if l.borderless {
		s.Separator, s.Rule, s.RuleCross, s.RuleFoot = "", "", "", ""
	}
	if l.boxed {
		s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
		s.Rows.Scrollbar.ThumbStyle = s.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	}
	if l.joined {
		s.Join = true
	}
	if l.shimmer {
		s.Shimmer = shimmerEvery
	}
	if l.guide != (collection.Guide{}) {
		s.Rows.Guide = l.guide
	}
	return s
}

// stripe returns the fill of every other row on sc, one step off sc's layer.
// The fill is empty where shades don't show, which is with 16 colors or
// none.
func stripe(sc style.Scope) lipgloss.Style {
	up := sc.Layer() + 1
	if up > style.Overlay {
		up = sc.Layer() - 1
	}
	bg := sc.Theme().On(up).Fill().GetBackground()
	if !style.HasColor(bg) || blend.Same(bg, sc.Fill().GetBackground()) {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Background(bg)
}

// joins returns the glyphs that join the table's light lines to frame's
// border on its left, right, top and bottom. They match the weight of the
// border: light, heavy or double.
func joins(frame lipgloss.Style) (left, right, top, bottom string) {
	switch frame.GetBorderStyle().Left {
	case "┃":
		return "┠", "┨", "┯", "┷"
	case "║":
		return "╟", "╢", "╤", "╧"
	}
	return "├", "┤", "┬", "┴"
}

// collection returns the styles that the collection under the table draws
// its rows with. They keep the rows' fills, but have no lead, checks or
// padding, because the table draws those itself in its gutter and its cells.
func (s *Styles) collection() collection.Styles {
	c := s.Rows
	c.Lead, c.LeadTail = "", ""
	c.Check, c.Uncheck, c.Partial, c.Chosen = "", "", "", ""
	c.Pad = 0
	// Groups and rows with children are branches of the collection. The table
	// draws their arrows and their indent itself.
	c.Indent, c.Expanded, c.Collapsed, c.Guide = "", "", "", collection.Guide{}
	return c
}

// gutterWidth returns the width of the gutter left of the cells, for the
// selection mode. The gutter holds the cursor's lead, and the selection's
// check with a space after it.
func (s *Styles) gutterWidth(mode SelectionMode, method ansi.Method) int {
	w := method.StringWidth(s.Rows.Lead)
	switch mode {
	case collection.SelectMultiple:
		if c := max(method.StringWidth(s.Rows.Check), method.StringWidth(s.Rows.Uncheck)); c > 0 {
			w += c + 1
		}
	case collection.SelectSingle:
		if c := method.StringWidth(s.Rows.Chosen); c > 0 {
			w += c + 1
		}
	case collection.SelectNone:
	}
	return w
}

// sizes returns the room that the table's own look puts around the values,
// for the selection mode. arrows is set when rows can open or are in groups,
// whose arrows go in the gutter, and nested when they have children.
func (s *Styles) sizes(mode SelectionMode, arrows, nested bool, method ansi.Method) Sizes {
	sz := Sizes{Gutter: s.gutterWidth(mode, method), Gap: s.sepWidth(method), Pad: s.Pad}
	if aw := s.arrowWidth(method); arrows && aw > 0 {
		if sz.Gutter == method.StringWidth(s.Rows.Lead) {
			sz.Gutter++ // keep the arrow apart from the lead, as the check's space does
		}
		sz.Gutter += aw
	}
	if w := max(method.StringWidth(s.SortAsc), method.StringWidth(s.SortDesc)); w > 0 {
		sz.Sort = 1 + w // a space and the arrow
	}
	if nested {
		sz.Indent = method.StringWidth(s.Rows.Indent)
		if aw := s.arrowWidth(method); aw > 0 {
			sz.Branch = aw + 1
		}
	}
	return sz
}

// sepWidth returns the width of the line between columns.
func (s *Styles) sepWidth(method ansi.Method) int { return method.StringWidth(s.Separator) }

// shell returns the parts of s that draw the frame around the rows.
func (s *Styles) shell() shell.Styles {
	return shell.Styles{
		Rows: &s.Rows, Frame: s.Frame, FrameFocused: s.FrameFocused, Title: s.Title, Count: s.Count,
		Empty: s.Empty, Query: s.Query, Hint: s.Hint,
	}
}
