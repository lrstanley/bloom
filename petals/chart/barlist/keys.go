// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import "bloomfx.dev/bloom/key"

// KeyMap holds the bar list's own keys. Those that move the cursor and open an item are
// in a [bloomfx.dev/petals/collection.KeyMap], for [Model.RowKeyMap].
type KeyMap struct {
	// All shows all of the items, or only the top ones again. It's bound only if there are
	// more than [Model.Top] shows.
	All key.Binding
}

// DefaultKeyMap returns a to show all of the items.
func DefaultKeyMap() KeyMap {
	return KeyMap{All: key.New("barlist.all", "all", "a")}
}

// Registered so that a [key.Map] knows the bar list's IDs.
var _ = key.Register(DefaultKeyMap())
