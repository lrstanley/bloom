// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/petals/input/prompt"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

// The clipboard of whoever runs the tests stays as it is.
func init() { clip.Native = false }

// TestPrompt plays the tour.
func TestPrompt(t *testing.T) {
	m := newModel()
	m.pace = 400 * time.Millisecond // it's stopped before it's done
	h := steep.NewHarness(t, m, demo.Options("prompt", 92, 24, effects.Mouse())...)
	caption := func(s string) { h.Caption(s, effects.CaptionSide(effects.SideTop)) }
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := func(s string) {
		for _, r := range s {
			h.Type(string(r))
			beat(45)
		}
	}

	h.Wait("Ask for a change")
	beat(600)
	caption("/ runs a command, and suggests its arguments")
	typed("/mo")
	h.Wait("switch model")
	beat(700)
	h.Key("tab").Wait("/model")
	h.Wait("haiku-5.5")
	beat(700)
	typed("op")
	beat(300)
	h.Key("enter").Wait("[effort]").Wait("max")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("effort"))
	typed("hi")
	beat(400)
	h.Key("enter").Wait("opus-5.6 · high")
	beat(700)
	h.EndCaption()

	caption("@ mentions a file")
	typed("Keep dialogs on top in @layer")
	h.Wait("in @layer").Wait("layer_test.go").WaitNot("layer.test")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("files"))
	h.EndCaption()
	h.Key("alt+i").Wait("ignored on").Wait("layer.test")
	beat(900)
	h.Key("alt+i").Wait("ignored off").WaitNot("layer.test")
	h.Key("alt+g").Wait("generated off").WaitNot("type_string.go")
	beat(900)
	h.Key("down").Key("down").Key("tab").WaitNot("tab accept")
	caption("$ has the agent use a skill")
	h.Key("ctrl+t").Wait("stack.go ×")
	typed("and $ben")
	h.Wait("and $ben").Wait("measure before and after")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("skills"))
	h.Key("tab").WaitNot("tab accept")
	typed("it")
	beat(700)
	h.Key("enter").Wait("Working on your request")
	h.EndCaption()

	caption("Messages wait while it's busy, and can be changed")
	typed("also run go vet")
	h.Key("enter")
	typed("then /review it all")
	h.Key("enter").Wait("queued · 2")
	beat(700)
	h.Locate(reel.Contains("also run go vet")).LeftClick()
	h.Wait("queued · 1")
	typed(" ./...")
	beat(300)
	h.Key("enter").Wait("2 also run go vet ./...")
	beat(900)
	h.EndCaption()

	caption("Esc stops it, and the queue waits")
	h.Key("esc").Wait("paused").Wait("Stopped.")
	beat(1200)
	h.AssertSnapshot(snapshot.WithSuffix("paused"))
	h.Locate(reel.Contains("×")).LeftClick()
	h.Wait("queued · 1")
	h.Locate(reel.Contains("×")).LeftClick()
	h.WaitNot("queued")
	h.EndCaption()

	caption("Hidden characters in a paste are dropped")
	h.Paste("Summarize\u200b this\u202e log")
	h.Wait("2 hidden characters removed")
	beat(1500)
	h.AssertSnapshot(snapshot.WithSuffix("hidden"))
	h.Key("shift+tab").Wait("▸ edit")
	beat(500)
	h.EndCaption()

	// The same composer in other looks.
	h.Key("ctrl+a").Key("backspace")
	typed("Draw the top layer last,")
	h.Key("ctrl+j")
	typed("and test it")
	h.Key("ctrl+t").Wait("stack.go ×")
	for _, l := range looks[1:] {
		h.Key("alt+s").Wait("alt+s " + l.name)
		beat(1200)
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(l.name))
		if l.name != "barred" {
			continue
		}
		for range 3 { // the bar takes the tone of each mode
			h.Key("shift+tab")
			beat(600)
		}
	}
	h.Key("alt+s").Wait("alt+s boxed")
	beat(600)

	caption("Ctrl+c copies what's selected, and twice quits")
	h.Key("ctrl+a")
	beat(600)
	h.Key("ctrl+c").Wait("copied 36 characters")
	beat(1500)
	h.Key("ctrl+c")
	h.WaitFinished()
}

// A command that can't run doesn't hold up the queue, or take the place of what's being written.
func TestReject(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.prompt.SetMessage(prompt.Message{Text: "/model gpt"})
	bad := m.prompt.Message()
	m.prompt.SetText("draft").SetQueue(prompt.Message{Text: "next"})
	m.submit(prompt.SubmitMsg{Message: bad})
	if s := m.prompt.Text(); s != "draft" || m.prompt.Err() == nil || len(m.prompt.Queue()) != 0 {
		t.Errorf("draft %q, error %v, %d queued", s, m.prompt.Err(), len(m.prompt.Queue()))
	}
	m.prompt.SetText("")
	m.submit(prompt.SubmitMsg{Message: bad})
	if s := m.prompt.Text(); s != "/model gpt" || m.prompt.Err() == nil {
		t.Errorf("got back %q, error %v", s, m.prompt.Err())
	}
}

// A key after the first ctrl+c takes it back, and a second one right away leaves the clipboard
// as it was.
func TestInterrupt(t *testing.T) {
	t.Parallel()
	start := func() (*steep.Harness, *model) {
		m := newModel()
		h := steep.NewHarness(t, m, steep.WithWindowSize(92, 24))
		h.Wait("Ask for a change")
		return h, m
	}

	h, m := start()
	h.Type("hello").Key("ctrl+c").Wait("ctrl+c again to quit").WaitNot("copied")
	h.Key("ctrl+a").WaitNot("again to quit")
	h.Key("ctrl+c").Key("x").Wait("│ x") // typed over, but copied before that
	h.Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	if m.last != "hello" {
		t.Errorf("copied %q", m.last)
	}

	h, m = start()
	h.Type("hello").Key("ctrl+a").Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	if m.last != "" {
		t.Errorf("copied %q on the way out", m.last)
	}

	// What's said can be selected too, and the keys still go to the composer.
	h, m = start()
	h.LeftDrag(4, 3, 30, 3).Key("ctrl+c").Wait("copied 27 characters")
	h.Type("thanks").Wait("│ thanks")
	h.Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	if m.last != "Hi! What should we work on?" {
		t.Errorf("copied %q of what was said", m.last)
	}
}
