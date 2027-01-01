// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The text of [session], as it's copied in a wide terminal. The lines that don't show are
// counted in it.
var copied = `system
You're in ~/src/flaky-shutdown.

you
TestShutdown is flaky in CI. Find out why, and fix it without making it slower.

It began last week.

claude
Read a file, searched once server/server.go +1

Bash go test -race -count=20 ./server
… 20 earlier lines
` + strings.Join(strings.Split(lines("--- FAIL: TestShutdown", 30), "\n")[20:], "\n") + `
The workers are canceled before the last request is done. I'll have ` + "`Shutdown`" + ` wait for it first.

Edit server/server.go
import "context"

func (s *Server) Shutdown(ctx context.Context) error {
	err := s.http.Shutdown(ctx)
	s.cancel()
	return s.http.Shutdown(ctx)
	s.workers.Wait()
	return err
}

Bash for i in 1 2 3; do
	go test -race -count=20 ./server
done
ok  	server	1.2s
ok  	server	1.1s
ok  	server	1.2s

Conversation compacted

It's fixed: 60 runs, and none failed.

you
Thanks!`

func (a *app) selected() string {
	s, _ := a.ui.Selection()
	return s
}

// TestCopyAll checks that what's copied from the whole conversation is the text as it was:
// lines aren't broken where they wrap, tabs are tabs, and nothing that isn't text is in it.
// It doesn't depend on how wide the conversation is, or on what's in sight.
func TestCopyAll(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, h := range []int{5, 9, 80} {
			t.Run(fmt.Sprintf("%v-%d", look, h), func(t *testing.T) {
				t.Parallel()
				a := newApp(t, 90, h)
				a.m.Look(look).SetMessages(session()...)
				a.rows()
				want := copied
				switch look {
				case Compact: // has no names, and no lines between the parts
					want = strings.NewReplacer("system\n", "", "\nyou\n", "\n", "\nclaude\n", "\n").Replace(want)
					head, rest, _ := strings.Cut(want, "Read a file")
					rest, tail, _ := strings.Cut(rest, "\n\nThanks")
					rest = strings.ReplaceAll(rest, "\n\n", "\n")
					rest = strings.Replace(rest, "import \"context\"\n", "import \"context\"\n\n", 1)
					want = head + "Read a file" + rest + "\n\nThanks" + tail
				case Rails, Flat, Filled:
				}
				for at := range 3 {
					if !a.ui.SelectAll(a.m.TextID()) {
						t.Fatal("there's nothing to select")
					}
					a.rows()
					if got := a.selected(); got != want {
						t.Fatalf("%d pages up, got:\n%s\nwant:\n%s", at, got, want)
					}
					a.m.Page(-1)
					a.rows()
				}
			})
		}
	}
}

// TestCopyAcross selects from one message to another, which is scrolled into sight while the
// button is down.
func TestCopyAcross(t *testing.T) {
	t.Parallel()
	a := newApp(t, 40, 9)
	a.m.SetMessages(session()...)
	a.rows()
	a.m.ScrollToTop()
	from := a.at("It began")
	a.send(tea.MouseClickMsg(from))
	a.send(tea.MouseMotionMsg{X: from.X + 7, Y: from.Y, Button: tea.MouseLeft})
	eq(t, "in one message", a.selected(), "It began")
	for range 60 {
		a.m.Scroll(1)
		a.rows()
	}
	to := a.at("none failed")
	a.send(tea.MouseMotionMsg{X: to.X + 3, Y: to.Y, Button: tea.MouseLeft})
	a.send(tea.MouseReleaseMsg{X: to.X + 3, Y: to.Y, Button: tea.MouseLeft})
	got := a.selected()
	_, want, _ := strings.Cut(copied, "slower.\n\n")
	want, _, _ = strings.Cut(want, " failed.\n\nyou")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	a.m.ScrollToTop()
	a.rows()
	eq(t, "once the end is out of sight", a.selected(), want)
}

