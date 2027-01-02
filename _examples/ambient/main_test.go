// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/petals/media/ambient"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// TestAmbient plays the tour. The scenes never stand still, so the test waits for text
// to appear rather than comparing whole frames.
func TestAmbient(t *testing.T) {
	t.Cleanup(func() { anim.SetMotion(anim.Full) })

	// Most pixels change in every frame, so the recording has fewer of them than others
	// do, to stay small.
	opts := append(demo.Options("ambient", 100, 30),
		steep.WithRecording(reel.Profile{FPS: 15}), steep.WithTimeout(40*time.Second))
	h := steep.NewHarness(t, newModel(), opts...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	h.Wait("aurora").Wait("layouts that come alive")
	beat(2500)

	// The tree grows behind the sign-in form.
	h.Key("f3").Wait("Password")
	h.Key("f2").Wait("blossom")
	beat(7000)
	h.Key("f2").Wait("ripples")
	beat(1500)

	// The rest of the scenes, over an empty page.
	h.Key("f3").Wait("Nothing planted yet")
	for _, name := range []string{"rain", "starfield", "fire", "plasma"} {
		h.Key("f2").Wait(name)
		beat(2000)
	}

	// Another theme, then fewer colors, then none.
	h.Key("f4")
	beat(1500)
	h.Key("f5")
	beat(1200)
	h.Key("f5")
	beat(1200)

	h.Key("ctrl+c")
	h.WaitFinished()
}

// It draws at any size.
func TestSizes(*testing.T) {
	m := newModel()
	for _, s := range []bloom.Size{{}, {W: 1, H: 1}, {W: 5, H: 3}, {W: 40, H: 9}, {W: 60, H: 60}, {W: 200, H: 12}} {
		for range len(ambient.Scenes()) + 1 {
			for range m.fronts() {
				m.ui.ViewSize(s.W, s.H, m.layout())
				m.nextFront()
			}
			m.nextScene()
		}
	}
}

// Pausing and motion both stop the scene, and start it again.
func TestPause(t *testing.T) {
	t.Cleanup(func() { anim.SetMotion(anim.Full) })
	m := newModel()
	m.Init()
	if !m.back.Started() {
		t.Fatal("it isn't started")
	}
	m.pause()
	if m.back.Started() {
		t.Error("it didn't pause")
	}
	if cmd := m.pause(); cmd == nil || !m.back.Started() {
		t.Error("it didn't go on")
	}
	m.nextMotion()
	if anim.Motion() != anim.Reduced {
		t.Error("motion isn't reduced")
	}
	if cmd := m.nextMotion(); cmd == nil || anim.Motion() != anim.Full {
		t.Error("it didn't go on with full motion")
	}
}
