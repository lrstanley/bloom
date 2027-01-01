// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cvt

import (
	"testing"

	"bloomfx.dev/petals/media/terminal/terminaltest"
)

func TestEngine(t *testing.T) { t.Parallel(); terminaltest.Engine(t, New) }