// TestCopyKeys copies with the keys and the buttons.
func TestCopyKeys(t *testing.T) {
	t.Parallel()
	a := newApp(t, 90, 20)
	a.m.SetMessages(session()...)
	a.rows()
	last := func() string {
		if len(a.copied) == 0 {
			return ""
		}
		return a.copied[len(a.copied)-1]
	}
	a.press("y")
	eq(t, "without a current message", last(), "The workers are canceled before the last request is done. I'll have `Shutdown` wait for it first.\n\nIt's fixed: 60 runs, and none failed.")
	a.press("{", "y")
	eq(t, "the last message", last(), "Thanks!")
	a.press("[", "y")
	eq(t, "a command's output", last(), "ok  \tserver\t1.2s\nok  \tserver\t1.1s\nok  \tserver\t1.2s")
	a.press("[", "y")
	if want := patched(); last() != want[0].Patch() {
		t.Errorf("the patch:\n%s", last())
	}
	a.press("[", "y")
	eq(t, "all of an output", last(), lines("--- FAIL: TestShutdown", 30))

	a.has("copied")
	a.now = a.now.Add(copiedFor)
	a.hasNot("copied")
	a.press("esc")
	a.hasNot(" copy")
	n := len(a.copied)
	a.m.ScrollToEnd()
	at := a.at("you 12:46")
	a.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
	a.click("copy")
	eq(t, "how many were copied", len(a.copied), n+1)
	eq(t, "with the button", last(), "Thanks!")
}

// drags holds the button from one cell to another, and returns how often the conversation
// scrolled until it no longer did.
func (a *app) drags(from, to tea.Mouse) (n int) {
	a.t.Helper()
	a.send(tea.MouseClickMsg(from))
	to.Button = tea.MouseLeft
	cmd := a.ui.Update(tea.MouseMotionMsg(to))
	a.rows()
	for was := -1; cmd != nil && was != a.m.top(); n++ {
		was = a.m.top()
		cmd = a.ui.Update(cmd())
		a.rows()
	}
	a.ui.Update(tea.MouseReleaseMsg(to))
	a.rows()
	return n
}

// TestCopyScrolls drags past an edge of the conversation, which scrolls it, in either
// direction and whatever is at that edge: a line of something else, the line that has the
// question, the button that goes to the end, or the edge of the screen.
func TestCopyScrolls(t *testing.T) {
	t.Parallel()
	long := []Message{
		{Role: User, Time: noon, Parts: []Part{Text("the question\n" + lines("more of it", 20))}},
		{Role: Assistant, Time: noon, Parts: []Part{Text(lines("answer", 30))}},
		{Role: User, Time: noon, Parts: []Part{Text("thanks\n" + lines("the end", 20))}},
	}
	for _, room := range []int{0, 1} { // above and below
		for _, pin := range []bool{false, true} {
			t.Run(fmt.Sprintf("room-%d-pin-%v", room, pin), func(t *testing.T) {
				t.Parallel()
				a := newApp(t, 40, 12)
				a.around = room
				o := a.m.Options()
				o.Pin = pin
				a.m.SetOptions(o).SetMessages(long...)
				a.rows()
				last := tea.Mouse{X: 30, Y: 10, Button: tea.MouseLeft}
				if n := a.drags(last, tea.Mouse{}); n < 20 || a.m.top() != 0 {
					t.Errorf("scrolled up %d times, to row %d", n, a.m.top())
				}
				up := a.selected()
				if !strings.Contains(up, "the question\nmore of it 1\n") || !strings.Contains(up, "answer 30\n\nyou\nthanks\n") {
					t.Errorf("selected upwards:\n%s", up)
				}
				if n := a.drags(tea.Mouse{Y: 2, Button: tea.MouseLeft}, tea.Mouse{X: 39, Y: 11}); n < 20 || !a.m.AtEnd() {
					t.Errorf("scrolled down %d times, to row %d", n, a.m.top())
				}
				if down := a.selected(); !strings.HasSuffix(down, "the end 19\nthe end 20") {
					t.Errorf("selected downwards:\n%s", down)
				}
			})
		}
	}
}
