// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/snapshot"
)

// TestMain runs the command instead of the tests in the process that TestAsk starts.
func TestMain(m *testing.M) {
	if os.Getenv("ASK_RUN") != "" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestAsk plays the tour: a deployment to production, whose token is mistyped at first.
func TestAsk(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("it needs a pseudo-terminal")
	}

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-pace", demo.Hold(100*time.Millisecond).String())
	cmd.Env = append(os.Environ(), "ASK_RUN=1", "CI=", "TERM=xterm-256color", "COLORTERM=truecolor")
	h := steep.NewExecHarness(t, cmd, demo.Options("ask", 72, 26)...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := func(s string) {
		for _, r := range s {
			h.Type(string(r))
			beat(60)
		}
	}

	h.Wait("enter submit")
	beat(700)
	typed("shop")
	h.Wait("shop").Key("enter")

	h.Wait("↑↓ move")
	beat(500)
	h.Key("down").Wait("› Production").WaitSettle().AssertSnapshot(snapshot.WithSuffix("select"))
	beat(500)
	h.Key("enter")

	h.Wait("space select")
	beat(400)
	h.Key("down").Key("space").Wait("[x] Virginia")
	beat(500)
	h.Key("enter")

	h.Wait("ctrl+r")
	beat(500)
	typed("hunter2")
	h.Key("enter").Wait(`✗ a token starts with "tok_"`)
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("token"), timeless())
	beat(900)
	h.Key("ctrl+u")
	typed("tok_hunter2")
	h.Key("enter")

	h.Wait("y yes")
	beat(700)
	h.Key("y").Wait("Ready in")
	beat(1500)
	h.AssertSnapshot(snapshot.WithSuffix("done"), timeless())
	h.WaitFinished()
}

// timeless takes the times that the work took out of a snapshot.
func timeless() snapshot.Option {
	took := regexp.MustCompile(`[\d.]+m?s\b *`)
	return snapshot.WithTransform(func(b []byte) []byte { return took.ReplaceAll(b, []byte("TIME")) })
}
