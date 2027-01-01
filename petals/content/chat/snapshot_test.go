// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

// render draws c on tm, w×h.
func (tm terminal) render(w, h int, c bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(tm.theme))
	ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	return ui.Render(w, h, c)
}

// TestLooks draws all of a conversation in each look.
func TestLooks(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{80, 66}, {30, 88}} {
				t.Run(fmt.Sprintf("%s-%v-%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					m := New().SetID("c").Look(look).SetMessages(session()...)
					snapshot.AssertEqual(t, tm.render(size[0], size[1], m), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

// TestScenes draws what's going on in a conversation.
func TestScenes(t *testing.T) {
	t.Parallel()
	now := noon.Add(2 * time.Minute)
	scenes := map[string]func() *Model{
		"empty": New,
		"working": func() *Model {
			m := New()
			m.now = func() time.Time { return now.Add(-12 * time.Second) }
			m.SetMessages(session()[:2]...)
			e := m.Start(Message{Role: Assistant, Name: "claude", Time: noon})
			e.Think("It's likely a race.")
			e.Call(Tool{Kind: Run, Name: "Bash", Arg: "go test ./server", Status: Running}).Write(lines("=== RUN TestShutdown", 20))
			e.Call(Tool{Kind: Edit, Name: "Edit", Arg: "server/server.go", Status: Waiting, Note: "allow this?"})
			e.Call(Tool{Kind: Run, Name: "Bash", Arg: "go vet ./...", Status: Queued})
			return m
		},
		"writing": func() *Model {
			m := New()
			m.now = func() time.Time { return now }
			m.SetMessages(session()[:2]...)
			m.Start(Message{Role: Assistant, Name: "claude", Time: noon}).Write("The workers are canceled before")
			return m
		},
		"scrolled": func() *Model {
			m := New()
			o := DefaultOptions()
			o.Pin = true
			m.SetOptions(o).SetMessages(session()...)
			m.goTo(place{m.entries[2].first + 5, 4})
			return m
		},
		"current": func() *Model {
			m := New().SetMessages(session()...)
			m.cur = m.entries[2].first + 8
			return m
		},
		"finding": func() *Model {
			m := New().SetMessages(session()...).OpenFind()
			_ = m.Find(code.Query{Text: "shutdown"})
			return m
		},
		"notices": func() *Model {
			return New().SetMessages(Message{Role: System, Parts: []Part{
				Notice{"Conversation compacted", style.Neutral},
				Notice{"Connected again", style.Success},
				Notice{"Nearly at the limit", style.Warning},
				Notice{"The model is overloaded, and didn't answer", style.Danger},
			}})
		},
	}
	for name, tm := range terminals() {
		for scene, fn := range scenes {
			t.Run(name+"-"+scene, func(t *testing.T) {
				t.Parallel()
				m := fn().SetID("c")
				if scene == "scrolled" { // it has to know its height
					tm.render(70, 24, m)
					m.goTo(place{m.entries[2].first + 5, 4})
				}
				if scene == "finding" {
					tm.render(70, 24, m)
					m.ScrollToTop()
					_ = m.Find(m.Query())
					for cmd := m.probe(); cmd != nil; cmd = m.probe() {
						m.Update(cmd(), nil)
						m.find.sent = time.Time{} // what came back from that isn't run
					}
					for range 5 {
						m.NextMatch()
					}
				}
				snapshot.AssertEqual(t, tm.render(70, 24, m), snapshot.WithSpinners(true))
			})
		}
	}
}
