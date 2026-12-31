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

func TestCombobox(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("combobox", 72, 26, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Deploy").Wait("type to narrow")
	beat(600)

	// Typing narrows the services, with the best match first and the matched
	// letters highlighted.
	h.Type("kbn", reel.Delay(120*time.Millisecond)).Wait("kube-bench").Wait(`Create "kbn"`)
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("matches"))
	h.Key("down").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("enter").Wait("service: picked kube-bench")
	beat(700)

	// Before anything is typed, the services picked last come first.
	h.Key("ctrl+u").Wait("Recent")
	beat(1000)
	h.Key("esc").WaitNot("Recent")

	// A service that isn't in the list can be created.
	h.Type("payments-v2", reel.Delay(70*time.Millisecond)).Wait(`Create "payments-v2"`)
	beat(600)
	h.Locate(reel.Contains(`Create "payments-v2"`)).LeftClick()
	h.Wait("service: created payments-v2")
	beat(900)

	// The image's options come from the registry once typing pauses.
	h.Key("tab").Type("post", reel.Delay(110*time.Millisecond)).Wait("│ post ").Wait("searching registry")
	h.AssertSnapshot(snapshot.WithSuffix("loading"), demo.Spinning())
	h.Wait("postgres:16-alpine").WaitNot("searching registry")
	beat(800)
	h.Key("down").Sleep(demo.Hold(400 * time.Millisecond))
	h.Key("enter").Wait("image: picked postgres:15")
	beat(700)
	h.Key("ctrl+u").Type("private/", reel.Delay(60*time.Millisecond)).Wait("need a login")
	beat(1000)
	h.Key("ctrl+u").Type("my-app:dev", reel.Delay(60*time.Millisecond)).Key("enter")
	h.Wait(`image: took "my-app:dev"`)
	beat(800)

	// The branch field completes what is typed, without a menu.
	h.Key("tab").Type("fe", reel.Delay(120*time.Millisecond)).Wait("feat/petals")
	beat(700)
	h.Key("down").Wait("feat/combo")
	beat(700)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("ghost"))
	h.Key("tab").Wait("branch: picked feat/combo")
	beat(1200)

	h.Key("ctrl+c")
	h.WaitFinished()
}
