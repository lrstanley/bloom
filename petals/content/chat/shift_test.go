// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// arrows has the lines that differ only in whether they're unfolded be the same.
var arrows = strings.NewReplacer("▾", "▸", "copied", "", "copy", "", " …", "  ", "┃", "")

func settled(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = strings.TrimRight(arrows.Replace(r), " ")
	}
	return out
}

// TestShift clicks on everything that unfolds, at every place the conversation can be
// scrolled to, and checks that neither that line nor any above it moves or says something
// else, at any time until it's unfolded or folded.
func TestShift(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, tools := range []Detail{Brief, Preview} {
			for _, w := range []int{50, 90} {
				t.Run(fmt.Sprintf("%v-%v-%d", look, tools, w), func(t *testing.T) {
					t.Parallel()
					a := newApp(t, w, 14)
					a.ui.SetTheme(style.New(truecolor()))
					o := plainOptions()
					o.Tools, o.Diffs, o.Effects = tools, tools, Calm
					a.m.Look(look).SetOptions(o).SetMessages(session()...)
					a.rows()
					clicks := 0
					for y := 0; ; {
						if y = a.next(y); y < 0 {
							if !a.m.Scroll(-3) {
								break
							}
							y = 0
							continue
						}
						for range 2 {
							a.still(y)
							if t.Failed() {
								return
							}
							clicks++
						}
						y++
					}
					if clicks < 20 {
						t.Errorf("only %d clicks", clicks)
					}
				})
			}
		}
	}
}

// next returns the next row from y on that can be unfolded or folded, or -1.
func (a *app) next(y int) int {
	for rows := a.rows(); y < len(rows); y++ {
		if strings.ContainsAny(rows[y], "▸▾") {
			return y
		}
	}
	return -1
}

// still clicks on row y, and checks that what's there and above stays.
func (a *app) still(y int) {
	a.t.Helper()
	x := len([]rune(a.rows()[y][:strings.IndexAny(a.rows()[y], "▸▾")])) + 5
	a.send(tea.MouseMotionMsg{X: x, Y: y}) // which can show a button
	was := settled(a.rows())
	a.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	a.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	took := a.m.laid.st.Open.Duration
	for i := range 9 {
		now := settled(a.rows())
		for r := range y + 1 {
			if now[r] != was[r] {
				a.t.Errorf("%d/8 of the way, after a click on row %d, row %d went from\n%q to\n%q. Before:\n%s\nafter:\n%s",
					i, y, r, was[r], now[r], strings.Join(was, "\n"), strings.Join(now, "\n"))
				return
			}
		}
		a.now = a.now.Add(took / 8)
	}
	a.now = a.now.Add(time.Second)
}

// TestShiftWritten checks that what's there doesn't go back down while a message is written,
// such as once a thought is over and only its line is left.
func TestShiftWritten(t *testing.T) {
	t.Parallel()
	a := newApp(t, 60, 14)
	a.ui.SetTheme(style.New(truecolor()))
	o := plainOptions()
	o.Effects = Calm
	a.m.SetOptions(o).SetMessages(session()...)
	a.rows()
	frame := func() {
		a.m.ticked()
		a.now = a.now.Add(40 * time.Millisecond)
	}
	e := a.m.Start(Message{Role: Assistant})
	e.Write("This comes first.")
	for range 20 {
		frame()
	}
	top := a.at("This comes first.").Y
	check := func(when string) {
		t.Helper()
		for range 20 {
			y := a.at("This comes first.").Y
			if y > top {
				t.Fatalf("it went down from row %d to %d %s:\n%s", top, y, when, a.draw())
			}
			top = y
			frame()
		}
	}
	e.Think(lines("thought", 6))
	check("while it thinks")
	c := e.Call(Tool{Kind: Run, Name: "Bash", Arg: "ls", Status: Running})
	check("once it's done with that")
	c.Write("a\nb\n")
	c.Done("")
	check("once the call is over")
	e.Done()
	check("once the message is")
	if !a.m.AtEnd() {
		t.Error("it's not at the end")
	}
}
