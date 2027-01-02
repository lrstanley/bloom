// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

var errBroken = errors.New("exit status 1")

// does returns a step that returns err.
func does(label string, err error) Step {
	return Step{Label: label, Run: func(context.Context, *Work) error { return err }}
}

func TestPlainWork(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		run  func(ctx context.Context, s *Session) error
		want string
		err  error
	}{
		"spin": {func(ctx context.Context, s *Session) error {
			return s.Spin(ctx, "Build", func(_ context.Context, w *Work) error { w.Print("noise"); w.Label("Built"); return nil })
		}, "  ✓ Built                                     0.0s", nil},
		"warns": {func(ctx context.Context, s *Session) error {
			return s.Spin(ctx, "Build", func(_ context.Context, w *Work) error { w.Warn("one"); w.Warn("two"); return nil })
		}, "  ! Build                                     0.0s\n    │ one\n    │ two", nil},
		"progress": {func(ctx context.Context, s *Session) error {
			return s.Progress(ctx, "Upload", 10, func(_ context.Context, w *Work) error { w.Add(4); w.To(10); return nil })
		}, "  ✓ Upload                                    0.0s", nil},
		"fails": {func(ctx context.Context, s *Session) error {
			return s.Steps(ctx, does("Install", nil), Step{Label: "Test", Run: func(_ context.Context, w *Work) error {
				for i := range 12 {
					fmt.Fprintf(w, "line %d\n", i)
				}
				return errBroken
			}}, does("Push", nil))
		}, "  ✓ Install                                   0.0s\n  ✗ Test                                      0.0s\n" +
			"    │ line 0\n    │ line 1\n    │ line 2\n    │ line 3\n    │ line 4\n    │ line 5\n" +
			"    │ line 6\n    │ line 7\n    │ line 8\n    │ line 9\n    │ line 10\n    │ line 11\n" +
			"    │ exit status 1\n  ⊘ Push", errBroken},
		"none": {func(ctx context.Context, s *Session) error { return s.Steps(ctx) }, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var b strings.Builder
			if err := tt.run(t.Context(), New().Output(&b)); !errors.Is(err, tt.err) {
				t.Errorf("returned %v, want %v", err, tt.err)
			}
			if got := timeless(plain(b.String())); got != tt.want {
				t.Errorf("wrote:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// The steps given to a session stay as they are, and work can't start other work.
func TestBusy(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	s := New().Output(&b)
	steps := []Step{{Label: "Build", Run: func(ctx context.Context, w *Work) error {
		w.Label("Built")
		s.Line("lost", "line")
		if _, err := s.Text("Name").Default("x").Ask(ctx); !errors.Is(err, ErrBusy) {
			t.Errorf("Ask returned %v", err)
		}
		return s.Spin(ctx, "Inner", nil)
	}}}
	if err := s.Steps(t.Context(), steps...); !errors.Is(err, ErrBusy) {
		t.Errorf("returned %v", err)
	}
	if steps[0].Label != "Build" || strings.Contains(b.String(), "lost") {
		t.Errorf("the label is %q, and it wrote:\n%s", steps[0].Label, b.String())
	}
}

// If the caller's context ends during work, its cause is returned.
func TestWorkContext(t *testing.T) {
	t.Parallel()

	why := errors.New("out of time")
	ctx, cancel := context.WithCancelCause(context.Background())
	var b strings.Builder
	err := New().Output(&b).Steps(ctx, Step{Label: "Build", Run: func(ctx context.Context, _ *Work) error {
		cancel(why)
		<-ctx.Done()
		return ctx.Err()
	}}, does("Push", nil))
	if !errors.Is(err, why) {
		t.Errorf("returned %v", err)
	}
	if got := timeless(plain(b.String())); !strings.Contains(got, "⊘ Build canceled") || !strings.Contains(got, "⊘ Push") {
		t.Errorf("wrote:\n%s", got)
	}
}

// What work says from many goroutines is all there, and nothing is taken once it's over.
func TestWorkConcurrent(t *testing.T) {
	t.Parallel()

	woken := make(chan struct{}, 1000)
	w := &Work{wake: func() { woken <- struct{}{} }}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 50 {
				w.Add(1)
				w.Print("x")
			}
		})
	}
	wg.Wait()
	<-woken
	if n := w.take(true); n.done != 1000 || len(n.printed) != 2000 {
		t.Errorf("done %v, printed %d bytes", n.done, len(n.printed))
	}
	w.Add(1)
	if w.take(false).moved {
		t.Error("it still takes news after it's over")
	}
}

// Work that prints more than is kept loses the start, at the end of a line.
func TestWorkPrintsALot(t *testing.T) {
	t.Parallel()

	w := &Work{}
	line := strings.Repeat("x", 99)
	for range 3 * mostPrinted / 100 {
		w.Print(line)
	}
	n := w.take(false)
	if len(n.printed) > 2*mostPrinted || !strings.HasPrefix(string(n.printed), line+"\n") {
		t.Errorf("kept %d bytes, from %.20q", len(n.printed), n.printed)
	}

	w.Print(strings.Repeat("x", 2*mostPrinted)) // with no other line to start from
	if n = w.take(false); len(n.printed) != mostPrinted {
		t.Errorf("kept %d bytes of a long line", len(n.printed))
	}
}

// A long line doesn't take room in all the others, which could be more than there is.
func TestPlainOutputIsWide(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	wide := strings.Repeat("x", 20_000)
	err := New().Output(&b).Spin(t.Context(), "Build", func(_ context.Context, w *Work) error {
		for range 2 * mostLines {
			w.Print("short")
		}
		w.Print("")
		w.Print(wide)
		return errBroken
	})
	lines := strings.Split(b.String(), "\n")
	if !errors.Is(err, errBroken) || len(lines) < mostLines || !strings.Contains(b.String(), "    │ short\n    │\n    │ "+wide+"\n") {
		t.Errorf("returned %v and wrote %d lines, ending in %.80q", err, len(lines), lines[max(len(lines)-6, 0):])
	}
}

// A line that goes on without an end is cut, at its start.
func TestOpenLine(t *testing.T) {
	t.Parallel()

	s := drawn()
	j := testJob(s, nil, does("Build", nil))
	r := newRig(t, s, j, 60, 6)
	_, _ = j.now.Write([]byte(strings.Repeat(".", 3*mostOpen) + "end"))
	r.send(newsMsg{j.now})
	if got := j.list.Output(j.key()).Text(0); len(got) != mostOpen || !strings.HasSuffix(got, ".end") {
		t.Errorf("kept %d bytes, to %q", len(got), got[max(len(got)-8, 0):])
	}
}

// job returns a job of steps that isn't run.
func testJob(s *Session, bar *feedback.Progress, steps ...Step) *job {
	j := &job{s: s, st: s.st(), steps: steps, bar: bar}
	j.ctx, j.stop = context.WithCancelCause(context.Background())
	j.list = feedback.NewChecklist().Summary(j.summary)
	return j
}

func TestCancelWork(t *testing.T) {
	t.Parallel()

	for _, k := range []string{"esc", "ctrl+c"} {
		t.Run(k, func(t *testing.T) {
			t.Parallel()
			s := drawn()
			j := testJob(s, nil, does("Build", nil), does("Push", nil))
			r := newRig(t, s, j, 60, 20)
			r.keys(k).shows("Build canceling")
			if r.p.over || !errors.Is(context.Cause(j.ctx), ErrCanceled) {
				t.Fatalf("over: %v, cause: %v", r.p.over, context.Cause(j.ctx))
			}
			r.send(ranMsg{j.ctx.Err()})
			if want := "  ⊘ Build canceled                            0.0s\n  ⊘ Push"; timeless(plain(r.p.left)) != want {
				t.Errorf("left:\n%s", plain(r.p.left))
			}
			if !errors.Is(r.p.err, ErrCanceled) {
				t.Errorf("ended with %v", r.p.err)
			}
		})
	}

	t.Run("twice", func(t *testing.T) {
		t.Parallel()
		s := drawn()
		r := newRig(t, s, testJob(s, nil, does("Build", nil)), 60, 20)
		r.keys("esc", "esc")
		if !r.p.over || !errors.Is(r.p.err, ErrCanceled) {
			t.Errorf("over: %v, err: %v", r.p.over, r.p.err)
		}
	})

	// Work that was done before it could stop is done, but what's after it isn't.
	t.Run("too late", func(t *testing.T) {
		t.Parallel()
		s := drawn()
		r := newRig(t, s, testJob(s, nil, does("Build", nil), does("Push", nil)), 60, 20)
		r.keys("esc").send(ranMsg{})
		if got := plain(r.p.left); !strings.Contains(got, "✓ Build") || !strings.Contains(got, "⊘ Push") || !errors.Is(r.p.err, ErrCanceled) {
			t.Errorf("ended with %v and left:\n%s", r.p.err, got)
		}
	})
}

// Each step leaves the screen once it's done, and the next one starts.
func TestSteps(t *testing.T) {
	t.Parallel()

	s := drawn()
	j := testJob(s, nil, does("Install", nil), does("Build", nil), does("Push", nil))
	r := newRig(t, s, j, 60, 20)
	r.shows("Install").shows("○ Build").shows("○ Push")
	j.now.Print("fetching")
	r.send(newsMsg{j.now}).shows("│ fetching")
	old := j.now
	r.send(ranMsg{})
	if got := plain(r.view()); strings.Contains(got, "Install") || strings.Contains(got, "○ Build") || r.p.over {
		t.Errorf("after the first step:\n%s", got)
	}
	old.Print("late")
	r.send(newsMsg{old}, ranMsg{}, ranMsg{})
	if !r.p.over || r.p.err != nil || !strings.Contains(r.p.left, "Push") {
		t.Errorf("over: %v, err: %v, left %q", r.p.over, r.p.err, r.p.left)
	}
}

// Steps that don't fit are counted.
func TestManySteps(t *testing.T) {
	t.Parallel()

	steps := make([]Step, 20)
	for i := range steps {
		steps[i] = does(fmt.Sprint("step ", i), nil)
	}
	s := drawn()
	r := newRig(t, s, testJob(s, nil, steps...), 60, 6)
	if got := strings.Count(r.view(), "\n") + 1; got != 6 {
		t.Errorf("%d rows:\n%s", got, plain(r.view()))
	}
	r.shows("step 4\n  … 15 more")

	// Only some are laid out, however much room there is.
	steps = slices.Repeat(steps, 10)
	s = drawn()
	r = newRig(t, s, testJob(s, nil, steps...), 60, 120)
	r.shows("… 150 more")
}

// The program's own messages don't reach a job that's over.
func TestOver(t *testing.T) {
	t.Parallel()

	s := drawn()
	r := newRig(t, s, testJob(s, nil, does("Build", nil)), 60, 6)
	r.send(ranMsg{}, ranMsg{}, press("esc"), tea.WindowSizeMsg{Width: 10, Height: 10})
	if r.p.err != nil || r.view() != "" {
		t.Errorf("err: %v, view: %q", r.p.err, r.view())
	}
}
