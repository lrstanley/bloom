// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package scope takes the focus out of a petal that kept it inside, such as a
// dialog.
package scope

import (
	"slices"

	"bloomfx.dev/bloom"
)

// Leave undoes the [bloom.Focus.Push] of the scope with the given ID, and gives
// the focus back to what had it before. It does nothing if f is nil or not in
// that scope.
//
// If something opened over the scope and still has the focus, that keeps it.
// Once that closes, the focus goes to what had it before both.
func Leave(f *bloom.Focus, id bloom.ID) {
	if f == nil {
		return
	}
	scopes := f.Scopes()
	i := slices.IndexFunc(scopes, func(s bloom.FocusScope) bool { return s.ID == id })
	switch {
	case i < 0:
	case i == len(scopes)-1:
		f.Pop()
	default:
		scopes[i+1].Return = scopes[i].Return
		f.SetScopes(slices.Delete(scopes, i, i+1)...)
	}
}
