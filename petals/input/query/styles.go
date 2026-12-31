// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Look is how the field is framed. The looks are those of a text input.
type Look = input.Look

const (
	// Inset draws the field as a filled well, set into what it's on.
	Inset = input.Inset
	// Boxed draws a line around the field, with the label and the count on its
	// top edge.
	Boxed = input.Boxed
	// Underline draws a line under the field.
	Underline = input.Underline
	// Inline draws no frame.
	Inline = input.Inline
)

// Styles holds how a [Model] looks. Make them from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// MenuStyles is the menu of suggestions. Hint is the style of the lines under
	// them, with a field's hint and the operators.
	dropdown.MenuStyles

	// Input is the field, styled as a text input's is: its frame, label,
	// placeholder, clear button, and the error under it. Prefix is the style of
	// Mark.
	Input input.Styles
	// Mark goes at the start of the field.
	Mark string

	// Filter returns how a filter in a tone is drawn. Typed returns how one is
	// while it's still text, onto the field's fill. Invalid is a filter that
	// can't be used, and Disabled one in a disabled field.
	Filter, Typed     func(tone style.Tone) FilterStyles
	Invalid, Disabled FilterStyles

	// Count is the style of how many items match, CountNone while it's none, and
	// CountOf of the text after it.
	Count, CountNone, CountOf lipgloss.Style

	// Number is the style of the count at the end of a suggestion.
	Number lipgloss.Style
	// Empty is the style of the text shown when no value matches what's typed.
	Empty lipgloss.Style
	// Keys is the style of the keys named at the bottom of the menu, and KeysFor
	// of what they do.
	Keys, KeysFor lipgloss.Style
}

// FilterStyles is how a filter is drawn in the field. They should share a fill,
// which also draws the space on either side.
type FilterStyles struct {
	// Name is the style of the field's name and the colon, Op of the operator, and
	// Value of the value.
	Name, Op, Value lipgloss.Style
}

// DefaultStyles returns the styles for drawing on sc, in the [Inset] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Inset) }

// StylesFor returns the styles of a field in look, for drawing on sc. The menu is on
// the [style.Overlay] layer, as that of a [dropdown.Combo] is.
//
// A filter is on a soft fill of its tone, or where colors can't show one, on a solid
// one. An invalid filter is in the danger tone and underlined, so that it can be
// told apart without color.
func StylesFor(sc style.Scope, look Look) Styles {
	on := sc
	if look == Inset {
		on = sc.Theme().On(style.Inset)
	}
	menu := sc.Theme().On(style.Overlay)
	s := Styles{
		MenuStyles: dropdown.ComboStylesFor(sc, look).MenuStyles,
		Input:      input.StylesFor(sc, look),
		Mark:       "⌕",
		Filter:     func(t style.Tone) FilterStyles { return filterStyles(on, look, t) },
		Typed: func(t style.Tone) FilterStyles {
			value := on.ToneText(t)
			if t == style.Neutral {
				value = on.Text()
			}
			return FilterStyles{Name: on.Muted(), Op: on.ToneText(style.Warning).Bold(true), Value: value.Bold(true)}
		},
		Invalid:   filterStyles(on, look, style.Danger).underlined(),
		Count:     sc.ToneText(style.Success).Bold(true),
		CountNone: sc.ToneText(style.Warning).Bold(true),
		CountOf:   sc.Subtle(),
		Number:    menu.Muted(),
		Empty:     menu.Subtle().Italic(true),
		Keys:      menu.Muted(),
		KeysFor:   menu.Subtle(),
	}
	off := on.Tone(style.Neutral, style.Soft, style.Disabled)
	s.Disabled = FilterStyles{off, off, off}
	return s
}

// filterStyles returns the styles of a filter in tone t, in a field on sc.
func filterStyles(sc style.Scope, look Look, t style.Tone) FilterStyles {
	st := style.Idle
	if look == Inset {
		// A focused well can be as strong as a soft fill at rest, which would hide
		// the filter.
		st = style.Active
	}
	if !sc.SoftShaded(t, st) {
		fill := sc.Tone(t, style.Solid, style.Idle).Bold(false)
		if look == Inset && !style.HasColor(sc.ToneText(style.Primary).GetForeground()) {
			// Without color, a focused well is in reverse video, as the filter is.
			fill = fill.Underline(true)
		}
		return FilterStyles{Name: fill, Op: fill.Bold(true), Value: fill.Bold(true)}
	}
	fill := sc.Tone(t, style.Soft, st).Bold(false)
	text := fill.Foreground(sc.Text().GetForeground())
	f := FilterStyles{Name: text, Op: text.Bold(true), Value: fill.Bold(true)}
	if look == Inset {
		f.Value = text.Bold(true) // the tone's own text is too faint on this fill
	} else {
		f.Name = fill.Foreground(sc.Muted().GetForeground())
		f.Op = fill.Foreground(sc.ToneText(style.Warning).GetForeground()).Bold(true)
	}
	return f
}

func (f FilterStyles) underlined() FilterStyles {
	return FilterStyles{Name: f.Name.Underline(true), Op: f.Op.Underline(true), Value: f.Value.Underline(true)}
}

// SavedStyles holds how a [Saved] looks. Make them from a theme with
// [DefaultSavedStyles].
type SavedStyles struct {
	// List is the box and the searches in it. Rows.Chosen marks the search that's
	// in the field.
	List list.Styles
	// Name is the input for the name of a new search.
	Name input.Styles
	// Add is the style of the row that saves the query, with AddMark before it.
	Add     lipgloss.Style
	AddMark string
	// Remove is the text of the button that removes a search, in RemoveStyle, or
	// under the pointer in RemoveHover.
	Remove                   string
	RemoveStyle, RemoveHover lipgloss.Style
}

// DefaultSavedStyles returns the styles for drawing on sc.
func DefaultSavedStyles(sc style.Scope) SavedStyles {
	s := SavedStyles{
		List:        list.DefaultStyles(sc),
		Name:        input.StylesFor(sc, Inline),
		Add:         sc.Muted(),
		AddMark:     "+",
		Remove:      "×",
		RemoveStyle: sc.Subtle(),
		RemoveHover: sc.ToneText(style.Danger).Bold(true),
	}
	s.List.Rows.Chosen = "•"
	// The box is set here instead of with the list's Boxed, so that it's one of the styles.
	s.List.Frame, s.List.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	s.List.Rows.Scrollbar.ThumbStyle = s.List.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	return s
}
