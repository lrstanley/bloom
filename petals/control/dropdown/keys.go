// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection"
)

// SelectKeyMap holds the keys of a [Select]'s field, and Close, which is for
// its menu. The keys that move through the options and pick one belong to
// the list in the menu, which takes the collection's keys (see
// [DefaultRowKeyMap]).
type SelectKeyMap struct {
	// Open opens the menu, with the cursor on the value picked.
	Open key.Binding
	// Close closes the menu without picking, and puts back the value if
	// another was previewed.
	Close key.Binding
	// Clear clears the value of a [Select.Clearable] select, while the menu
	// is closed.
	Clear key.Binding
}

// DefaultSelectKeyMap returns enter, space, down and alt+down to open the menu,
// esc to close it, and backspace and delete to clear.
func DefaultSelectKeyMap() SelectKeyMap {
	return SelectKeyMap{
		Open:  key.New("select.open", "open", "enter", "space", "down", "alt+down"),
		Close: key.New("select.close", "restore", "esc"),
		Clear: key.New("select.clear", "clear", "backspace", "delete"),
	}
}

// Registered so that a [key.Map] knows the select's IDs.
var _ = key.Register(DefaultSelectKeyMap())

// DefaultRowKeyMap returns the keys of the options in an open menu. They are
// the collection's keys that move the cursor, without the letters, and enter
// and space to pick. Letters are left out because typing them finds an
// option by its label. While letters are being typed, space adds to them, so
// that "New York" can be found.
func DefaultRowKeyMap() collection.KeyMap {
	km := collection.DefaultKeyMap()
	for _, b := range []*key.Binding{&km.Up, &km.Down, &km.PageUp, &km.PageDown, &km.Home, &km.End} {
		*b = untyped(*b)
	}
	km.Activate = km.Activate.WithKeys("enter", "space")
	km.Activate.Label = "pick"
	for _, b := range []*key.Binding{
		&km.Expand, &km.Collapse, &km.Toggle,
		&km.ExtendUp, &km.ExtendDown, &km.ExtendHome, &km.ExtendEnd, &km.SelectAll, &km.ClearSelection,
	} {
		*b = b.WithDisabled(true)
	}
	return km
}

// untyped returns b without the keys that type text. It removes them from
// the help too, so "↑/k" loses its k.
func untyped(b key.Binding) key.Binding {
	var gone []string
	keys := slices.DeleteFunc(slices.Clone(b.Keys), func(k string) bool {
		if key.TypesText(k) {
			gone = append(gone, k)
			return true
		}
		return false
	})
	if b.Help != "" && len(gone) > 0 {
		parts := slices.DeleteFunc(strings.Split(b.Help, "/"), func(p string) bool { return slices.Contains(gone, p) })
		b.Help = strings.Join(parts, "/")
	}
	return b.WithKeys(keys...)
}

// ComboKeyMap holds the keys a [Combo] handles before those of its text
// input, which edit what's typed (see [input.TextKeyMap]).
type ComboKeyMap struct {
	// Down moves the cursor to the next option, opening the menu if it's
	// closed. Up moves it to the option before. In a [Combo.GhostOnly]
	// combo, they go through the options that complete what's typed.
	Down, Up key.Binding
	// PageDown and PageUp move the cursor a page of the menu at a time.
	PageDown, PageUp key.Binding
	// Pick picks the option under the cursor and closes the menu. In a free
	// text combo, it takes the text as it is until the cursor has moved. If
	// there's no option to pick, it takes what's typed, and the key goes on
	// to the input, which submits it.
	Pick key.Binding
	// Accept picks the option whose ghost text shows. It works only while
	// there is ghost text, which needs the caret to be at the end of what's
	// typed.
	Accept key.Binding
	// Close closes the menu without picking. The menu stays closed until
	// what's typed changes or the user opens it again.
	Close key.Binding
}

// DefaultComboKeyMap returns down, ctrl+n, up, ctrl+p and the paging keys to
// move, enter to pick, tab, right and end to accept the ghost text, and esc
// to close the menu.
func DefaultComboKeyMap() ComboKeyMap {
	return ComboKeyMap{
		Down:     key.New("combo.down", "next", "down", "ctrl+n"),
		Up:       key.New("combo.up", "previous", "up", "ctrl+p"),
		PageDown: key.New("combo.page-down", "page down", "pgdown").WithHidden(),
		PageUp:   key.New("combo.page-up", "page up", "pgup").WithHidden(),
		Pick:     key.New("combo.pick", "pick", "enter"),
		Accept:   key.New("combo.accept", "accept", "tab", "right", "end").WithHelp("tab"),
		Close:    key.New("combo.close", "close", "esc"),
	}
}

// Registered so that a [key.Map] knows the combo's IDs.
var _ = key.Register(DefaultComboKeyMap())

