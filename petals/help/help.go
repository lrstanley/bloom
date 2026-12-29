// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package help

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/capital"
)

// Hint is a binding as help shows it. An Annotate function (see
// [Bar.Annotate]) fills in what the binding doesn't say itself: whether it
// can run, how much it matters, and whether it's listed.
type Hint struct {
	bloom.KeyBinding

	// Scope is the ID of the node the binding is on.
	Scope bloom.ID
	// Status is whether the hint's action can run, marked as in the
	// [bloomfx.dev/petals/feedback] petal. Why is the app's own reason,
	// shown in the hint's tooltip. A binding that doesn't work now (see
	// [bloom.KeyBinding.Active]) starts as [feedback.Unavailable].
	Status feedback.Status
	Why    string
	// Members are the hints that this hint combines, if it stands for a
	// [key.Binding.Group]. They are in the order keys reach them, and a
	// click on a member's key runs that member. Members is nil for a hint
	// that isn't in a group.
	Members []Hint
}

// HintOf returns the binding b, on the node with ID scope, as a hint, and
// reports whether to list it. A binding isn't listed if it's
// [key.Binding.Hidden], or if bindings before it take all its keys. If
// annotate isn't nil, it fills in the hint (see [Bar.Annotate]), and can
// hide it.
//
// Use it to list bindings in another way than this package does, such as in
// a menu, by the same rules.
func HintOf(b bloom.KeyBinding, scope bloom.ID, annotate func(*Hint)) (Hint, bool) {
	if b.Hidden || b.Shadowed {
		return Hint{}, false
	}
	h := Hint{KeyBinding: b, Scope: scope}
	if !b.Active {
		h.Status = feedback.Unavailable
	}
	if annotate != nil {
		annotate(&h)
	}
	return h, !h.Hidden
}

// scopeName returns the default name of s. That is the ID of its first
// binding up to the first dot, such as "Files" for "files.up". A scope
// without bindings is named for its own ID.
func scopeName(s bloom.KeyScope) string {
	name := string(s.ID)
	if len(s.Bindings) > 0 {
		name, _, _ = strings.Cut(s.Bindings[0].ID, ".")
	}
	return capital.First(name)
}
