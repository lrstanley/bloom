// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

// scenes returns what's drawn.
func scenes() map[string]func() *Model {
	full := func() *Model {
		return New().Sources(sources()...).Badge("sonnet-5.5").Counter(Tokens).
			Modes(Mode{"plan", style.Info}, Mode{"edit", style.Primary}, Mode{"auto", style.Warning}).
			Placeholder("Ask for a change, or type / for commands").
			History(input.NewHistory("run the tests"))
	}
	const text = "Rewrite the route matcher in internal/router so that wildcards match last, then add a benchmark for 1,000 routes."
	typed := func(m *Model, s string) *Model {
		for _, r := range s {
			m.HandleKey(press(r), nil)
		}
		return m
	}
	attached := func(m *Model) *Model {
		return m.Attach(Attachment{Name: "serve.go"}, Attachment{Name: "trace.png", Mark: "▨"})
	}
	waiting := func(m *Model, n int) *Model {
		m.SetBusy(true)
		for i := range n {
			m.SetQueue(append(m.Queue(), Message{Text: []string{"also run go vet ./...", "then open a PR as draft", "and " + text, "done?"}[i%4]})...)
		}
		return m
	}
	out := map[string]func() *Model{
		"empty":    full,
		"bare":     New,
		"text":     func() *Model { return attached(full()).SetText(text) },
		"commands": func() *Model { return typed(full(), "/") },
		"command":  func() *Model { return typed(full(), "/compact the tests") },
		"within":   func() *Model { return typed(full(), "fix the matcher, /compact it, then /re") },
		"files": func() *Model {
			s := Source{Trigger: "@", Title: "files", Chip: true, Icon: fileIcon}
			for name := range strings.FieldsSeq("docs/ docs/routing.md internal/router/ internal/router/match.go internal/router/routes.png") {
				s.Items = append(s.Items, Item{Name: name})
			}
			return typed(New().Sources(s), "@rout")
		},
		"args": func() *Model {
			effort := Arg{Name: "effort", Optional: true, Items: []Item{{Name: "low"}, {Name: "medium"}, {Name: "high", Detail: "slow"}}}
			cmd := Item{Name: "model", Args: []Arg{{Name: "name", Items: []Item{{Name: "opus-5.6"}}}, effort}}
			return typed(New().Sources(Commands(cmd)), "/model opus-5.6 ")
		},
		"searching": func() *Model { return typed(full(), "@") },
		"failed": func() *Model {
			m := New().Sources(Source{Trigger: "@", Title: "files", Find: func(context.Context, string) ([]Item, error) {
				return nil, errors.New("permission denied")
			}})
			cmd, _ := m.HandleKey(press('@'), nil)
			for _, c := range cmd().(tea.BatchMsg) { // the search, and the change
				m.Update(c(), nil)
			}
			return m
		},
		"queue":    func() *Model { return waiting(full(), 2).SetText("and one more") },
		"queue-5":  func() *Model { return waiting(full(), 5) },
		"paused":   func() *Model { m := waiting(full(), 2); m.Stop(); m.SetBusy(false); return m },
		"error":    func() *Model { return full().SetText(text).SetErr(errors.New("couldn't reach the server")) },
		"disabled": func() *Model { return attached(waiting(full(), 1)).SetText(text).Disabled(true) },
		"hidden": func() *Model {
			m := full()
			m.Update(tea.PasteMsg{Content: "fix\u200b the\u202e tests"}, nil)
			return m
		},
		"long": func() *Model { return full().SetText(strings.Repeat(text+"\n", 9)) },
	}
	for _, l := range []Look{Inset, Underline, Inline, Ruled, Barred, Filled} {
		out["look-"+l.String()] = func() *Model { return attached(waiting(full().Look(l), 1)).SetText("/review " + text) }
	}
	return out
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for depth, tm := range terminals() {
		for name, scene := range scenes() {
			for _, size := range [][2]int{{80, 18}, {36, 12}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, depth, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := scene()
					snapshot.RequireEqual(t, tm.render(size[0], size[1], bloom.Column(bloom.Fill(nil), bloom.Auto(m))))
				})
			}
		}
	}
}
