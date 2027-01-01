// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/ghostty"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// paint returns what a program sends to draw all of a screen, in many colors, as one frame.
func paint(n, w, h int) []byte {
	var b strings.Builder
	b.WriteString("\x1b[?2026h\x1b[H")
	for y := range h {
		fmt.Fprintf(&b, "\x1b[%d;1H", y+1)
		for x := 0; x < w; x += 4 {
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm%04d", (x+n)%256, (y*4)%256, 128, (n+x*y)%10000)
		}
	}
	fmt.Fprintf(&b, "\x1b]2;%d\a\x1b[?2026l", n)
	return []byte(b.String())
}

// bench is a screen with a view on it, to measure.
type bench struct {
	ui   *bloom.Root
	v    *terminal.View
	fake *fake
	out  *io.PipeWriter
	root func(*terminal.View) bloom.Child
	msgs chan tea.Msg
}

func newBench(b *testing.B, w, h int, root func(*terminal.View) bloom.Child) *bench {
	b.Helper()
	p := &bench{fake: &fake{}, root: root, msgs: make(chan tea.Msg, 1000)}
	s := screens()["truecolor"]
	p.ui = bloom.New(bloom.WithTheme(s.theme))
	p.ui.Update(tea.ColorProfileMsg{Profile: s.profile})
	p.ui.Update(tea.WindowSizeMsg{Width: w, Height: h})
	p.v = terminal.New(ghostty.New, p.fake).FPS(1 << 20)
	if p.root == nil {
		p.root = func(v *terminal.View) bloom.Child { return v }
	}
	b.Cleanup(p.v.Close)
	p.run(p.v.Start())
	p.draw()
	for p.fake.count() == 0 {
		runtime.Gosched()
	}
	p.fake.mu.Lock()
	defer p.fake.mu.Unlock()
	p.out = p.fake.now.out
	return p
}

func (p *bench) draw() { p.ui.View(p.root(p.v)) }

func (p *bench) run(cmd tea.Cmd) {
	if cmd != nil {
		go func() { p.msgs <- cmd() }()
	}
}

// wait takes what comes until the program has set the title.
func (p *bench) wait(title string) {
	for p.v.State().Title != title {
		p.step()
	}
}

// step takes one message.
func (p *bench) step() {
	msg := <-p.msgs
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, cmd := range batch {
			p.run(cmd)
		}
		return
	}
	cmd, _ := p.v.Update(msg, p.ui.Frame())
	p.run(cmd)
}

func (p *bench) write(b *testing.B, data []byte) {
	b.Helper()
	if _, err := p.out.Write(data); err != nil {
		b.Fatal(err)
	}
}

// BenchmarkFrame measures a frame of a program that draws all of its screen each time, from
// what it writes to what's sent to the terminal.
func BenchmarkFrame(b *testing.B) {
	for _, size := range [][2]int{{80, 24}, {200, 60}} {
		b.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(b *testing.B) {
			p := newBench(b, size[0], size[1], nil)
			var frames [64][]byte
			for i := range frames {
				frames[i] = paint(i+1, size[0], size[1])
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(frames[0])))
			for i := 0; b.Loop(); i++ {
				f := i % len(frames)
				p.write(b, frames[f])
				p.wait(strconv.Itoa(f + 1))
				p.draw()
			}
		})
	}
}

// BenchmarkLine measures a frame of a program that only changes one line, such as a shell
// that's typed in.
func BenchmarkLine(b *testing.B) {
	p := newBench(b, 200, 60, nil)
	p.write(b, paint(0, 200, 60))
	p.wait("0")
	p.draw()
	b.ReportAllocs()
	for i := 1; b.Loop(); i++ {
		p.write(b, fmt.Appendf(nil, "\x1b[?2026h\x1b[30;10H%d\x1b]2;%d\a\x1b[?2026l", i, i))
		p.wait(strconv.Itoa(i))
		p.draw()
	}
}

// BenchmarkFlood measures a program that writes as much as it can, while it's shown.
func BenchmarkFlood(b *testing.B) {
	p := newBench(b, 200, 60, nil)
	p.v.FPS(120)
	line := strings.Repeat("the quick brown fox jumps over the lazy dog ", 3) + "\r\n"
	data := []byte(strings.Repeat(line, (1<<20)/len(line)))
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for i := 1; b.Loop(); i++ {
		p.write(b, data)
		p.write(b, fmt.Appendf(nil, "\x1b]2;%d\a", i))
		for p.v.State().Title != strconv.Itoa(i) {
			p.wait(strconv.Itoa(i))
			p.draw()
		}
	}
}

// BenchmarkMove measures a frame in which a window with a terminal is moved over another one.
func BenchmarkMove(b *testing.B) {
	window := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
	x := 0
	desk := bloom.Text("")
	p := newBench(b, 200, 60, func(v *terminal.View) bloom.Child {
		return bloom.Overlay(desk, bloom.Layer(bloom.Box(window, v)).Anchor(bloom.Start, bloom.Start).Offset(x, 4).Size(120, 40))
	})
	p.write(b, paint(0, 118, 38))
	p.wait("0")
	p.draw()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		x = i % 80
		p.draw()
	}
}

// BenchmarkIdle measures a frame in which only something else changed.
func BenchmarkIdle(b *testing.B) {
	n := 0
	p := newBench(b, 200, 60, func(v *terminal.View) bloom.Child {
		return bloom.Column(bloom.Fill(v), bloom.Text(strconv.Itoa(n)))
	})
	p.write(b, paint(0, 200, 59))
	p.wait("0")
	p.draw()
	b.ReportAllocs()
	for b.Loop() {
		n++
		p.draw()
	}
}

// BenchmarkProcess measures a process that writes as much as it can to its terminal, while it's
// shown.
func BenchmarkProcess(b *testing.B) {
	const size = 32 << 20
	write := fmt.Sprintf("yes the quick brown fox jumps over the lazy dog | head -c %d", size)
	b.SetBytes(size)
	frames := 0
	for b.Loop() {
		p := &bench{ui: bloom.New(), msgs: make(chan tea.Msg, 100)}
		p.ui.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
		p.v = terminal.New(ghostty.New, terminal.Exec("sh", "-c", write)).FPS(120)
		p.root = func(v *terminal.View) bloom.Child { return v }
		p.run(p.v.Start())
		p.draw()
		for ended := false; !ended; _, ended = p.v.Exit() {
			p.step()
			p.draw()
			frames++
		}
		p.v.Close()
	}
	b.ReportMetric(float64(frames)/b.Elapsed().Seconds(), "fps")
}
