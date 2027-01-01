// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package pty

import (
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEnv(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("it has no locale there")
	}
	for name, tt := range map[string]struct{ env, has, hasNot []string }{
		"host": {
			[]string{"HOME=/h", "TERM=foot", "TMUX=x", "KITTY_WINDOW_ID=1", "NO_COLOR=1", "TERMINFO=/t"},
			[]string{"HOME=/h", "TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=1", "TERMINFO=/t"},
			[]string{"TERM=foot", "TMUX=x", "KITTY_WINDOW_ID=1"},
		},
		"utf-8 already": {[]string{"LANG=de_DE.UTF-8"}, []string{"LANG=de_DE.UTF-8"}, []string{"LC_CTYPE=C.UTF-8", "LC_CTYPE=en_US.UTF-8"}},
	} {
		got := Env(tt.env)
		for _, kv := range tt.has {
			if !slices.Contains(got, kv) {
				t.Errorf("%s: %q is missing from %q", name, kv, got)
			}
		}
		for _, kv := range tt.hasNot {
			if slices.Contains(got, kv) {
				t.Errorf("%s: %q is in %q", name, kv, got)
			}
		}
	}
	for _, env := range [][]string{{}, {"LANG=C"}, {"LC_ALL=POSIX", "LANG=de_DE.UTF-8"}} {
		got := Env(env)
		ctype := Lookup(got, "LC_ALL")
		if ctype == "" {
			ctype = Lookup(got, "LC_CTYPE")
		}
		if !strings.Contains(ctype, "UTF-8") {
			t.Errorf("%q isn't UTF-8 in %q", env, got)
		}
	}
}

func TestLookup(t *testing.T) {
	t.Parallel()
	if got := Lookup([]string{"A=1", "B=2", "A=3"}, "A"); got != "3" {
		t.Errorf("got %q", got)
	}
}

func start(t *testing.T, script string) *Process {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("there's no sh")
	}
	p, err := Start(exec.Command("sh", "-c", script), 40, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func TestProcess(t *testing.T) {
	t.Parallel()
	for script, want := range map[string]int{"exit 0": 0, "exit 7": 7, "kill -TERM $$": 143} {
		p := start(t, script)
		go func() { _, _ = io.Copy(io.Discard, p) }()
		if code, err := p.Wait(); code != want || err != nil {
			t.Errorf("%q ended with %d and %v, want %d", script, code, err, want)
		}
	}
	if _, err := Start(exec.Command("/not/a/program"), 40, 10); err == nil {
		t.Error("it started a program that doesn't exist")
	}
}

// What ignores the hangup is killed, and so is what it started.
func TestClose(t *testing.T) {
	t.Parallel()
	p := start(t, "trap '' HUP; echo ready; while :; do sleep 1; done")
	buf := make([]byte, 100)
	if n, err := p.Read(buf); err != nil || !strings.Contains(string(buf[:n]), "ready") {
		t.Fatalf("read %q and %v", buf[:n], err)
	}
	if err := p.Close(); err != nil {
		t.Error(err)
	}
	if err := p.Close(); err != nil {
		t.Errorf("closing it again: %v", err)
	}
	ended := make(chan int, 1)
	go func() { code, _ := p.Wait(); ended <- code }()
	select {
	case code := <-ended:
		if code != 137 {
			t.Errorf("it ended with %d, want to have been killed", code)
		}
	case <-time.After(5 * grace):
		t.Error("it's still there")
	}
}
