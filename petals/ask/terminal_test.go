// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build !windows

package ask

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"getsteep.dev/steep"
)

// scripts are the programs that the tests below run in a terminal, each in a process of
// its own, which is this test binary again.
var scripts = map[string]func(ctx context.Context) error{
	"questions": func(ctx context.Context) error {
		q := New()
		name, err := q.Text("Name").Ask(ctx)
		if err != nil {
			return err
		}
		sure, err := q.Confirm("Sure?").Ask(ctx)
		fmt.Fprintln(os.Stdout, "name", name, "sure", sure)
		return err
	},
	"ahead": func(ctx context.Context) error {
		q := New()
		if _, err := q.Text("Name").Ask(ctx); err != nil {
			return err
		}
		fmt.Fprintln(os.Stdout, "working")
		time.Sleep(500 * time.Millisecond)
		sure, err := q.Confirm("Sure?").Ask(ctx)
		fmt.Fprintln(os.Stdout, "sure", sure)
		return err
	},
	"work": func(ctx context.Context) error {
		q := New().Look(Guide)
		err := q.Steps(ctx, does("Install", nil), does("Build", nil), does("Push", nil))
		if err != nil {
			return err
		}
		return q.Spin(ctx, "Wait", func(ctx context.Context, w *Work) error {
			w.Print("waiting")
			<-ctx.Done()
			return ctx.Err()
		})
	},
	"timeout": func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		_, err := New().Text("Name").Ask(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintln(os.Stdout, "too late")
			return nil
		}
		return err
	},
}

// TestScript isn't a test: it's what the process of a script runs.
func TestScript(t *testing.T) {
	script, ok := scripts[os.Getenv("ASK_SCRIPT")]
	if !ok {
		t.Skip("it's run by the other tests")
	}
	switch err := script(context.Background()); {
	case errors.Is(err, ErrCanceled):
		fmt.Fprintln(os.Stdout, "it was canceled")
		os.Exit(130)
	case err != nil:
		fmt.Fprintln(os.Stdout, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// script runs a script in a terminal.
func script(t *testing.T, name string) *steep.Harness {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestScript$")
	cmd.Env = append(os.Environ(), "ASK_SCRIPT="+name, "CI=", "TERM=xterm-256color")
	return steep.NewExecHarness(t, cmd, steep.WithWindowSize(60, 12))
}

func TestTerminalQuestions(t *testing.T) {
	t.Parallel()

	h := script(t, "questions")
	h.Wait("enter submit").Type("api").Wait("api").Key("enter")
	h.Wait("Sure?").Wait("y yes").Paste("y").WaitSettle().Assert("y yes")
	h.Key("y").Wait("name api sure true")
	if got := h.ExitStatus(); got != 0 {
		t.Errorf("it exited with %d", got)
	}
	want := "  Name            api\n  Sure?           Yes\nname api sure true"
	if got := plain(h.View()); got != want {
		t.Errorf("it left:\n%s\nwant:\n%s", got, want)
	}
}

// What's typed while nothing is asked doesn't answer the next question.
func TestTerminalTypedAhead(t *testing.T) {
	t.Parallel()

	h := script(t, "ahead")
	h.Wait("enter submit").Key("enter").Wait("working").Type("y")
	h.Wait("y yes").WaitSettle().AssertNot("sure true")
	h.Key("enter").Wait("sure false")
}

func TestTerminalWork(t *testing.T) {
	t.Parallel()

	h := script(t, "work")
	h.Wait("│ waiting").Key("esc").Wait("it was canceled")
	if got := h.ExitStatus(); got != 130 {
		t.Errorf("it exited with %d", got)
	}
	want := "│ ✓ Install                                   0.0s\n" +
		"│ ✓ Build                                     0.0s\n" +
		"│ ✓ Push                                      0.0s\n" +
		"│\n" +
		"│ ⊘ Wait canceled                             0.0s\n" +
		"it was canceled"
	if got := timeless(plain(h.View())); got != want {
		t.Errorf("it left:\n%s\nwant:\n%s", got, want)
	}
}

func TestTerminalTimeout(t *testing.T) {
	t.Parallel()

	h := script(t, "timeout")
	h.Wait("too late")
	if got, want := plain(h.View()), "  Name            canceled\ntoo late"; got != want {
		t.Errorf("it left:\n%s\nwant:\n%s", got, want)
	}
}
