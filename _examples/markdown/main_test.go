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

func TestMarkdown(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("markdown", 110, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Orchard guide").Wait("Contents").WaitSettle()
	beat(1200)
	h.AssertSnapshot(snapshot.WithSuffix("start"))

	// The keys go from section to section, and the contents follow.
	h.Key("}").Wait("› Install")
	beat(700)
	h.Key("}").Wait("› First deploy")
	beat(700)

	// The text follows the contents too.
	h.Key("t").Wait("filter")
	h.Key("down").Key("down").Wait("› The plan").WaitSettle()
	beat(1000)
	h.AssertSnapshot(snapshot.WithSuffix("contents"))
	h.Locate(reel.Contains("Roll back")).LeftClick()
	h.Wait("› Roll back").Wait("sections").WaitSettle()
	beat(900)

	// A search marks what it finds, also in the code.
	h.Key("/")
	beat(300)
	h.Type("deploy").Wait("of 6").WaitSettle()
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("search"))
	h.Key("esc").Wait("sections")

	// A link to the other page opens it at the right section.
	h.Locate(reel.Contains("the limits")).LeftClick()
	h.Wait("› Limits").Wait("200 services").WaitSettle()
	beat(1200)
	h.AssertSnapshot(snapshot.WithSuffix("link"))

	// So does the path at the top, which has a menu of the pages.
	h.Locate(reel.Contains("▾")).LeftClick()
	h.Wait("✓ Reference").WaitSettle()
	beat(900)
	h.Key("up").Key("enter").Wait("First deploy").WaitSettle()
	beat(700)

	// In a narrow window, the contents are in a popover.
	h.Resize(64, 26).Wait("☰ Contents").WaitSettle()
	beat(700)
	h.Key("t").Wait("Get help").WaitSettle()
	beat(700)
	h.Key("down").Key("down").Wait("› The file").WaitSettle()
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("popover"))
	h.Key("enter").WaitNot("Get help").WaitSettle()
	beat(1200)
}
