// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// clockedTasks returns tasks whose clock starts at onEveryPace and stands
// still. The returned func moves the clock on.
func clockedTasks(tasks ...Task) (t *Tasks, tick func(time.Duration)) {
	at := onEveryPace
	t = NewTasks()
	t.now = func() time.Time { return at }
	return t.SetTasks(tasks...), func(d time.Duration) { at = at.Add(d) }
}

// pull returns the tasks of the catalog: layers being pulled. Two are done,
// three are running, one of them without a total, one failed, and one waits.
func pull(st TasksStyles) *Tasks {
	st.Bar.Frequency, st.OverallBar.Frequency = 0, 0
	t, tick := clockedTasks(
		Task{Name: "base", Note: "alpine:3.20", Total: 3.4e6},
		Task{Name: "deps", Note: "go mod download", Total: 41.2e6},
		Task{Name: "build", Note: "linux/amd64", Total: 44.6e6},
		Task{Name: "assets", Note: "web/dist", Total: 18.3e6},
		Task{Name: "index", Note: "search"},
		Task{Name: "sha256:9c1f…e07", Total: 41e6},
		Task{Name: "push", Total: 12e6},
	)
	t.Title("Pulling 7 layers").Unit(Bytes).Styles(st).OnRetry(func(string) tea.Cmd { return nil })
	t.Start("base")
	t.Start("deps")
	t.Start("sha256:9c1f…e07")
	tick(800 * time.Millisecond)
	t.Done("base")
	t.Start("build")
	tick(2300 * time.Millisecond)
	t.Done("deps")
	t.Start("assets")
	t.Start("index")
	for range 4 {
		tick(700 * time.Millisecond)
		t.Add("build", 8e6)
		t.Add("assets", 0.8e6)
		t.Add("index", 0.3e6)
		t.Add("sha256:9c1f…e07", 5e6)
	}
	t.Fail("sha256:9c1f…e07", errors.New("digest mismatch, expected 4be2…a1d"))
	return t
}

// TestTasksLooks draws the catalog's tasks in each look, at each color depth
// and at three widths. The boxed ones have the titles of their columns.
func TestTasksLooks(t *testing.T) {
	t.Parallel()

	looks := map[string]TasksLook{"block": TasksBlock, "line": TasksLine, "compact": TasksCompact}
	for name, sc := range spinDepths() {
		for lookName, look := range looks {
			for _, w := range []int{96, 56, 28} {
				t.Run(name+"/"+lookName+"/"+strconv.Itoa(w), func(t *testing.T) {
					t.Parallel()
					both := bloom.Column(
						bloom.Auto(pull(TasksStylesFor(sc, look))),
						bloom.Fixed(1, nil),
						bloom.Auto(pull(TasksStylesFor(sc, look, style.Info, style.Success)).Boxed(true).Header("LAYER")),
					)
					snapshot.RequireEqual(t, bloom.New().Render(w, 23, both), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

// TestTasksEnds draws tasks as they wait, once all are done, once all have
// ended with one that failed and can be retried with a key, and with too little
// height for all of them.
func TestTasksEnds(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := TasksStylesFor(sc, TasksBlock)
			waiting := pull(st).Reset()
			failed := pull(st)
			for _, k := range []string{"build", "assets", "index", "push"} {
				failed.Done(k)
			}
			failed.Focus()
			all := pull(st)
			all.SetTasks(Task{Name: "base"}, Task{Name: "deps"})
			short := pull(st).MaxRows(4).Boxed(true)
			snapshot.RequireEqual(t, bloom.New().Render(64, 36, bloom.Column(
				bloom.Auto(waiting), bloom.Fixed(1, nil), bloom.Auto(failed), bloom.Fixed(1, nil),
				bloom.Auto(all), bloom.Fixed(1, nil), bloom.Auto(short),
			)), snapshot.WithSpinners(true))
		})
	}
}
