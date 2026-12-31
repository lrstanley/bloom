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

func TestEditable(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("editable", 72, 12, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(120 * time.Millisecond))
	h.Wait("liam.stanley ✎").Wait("enter edit")
	beat(700)

	// Enter edits the owner, and esc takes it back.
	h.Key("enter").Wait("esc cancel")
	h.Type(".dev", typed).Wait("liam.stanley.dev")
	beat(500)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("editing"))
	h.Key("esc").Wait("liam.stanley ✎")
	beat(500)

	// A double click edits the port. One that's too large keeps the field open.
	h.Locate(reel.Contains("8080")).LeftClick()
	h.Locate(reel.Contains("8080")).LeftClick()
	h.Wait("esc cancel")
	h.Type("0", typed).Key("enter").Wait("✗ 1–65535")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("invalid"))
	h.Key("backspace").Key("backspace").WaitNot("✗ 1–65535")
	h.Key("enter").Wait("port: 808 ")
	beat(500)

	// Saving the team takes a moment, and the first try fails.
	h.Key("down").Key("f2").Wait("esc cancel")
	h.Key("ctrl+u").Type("root", typed).Key("enter").Wait("saving…")
	h.Wait("✗ no such team")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("failed"))
	h.Key("ctrl+u").Type("core", typed).Key("enter").Wait("✓ saved").Wait("team: core")
	beat(900)

	// R edits the name, and the focus then goes back to the team.
	h.Key("r").Wait("esc cancel")
	h.Type("-v2", typed).Key("enter").Wait("name: api-gateway-v2").Wait("core ✎")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("renamed"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
