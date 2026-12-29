// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/tones"
	"bloomfx.dev/petals/overlay"
	"charm.land/lipgloss/v2"
)

// Look is how a select's or a combo's field is framed. The looks are
// those of a text input, so a select or combo matches an input beside it
// in a form.
type Look = input.Look

const (
	// Inset draws the field as a filled well, sunk into what it's on. Where
	// the well can't show, the field's text is underlined.
	Inset = input.Inset
	// Boxed draws a line around the field, with the label on its top border.
	Boxed = input.Boxed
	// Underline draws a line under the field.
	Underline = input.Underline
	// Inline draws no frame. It's for a select in a line of text, for
	// example in a list of settings.
	Inline = input.Inline
)

// MenuStyles holds how the menu of options of a [Select], a [Combo] or a
// [MultiSelect] looks.
type MenuStyles struct {
	// Menu is the box the options are in. MenuRows is the most rows of
	// options it shows before they scroll. Zero sets no limit. The scrollbar
	// goes on the box's right border. In a box without one, it goes in a
	// column beside the options while they scroll.
	Menu     lipgloss.Style
	MenuRows int

	// List holds how the options look: the cursor's row, the check of the
	// value picked, the headings and separators of groups, and the
	// scrollbar. An option's label is drawn in its Text styles, its detail
	// in Muted, and the letters that matched what's typed in Match. A
	// scrollbar on the menu's border whose thumb has no color of its own
	// takes the border's color.
	List list.Styles

	// Hint is the style of the hint of the option under the cursor, which
	// goes under the options. The hint wraps to at most HintLines lines.
	Hint      lipgloss.Style
	HintLines int

	// Float holds how the menu floats, including its motion as it opens and
	// closes. The menu's box is Menu, so leave Float's Box unset.
	Float overlay.Styles
}

// menuStylesFor returns the menu's styles, for a field drawn on sc. The
// menu is on the [style.Overlay] layer, and its shade alone sets it apart.
// Where the shade can't show, as with 16 colors or none, it has a line
// around it instead.
func menuStylesFor(sc style.Scope) MenuStyles {
	t := sc.Theme()
	menu := t.On(style.Overlay)

	rows := list.DefaultStyles(menu)
	rows.Rows.Chosen = "✓"
	// The shade sets the menu apart only if it differs from both the
	// background and what the field is drawn on. The field can be in a
	// dialog, or in a popover on the overlay layer itself.
	box := menu.Fill()
	if !menu.Shaded() || blend.Same(box.GetBackground(), sc.Fill().GetBackground()) {
		box = menu.Frame(style.Neutral, style.Idle)
		// The scrollbar goes on the menu's line. Its thumb is left without a
		// color, so that it takes the line's.
		rows.Rows.Scrollbar.ThumbStyle = rows.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	}

	fs := overlay.DefaultStyles(t)
	fs.Box, fs.Framed = lipgloss.NewStyle(), lipgloss.NewStyle()

	return MenuStyles{
		Menu:      box,
		MenuRows:  8,
		List:      rows,
		Hint:      menu.Muted().Italic(true),
		HintLines: 1,
		Float:     fs,
	}
}

// SelectStyles holds how a [Select] looks: its field, and the menu of its
// options. Make them from a theme with [DefaultSelectStyles] or
// [SelectStylesFor].
type SelectStyles struct {
	// FieldStyles is the field, styled as a text input's is (see
	// [input.FieldStyles]), so that the select matches an input beside it:
	//
	//   - The box around the value, the arrow and what sits beside them. Its
	//     Focused style is used while the select has focus or is open.
	//   - The label, on the box's top border if it has one, or else before
	//     the field.
	//   - The placeholder shown while nothing is picked.
	//   - The button that clears a [Select.Clearable] select.
	//   - The error under the field, and its mark at the field's end.
	input.FieldStyles

	// MenuStyles is the menu. A box with a top border shows on it the
	// letters typed to find an option. While another option is previewed,
	// the menu says how to put the value back: on its bottom border, or
	// without one, on a line under the options and the hint.
	MenuStyles

	// Value is the style of the label of the value picked, or of the option
	// previewed while the menu is open. Struck replaces it while the
	// select's status keeps it from opening. Each is drawn onto the field's
	// fill (see [style.Onto]).
	Value, Struck lipgloss.Style

	// Arrow is drawn at the end of the field while the menu is closed, and
	// ArrowOpen while it's open. Both are drawn in ArrowStyle.
	Arrow, ArrowOpen string
	ArrowStyle       lipgloss.Style

	// Marks holds how a [Select.Status] marks the select: its mark at the
	// end of the field, which takes the place of the arrow if the status
	// keeps the select from opening.
	Marks feedback.Styles

	// Typed is the style of the letters typed to find an option, on the
	// menu's top border. Restore is the style of the text that says how to
	// put the value back, on the menu's bottom border or on a line under
	// the hint.
	Typed, Restore lipgloss.Style
}

