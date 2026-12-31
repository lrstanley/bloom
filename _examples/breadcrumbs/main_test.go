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

func TestBreadcrumbs(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("breadcrumbs", 66, 14, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	keys := func(ms int, ks ...string) {
		for _, k := range ks {
			h.Key(k)
			beat(ms)
		}
	}
	h.Wait("pod-7c9f4").Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(700)

	// The ▾ after a crumb lists its siblings, and picking one switches to it.
	h.Locate(reel.Contains("production ▾")).Offset(11, 0).LeftClick()
	h.Wait("✓ production").Wait("canary")
	beat(700)
	h.Locate(reel.Contains("canary")).Hover()
	beat(400)
	h.Locate(reel.Contains("canary")).LeftClick()
	h.Wait("› canary ▾").WaitNot("api-gateway ▾").Wait("webhooks")
	beat(600)

	// The list opens what's in it, which adds a crumb. A click on another goes
	// back up to it.
	keys(250, "down", "enter")
	h.Wait("› ledger ▾").Wait("pod-7c9f4")
	keys(250, "enter")
	h.Wait("› pod-7c9f4 ▾").Wait("proxy")
	beat(600)
	h.Locate(reel.Contains("payments")).Hover()
	beat(500)
	h.Locate(reel.Contains("payments")).LeftClick()
	h.WaitNot("canary ▾").Wait("sandbox")
	beat(600)

	// The keys do the same.
	keys(250, "enter", "enter", "enter")
	h.Wait("› pod-7c9f4 ▾")
	h.Key("shift+tab")
	keys(250, "left", "left", "down")
	h.Wait("✓ canary")
	keys(200, "up", "enter")
	h.Wait("› production ▾").WaitNot("› api-gateway ▾")
	beat(600)

	// The separator has three looks.
	h.Key("s").Wait("acme / payments")
	beat(500)
	h.Key("s").Wait("acme ❯ payments")
	beat(500)
	h.Key("s").Wait("acme › payments")

	// In a narrow window, the crumbs in the middle fold into a menu.
	keys(250, "enter", "enter")
	h.Wait("› pod-7c9f4 ▾")
	h.Resize(38, 14).Wait("acme › … ›")
	beat(700)
	h.Locate(reel.Contains("…")).LeftClick()
	h.Wait("payments")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("folded"))
	beat(700)
	h.Locate(reel.Contains("payments")).LeftClick()
	h.Wait("acme › payments ▾")
	beat(700)

	h.Key("q")
	h.WaitFinished()
}
