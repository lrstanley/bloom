// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import "slices"

// defaultRecent is how many colors a [Recent] keeps unless it's told otherwise.
const defaultRecent = 9

// Recent is the colors picked last, which a [Picker] shows as swatches. The
// program makes one with [NewRecent] and gives it to the picker with
// [Picker.Recent]. Pickers given the same Recent share its colors.
//
// It isn't safe for concurrent use.
type Recent struct {
	colors []RGB // newest first
	limit  int
}

// NewRecent returns the recent colors cs, newest first, for example those that
// [Recent.Colors] returned when the program last ran. It keeps up to 9.
func NewRecent(cs ...RGB) *Recent {
	r := &Recent{limit: defaultRecent}
	for _, c := range slices.Backward(cs) {
		r.Add(c)
	}
	return r
}

// Limit sets how many colors are kept, at least one. The oldest are dropped.
func (r *Recent) Limit(n int) *Recent {
	r.limit = max(n, 1)
	r.trim()
	return r
}

// Add puts c first. If it's there already, it moves. A picker adds each color
// that's picked, so call Add only for colors that come from elsewhere.
func (r *Recent) Add(c RGB) {
	r.colors = slices.DeleteFunc(r.colors, func(o RGB) bool { return o == c })
	r.colors = slices.Insert(r.colors, 0, c)
	r.trim()
}

// Colors returns a copy of the colors, newest first, for example to save them.
func (r *Recent) Colors() []RGB { return slices.Clone(r.colors) }

func (r *Recent) trim() { r.colors = r.colors[:min(len(r.colors), r.limit)] }
