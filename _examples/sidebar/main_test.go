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

func TestSidebar(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), demo.Options("sidebar", 84, 28, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("Everything is running")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(1200)

	// A click goes to a page, and so does its key.
	h.Locate(reel.Contains("worker  ")).LeftClick()
	h.Wait("1,204 jobs")
	beat(700)
	h.Key("2").Wait("wait for a review")
	beat(500)
	h.Locate(reel.Contains("Review all")).LeftClick()
	h.Wait("reviewed all of them")
	beat(700)

	// A star moves a project to the favorites.
	h.Locate(reel.Contains("beacon")).Hover()
	h.Wait("☆")
	beat(500)
	h.Locate(reel.Contains("☆")).LeftClick()
	h.Wait("FAVORITES").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("starred"))
	beat(1000)

	// The filter finds what the section has no room for.
	h.LeftClick(23, 0).Wait("/ filter")
	for _, k := range []string{"h", "a", "r"} {
		h.Key(k)
		beat(150)
	}
	h.WaitNot("WORKSPACE").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("filter"))
	beat(900)
	h.Key("enter").Wait("the project harbor").WaitSettle()
	beat(1000)

	// The rest of the section shows too. Its header stays in sight.
	h.Locate(reel.Contains("7 more")).LeftClick()
	h.Wait("dynamo").WaitSettle()
	beat(600)
	for range 4 {
		h.Wheel(vt.MouseWheelDown, 8, 12)
		beat(120)
	}
	h.Wait("fewer").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("sticky"))
	beat(1100)
	h.Locate(reel.Contains("fewer")).LeftClick()
	h.Wait("7 more").WaitSettle()
	beat(600)
	h.Locate(reel.Contains("ACCOUNT")).LeftClick()
	h.WaitNot("12.2 of 20 GB").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("closed"))
	beat(900)

	// The edge resizes it, and folds it once it's too narrow.
	h.LeftDrag(26, 12, 32, 12).Wait("32 cells wide").WaitSettle()
	beat(500)
	h.LeftDrag(32, 12, 6, 12).Wait("is a rail").WaitSettle()
	beat(700)

	// In the rail, a branch opens a menu.
	h.LeftClick(2, 2).Wait("Services").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("rail"))
	beat(900)
	h.Locate(reel.Contains("api")).LeftClick()
	h.Wait("4 of 4 replicas").WaitNot("Services")
	beat(600)
	h.Key("ctrl+b").Wait("WORKSPACE").WaitSettle()
	beat(600)

	// The looks mark the current page, and the frames set the sidebar apart from it.
	for _, look := range []string{"filled", "soft", "plain", "bar"} {
		h.Key("v").Wait("look: " + look).WaitSettle()
		beat(800)
	}
	for _, frame := range []string{"panel", "boxed"} {
		h.Key("b").Wait("frame: " + frame).WaitSettle()
		h.AssertSnapshot(snapshot.WithSuffix(frame))
		beat(1300)
	}
	h.Key("v").Wait("look: filled").WaitSettle()
	beat(900)
	h.Key("b").Wait("frame: bare").WaitSettle()
	h.AssertSnapshot(snapshot.WithSuffix("bare"))
	beat(1500)

	h.Key("q")
	h.WaitFinished()
}

// A right click on a project opens its menu.
func TestMenu(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), steep.WithWindowSize(84, 28), steep.WithTimeout(20*time.Second))
	h.Wait("Everything is running")
	h.Locate(reel.Contains("cinder")).RightClick()
	h.Wait("Add to favorites").WaitSettle()
	h.AssertSnapshot()
	h.Locate(reel.Contains("Add to favorites")).LeftClick()
	h.Wait("cinder is a favorite")
	h.Key("q")
	h.WaitFinished()
}

// In a narrow terminal the sidebar is a rail, and shows over the page.
func TestNarrow(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel(), steep.WithWindowSize(48, 18), steep.WithTimeout(20*time.Second))
	h.Wait("Everything is running").WaitNot("WORKSPACE")
	h.Key("ctrl+b").Wait("WORKSPACE").WaitSettle()
	h.AssertSnapshot()
	h.Key("down").Key("enter").Wait("wait for a review").WaitNot("WORKSPACE")
	h.Key("q")
	h.WaitFinished()
}
