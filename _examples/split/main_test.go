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
	"getsteep.dev/steep/reel/vt"
	"getsteep.dev/steep/snapshot"
)

func TestSplit(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("split", 90, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("health.go").Wait("$ go run .")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(1000)

	// The divider follows the pointer, also past where it can go.
	h.MouseDrag(vt.MouseLeft, 25, 8, 40, 8, reel.Delay(25*time.Millisecond)).Wait("the file list has 45% of the room")
	beat(700)

	// Well past the smallest size, the files collapse. A click brings them back.
	h.MouseDrag(vt.MouseLeft, 40, 8, 3, 8, reel.Delay(20*time.Millisecond)).Wait("collapsed the first pane").WaitNot("go.mod")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("collapsed"))
	beat(700)
	h.LeftClick(0, 8).Wait("the file list has 45% of the room").Wait("go.mod").WaitSettle()
	beat(700)
	h.LeftClick(40, 8, reel.Repeat(2)).Wait("the file list has 28% of the room").WaitSettle()
	beat(700)

	// Dragging has focused the divider, which the keys move too.
	h.Key("shift+right").Wait("the file list has 34% of the room")
	beat(400)
	h.Key("end").Wait("the file list has 73% of the room").WaitSettle()
	beat(700)
	h.Key("enter").Wait("the file list has 28% of the room").WaitSettle()
	beat(700)

	// The output goes beside the code, and away.
	h.Key("p").Wait("14:02:19").WaitSettle().AssertSnapshot(snapshot.WithSuffix("beside"))
	beat(900)
	h.Key("p")
	h.Key("o").Wait("collapsed the second pane").WaitNot("$ go run .").WaitSettle()
	beat(700)
	h.Key("o").Wait("$ go run .").WaitSettle()
	beat(500)

	// The keys work in the code too.
	h.LeftClick(50, 3).Key("t").WaitNot("go.mod").WaitSettle()
	h.Key("t").Wait("go.mod").WaitSettle()
	beat(500)
	h.Key("v").Wait("look: thick").WaitSettle().AssertSnapshot(snapshot.WithSuffix("thick"))
	beat(900)
	h.Key("v").Wait("look: dots").WaitSettle().AssertSnapshot(snapshot.WithSuffix("dots"))
	beat(900)
	h.Key("v").Wait("look: line")

	h.Key("q")
	h.WaitFinished()
}

// Where there's no room for the files, only the code shows.
func TestNarrow(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), steep.WithWindowSize(36, 14), steep.WithTimeout(20*time.Second))
	h.Wait("$ go run .").WaitNot("go.mod").WaitSettle().AssertSnapshot()
	h.Key("q")
	h.WaitFinished()
}
