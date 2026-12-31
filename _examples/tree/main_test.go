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

func TestTree(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("tree", 100, 32, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Guides · read later").Wait("3 matches")
	beat(800)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))

	// A directory is read once it's opened. Its arrow is a spinner
	// meanwhile.
	h.Key("down").Key("down").Key("down").Key("down").Key("right").Wait("loading…")
	beat(300)
	h.Wait("focus.go")
	beat(600)
	h.Key("right").Key("down").Key("down").Key("right")
	h.Wait("cmd/  loading…").Wait("│ ├─▸ bloom/")
	beat(500)

	// A directory that can't be read says why, and r reads it again.
	h.Key("down").Key("down").Key("down").Key("right")
	h.Wait("permission denied  r retry")
	beat(900)
	h.Key("r").Wait("loading…").Wait("modules.txt")
	beat(800)

	// Files can be marked at any depth, and are counted inside a collapsed
	// directory. A drag moves the marked files into another directory.
	h.Key("tab")
	beat(400)
	// The drag pauses at each step, so that the frames show the rows it
	// passes over, and the line where the files would go.
	h.Locate(reel.Contains("README.md")).LeftDrag(h.Locate(reel.Contains("▣ layer/")).Offset(2, 0), reel.Delay(40*time.Millisecond))
	h.Wait("marks: moved 3 into bloom/layer")
	beat(900)
	h.Key("alt+up").Wait("marks: moved 1 into")
	beat(700)

	// Marking the last of a directory's files marks the directory, and
	// marking a partly marked directory marks everything inside it.
	h.Locate(reel.Contains("□ layer.go")).LeftClick().Wait("■ layer/")
	beat(800)
	h.Locate(reel.Contains("▣ bloom/")).LeftClick().WaitNot("▣ bloom/")
	beat(900)

	// The servers have arrows only. A click on an arrow opens a region.
	h.Locate(reel.Contains("us-east")).Offset(-2, 0).LeftClick()
	h.Wait("worker-2")
	beat(700)

	// The filter keeps the ancestors of each match open.
	h.Locate(reel.Contains("/ gen")).LeftClick()
	h.Type("e").Wait("2 matches")
	beat(800)
	h.Key("esc").WaitNot("2 matches")
	beat(600)
	h.Key("z").WaitSettle()
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("end"))
}