// DefaultSelectStyles returns the styles of a select in the [Inset] look,
// for drawing on sc.
func DefaultSelectStyles(sc style.Scope) SelectStyles { return SelectStylesFor(sc, Inset) }

// SelectStylesFor returns the styles of a select whose field is in look, for
// drawing on sc. The menu is on the [style.Overlay] layer, and its shade
// alone sets it apart. Where the shade can't show, as with 16 colors or
// none, it has a line around it instead.
func SelectStylesFor(sc style.Scope, look Look) SelectStyles {
	menu := sc.Theme().On(style.Overlay)
	return SelectStyles{
		FieldStyles: input.StylesFor(sc, look).FieldStyles,
		MenuStyles:  menuStylesFor(sc),

		Value:  lipgloss.NewStyle(),
		Struck: sc.Subtle().Strikethrough(true),

		Arrow:      "▾",
		ArrowOpen:  "▴",
		ArrowStyle: sc.Muted(),

		Marks: feedback.DefaultStyles(sc),

		Typed:   menu.ToneText(style.Primary).Bold(true),
		Restore: menu.Subtle(),
	}
}

// ComboStyles holds how a [Combo] looks: its field, which is a text input's,
// and the menu of options that match what's typed. Make them from a theme
// with [DefaultComboStyles] or [ComboStylesFor].
type ComboStyles struct {
	// MenuStyles is the menu. The heading of the recent options is drawn as
	// the headings of groups are.
	MenuStyles

	// Input is the field, styled as a text input's is. Its Ghost style draws
	// the ghost text of the option under the cursor. While its AcceptHint is
	// set, the key that accepts the ghost text shows beside the text.
	Input input.Styles

	// Create is the style of the row that creates what's typed, and
	// CreateMark is drawn at the row's start. CreateText is the style of the
	// text typed, which is shown in quotes.
	Create, CreateText lipgloss.Style
	CreateMark         string

	// Loading holds the styles of the row that says options are loading, its
	// spinner and its text. Empty is the style of the text shown in place of
	// the options when none match what's typed. Failed is the style of the
	// row that says why options didn't load, which takes the place of the
	// loading row.
	Loading       feedback.SpinnerStyles
	Empty, Failed lipgloss.Style
}

// DefaultComboStyles returns the styles of a combo in the [Inset] look, for
// drawing on sc.
func DefaultComboStyles(sc style.Scope) ComboStyles { return ComboStylesFor(sc, Inset) }

// ComboStylesFor returns the styles of a combo whose field is in look, for
// drawing on sc. The menu is on the [style.Overlay] layer, as
// [SelectStylesFor] draws it.
func ComboStylesFor(sc style.Scope, look Look) ComboStyles {
	menu := sc.Theme().On(style.Overlay)
	loading := feedback.DefaultSpinnerStyles(menu)
	loading.Label = menu.Subtle().Italic(true)
	return ComboStyles{
		Input:      input.StylesFor(sc, look),
		MenuStyles: menuStylesFor(sc),
		Create:     menu.Text(),
		CreateText: menu.Text().Bold(true),
		CreateMark: "+",
		Loading:    loading,
		Empty:      menu.Subtle().Italic(true),
		Failed:     menu.ToneText(style.Danger),
	}
}

// TagsStyles holds how a [Tags] looks: its field, the tags in it, and the menu
// of suggestions. Make them from a theme with [DefaultTagsStyles] or
// [TagsStylesFor].
type TagsStyles struct {
	// ComboStyles holds the styles of the field, in Input, and of the menu.
	// Input's Counter and CounterFull draw how many tags there are.
	ComboStyles

	// Tag is a tag at rest, and TagSelected one that the keys act on.
	// TagInvalid and TagInvalidSelected are one that [Tags.Validate] turns
	// away. TagDisabled is a tag of a disabled field. All of them are drawn in
	// their Idle style, and should be equally wide apart from TagDisabled.
	Tag, TagSelected, TagInvalid, TagInvalidSelected, TagDisabled feedback.TagStyles

	// Gap is the number of cells between two tags.
	Gap int

	// Notice is the style of the line under the field that says why a tag
	// wasn't added. NoticeMark goes before its text.
	Notice     lipgloss.Style
	NoticeMark string
}

// DefaultTagsStyles returns the styles of tags in the [Inset] look, for drawing
// on sc.
func DefaultTagsStyles(sc style.Scope) TagsStyles { return TagsStylesFor(sc, Inset) }

