// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
)

// view is the source of one side: some of the items of src. at is where each of
// them is there.
type view struct {
	src list.Source
	at  []int
}

// Len implements [list.Source].
func (v view) Len() int { return len(v.at) }

// Item implements [list.Source].
func (v view) Item(i int) list.Item { return v.src.Item(v.at[i]) }

// ordered returns a view of the items with the given keys, in that order. at is
// where each key is in src.
func ordered(src list.Source, at map[string]int, keys []string) view {
	v := view{src: src, at: make([]int, len(keys))}
	for n, k := range keys {
		v.at[n] = at[k]
	}
	return v
}

// grouped returns a view of the items of src that in reports true for, in the
// order of src. It has the headings of the groups that still have items, and
// the separators between them. all is src as a collection reads it.
func grouped(src list.Source, all collection.Source, in func(i int) bool) view {
	v := view{src: src}
	// The heading and the separator since the last item that is in the view.
	// They show once another one does.
	heading, separator := -1, -1
	for i := range all.Len() {
		if it := all.Item(i); it.Inert {
			if it.Text == "" {
				heading, separator = -1, i
			} else {
				heading = i
			}
			continue
		}
		if !in(i) {
			continue
		}
		if separator >= 0 && len(v.at) > 0 {
			v.at = append(v.at, separator)
		}
		if heading >= 0 {
			v.at = append(v.at, heading)
		}
		heading, separator = -1, -1
		v.at = append(v.at, i)
	}
	return v
}
