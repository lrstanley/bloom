// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package query is a search field that takes filters as well as text, such as
// status:open label:bug. A filter becomes a chip once it's typed, a menu suggests the
// fields and their values, and the rest is text to search for:
//
//	╭─ Issues ─────────────────────────────── 42 of 318 ─╮
//	│ ⌕  status:open   label:bug   age:>7d  timeout la   │
//	╰────────────────────────────────────────────────────╯
//	                                       ╭────────────────────────────╮
//	                                       │▎ label:  what it's about   │
//	                                       ╰── tab accept · up history ─╯
//
// For text alone, use an [input.Text], and to pick from a list, a [dropdown.Combo].
//
// # Fields
//
// A [Field] is something to filter by. Its values are what the menu suggests, with how
// many items have each:
//
//	m.search = query.New(
//		query.Field{Name: "status", Strict: true, Values: []query.Value{
//			{Text: "open", Count: 212, Tone: style.Success},
//			{Text: "closed", Count: 106},
//		}},
//		query.Field{Name: "label", Tone: style.Danger, Suggest: m.labels},
//		query.Field{Name: "age", Ordered: true, Validate: checkAge, Hint: "a duration such as 7d"},
//	).Label("Issues").Look(query.Boxed).FocusFrom(&m.focus)
//
// Any value can be typed unless the field is Strict, or Validate has something against it. A
// filter that can't be used is marked, with the reason under the field, and is left out of the
// query.
//
// # Operators
//
// An operator can go before the value:
//
//	label:bug     is
//	label:!bug    is not
//	label:~bu     contains
//	label:!~bu    doesn't contain
//	age:<7d       less, and <= for at most
//	age:>7d       more, and >= for at least
//
// Those that compare more and less are for fields that are Ordered. A value with a space in it
// goes in quotes, as in label:"good first issue". A word with a colon that doesn't start with
// a field's name is text, such as a URL, and so is anything else in quotes.
//
// # Searching
//
// The field doesn't search. It gives the program a [Query] when that changes, and the program
// says how many items it finds with [Model.Count]:
//
//	m.search.OnChange(func(msg query.ChangeMsg) tea.Cmd {
//		m.shown = m.find(msg.Query)
//		m.search.Count(len(m.shown), len(m.issues))
//		return nil
//	})
//
// [Filter.Matches] compares an item's values to a filter, and [Op.Holds] is for those that the
// program compares itself:
//
//	func (i issue) matches(f query.Filter) bool {
//		switch f.Field {
//		case "label":
//			return f.Matches(i.labels...)
//		case "age":
//			age, _ := parseDays(f.Value)
//			return f.Op.Holds(cmp.Compare(i.age, age))
//		}
//		return false
//	}
//
// Text is searched for as it's typed. A filter isn't part of the query until it's whole: once
// there's a space after it, the caret goes elsewhere, or the query is submitted. Two filters by
// the same field both have to hold. [Parse] reads a query without a field on screen, such as one
// from the command line.
//
// Keep the field in the model, and pass it every message after [bloom.Root.Update] has handled
// it, for pasted text and to close the menu once the focus leaves:
//
//	cmd, _ := m.search.Update(msg, m.ui.Frame())
//
// # History
//
// With [Model.History], each query submitted is kept, and up and down go through them. What was in
// the field before is still there past the newest.
//
// # Saved searches
//
// A [Saved] is a list of searches with names, for beside what they search:
//
//	╭─ Saved ──────── ctrl+s ─╮
//	│▎ • my open bugs    42 × │
//	│    needs triage    17   │
//	│    + save this query    │
//	╰─────────────────────────╯
//
//	m.saved = query.NewSaved(m.search, searches...).FocusFrom(&m.focus).OnChange(m.writeSearches)
//
// Picking one submits it, and the one that's in the field is marked. [Saved.SetSearches] changes
// the counts.
//
// # Keys
//
// The field's bindings are in [DefaultKeyMap], with these IDs:
//
//	query.accept   tab         accept the suggestion under the menu's cursor
//	query.submit   enter       submit the query, or accept the suggestion moved to
//	query.reopen   backspace   turn the filter before the caret back into text
//	query.next     down        the next suggestion, or open the menu
//	query.prev     up          the suggestion before, once down was pressed
//	query.older    up          the query submitted before
//	query.newer    down        the query submitted after
//	query.close    esc         close the menu
//	query.clear    esc         empty the field, once the menu is closed
//	query.save     ctrl+s      save the query, in a field with a list of saved searches
//
// Enter also accepts a suggestion where what's typed can't be submitted, which the menu says at
// its bottom: a filter without a value, or part of a value of a Strict field.
//
// The others edit, with the IDs of [textedit.DefaultKeyMap]. A filter is one character to them, so
// ctrl+w deletes it, and ctrl+o also turns it back into text.
//
// The list of saved searches has the keys of a [list.Model], and these, which are in
// [DefaultSavedKeyMap]:
//
//	saved.remove   d, delete   remove the search under the cursor
//	saved.cancel   esc         leave the name of a new one without saving it
//
// # Mouse
//
// A click on the field opens the menu, and one on a suggestion accepts it. A click on a filter
// selects it, to delete or copy, and a double click turns it back into text. The "×" at the end empties
// the field. In the list, a click runs a search, and the "×" on the row under the pointer removes it.
//
// # Styles
//
// [Model.Look] sets how the field is framed, as for the other inputs. For anything else, give a
// [Styles] to [Model.Styles], or build one in [Model.StylesFunc], starting from [StylesFor]. A filter is in
// the tone of its value or its field. One that can't be used is underlined as well, so it can be told
// apart without color.
//
// [dropdown.Combo]: https://pkg.go.dev/bloomfx.dev/petals/control/dropdown#Combo
// [input.Text]: https://pkg.go.dev/bloomfx.dev/petals/input#Text
// [list.Model]: https://pkg.go.dev/bloomfx.dev/petals/collection/list#Model
// [textedit.DefaultKeyMap]: https://pkg.go.dev/bloomfx.dev/petals/input/textedit#DefaultKeyMap
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package query