// TagsStylesFor returns the styles of tags whose field is in look, for drawing
// on sc. The field and the menu are those of [ComboStylesFor]. An invalid tag
// is in the danger tone and underlined, so that it can be told apart without
// color.
func TagsStylesFor(sc style.Scope, look Look) TagsStyles {
	on := sc
	if look == Inset {
		on = sc.Theme().On(style.Inset)
	}
	s := TagsStyles{
		ComboStyles:        ComboStylesFor(sc, look),
		Tag:                feedback.TagStylesFor(on, style.Neutral, style.Soft),
		TagSelected:        feedback.TagStylesFor(on, style.Primary, style.Solid),
		TagInvalid:         feedback.TagStylesFor(on, style.Danger, style.Soft),
		TagInvalidSelected: feedback.TagStylesFor(on, style.Danger, style.Solid),
		TagDisabled:        feedback.TagStylesFor(on, style.Neutral, style.Soft),
		Gap:                1,
		Notice:             sc.ToneText(style.Warning),
		NoticeMark:         tones.Glyph(style.Warning),
	}
	for _, t := range []*feedback.TagStyles{&s.TagInvalid, &s.TagInvalidSelected} {
		t.Idle.Face = t.Idle.Face.Underline(true)
	}
	s.TagDisabled.Idle.Face = s.TagDisabled.Idle.Face.Foreground(sc.Subtle().GetForeground())
	s.TagDisabled.Mark, s.TagDisabled.Gap = "", 0
	return s
}

// MultiSelectStyles holds how a [MultiSelect] looks: its field, the options
// picked that show in it, and the menu. Make them from a theme with
// [DefaultMultiSelectStyles] or [MultiSelectStylesFor].
type MultiSelectStyles struct {
	// FieldStyles is the field, and MenuStyles the menu. They're styled as those
	// of a [Select] are. In the menu, List's Check and Uncheck go before the
	// options, and its Separator is also the line under the search.
	input.FieldStyles
	MenuStyles

	// Tag is an option picked, in the [Chips] display, TagSelected one that the
	// keys act on (see [MultiSelect.HidePicked]), and TagDisabled one of a field
	// that can't be changed. They're drawn in their Idle style. Gap is the number
	// of cells between two of them.
	Tag, TagSelected, TagDisabled feedback.TagStyles
	Gap                           int
	// Value is the style of the options picked in the [List] display, and Struck
	// replaces it while the status keeps the menu from opening. Each is drawn
	// onto the field's fill (see [style.Onto]).
	Value, Struck lipgloss.Style
	// More is the badge that says how many more are picked than fit in the field.
	More feedback.BadgeStyles
	// Number is the style of an option's place in the order, in the field, and
	// RowNumber its style in the menu. See [MultiSelect.Ordered].
	Number, RowNumber lipgloss.Style

	// Arrow is drawn at the end of the field while the menu is closed, and
	// ArrowOpen while it's open. Both are drawn in ArrowStyle.
	Arrow, ArrowOpen string
	ArrowStyle       lipgloss.Style
	// Marks holds how a [MultiSelect.Status] marks the field.
	Marks feedback.Styles

	// Search is the text input at the top of the menu, with SearchMark before
	// it. Its Counter and CounterFull draw how many are picked.
	Search     input.Styles
	SearchMark string
	// Action is the style of the buttons that pick all and none, ActionHover
	// their style under the pointer, and ActionOff their style while there's
	// nothing for them to do. Keys is the style of the keys that the menu names.
	Action, ActionHover, ActionOff, Keys lipgloss.Style
}

// DefaultMultiSelectStyles returns the styles of a multi-select in the [Inset]
// look, for drawing on sc.
func DefaultMultiSelectStyles(sc style.Scope) MultiSelectStyles {
	return MultiSelectStylesFor(sc, Inset)
}

// MultiSelectStylesFor returns the styles of a multi-select whose field is in
// look, for drawing on sc. The field and the menu are those of
// [SelectStylesFor], and the tags in the field those of [TagsStylesFor].
func MultiSelectStylesFor(sc style.Scope, look Look) MultiSelectStyles {
	on, menu := sc, sc.Theme().On(style.Overlay)
	if look == Inset {
		on = sc.Theme().On(style.Inset)
	}
	sel, tags := SelectStylesFor(sc, look), TagsStylesFor(sc, look)
	return MultiSelectStyles{
		FieldStyles: sel.FieldStyles,
		MenuStyles:  sel.MenuStyles,

		Tag:         tags.Tag,
		TagSelected: tags.TagSelected,
		TagDisabled: tags.TagDisabled,
		Gap:         tags.Gap,
		Value:       sel.Value,
		Struck:      sel.Struck,
		More:        feedback.BadgeStylesFor(on, style.Primary, style.Soft),
		Number:      on.ToneText(style.Primary).Bold(true),
		RowNumber:   menu.ToneText(style.Primary).Bold(true),

		Arrow:      sel.Arrow,
		ArrowOpen:  sel.ArrowOpen,
		ArrowStyle: sel.ArrowStyle,
		Marks:      sel.Marks,

		Search:      input.StylesFor(menu, Inline),
		SearchMark:  "⌕",
		Action:      menu.ToneText(style.Primary),
		ActionHover: menu.ToneText(style.Primary).Bold(true).Underline(true),
		ActionOff:   menu.Subtle(),
		Keys:        menu.Subtle(),
	}
}
