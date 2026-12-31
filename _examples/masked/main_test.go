// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func TestMasked(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("masked", 68, 23, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(90 * time.Millisecond))
	h.Wait("dd mmm yyyy").Wait("___.___.___.___").Wait("f1 help")
	beat(700)

	// An "n" is enough for November. Up goes to the next month, and past the
	// last one it goes on from the first.
	h.Type("28n2026", typed).Wait(`Starts is "28 Nov 2026"`)
	beat(500)
	h.Key("left").Key("up").Wait("28 Dec 2026")
	beat(300)
	h.Key("up").Wait("28 Jan 2026")
	beat(600)

	// So is a "p" for PM. A minus sign is part of the offset.
	h.Key("tab").Type("0230p-0530", typed).Wait(`At is "02:30 PM -05:30"`)
	beat(600)

	// An octet that's too big is an error at once. Stepping it brings it back
	// into its range.
	h.Key("tab").Type("10.0.300.12", typed).Wait("octet must be 0–255").Wait(`Address is "10.0.300.12"`)
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("invalid"), snapshot.WithSpinners(true))
	h.Key("left").Key("up").WaitNot("octet must be").Wait(`Address is "10.0.255.12"`)
	beat(600)

	// A click goes to the prefix of the subnet.
	h.Locate(reel.Contains("24")).LeftClick()
	h.Type("28", typed).Wait(`Subnet is "10.0.4.0/28"`)
	beat(500)

	h.Key("tab").Type("10.0.4.1:67", typed).Wait(`Relay is "10.0.4.1:67"`)
	beat(500)

	// Pasted text is rewritten to fit.
	h.Key("tab").Paste("3C22.FB00.1A2B")
	h.Wait(`MAC is "3c:22:fb:00:1a:2b"`)
	beat(700)
	h.Key("tab").Paste("90m")
	h.Wait(`Lease is "1h30m00s"`).Wait("= 5400s")
	beat(700)

	h.Key("tab").Type("fra-7-1", typed).Wait("FRA-07-U1")
	beat(400)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("typing"), snapshot.WithSpinners(true))
	h.Type("2", typed).Wait(`Rack is "FRA-07-U12"`)
	beat(500)
	h.Key("tab").Paste("#F69")
	h.Wait(`Tag is "#ff6699"`).Wait("███")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filled"), snapshot.WithSpinners(true))

	// A click on the color's sample opens a picker to change it.
	h.Locate(reel.Contains("███")).LeftClick()
	h.Wait("enter pick")
	beat(700)
	h.LeftDrag(20, 5, 34, 7, typed).WaitNot(`Tag is "#ff6699"`)
	beat(500)
	h.LeftDrag(38, 13, 27, 13, typed)
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("color"), snapshot.WithSpinners(true))
	h.Key("enter").WaitNot("enter pick").WaitSettle()
	beat(700)

	h.Key("f1").Wait("a lot more")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("help"), snapshot.WithSpinners(true))
	h.Key("esc").WaitNot("a lot more")
	beat(500)

	h.Key("ctrl+c")
	h.WaitFinished()
}
