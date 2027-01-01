// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/media/picture"
)

// step is one thing that the made-up agent does, and how long it takes before it does it, as
// a multiple of how long it takes for a word.
type step struct {
	after int
	do    func(e *chat.Entry)
}

// turn is everything it does about a message.
type turn []step

func (t *turn) add(after int, do func(e *chat.Entry)) { *t = append(*t, step{after, do}) }

// think has the agent think, a word at a time.
func (t *turn) think(text string) {
	for _, w := range strings.SplitAfter(text, " ") {
		t.add(1, func(e *chat.Entry) { e.Think(w) })
	}
}

// say has it write Markdown.
func (t *turn) say(text string) {
	for _, w := range strings.SplitAfter(text, " ") {
		t.add(1, func(e *chat.Entry) { e.Write(w) })
	}
}

// use has it call a tool. What comes back does so a line at a time, and then end is called.
func (t *turn) use(c chat.Tool, end func(c *chat.Call)) {
	var call *chat.Call
	out := c.Output
	c.Status, c.Output = chat.Running, ""
	t.add(3, func(e *chat.Entry) { call = e.Call(c) })
	for l := range strings.SplitAfterSeq(out, "\n") {
		t.add(1, func(*chat.Entry) { call.Write(l) })
	}
	t.add(4, func(*chat.Entry) { end(call) })
}

func done(note string) func(*chat.Call) { return func(c *chat.Call) { c.Done(note) } }
func fail(note string) func(*chat.Call) { return func(c *chat.Call) { c.Fail(note) } }

// turns are what the agent does, one for each message.
var turns = []func() turn{fix, chart, review}

func fix() (t turn) {
	t.think("The test fails only now and then, so it's likely a race. Two things stop the layers: closing the stack, and the animation that takes the last one out. I'll look at which comes first.")
	t.use(chat.Tool{Kind: chat.Search, Name: "Grep", Arg: "func (s *Stack)", Output: "layer/stack.go:31\nlayer/stack.go:44\nlayer/stack_test.go:12"}, done("3 matches"))
	t.use(chat.Tool{Kind: chat.Read, Name: "Read", Arg: "layer/stack.go", File: "layer/stack.go", Line: 31, Output: stackBefore}, done("14 lines"))
	t.use(chat.Tool{Kind: chat.Read, Name: "Read", Arg: "layer/stack_test.go", File: "layer/stack_test.go", Line: 12, Output: stackTest}, done("12 lines"))
	t.use(chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go test -race -count=50 ./layer", Output: testFails}, fail("3 failed"))
	t.say("`Close` drops the layers **before** the last one has left, so what draws them can find nothing there. It should wait, and hold the lock for less:")
	t.use(chat.Tool{Kind: chat.Edit, Name: "Edit", Arg: "layer/stack.go"}, func(c *chat.Call) {
		c.Diff(diff.Compare("layer/stack.go", "layer/stack.go", stackBefore, stackAfter))
		c.Done("")
	})
	t.use(chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "for i in 1 2 3; do\n\tgo test -race -count=50 ./layer || exit 1\ndone", Output: "ok  \texample.com/layer\t4.81s\nok  \texample.com/layer\t4.79s\nok  \texample.com/layer\t4.80s"}, done("150 runs"))
	t.say(`All 42 tests pass now, 150 times in a row. What was wrong:

1. ` + "`Close`" + ` set the slice to nil while a frame was being drawn.
2. The test closed the stack *right after* it took a layer out, which made that likely.

Code that closes a stack doesn't have to change, but it can wait for the end now:

` + "```" + `
func (m *model) quit() tea.Cmd {
	m.stack.Close()
	return func() tea.Msg { m.stack.Wait(); return tea.QuitMsg{} }
}
` + "```" + `

See [the guide](https://bloomfx.dev/) for more about layers.`)
	return t
}

