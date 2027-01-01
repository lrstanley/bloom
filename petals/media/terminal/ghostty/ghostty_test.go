// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ghostty

import (
	"testing"

	"bloomfx.dev/petals/media/terminal/terminaltest"
	"getsteep.dev/steep/reel/vt"
)

func TestEngine(t *testing.T) { t.Parallel(); terminaltest.Engine(t, New) }

// The encoder panics for a name that it doesn't know.
func TestNamed(t *testing.T) {
	t.Parallel()
	term, err := runtime().Open(t.Context(), 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for code, name := range named {
		if _, err = term.EncodeKey(vt.Key{Code: name}); err != nil {
			t.Errorf("%#x: %v", code, err)
		}
	}
}
