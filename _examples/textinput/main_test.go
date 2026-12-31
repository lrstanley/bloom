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

func TestTextInput(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("textinput", 64, 22, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := reel.Delay(demo.Hold(70 * time.Millisecond))
	h.Wait("a kubectl command").Wait("enter a service name")
	beat(700)

	// Ghost text completes the command, and tab accepts it. The line at the
	// bottom shows each change to the input.
	h.Type("kubectl ro", typed).Wait("kubectl rollout status deploy/api").Wait("[tab]").
		Wait(`command changed to "kubectl ro"`)
	beat(600)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("ghost"))
	h.Key("tab").WaitNot("[tab]").Wait(`command changed to "kubectl rollout status deploy/api"`)
	beat(500)
	h.Key("enter").Wait(`command submitted "kubectl rollout status deploy/api"`)
	beat(600)

	// Up goes back through the commands submitted before. Down goes forward
	// again, and then to the command that wasn't submitted yet.
	h.Key("ctrl+u").Type("kubectl top", typed).Wait(`command changed to "kubectl top"`)
	beat(600)
	h.Key("up").Wait(`command changed to "kubectl rollout status deploy/api"`)
	beat(500)
	h.Key("up").Wait(`command changed to "kubectl get deployments"`)
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("history"))
	h.Key("down").Wait(`command changed to "kubectl rollout status deploy/api"`)
	beat(400)
	h.Key("down").Wait(`command changed to "kubectl top"`)
	beat(700)

	// The port takes at most five characters, all digits. It checks its
	// range once the focus leaves it.
	h.Key("tab").Type("8o08o00", typed).Wait("80800").Wait("5/5")
	beat(400)
	h.Key("tab").Wait("must be between 1 and 65535")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("invalid"))

	// Go back to the port. The error goes away once the value is fixed.
	h.Key("shift+tab").Key("backspace").Key("backspace").WaitNot("must be between").Wait("3/5")
	beat(600)

	// A click on × clears the branch, and undo brings it back.
	h.Locate(reel.Contains("×")).LeftClick().WaitNot("feat/petals").Wait("0/40")
	beat(500)
	h.Key("ctrl+z").Wait("feat/petals").Wait("11/40")
	beat(500)
	h.Key("esc").WaitNot("feat/petals")
	beat(400)
	h.Type("fix/caret", typed).Wait("fix/caret")
	beat(400)

	// The name accepts only text that matches its pattern.
	h.Locate(reel.Contains("enter a service name")).LeftClick()
	h.Type("Api Gateway", typed).Wait("piateway").WaitNot("Api")
	beat(400)
	h.Key("ctrl+w").WaitNot("piateway")
	h.Type("api-gateway", typed).Wait(`name changed to "api-gateway"`)
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("done"))

	h.Key("ctrl+c")
	h.WaitFinished()
}
