// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package dropdown holds fields that open a menu of options.
//
// [Select] is a field that shows a value and opens a menu to pick another:
//
//	region := dropdown.New(
//		dropdown.Option[string]{Value: "eu-west-1", Label: "Dublin", Detail: "eu-west-1", Group: "Europe"},
//		dropdown.Option[string]{Value: "eu-central-1", Label: "Frankfurt", Detail: "eu-central-1", Group: "Europe"},
//		dropdown.Option[string]{Value: "ap-northeast-2", Label: "Seoul", Group: "Asia Pacific", Disabled: true, Why: "no quota"},
//	).Label("Region").FocusFrom(&m.focus).OnPreview(m.showRegion)
//
// [Combo] is a text input whose menu suggests the options that match what's
// typed. It works as a combobox or an autocomplete (see Combos, below):
//
//	service := dropdown.NewCombo(services...).Placeholder("Search services").
//		Recent(5).OnCreate(m.addService).FocusFrom(&m.focus)
//
// [Tags] is a combo for several values, each of which shows as a tag that can be
// removed (see Tags, below):
//
//	topics := dropdown.NewTags(known...).Label("Topics").Max(5).Counter(true).
//		Validate(checkTopic).FocusFrom(&m.focus)
//
// [MultiSelect] is a field for several of a list of options, which are checked in
// a menu that stays open (see Multi-selects, below):
//
//	services := dropdown.NewMultiSelect(known...).Label("Services").Max(6).
//		FocusFrom(&m.focus)
//
// The sections below describe a Select, up to the section on Combos.
//
// # The menu
//
// The menu floats in a layer of the select's own layout, from
// [bloomfx.dev/petals/overlay]. It can therefore extend past the edges of a
// dialog the select is in, and the program does nothing to show it.
//
// The menu is at least as wide as the field. It opens below the field, or
// above it where there's no room below. It shows at most [MenuStyles]
// MenuRows rows of options, or as many as fit in the room it has, and the
// rest scroll. While they scroll, a scrollbar is drawn beside them, or on
// the menu's border where it has one. [Select.HideScrollbar] leaves the
// scrollbar out.
//
// Options next to each other with the same [Option.Group] go under a heading
// with the group's name, and a line separates one group from the next. An
// option's [Option.Detail] is beside its label, and the details line up in a
// column. Its [Option.Hint] shows on a line under the options while the
// cursor is on it. The value picked has a check mark.
//
// A [Option.Disabled] option is struck through, and shows [Option.Why] in
// place of its detail. The cursor can rest on it, but it can't be picked.
//
//	Region  Paris              ▴
//	          Europe
//	            Dublin     eu-west-1
//	          ✓ Frankfurt  eu-central-1
//	        ▎   Paris      eu-west-3
//	        ────────────────────────────
//	          Asia Pacific
//	            Seoul      ⊘ no quota
//	                       esc restores
//
// # Picking
//
// Enter, space, down or a click opens the menu, with the cursor on the value
// picked. The arrows move the cursor. Enter, space or a click picks the
// option under it and closes the menu.
//
// Typing the first letters of an option's label moves the cursor to that
// option, and opens the menu if it's closed. The letters typed are marked in
// the option's label, and shown on the menu's top border where it has one.
// While letters are being typed, space adds to them, so "New York" can be
// found. [Select.Typeahead] turns this off.
//
// Esc, a click outside the menu, or moving the focus out of it closes the
// menu without picking.
//
// [Select.Preview] or [Select.OnPreview] turns on previewing, so that the
// user can try a value before picking it. While the menu is open, the field
// shows the option under the cursor, and the select sends a [PreviewMsg]
// each time that changes. The page can then show the option too, for example
// a theme. Closing the menu without picking puts the value back, and sends a
// PreviewMsg with Restored set. The menu says which key does this.
//
// When the user picks another option, the select runs [Select.OnChange], or
// sends a [ChangeMsg] if OnChange isn't set. It runs [Select.OnPreview] in
// place of sending a PreviewMsg. A program sets the value with
// [Select.SetValue], [Select.Select] and [Select.Clear], which send nothing.
//
// # The field
//
// [Select.Placeholder] sets the text shown while nothing is picked.
// [Select.Clearable] is for an optional value: it adds a button that clears
// the value, and makes backspace and delete clear it too. [Select.Required]
// makes the select invalid while nothing is picked. Its error is then
// [ErrRequired], which [Select.Check] shows under the field.
//
// [Select.Disabled] dims the select and takes it out of the focus order.
//
// [Select.Status] marks a select that can't be changed the way
// [bloomfx.dev/petals/feedback] marks actions everywhere. The value is
// struck through, the status's mark takes the place of the arrow, and the
// tooltip says why. The select still takes focus, so that keyboard users can
// reach the reason. A key or a click that would open the menu shows the
// reason for a while instead.
//
// # Routing
//
// The field's node carries the select's keys, and [bloom.Root.Update] routes
// keys to it while it has focus. While the menu is open, the field captures
// every key. The options therefore take the arrows before the nodes around
// the select do, and letters find options before the program's keys run.
//
// Give the select the model's focus with [Select.FocusFrom]. Tab and a click
// can then move the focus to it, and the menu closes when the focus leaves
// it. Pass the select every message, with the frame on screen, after the
// Root has handled the message:
//
//	cmd, _ := m.region.Update(msg, m.ui.Frame())
//
// A program that routes keys itself, without the Root, passes them to
// [Select.HandleKey], which handles them as [key.Run] does.
//
// # Keys
//
// The select's own bindings are in [DefaultSelectKeyMap], with these IDs:
//
//	select.open   enter, space, down, alt+down  open the menu
//	select.close  esc                           close the menu, restoring the value
//	select.clear  backspace, delete             clear a clearable select's value
//
// The options of the open menu take the collection's keys, with the
// collection's IDs, as [DefaultRowKeyMap] sets them (see
// [Select.RowKeyMap]). Up, down, ctrl+p, ctrl+n, the paging keys, home and
// end move the cursor. Enter and space pick, with the ID
// collection.activate. The letters j and k don't move, because they are
// for typing.
//
// # Styles
//
// [Select.Look] sets how the field is framed. The looks are those of a text
// input, so a select matches an input beside it:
//
//   - [Inset] is a filled well.
//   - [Boxed] is a box with the label on its top border.
//   - [Underline] is a line under the field.
//   - [Inline] has no frame.
//
// For any other look, give [Select.Styles] or [Select.StylesFunc] a
// [SelectStyles], starting from [SelectStylesFor] a look.
//
// The menu's styles are [MenuStyles]. The menu is on the [style.Overlay]
// layer, and its shade sets it apart. Where the shade can't show, as with 16
// colors or none, it's in a box instead. Its options are drawn by a
// [bloomfx.dev/petals/collection/list], with its [list.Styles]. The menu
// fades in and out with the theme's motion.
//
// # Combos
//
// The field of a [Combo] is a [bloomfx.dev/petals/input] text input,
// which handles its typing, editing, caret and mouse. [Combo.Input] gives
// access to it, for what the combo doesn't set itself, for example a
// prefix or validation.
//
// Typing opens the menu with the options that match what's typed, best match
// first, as fzf ranks them. The letters that matched are highlighted.
// [Combo.Matcher] sets another way to match, for example by the words typed.
//
// Down, or pressing the mouse button on the field, opens the menu with every
// option in its group, and the value picked checked. [Combo.Recent] keeps
// the options picked last, and the menu shows those first, under a heading
// of their own. The cursor passes over options that can't be picked. Esc
// closes the menu, which stays closed until what's typed changes or the user
// opens it again.
//
//	kbn
//	╭──────────────────────────────╮
//	│▎   k8s-bundle-ctl  svc       │
//	│    kube-bench      job       │
//	│    ⠹ Searching…              │
//	│    + Create "kbn"            │
//	╰──────────────────────────────╯
//
// If the label of the option under the cursor starts with what's typed, the
// rest of the label shows after it as ghost text, along with the key that
// accepts it. Tab picks that option, and so does right or end at the end of
// the text.
//
// [Combo.GhostOnly] keeps the menu closed and suggests with ghost text
// alone, as a shell does. Down and up then go through the options that
// complete what's typed.
//
// Enter picks the option under the cursor and closes the menu.
//
// A combo is strict by default, which means its value is one of the options,
// or none. When the focus leaves, or enter is pressed with no option to
// pick, a strict combo settles what's typed:
//
//   - The label of an option, in any case, picks that option.
//   - Any other text is replaced by the label of the value picked before.
//   - Empty text clears the value.
//
// With [Combo.Strict] off, the combo takes free text. The value is what's
// typed, and also the option with that label, if there is one. Enter takes
// the text as it is, until the cursor moves onto an option.
//
// When the user changes the value, the combo runs [Combo.OnChange], or sends
// a [ChangeMsg] if OnChange isn't set. Its Text is what the field shows.
//
// [Combo.Creatable] adds a row after the options for creating what's typed,
// while no option has that label. Picking the row runs [Combo.OnCreate], or
// sends a [CreateMsg] if OnCreate isn't set. The program then adds an option
// for the text, and picks it with [Combo.SetValue].
//
// [Combo.Load] gets the options for what's typed from a function, for
// example one that searches a server. The function runs in a command of its
// own once typing pauses. While options are loading, a row says so, under
// the options the combo already had, matched to what's typed. Once the new
// options arrive, they show in the order given. If loading fails, the error
// shows in place of the loading row.
//
// Only the answer to the last request counts, and the contexts of earlier
// requests are canceled. Pass the combo every message, with the frame on
// screen, after the Root has handled the message, as for a select. A combo
// that loads options needs this to receive them:
//
//	cmd, _ := m.service.Update(msg, m.ui.Frame())
//
// The combo's bindings come before those of its input (see
// [input.DefaultTextKeyMap]). They are in [DefaultComboKeyMap], with
// these IDs:
//
//	combo.down       down, ctrl+n     next option, opening the menu
//	combo.up         up, ctrl+p       option before
//	combo.page-down  pgdown           a page of options on
//	combo.page-up    pgup             a page of options back
//	combo.pick       enter            pick the option under the cursor, or take what's typed
//	combo.accept     tab, right, end  pick the option whose ghost text shows
//	combo.close      esc              close the menu
//
// A combo has the same looks, set with [Combo.Look]. [ComboStyles] holds
// the styles of its input, of its menu, which are the same as a select's,
// and of the menu's rows that aren't options. Make it with [ComboStylesFor]
// a [Look].
//
// # Tags
//
// A [Tags] is a field with a tag for each of its values, and a text input after
// them. The tags go on as many lines as they need, and the field grows with them.
//
//	╭─ Topics ───────────────────────── 3/5 ─╮
//	│ [go ×] [tui ×] [bubble tea ×] lip      │
//	╰────────────────────────────────────────╯
//	╭────────────────────────────────────────╮
//	│▎   lipgloss     4,102                  │
//	│    lipgloss-v2  310                    │
//	╰────────────────────────────────────────╯
//
// Enter makes a tag of what's typed, and so does a comma, or any other of the
// [Tags.Separators]. Leaving the field does too. Pasted text is split at the
// separators and at line breaks.
//
// The menu is that of a combo. It suggests the options that match what's typed,
// except those added already. Enter takes the text as it is until the cursor moves
// onto an option. With [Tags.Strict] on, only the options can be tags. [Tags.Combo]
// gives access to the combo, for example to load the options.
//
// While nothing is typed, backspace puts the last tag back in the input. Left and
// right select a tag, which enter then edits in its place, and backspace or delete
// removes. With the mouse, a click on a tag's "×" removes it, a click on the rest
// of it selects it, and a double click edits it.
//
// A tag that's there already isn't added again, whatever its case, and a line under
// the field says so. [Tags.Max] sets how many tags there can be, and
// [Tags.Counter] shows how many there are. At the limit, nothing more can be
// typed until a tag is removed.
//
// [Tags.Validate] checks each tag. One that isn't valid stays, in the danger tone,
// with its error under the field and in its tooltip.
//
// When the user changes the tags, the field runs [Tags.OnChange], or sends
// a [TagsChangeMsg]. Enter with nothing typed submits them, which runs
// [Tags.OnSubmit] or sends a [TagsSubmitMsg]. Pass the field every message, as for
// a combo.
//
// Its bindings come before those of its combo and of its input. They are in
// [DefaultTagsKeyMap], with these IDs:
//
//	tags.add        enter              make a tag of what's typed
//	tags.edit-last  backspace          put the last tag back in the input
//	tags.left       left               select the tag before
//	tags.right      right              select the tag after
//	tags.edit       enter              edit the selected tag
//	tags.remove     backspace, delete  remove the selected tag
//	tags.cancel     esc                leave the selected tag, or undo its edit
//
// [TagsStyles] holds the styles of a combo and those of the tags. Make it with
// [TagsStylesFor] a [Look].
//
// # Multi-selects
//
// A [MultiSelect] is for picking several options from a list, where a Tags is for
// typing them. Its field stays on one line, unless its picks leave the menu. Once what's picked doesn't fit there,
// the rest folds into a badge, whose tooltip names them.
//
//	╭─ Services ─────────────────────────────╮
//	│ [api ×] [web ×] [worker ×] [+3]      ▴ │
//	╰────────────────────────────────────────╯
//	╭────────────────────────────────────────╮
//	│  ⌕ filter…              6/6        all │
//	│────────────────────────────────────────│
//	│  [x] api                               │
//	│▎ [x] web                               │
//	│  [ ] billing  ⊘ max 6                  │
//	╰─────────── space toggle · ctrl+a none ─╯
//
// The menu opens as a select's does, and stays open. Space, enter or a click picks
// the option under the cursor, or takes it away. Shift with a move, or dragging
// across the options, picks a range. Each change counts at once, so closing the
// menu keeps it.
//
// Letters go to the search at the top of the menu, which leaves only the options
// that match, best first. A pick keeps the options as they are, and the next letter
// starts another search. Space is typed instead of picking while what's typed and
// a space still match an option, so "New York" can be found. Enter picks then too.
// [MultiSelect.Searchable] leaves the search out, for a few options.
//
// The buttons in the menu pick all of the options and none. While something is
// typed in the search, they act only on the options that match it. Ctrl+a does
// both: it picks all, and once there's nothing left to pick, none.
//
// [MultiSelect.Max] sets how many can be picked. The menu counts them, and at the
// limit the other options are disabled and say why. Picking a range or all stops
// there too. A [Option.Disabled] option stays as the program sets it, picked or
// not.
//
// The field shows what's picked in one of these ways:
//
//	[api ×] [web ×] [+4]      Chips, the default: a click on "×" removes one
//	api, web, worker [+3]     List
//	[1 web ×] [2 api ×]       Chips with MultiSelect.Ordered
//	1 web  2 api  3 worker    List with MultiSelect.Ordered
//
// With [MultiSelect.Ordered] on, the options are numbered in the order that they're
// picked, in the field and in the menu, and [MultiSelect.Value] has them in that
// order. Otherwise they're in the order of the options.
//
// [MultiSelect.HidePicked] replaces the check boxes. A pick then leaves the menu for
// the field, and goes back to its place in the menu when it's taken away. The menu
// holds what's left to pick, which suits a few picks out of many options.
//
//	╭─ Services ─────────────────────────────╮
//	│ [web ×] [worker ×] [billing ×]       ▴ │
//	│ [cron ×]                               │
//	╰────────────────────────────────────────╯
//	╭────────────────────────────────────────╮
//	│  ⌕ filter…        4 picked  ctrl+a all │
//	│────────────────────────────────────────│
//	│▎ api                                   │
//	│  db                                    │
//	╰──────────────────── space pick · none ─╯
//
// Only the field shows what's picked then, so it doesn't fold any of it away. It
// always shows tags, on as many lines as they need. While there's no text in the
// search, left and right select a tag, which backspace, delete, enter or space takes
// away, and esc leaves. Without one selected, backspace takes away the last, in the
// open menu too. All and none work as with check boxes: while something is typed,
// none takes away the picks that match it.
//
// When the user changes what's picked, the field runs [MultiSelect.OnChange], or
// sends a [MultiChangeMsg]. Pass the field every message, as for a combo.
//
// Its bindings are in [DefaultMultiSelectKeyMap], with these IDs:
//
//	multiselect.open    enter, space, down, alt+down  open the menu
//	multiselect.close   esc                           close it
//	multiselect.remove  backspace, delete             remove the last pick, or the selected tag
//	multiselect.left    left                          select the tag before (with HidePicked)
//	multiselect.right   right                         select the tag after (with HidePicked)
//	multiselect.toggle  space, enter                  pick the option under the cursor, or take it away
//	multiselect.all     ctrl+a                        pick all
//	multiselect.none    ctrl+a                        pick none, once all are picked
//
// To have a key that picks none at any time, bind multiselect.none to another one.
// The keys that move through the options and mark a range are the collection's,
// from [DefaultMultiSelectRowKeyMap]. The search takes the keys of a text input.
//
// [MultiSelectStyles] holds the styles of the field, of what's picked, and of the
// menu. Make it with [MultiSelectStylesFor] a [Look].
//
// [key.Run]: https://pkg.go.dev/bloomfx.dev/bloom/key#Run
// [style.Overlay]: https://pkg.go.dev/bloomfx.dev/bloom/style#Overlay
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [input.DefaultTextKeyMap]: https://pkg.go.dev/bloomfx.dev/petals/input#DefaultTextKeyMap
package dropdown
