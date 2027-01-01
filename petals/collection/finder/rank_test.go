// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/petals/collection"
	tea "charm.land/bubbletea/v2"
)

// many returns n paths that are all different.
func many(n int) []Item {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same for each run
	dirs := []string{"layer", "internal/style", "cmd/server", "docs", "petals/nav", "web/assets"}
	names := []string{"stack", "handler", "mouse", "button", "theme", "layout"}
	out := make([]Item, n)
	for i := range out {
		out[i].Text = fmt.Sprintf("%s/%s_%d.go", dirs[r.IntN(len(dirs))], names[r.IntN(len(names))], i)
	}
	return out
}

func TestRanking(t *testing.T) {
	t.Parallel()
	items := many(50_000)
	for _, query := range []string{"l", "lyrst", "handler mouse", "zzz", "nav theme 1"} {
		// What the order should be, the slow way.
		type found struct{ i, score int }
		var want []found
		match := collection.Fuzzy(query)
		for i := range items {
			if score, _, ok := match(items[i].Text, nil); ok {
				want = append(want, found{i, score})
			}
		}
		slices.SortStableFunc(want, func(a, b found) int {
			if a.score != b.score {
				return b.score - a.score
			}
			return len(items[a.i].Text) - len(items[b.i].Text)
		})
		for _, workers := range []int{1, 7} {
			r := &ranking{items: items, query: query, matcher: collection.Fuzzy}
			got := r.run(t.Context(), workers)
			// Items that come later give the same as all of them at once.
			first := &ranking{items: items[:20_000], query: query, matcher: collection.Fuzzy}
			rest := &ranking{items: items, from: 20_000, query: query, matcher: collection.Fuzzy}
			if parts := merge(first.run(t.Context(), workers), rest.run(t.Context(), workers)); !slices.Equal(parts, got) {
				t.Fatalf("%q: in two parts, the results differ", query)
			}
			if len(got) != len(want) {
				t.Fatalf("%q with %d workers: %d results, want %d", query, workers, len(got), len(want))
			}
			for j := range got {
				if got[j].index() != want[j].i {
					t.Fatalf("%q with %d workers: result %d is %q, want %q", query, workers, j,
						items[got[j].index()].Text, items[want[j].i].Text)
				}
			}
		}
	}
}

func TestHit(t *testing.T) {
	t.Parallel()
	better := []hit{
		newHit(9, 1<<40, 5), newHit(3, 100, 2), newHit(1, 100, 7), newHit(2, 100, 7),
		newHit(0, 99, 1), newHit(0, 0, 1), newHit(0, -5, 1<<20), newHit(1<<31, -1<<40, 1),
	}
	if !slices.IsSorted(better) {
		t.Errorf("%v isn't sorted", better)
	}
	if got := better[7].index(); got != 1<<31 {
		t.Errorf("index = %d, want %d", got, 1<<31)
	}
}

func TestKeepOrder(t *testing.T) {
	t.Parallel()
	m := New(Item{Text: "git log"}, Item{Text: "going"}, Item{Text: "go"}).KeepOrder(true)
	m.SetQuery("go")
	if got, want := shown(m), []string{"git log", "going", "go"}; !slices.Equal(got, want) {
		t.Errorf("results = %q, want %q", got, want)
	}
	m.KeepOrder(false)
	m.SetQuery("go")
	if got, want := shown(m), []string{"go", "going", "git log"}; !slices.Equal(got, want) {
		t.Errorf("best first, results = %q, want %q", got, want)
	}
}

func TestMatcher(t *testing.T) {
	t.Parallel()
	m := New(paths()...)
	m.SetQuery("lst")
	fuzzy := m.Matches()
	m.Matcher(collection.Contains)
	m.SetItems(paths()...)
	if fuzzy == 0 || m.Matches() != 0 {
		t.Errorf("%d fuzzy matches and %d that contain it, want some and none", fuzzy, m.Matches())
	}
}