// TagsKeyMap holds the keys a [Tags] handles before those of its [Combo],
// which move through the suggestions, and those of the text input, which edit
// what's typed.
//
// The input's Submit key, enter, submits the tags while nothing is typed (see
// [input.TextKeyMap]).
type TagsKeyMap struct {
	// Add makes a tag of what's typed. The characters set with
	// [Tags.Separators] do too.
	Add key.Binding
	// EditLast puts the last tag back in the input, while nothing is typed.
	EditLast key.Binding
	// Left and Right select the tag before and after, while nothing is typed.
	// Right goes back to the input from the last one. Edit puts the selected
	// tag back in the input, and Remove removes it.
	Left, Right, Edit, Remove key.Binding
	// Cancel leaves the selected tag, or puts back a tag that's being edited as
	// it was.
	Cancel key.Binding
}

// DefaultTagsKeyMap returns enter to add and edit a tag, backspace to edit the
// last one, left and right to select one, backspace and delete to remove it,
// and esc to cancel.
func DefaultTagsKeyMap() TagsKeyMap {
	return TagsKeyMap{
		Add:      key.New("tags.add", "add", "enter"),
		EditLast: key.New("tags.edit-last", "edit last", "backspace"),
		Left:     key.New("tags.left", "select tag", "left"),
		Right:    key.New("tags.right", "next tag", "right").WithHidden(),
		Edit:     key.New("tags.edit", "edit", "enter"),
		Remove:   key.New("tags.remove", "remove", "backspace", "delete"),
		Cancel:   key.New("tags.cancel", "cancel", "esc"),
	}
}

// Registered so that a [key.Map] knows the tags' IDs.
var _ = key.Register(DefaultTagsKeyMap())

// toggleLabel is the label of [MultiSelectKeyMap] Toggle by default.
const toggleLabel = "toggle"

// MultiSelectKeyMap holds the keys of a [MultiSelect]: those of its field, and
// those of its menu that pick. The keys that move through the options and mark
// a range of them belong to the menu's rows (see [DefaultMultiSelectRowKeyMap]).
type MultiSelectKeyMap struct {
	// Open opens the menu, and Close closes it. What's picked stays picked.
	Open, Close key.Binding
	// Remove takes away the last of the options picked, while the menu is
	// closed. With [MultiSelect.HidePicked], it does so in the open menu too while
	// there's no text in the search, and it takes away the tag that Left and
	// Right selected, if they did.
	Remove key.Binding
	// Left and Right select a tag in the field, with [MultiSelect.HidePicked] and
	// while there's no text in the search. Remove or Toggle then takes it away,
	// Close leaves it, and any other key acts on the menu again.
	Left, Right key.Binding
	// Toggle picks the option under the cursor, or takes it away, and leaves the
	// menu open. While the text in the search and a space still match an option,
	// a key that types a space types it instead.
	Toggle key.Binding
	// All picks every option that the search shows, as far as [MultiSelect.Max]
	// allows, and None takes those away. If one key is bound to both, it runs
	// None once there's nothing left for All to pick.
	All, None key.Binding
}

// DefaultMultiSelectKeyMap returns enter, space, down and alt+down to open the
// menu, esc to close it, backspace and delete to remove the last pick, left and
// right to select one, space and enter to toggle an option, and ctrl+a to pick
// all, then none.
func DefaultMultiSelectKeyMap() MultiSelectKeyMap {
	return MultiSelectKeyMap{
		Open:   key.New("multiselect.open", "open", "enter", "space", "down", "alt+down"),
		Close:  key.New("multiselect.close", "close", "esc"),
		Remove: key.New("multiselect.remove", "remove", "backspace", "delete"),
		Left:   key.New("multiselect.left", "select tag", "left"),
		Right:  key.New("multiselect.right", "next tag", "right").WithHidden(),
		Toggle: key.New("multiselect.toggle", toggleLabel, "space", "enter"),
		All:    key.New("multiselect.all", "all", "ctrl+a"),
		None:   key.New("multiselect.none", "none", "ctrl+a"),
	}
}

// Registered so that a [key.Map] knows the multi-select's IDs.
var _ = key.Register(DefaultMultiSelectKeyMap())

// DefaultMultiSelectRowKeyMap returns the keys of the options in the open menu of
// a [MultiSelect]. They are the collection's keys that move the cursor, without
// the letters, which go to the search, and those that mark a range. While
// there's text in the search, home and end move its caret instead.
func DefaultMultiSelectRowKeyMap() collection.KeyMap {
	km := DefaultRowKeyMap()
	all := collection.DefaultKeyMap()
	km.Activate = km.Activate.WithDisabled(true) // Toggle's keys pick
	km.ExtendUp, km.ExtendDown = all.ExtendUp, all.ExtendDown
	km.ExtendHome, km.ExtendEnd = all.ExtendHome, all.ExtendEnd
	return km
}
