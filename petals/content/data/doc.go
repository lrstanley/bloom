// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package data shows structured data, such as a JSON or YAML file, as a tree to
// look through. Objects and arrays fold, with how many values are in them, and
// values are colored by their type. A filter finds values by a path, a condition
// or their text. The path of the value under the cursor shows below, and it and
// the value can be copied.
//
// It is built on [bloomfx.dev/petals/collection], which moves the cursor and lays
// out only the rows in sight. A value costs nothing until it's looked at, so a
// document of a million values opens as fast as a small one.
//
//	docs, err := data.ParseJSON(b)
//	if err != nil {
//		return err // says on which line and column
//	}
//	m.explorer = data.New(docs...).Title("pod.json").FocusFrom(&m.focus)
//
// # Documents
//
// A [Node] is a value with the values inside it. [ParseJSON] makes them from
// JSON. The keys keep their order, and numbers the way they're written. It reads
// any number of values after each other, so it also reads JSON Lines. Each is a
// document with a row of its own.
//
// For YAML, use the Parse function of [bloomfx.dev/petals/content/data/yaml]. That
// is a module of its own, so that only programs that read YAML depend on a parser
// for it. For any other format, make the nodes from what its parser returns.
//
// [Model.Syntax] sets whether the values are written as [JSON] or [YAML],
// whatever they were read from.
//
// [Model.SetNodes] replaces the documents, for example once a file has changed.
// The cursor and what's expanded stay with their paths.
//
// # Paths
//
// The line under the rows has the path of the value under the cursor, such as
// ".spec.containers[0].image". A click on a part of it goes to that value. The
// path is an expression of the filter, and of jq. A key that isn't a plain name
// goes in brackets, as in `.labels["app.kubernetes.io/name"]`. [Model.Reveal]
// goes to a path, and [Model.HidePath] leaves the line out.
//
// # Filtering
//
// The / key opens the filter, a line above the rows. It shows the values it
// finds and what they're in, expanded, and says how many it found. Enter goes
// back to the rows, and esc clears the filter.
//
// A query is text to find, unless it starts with a dot or with "select(". The
// text can be in a key or a value, and each of its words has to be in one of the
// two. "name: web" finds a key with "name" at its end, and text in quotes is
// found as it is, spaces and all. Case counts only if the query has capitals.
//
// A query that starts with a dot is an expression, in a small part of jq's
// language:
//
//	.spec.replicas             a key
//	.labels["a key"]           a key that isn't a plain name
//	.items[0]  .items[-1]      an item, or one counted from the end
//	.items[1:3]                items 1 and 2
//	.items[]                   each item, or each value of an object
//	..                         the value, and everything inside it
//	..image                    each "image" anywhere, short for ..|.image
//	.a, .b                     both
//	.items[] | .name           what's on the right, for each on the left
//	select(.replicas > 1)      only the values this holds for
//
// In a condition, == != < <= > >= compare, "and", "or" and "not" combine, and
// length, type, has("key"), contains("text"), startswith("text"),
// endswith("text") and test("regexp"; "i") test. Strings, numbers, booleans,
// nulls, arrays, objects, scalars, iterables and values keep the values of those
// types.
//
// It differs from jq in a few ways, because it finds values instead of making
// them:
//
//   - An expression must give values of the document. ".items | length" doesn't.
//   - A query that starts with "select(" looks everywhere, as with "..|" before it.
//   - A path to something that isn't there finds nothing, and is no error.
//   - A < or > only holds between two numbers or two strings.
//   - While a name at the end is being typed, it finds the keys that start with
//     it.
//
// The parts of an expression are colored as it's typed, as they are in the rows.
// While an expression isn't finished or has something wrong with it, the end of
// the filter's line says what, and the rows stay as they were. See
// [Model.FilterErr].
//
// # Mouse
//
// A click on an object or array expands or folds it, and a click on any other
// value activates it. The wheel, a drag across the rows and the scrollbar move
// the cursor. The keys that copy, at the end of the path's line, can be clicked.
//
// # Keys
//
// The explorer's own bindings are in [DefaultKeyMap], with these IDs:
//
//	data.filter           /               open the filter
//	data.apply-filter     enter           back to the rows (while typing)
//	data.clear-filter     esc             clear the filter
//	data.fold             space           expand or fold
//	data.copy-path        y               copy the path
//	data.copy-value       Y               copy the value
//	data.expand-inside    shift+right, L  expand a value and everything inside it
//	data.collapse-inside  shift+left, H   fold a value and everything inside it
//
// The rows take the collection's keys, with the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]): the arrows, h, j, k and l,
// and the paging keys move, expand and collapse. Enter expands or folds, and
// activates a value that has nothing inside it.
//
// The bindings are on the explorer's node, and [bloom.Root.Update] routes keys to
// them. Pass every other message to [Model.Update], for text pasted into the
// filter.
//
// # Styles
//
// [Model.Look] marks the cursor's row, [Model.Guides] draws lines in the indent,
// and [Model.Boxed] puts the explorer in a box. [Styles] has the rest, with a
// style for each type of value in [Tokens]. Without colors, quotes and brackets
// still tell the types apart.
package data