// A query that's already matched is matched again once the matcher or the order changes.
func TestMatcherChanges(t *testing.T) {
	t.Parallel()
	p := show(60, 12, New(paths()...))
	p.typing("lyrst")
	p.m.Matcher(collection.Contains)
	p.press("esc")
	if p.m.Query() != "" || p.m.Matches() != p.m.Len() {
		t.Errorf("without a query, %d of %d match", p.m.Matches(), p.m.Len())
	}

	// Also if it changes while the items are being matched.
	m, want := New(many(2*atOnce)...), New(many(2*atOnce)...).KeepOrder(true)
	cmd := m.SetQuery("9")
	m.KeepOrder(true)
	m.Update(hold(t, cmd), nil)
	run(m, m.fed(fedMsg{items: []Item{{Text: "9"}}}))
	run(want, want.SetQuery("9"))
	run(want, want.fed(fedMsg{items: []Item{{Text: "9"}}}))
	if !slices.Equal(shown(m), shown(want)) {
		t.Error("the results aren't in the order of the items")
	}
}

// Until new items are matched, the rows are still those of the items before.
func TestItemsReplaced(t *testing.T) {
	t.Parallel()
	m := New(many(3 * atOnce)...).Reverse(true)
	p := show(60, 10, m)
	before, _ := m.Cursor()
	m.SetQuery("mouse")
	cmd := m.SetItems(many(2 * atOnce)[1:]...)
	p.has(t, before.Text)
	if it, _ := m.Cursor(); it != before {
		t.Errorf("the cursor is on %q, want %q", it.Text, before.Text)
	}
	m.Reverse(false)
	if it, _ := m.Cursor(); it != many(1)[0] {
		t.Errorf("turned around, the cursor is on %q, want the first", it.Text)
	}
	p.run(cmd)
	if it, _ := m.Cursor(); !strings.Contains(it.Text, "mouse") {
		t.Errorf("the cursor is on %q, want a match", it.Text)
	}
}

// hold returns the message of a command that matches in the background.
func hold(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("nothing is matched in the background")
	}
	return cmd()
}

func TestBackground(t *testing.T) {
	t.Parallel()
	m := New(many(3 * atOnce)...)
	frame := show(60, 10, m)
	before := shown(m)[0]

	// The old results stay until the new ones are there.
	older := m.SetQuery("mouse")
	if got := shown(m)[0]; got != before {
		t.Errorf("the first row is %q before it's matched, want %q", got, before)
	}
	newer := m.SetQuery("nav mouse 77")
	m.Update(hold(t, newer), nil)
	n := m.Matches()
	if n == 0 || n == m.Len() {
		t.Fatalf("%d results", n)
	}
	if msg := older(); msg != nil {
		t.Errorf("a query that was replaced sent %T", msg)
	}

	// Enter is for what's typed, even if it isn't matched yet.
	cmd := m.SetQuery("server button 9")
	frame.press("enter")
	for _, msg := range frame.got {
		if _, ok := msg.(PickMsg); ok {
			t.Fatal("it picked from the results of another query")
		}
	}
	frame.run(cmd)
	want, _ := m.Cursor()
	if got := last[PickMsg](t, frame).Items; len(got) != 1 || got[0] != want {
		t.Errorf("picked %v, want %v", got, want)
	}

	// Items that come while it's matching are matched after that.
	cmd = m.SetQuery("extra")
	m.fed(fedMsg{items: []Item{{Text: "extra"}}})
	if m.Matches() == 1 {
		t.Error("it's matched twice at once")
	}
	frame.run(cmd)
	if m.Matches() != 1 {
		t.Errorf("%d results, want the one that came later", m.Matches())
	}
}

