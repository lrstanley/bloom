// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"github.com/charmbracelet/x/ansi"
)

// TestEdges checks that the lines at an edge fade while there are more beyond it, and that
// none do once there aren't, or if the user wants no effects.
func TestEdges(t *testing.T) {
	t.Parallel()
	draw := func(level anim.MotionLevel, edges bool, to func(m *Model)) []string {
		o := plainOptions()
		o.Edges = edges
		m := New().SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{Text(lines("line", 60))}})
		ui := bloom.New(bloom.WithTheme(style.New(truecolor(), style.WithMotion(level))))
		ui.Render(40, 20, m)
		to(m)
		return strings.Split(ui.Render(40, 20, m), "\n")
	}
	colors := func(line string) string { // what's left of it without its text
		return strings.ReplaceAll(line, strings.TrimSpace(ansi.Strip(line)), "")
	}
	middle := func(m *Model) { m.Scroll(-20) }
	for name, tt := range map[string]struct {
		level       anim.MotionLevel
		edges       bool
		to          func(m *Model)
		above, last bool
	}{
		"middle":  {anim.Full, true, middle, true, true},
		"reduced": {anim.Reduced, true, middle, true, true},
		"end":     {anim.Full, true, (*Model).ScrollToEnd, true, false},
		"off":     {anim.Off, true, middle, false, false},
		"option":  {anim.Full, false, middle, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			faded, plain := draw(tt.level, tt.edges, tt.to), draw(tt.level, false, tt.to)
			if ansi.Strip(strings.Join(faded, "\n")) != ansi.Strip(strings.Join(plain, "\n")) {
				t.Fatal("the text isn't the same")
			}
			if got := colors(faded[0]) != colors(plain[0]); got != tt.above {
				t.Errorf("the first line fades: %v", got)
			}
			if got := colors(faded[19]) != colors(plain[19]); got != tt.last {
				t.Errorf("the last line fades: %v", got)
			}
			if faded[10] != plain[10] {
				t.Errorf("the line in the middle does:\n%q\n%q", faded[10], plain[10])
			}
		})
	}
}

// TestEnter checks that a new message comes in, in as far as the user wants things to move.
func TestEnter(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		level         anim.MotionLevel
		effects       Effects
		fades, slides bool
	}{
		"lively":  {anim.Full, Lively, true, true},
		"calm":    {anim.Full, Calm, true, false},
		"still":   {anim.Full, Still, false, false},
		"reduced": {anim.Reduced, Lively, true, false},
		"off":     {anim.Off, Lively, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			now := noon
			o := plainOptions()
			o.Effects = tt.effects
			m := New().SetOptions(o)
			m.now = func() time.Time { return now }
			ui := bloom.New(bloom.WithTheme(style.New(truecolor(), style.WithMotion(tt.level))))
			draw := func() string { return ui.Render(40, 6, m) }
			m.Add(Message{Role: Assistant, Parts: []Part{Text("before")}})
			first := draw()
			now = now.Add(time.Hour)
			if draw() != first {
				t.Error("a message that was there from the start came in")
			}
			m.Add(Message{Role: User, Parts: []Part{Text("hello")}})
			now = now.Add(m.laid.st.Enter.Duration / 4)
			mid := draw()
			if ticks := m.Tick() != nil; ticks != tt.fades {
				t.Errorf("it's drawn again: %v", ticks)
			}
			now = now.Add(time.Hour)
			end := draw()
			if got := mid != end; got != tt.fades {
				t.Errorf("it fades in: %v", got)
			}
			if got := ansi.Strip(mid) != ansi.Strip(end); got != tt.slides {
				t.Errorf("it slides in: %v\n%s", got, ansi.Strip(mid))
			}
			if m.Tick() != nil {
				t.Error("it's still drawn again once it's there")
			}
		})
	}
}
