// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// harness draws an editor with a root, and runs its commands the way a program does, in
// the time of a synctest bubble.
type harness struct {
	t       *testing.T
	r       *bloom.Root
	focus   bloom.Focus
	m       *Model
	w, h    int
	out     string
	mu      sync.Mutex
	got     []tea.Msg // what the commands returned
	changes []string  // as "id=keys", or "-id" for one that was reset
}

// bubble runs fn with a harness that draws m at w×h, with the focus on it.
func bubble(t *testing.T, w, h int, m func() *Model, fn func(hs *harness)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hs := &harness{t: t, m: m(), w: w, h: h}
		hs.r = bloom.New(bloom.WithFocus(&hs.focus))
		hs.m.FocusFrom(&hs.focus).Focus()
		hs.draw()
		defer time.Sleep(time.Hour) // for the timers to end
		fn(hs)
	})
}

func (hs *harness) draw() {
	lines := strings.Split(ansi.Strip(hs.r.Render(hs.w, hs.h, hs.m)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	hs.out = strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (hs *harness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		if c, ok := msg.(ChangeMsg); ok {
			for _, c := range c.Changes {
				if c.Unset {
					hs.changes = append(hs.changes, "-"+c.ID)
				} else {
					hs.changes = append(hs.changes, fmt.Sprintf("%s=%s", c.ID, strings.Join(c.Keys, ",")))
				}
			}
		}
		cmd := hs.r.Update(msg)
		more, _ := hs.m.Update(msg, hs.r.Frame())
		hs.draw()
		hs.run(tea.Batch(cmd, more))
	}
}

// run runs cmd, and handles the messages that it has by now. Those of its timers come
// with [harness.pass].
func (hs *harness) run(cmd tea.Cmd) {
	hs.start(cmd)
	hs.deliver()
}

func (hs *harness) start(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				hs.start(c)
			}
			return
		}
		hs.mu.Lock()
		defer hs.mu.Unlock()
		hs.got = append(hs.got, msg)
	}()
}

// deliver handles the messages that the commands have by now.
func (hs *harness) deliver() {
	synctest.Wait()
	hs.mu.Lock()
	msgs := hs.got
	hs.got = nil
	hs.mu.Unlock()
	hs.send(slices.DeleteFunc(msgs, func(m tea.Msg) bool { return m == nil })...)
	hs.draw()
}

// pass lets d pass.
func (hs *harness) pass(d time.Duration) { time.Sleep(d); hs.deliver() }

// press presses each of keys, which are characters or the names of keys.
func (hs *harness) press(keys ...string) {
	for _, k := range keys {
		hs.send(press(k))
	}
}

// typed types each character of s.
func (hs *harness) typed(s string) {
	for _, r := range s {
		hs.press(strings.ReplaceAll(string(r), " ", "space"))
	}
}

func press(k string) tea.KeyPressMsg {
	strokes, err := key.Parse(k)
	if err != nil {
		panic(err)
	}
	return strokes[0].Msg()
}

// at returns the cell where s starts on screen, on the first line that has line in it.
func (hs *harness) at(line, s string) tea.Mouse {
	hs.t.Helper()
	for y, l := range strings.Split(hs.out, "\n") {
		if !strings.Contains(l, line) {
			continue
		}
		if before, _, ok := strings.Cut(l, s); ok {
			return tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		}
	}
	hs.t.Fatalf("no %q on a line with %q in\n%s", s, line, hs.out)
	return tea.Mouse{}
}

// click clicks s on the line that has line in it.
func (hs *harness) click(line, s string) {
	hs.t.Helper()
	at := hs.at(line, s)
	hs.send(tea.MouseMotionMsg{X: at.X, Y: at.Y}, tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
}

func (hs *harness) hover(line string) {
	hs.t.Helper()
	at := hs.at(line, line)
	hs.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
}

func (hs *harness) has(want ...string) {
	hs.t.Helper()
	for _, s := range want {
		if !strings.Contains(hs.out, s) {
			hs.t.Fatalf("no %q in\n%s", s, hs.out)
		}
	}
}

func (hs *harness) hasNot(not ...string) {
	hs.t.Helper()
	for _, s := range not {
		if strings.Contains(hs.out, s) {
			hs.t.Fatalf("%q in\n%s", s, hs.out)
		}
	}
}

// line returns the line that has s in it, without the spaces around it.
func (hs *harness) line(s string) string {
	hs.t.Helper()
	return strings.TrimSpace(strings.Split(hs.out, "\n")[hs.at(s, s).Y])
}

// wantChanges checks what was sent since the last time.
func (hs *harness) wantChanges(want ...string) {
	hs.t.Helper()
	if !slices.Equal(hs.changes, want) {
		hs.t.Fatalf("the changes are %q, want %q\n%s", hs.changes, want, hs.out)
	}
	hs.changes = nil
}

func (hs *harness) wantCursor(want string) {
	hs.t.Helper()
	if got, _ := hs.m.Cursor(); got != want {
		hs.t.Fatalf("the cursor is on %q, want %q\n%s", got, want, hs.out)
	}
}

// wantKeys checks the keys that the keymap has for a binding.
func (hs *harness) wantKeys(id string, want ...string) {
	hs.t.Helper()
	b, _ := key.Default(id)
	if got := hs.m.Map().Resolve(b).Keys; !slices.Equal(got, want) {
		hs.t.Fatalf("%s has %q, want %q\n%s", id, got, want, hs.out)
	}
}

func (hs *harness) wantModified(want ...string) {
	hs.t.Helper()
	if got := hs.m.Modified(); !slices.Equal(got, want) {
		hs.t.Fatalf("set are %q, want %q", got, want)
	}
}

// Each of these is a widget, whose bindings work at the same time.
var (
	_ = key.Register([]key.Binding{
		key.New("files.up", "up", "up", "k"),
		key.New("files.down", "down", "down", "j"),
		key.New("files.top", "first", "g g", "home"),
		key.New("files.open", "open", "enter"),
		key.New("files.keep", "keep the name", "enter"), // only while it's typed
		key.New("files.delete", "delete", "d"),
	})
	_ = key.Register([]key.Binding{
		key.New("app.quit", "quit", "q", "ctrl+c"),
		key.New("app.find", "find", "space f", "/"),
		key.New("app.off", "off", "o").WithDisabled(true),
	})
)

// ours has an editor list only the bindings of these tests.
func ours(b key.Binding) bool {
	return strings.HasPrefix(b.ID, "files.") || strings.HasPrefix(b.ID, "app.")
}

// editor returns an editor of those, with overrides.
func editor(overrides map[string][]string) *Model {
	km, _ := key.NewMap(overrides) //nolint:errcheck // some conflict
	return New(km).Only(ours).Group("app", "Program")
}
