// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/petals/content/code"
)

// long returns a session with about so many lines, most of which came back from tools.
func long(rows int) []Message {
	source := strings.Repeat(newServer, 8)
	out := lines("ok  \tbloomfx.dev/petals/content/chat", 100)
	files := patched()
	var msgs []Message
	for n := 0; n < rows; {
		i := len(msgs) / 2
		msgs = append(msgs,
			Message{Role: User, Time: noon, Parts: []Part{Text(fmt.Sprintf("Question %d: why does it do that, and not what the documentation says it does?", i))}},
			Message{Role: Assistant, Name: "claude", Time: noon, Parts: []Part{
				Reasoning{"I'll look at the code first.\nThen at the tests.", time.Second},
				// Each has its own text, or a search would find it in the cache of the processor.
				Tool{Kind: Read, Name: "Read", Arg: "server/server.go", Output: strings.Clone(source), File: "server/server.go", Line: 1},
				Tool{Kind: Search, Name: "Grep", Arg: "Shutdown", Output: strings.Clone(out)},
				Tool{Kind: Run, Name: "Bash", Arg: "go test ./...", Output: strings.Clone(out)},
				Text(strings.Repeat("It's because the context is canceled before the last request is done. ", 6) + "\n\nHere is the fix:"),
				Tool{Kind: Edit, Name: "Edit", Arg: "server/server.go", Diff: files},
				Text("That's all there was to it."),
			}})
		n += 330
	}
	return msgs
}

const million = 1_000_000

// BenchmarkRestore is how long it takes to show a session with a million lines.
func BenchmarkRestore(b *testing.B) {
	msgs := long(million)
	b.Logf("%d messages", len(msgs))
	a := newApp(b, 120, 40)
	a.m.SetOptions(DefaultOptions())
	b.ReportAllocs()
	for b.Loop() {
		a.m.SetMessages(msgs...)
		a.ui.Render(a.w, a.h, a.m)
	}
}

// BenchmarkLong is how long a frame takes in a session with a million lines, and what
// changes in it.
func BenchmarkLong(b *testing.B) {
	setup := func(b *testing.B) *app {
		b.Helper()
		a := newApp(b, 120, 40)
		a.m.SetOptions(DefaultOptions()).SetMessages(long(million)...)
		a.ui.Render(a.w, a.h, a.m)
		b.ReportAllocs()
		b.ResetTimer()
		return a
	}
	b.Run("still", func(b *testing.B) {
		a := setup(b)
		for b.Loop() {
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("scroll", func(b *testing.B) { // up, through what was never seen
		a := setup(b)
		for b.Loop() {
			if !a.m.Scroll(-3) {
				a.m.ScrollToEnd()
			}
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("jump", func(b *testing.B) {
		a := setup(b)
		at := 0
		for b.Loop() {
			at = (at + 7919) % a.m.Len()
			a.m.ScrollTo(at)
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("stream", func(b *testing.B) {
		a := setup(b)
		e := a.m.Start(Message{Role: Assistant})
		for b.Loop() {
			e.Write("some more words, ")
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("output", func(b *testing.B) {
		a := setup(b)
		c := a.m.Start(Message{Role: Assistant}).Call(Tool{Kind: Run, Name: "Bash", Status: Running})
		for b.Loop() {
			c.Write("another line of what came back\n")
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("earlier", func(b *testing.B) { // to a message that isn't the last, as several agents do
		a := setup(b)
		e := a.m.Entry(a.m.Len() / 2)
		for b.Loop() {
			e.Add(Text("one more"))
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("line", func(b *testing.B) { // an output that's a single line of a megabyte
		a := newApp(b, 120, 40)
		a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Name: "Get", Output: strings.Repeat("some words ", 100_000)}}})
		a.m.ToggleAll()
		for b.Loop() {
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("resize", func(b *testing.B) {
		a := setup(b)
		for b.Loop() {
			a.w = 241 - a.w
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("options", func(b *testing.B) {
		a := setup(b)
		for b.Loop() {
			a.m.ToggleAll()
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("copy", func(b *testing.B) {
		a := setup(b)
		for b.Loop() {
			a.ui.SelectAll(a.m.TextID())
			if s, _ := a.ui.Selection(); len(s) < million {
				b.Fatalf("copied only %d bytes", len(s))
			}
			a.ui.ClearSelection()
		}
	})
}

// BenchmarkFind is how long it takes to look through a session with a million lines. First is
// until the first match is gone to, block what the program can't do anything else for, and all
// until every match is counted.
func BenchmarkFind(b *testing.B) {
	a := newApp(b, 120, 40)
	a.m.SetOptions(DefaultOptions()).SetMessages(long(million)...)
	a.ui.Render(a.w, a.h, a.m)
	for name, q := range map[string]code.Query{
		"word": {Text: "canceled"}, "letter": {Text: "e"}, "nothing": {Text: "nowhere"},
		"whole": {Text: "context", Word: true}, "regexp": {Text: `Shut\w+\(`, Regexp: true},
	} {
		b.Run(name, func(b *testing.B) {
			var first, block time.Duration
			b.ReportAllocs()
			for b.Loop() {
				start := time.Now()
				_ = a.m.Find(code.Query{}) // or it looks only where the last one had some
				_ = a.m.Find(q)
				cmd := a.m.probe()
				longest := time.Since(start)
				for cmd != nil {
					msg, _ := cmd().(foundMsg)
					at := time.Now()
					a.m.took(msg)
					if first == 0 && !a.m.find.seeks {
						first = time.Since(start)
					}
					cmd = a.m.probe()
					longest = max(longest, time.Since(at))
				}
				block = max(block, longest)
			}
			_, n := a.m.Matches()
			b.ReportMetric(float64(n), "matches")
			b.ReportMetric(float64(first.Microseconds())/1000, "ms/first")
			b.ReportMetric(float64(block.Microseconds())/1000, "ms/block")
		})
	}
	b.Run("frame", func(b *testing.B) {
		_ = a.m.Find(code.Query{Text: "e"})
		a.seek()
		for b.Loop() {
			a.m.NextMatch()
			a.ui.Render(a.w, a.h, a.m)
		}
	})
	b.Run("colors", func(b *testing.B) { // from one match to the next in a long output with colors
		one := newApp(b, 120, 40)
		one.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Name: "Get", Output: strings.Repeat("\x1b[31mcanceled\x1b[m before\n", 200_000)}}})
		one.ui.Render(one.w, one.h, one.m)
		_ = one.m.Find(code.Query{Text: "canceled"})
		one.seek()
		for b.Loop() {
			one.m.NextMatch()
			one.ui.Render(one.w, one.h, one.m)
		}
	})
}
