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

func TestCards(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("cards", 116, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("api-gateway").Wait("eu-west-1")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// The arrows move on the grid. Down goes past a line that's too short, and
	// comes back to its column.
	h.Key("right")
	beat(350)
	h.Key("right")
	beat(350)
	h.Key("down")
	beat(350)
	h.Key("down")
	beat(350)
	h.Key("down").WaitSettle()
	beat(700)
	h.AssertSnapshot(snapshot.WithSuffix("moved"))

	// r restarts the service under the cursor, which its card then says.
	h.Key("r").Wait("restarted web-next").Wait("restarting")
	beat(900)

	// The card under the pointer has its actions to click on.
	h.Locate(reel.Contains("search-index")).Hover()
	h.Wait("open  restart  logs")
	beat(700)
	h.Locate(reel.Contains("open  restart  logs")).Offset(16, 0).LeftClick()
	h.Wait("read the logs of search-index")
	beat(900)

	// / filters, and keeps the headings of the groups.
	h.Key("/")
	beat(300)
	h.Type("api").Wait("/ api").Wait("2 of 10")
	beat(900)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filter"))
	h.Key("esc").WaitNot("of 10")
	beat(500)

	// v changes the look, and m turns marking on.
	h.Key("v").Wait("the cards are filled")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filled"))
	h.Key("v").Wait("the cards are compact")
	beat(700)
	h.Key("m").Wait("marking is on")
	h.Key("space").Wait("1 marked")
	beat(300)
	h.Key("right").Key("space").Wait("2 marked")
	beat(1000)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("marked"))

	// The nodes are one to a line, with charts in them.
	h.Key("tab").Key("down").Key("down").Key("enter").Wait("opened us-east-1")
	beat(1200)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("end"))
}
