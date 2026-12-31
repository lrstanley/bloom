// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestQR(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("qr", 110, 36, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	click := func(label string) { h.Locate(reel.Contains(label)).LeftClick() }
	h.Wait("version 2, 25×25 modules")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSpinners(true))

	// The code follows the text.
	h.Type("/petals?from=qr", reel.Delay(demo.Hold(90*time.Millisecond))).Wait("version 3, 29×29")
	beat(900)
	click("Wi-Fi")
	h.Wait("water-the-petals")
	beat(900)
	click("Sign-in")
	h.Wait("version 4, 33×33")
	beat(900)
	click("Link")
	h.Wait("version 2, 25×25")
	beat(600)

	// A higher level needs a larger code.
	h.Key("tab").Key("right")
	beat(500)
	h.Key("right").Key("right").Wait("version 3, 29×29")
	beat(900)

	click("full")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("full"), snapshot.WithSpinners(true))
	click("Light on dark")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("inverted"), snapshot.WithSpinners(true))
	click("Light on dark")
	beat(500)
	click("No background")
	beat(1500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("no-background"), snapshot.WithSpinners(true))
	click("No background")
	beat(500)

	// What doesn't fit isn't drawn, and neither is what no code can hold.
	click("Link")
	h.Key("shift+tab")
	h.Paste(strings.Repeat("/a-very-long-path", 20)).Wait("Too small for the QR code").Wait("It needs")
	beat(1500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("too-small"), snapshot.WithSpinners(true))
	h.Paste(strings.Repeat("/a-very-long-path", 80)).Wait("Too long for a QR code")
	beat(1500)

	h.Key("ctrl+c")
	h.WaitFinished()
}