// Enter isn't for what's found after the user has left.
func TestCancelWhileMatching(t *testing.T) {
	t.Parallel()
	km := DefaultKeyMap()
	km.Clear = km.Clear.WithDisabled(true)
	m := New(many(2 * atOnce)...).KeyMap(km)
	p := show(60, 10, m)
	cmd := m.SetQuery("mouse")
	p.press("enter", "esc")
	p.run(cmd)
	last[CancelMsg](t, p)
	for _, msg := range p.got {
		if _, ok := msg.(PickMsg); ok {
			t.Error("it picked after it was canceled")
		}
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := New(Item{Text: "old"})
		p := show(50, 8, m)
		p.typing("b")
		more := make(chan []Item)
		msgs := make(chan tea.Msg)
		go func() {
			cmd := m.Load(func(ctx context.Context, send func(...Item)) error {
				for {
					select {
					case items, ok := <-more:
						if !ok {
							return errTest
						}
						send(items...)
					case <-ctx.Done():
						return ctx.Err()
					}
				}
			})
			each(cmd, func(msg tea.Msg) {
				msgs <- msg
				for f, ok := msg.(fedMsg); ok && !f.done; f, ok = msg.(fedMsg) {
					msg = f.next()
					msgs <- msg
				}
			})
			close(msgs)
		}()
		next := func() {
			t.Helper()
			msg := <-msgs
			for {
				if _, ok := msg.(fedMsg); ok {
					break
				}
				msg = <-msgs
			}
			m.Update(msg, p.ui.Frame())
		}
		more <- []Item{{Text: "abc"}, {Text: "xyz"}}
		next()
		if got := shown(m); !slices.Equal(got, []string{"abc"}) {
			t.Fatalf("results = %q", got)
		}
		time.Sleep(time.Second) // longer than the spinner waits
		p.has(t, "scanning", "1/2")

		// The cursor is on the best result until the user moves it.
		more <- []Item{{Text: "b"}}
		next()
		if it, _ := m.Cursor(); it.Text != "b" {
			t.Errorf("the cursor is on %q, want the best result", it.Text)
		}
		p.press("down")
		more <- []Item{{Text: "b1"}, {Text: "b2"}}
		next()
		if it, _ := m.Cursor(); it.Text != "abc" {
			t.Errorf("the cursor is on %q, want it to stay on abc", it.Text)
		}
		close(more)
		next()
		if m.Loading() || m.Err() == nil {
			t.Errorf("loading = %v, err = %v", m.Loading(), m.Err())
		}
		p.has(t, "the disk is gone", "4/5")
		p.hasNot(t, "scanning")
		for range msgs { //nolint:revive // wait for the end
		}
	})
}

// A load starts over, with the cursor on the best result.
func TestLoadAgain(t *testing.T) {
	t.Parallel()
	m := New(paths()...)
	p := show(60, 12, m)
	p.typing("o")
	p.press("down")
	m.Load(func(context.Context, func(...Item)) error { return nil })
	m.fed(fedMsg{items: []Item{{Text: "a/xo"}}})
	m.fed(fedMsg{items: []Item{{Text: "o"}}})
	if it, _ := m.Cursor(); it.Text != "o" {
		t.Errorf("the cursor is on %q, want the best result", it.Text)
	}
}

// However fast items come, they're taken all at once.
func TestLoadTogether(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := New()
		p := show(50, 8, m)
		p.run(m.Load(func(_ context.Context, send func(...Item)) error {
			for i := range 1000 {
				time.Sleep(time.Millisecond)
				send(Item{Text: strconv.Itoa(i)})
			}
			return nil
		}))
		if m.Len() != 1000 || m.Loading() {
			t.Errorf("%d items, loading = %v", m.Len(), m.Loading())
		}
		n := 0
		for _, msg := range p.got {
			if _, ok := msg.(fedMsg); ok {
				n++
			}
		}
		if n > 15 {
			t.Errorf("1000 items took %d messages", n)
		}
	})
}

func TestStop(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for name, stop := range map[string]func(m *Model){
			"stop":  func(m *Model) { m.Stop() },
			"items": func(m *Model) { m.SetItems() },
			"load": func(m *Model) {
				m.Load(func(context.Context, func(...Item)) error { return nil })
				m.Stop()
			},
		} {
			m := quiet(New())
			ended := false
			cmd := m.Load(func(ctx context.Context, send func(...Item)) error {
				<-ctx.Done()
				send(Item{Text: "late"})
				ended = true
				return ctx.Err()
			})
			go each(cmd, func(tea.Msg) {})
			synctest.Wait()
			stop(m)
			synctest.Wait()
			if !ended || m.Loading() || m.Err() != nil || m.Len() != 0 {
				t.Errorf("%s: ended = %v, loading = %v, err = %v, %d items", name, ended, m.Loading(), m.Err(), m.Len())
			}
		}
	})
}