func chart() (t turn) {
	t.think("They want numbers, so I'll run the benchmark, and draw it.")
	t.use(chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go test -bench Top ./layer | benchplot -o top.png", Output: "goos: linux\ngoarch: amd64\npkg: example.com/layer\nBenchmarkTop/10-32      \t28193210\t    42.1 ns/op\nBenchmarkTop/100-32     \t 5210442\t   231.0 ns/op\nBenchmarkTop/1000-32    \t  662510\t  1803.0 ns/op\nPASS"}, done(""))
	t.add(2, func(e *chat.Entry) {
		e.Add(chat.Tool{Kind: chat.Read, Name: "Read", Arg: "top.png", Images: []*picture.Picture{plot()}})
	})
	t.say("Top is a good deal faster with many layers, and no slower with a few:\n\n| layers | before | after |\n|---:|---:|---:|\n| 10 | 41 ns | 42 ns |\n| 100 | 604 ns | 231 ns |\n| 1,000 | 6.3 µs | **1.8 µs** |\n\n> [!NOTE]\n> Nothing is allocated in either.")
	return t
}

func review() (t turn) {
	t.use(chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go vet ./... && git status --short", Output: " M layer/stack.go\n M layer/stack_test.go"}, done("2 files"))
	t.say("`go vet` has nothing to say about it, and only the two files changed. I'd merge it.")
	return t
}

// plot draws the chart that the agent looks at.
func plot() *picture.Picture {
	const w, h = 360, 150
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	at := func(x, y float64, c color.Color) { img.Set(int(x), int(h-1-y), c) }
	for x := range w {
		for y := range h {
			c := color.RGBA{0x1f, 0x23, 0x35, 0xff}
			if y%30 == 0 || x%60 == 0 {
				c = color.RGBA{0x2c, 0x32, 0x4a, 0xff}
			}
			img.Set(x, y, c)
		}
	}
	for i := range w * 8 {
		x := float64(i) / 8
		for d := -2.0; d <= 2; d += 0.5 {
			at(x, 8+d+130*math.Pow(x/w, 1.6), color.RGBA{0xf7, 0x76, 0x8e, 0xff})
			at(x, 8+d+38*math.Pow(x/w, 1.2), color.RGBA{0x9e, 0xce, 0x6a, 0xff})
		}
	}
	return picture.New(img).Alt("a chart: 6.3 µs before, 1.8 µs after")
}

// session returns a conversation of about so many lines, such as one that's gone on for weeks.
func session(lines int) []chat.Message {
	var log strings.Builder
	for i := range 400 {
		fmt.Fprintf(&log, "ok  \texample.com/layer/pkg%03d\t0.%03ds\n", i, i*7%997)
	}
	start := time.Date(2026, 11, 2, 9, 0, 0, 0, time.Local)
	edit := []diff.File{diff.Compare("layer/stack.go", "layer/stack.go", stackBefore, stackAfter)}
	var out []chat.Message
	for n := 0; n < lines; n += 480 {
		i := len(out)/2 + 1
		at := start.Add(time.Duration(i) * 11 * time.Minute)
		out = append(out,
			chat.Message{Role: chat.User, Time: at, Parts: []chat.Part{chat.Text(fmt.Sprintf("Task %d: make the layers of package %03d wait for each other, as those of the last one do.", i, i%400))}},
			chat.Message{Role: chat.Assistant, Name: agent, Time: at.Add(time.Minute), Parts: []chat.Part{
				chat.Reasoning{Text: "It's the same as before. I'll look at the files first.", Took: 2 * time.Second},
				chat.Tool{Kind: chat.Read, Name: "Read", Arg: "layer/stack.go", Output: stackBefore, File: "layer/stack.go", Line: 31, Note: "14 lines"},
				chat.Tool{Kind: chat.Search, Name: "Grep", Arg: "Close()", Output: "layer/stack.go:44", Note: "1 match"},
				chat.Tool{Kind: chat.Edit, Name: "Edit", Arg: "layer/stack.go", Diff: edit},
				chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go test ./...", Output: log.String(), Took: 41 * time.Second},
				chat.Text("That's done for package " + fmt.Sprintf("`pkg%03d`", i%400) + ", and **all tests pass**:\n\n- `Close` waits for the last layer\n- nothing else had to change\n"),
			}})
	}
	return out
}

const stackBefore = `func (s *Stack) Remove(l *Layer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l.leave()
	s.layers = slices.DeleteFunc(s.layers, func(o *Layer) bool { return o == l })
}

// Close takes all layers out.
func (s *Stack) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.layers = nil
	s.closed = true
}
`

const stackAfter = `func (s *Stack) Remove(l *Layer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l.leave()
	s.layers = slices.DeleteFunc(s.layers, func(o *Layer) bool { return o == l })
}

// Close takes all layers out. [Stack.Wait] returns once the last one has left.
func (s *Stack) Close() {
	s.mu.Lock()
	layers := slices.Clone(s.layers)
	s.closed = true
	s.mu.Unlock()
	for _, l := range layers {
		s.leaving.Go(l.leave)
	}
}
`

const stackTest = `func TestClose(t *testing.T) {
	t.Parallel()
	s := New(WithFrames(60))
	l := s.Push(Dialog)
	go s.Draw()
	s.Remove(l)
	s.Close()
	if n := s.Len(); n != 0 {
		t.Errorf("%d layers are left", n)
	}
}
`

var testFails = func() string {
	var b strings.Builder
	for i := range 50 {
		if i%17 == 9 {
			fmt.Fprintf(&b, "--- FAIL: TestClose (0.0%ds)\n    stack_test.go:%d: 1 layers are left\n", i%7, 20)
			continue
		}
		fmt.Fprintf(&b, "=== RUN   TestClose#%02d\n", i)
	}
	return b.String() + "FAIL\texample.com/layer\t4.92s"
}()
