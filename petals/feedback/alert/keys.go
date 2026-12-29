// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys an [Alert] handles while one of its buttons has focus.
// Enter and space press the button (see [control.ButtonKeyMap]). The actions
// have keys of their own (see [Alert.Action]).
type KeyMap struct {
	// Dismiss dismisses an alert that is [Alert.Dismissible].
	Dismiss key.Binding
}

// DefaultKeyMap returns x and delete to dismiss, as for a toast.
func DefaultKeyMap() KeyMap {
	return KeyMap{Dismiss: key.New("alert.dismiss", "dismiss", "x", "delete")}
}

// Registered so that a [key.Map] knows the ID of the alert's binding.
var _ = key.Register(DefaultKeyMap())
