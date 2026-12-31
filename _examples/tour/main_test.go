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

func TestTour(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("tour", 104, 26, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Folders").Wait("Lunch on Friday?")
	beat(600)

	// ? leads through the app, with the keys.
	h.Key("?").Wait("Welcome to Mail").WaitSettle()
	beat(1300)
	h.AssertSnapshot(snapshot.WithSuffix("welcome"))
	h.Key("enter").Wait("Folders live here").WaitSettle()
	beat(1300)
	h.AssertSnapshot(snapshot.WithSuffix("folders"))
	h.Key("enter").Wait("Read without opening").WaitSettle()
	beat(1300)
	h.Key("enter").Wait("mark as read").WaitSettle() // on the other tab
	beat(1300)
	h.AssertSnapshot(snapshot.WithSuffix("rules"))
	h.Key("left").Wait("Read without opening").WaitSettle()
	beat(700)

	// The dots of the steps can be clicked.
	h.Locate(reel.Contains("○ ○ ● ○ ○")).Offset(8, 0).LeftClick()
	h.Wait("Write to someone").WaitSettle()
	beat(1300)
	h.Key("enter").Wait("tour: finished")
	beat(700)

	// w shows what's new.
	h.Key("w").Wait("Faster, everywhere").WaitSettle()
	beat(1500)
	h.AssertSnapshot(snapshot.WithSuffix("news"))
	h.Key("enter").Wait("Drag them into order").WaitSettle()
	beat(1300)
	h.Key("enter").Wait("news: finished")
	beat(500)

	// b marks it with dots, which the app keeps working around.
	h.Key("b").Wait("●")
	beat(1500)
	h.Key("down")
	beat(500)
	h.Locate(reel.Contains("●")).LeftClick()
	h.Wait("Got it").WaitSettle()
	beat(1300)
	h.AssertSnapshot(snapshot.WithSuffix("dot"))
	h.Key("enter").WaitNot("Got it").WaitSettle()
	beat(1500)
}
