// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import "bloomfx.dev/bloom/key"

// KeyMap holds the keys of a question, and of work while it runs. The control
// that answers a question has keys of its own, such as the arrows of a list. They
// come first, except before Interrupt.
type KeyMap struct {
	// Submit answers with what's typed or picked.
	Submit key.Binding
	// Cancel leaves the question, or asks the work to stop. In a list whose filter
	// is open, the key closes the filter first. Interrupt does the same from
	// anywhere, and isn't listed in the hints.
	Cancel, Interrupt key.Binding
	// Yes and No answer a confirm at once.
	Yes, No key.Binding
}

// DefaultKeyMap returns the default keys: enter submits, esc and ctrl+c cancel, and
// y and n answer a confirm.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Submit:    key.New("ask.submit", "submit", "enter").WithOrder(1).WithWeight(1),
		Cancel:    key.New("ask.cancel", "cancel", "esc").WithOrder(2).WithWeight(1),
		Interrupt: key.New("ask.interrupt", "cancel", "ctrl+c").WithPriority().WithHidden(),
		Yes:       key.New("ask.yes", "yes", "y").WithWeight(1),
		No:        key.New("ask.no", "no", "n").WithWeight(1),
	}
}

// Registering the keys lets a [key.Map] recognize their IDs.
var _ = key.Register(DefaultKeyMap())
