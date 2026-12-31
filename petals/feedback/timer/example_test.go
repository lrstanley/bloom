// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer_test

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback/timer"
	"github.com/charmbracelet/x/ansi"
)

// trim removes the styles from s, and the spaces at the end of each line.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// A break of five minutes, before it starts.
func ExampleNew() {
	t := timer.New(5 * time.Minute).Title("Break")

	fmt.Println(trim(bloom.Render(30, 1, t)))
	fmt.Println(t.State(), t.Left())
	// Output:
	// ○ Break 05:00 ████████████████
	// ready 5m0s
}

// A stopwatch in large digits, in a box with its controls.
func ExampleNewStopwatch() {
	t := timer.NewStopwatch().Title("Run").Look(timer.Digits).Boxed(true).Controls(true)

	fmt.Println(trim(bloom.Render(36, 5, t)))
	// Output:
	// ╭─ Run ────────────────── ○ ready ─╮
	// │ ┌─┐ ┌─┐   ┌─┐ ┌─┐   ┌─┐          │
	// │ │ │ │ │ · │ │ │ │   │ │          │
	// │ └─┘ └─┘ · └─┘ └─┘ . └─┘          │
	// ╰────────────────────────── start ─╯
}

// How long a token has left of the 15 minutes that it's good for.
func ExampleNewExpiry() {
	issued := time.Now().Add(-5 * time.Minute)
	t := timer.NewExpiry(issued.Add(15 * time.Minute)).Lifetime(15 * time.Minute)

	fmt.Println(trim(bloom.Render(26, 1, t)))
	// Output:
	// 10m 00s ███████████▉░░░░░░
}

// Whole minutes, for a long countdown.
func ExampleFormat() {
	t := timer.New(90 * time.Minute).Format(timer.Format{
		Every: time.Minute,
		Text:  func(d time.Duration) string { return fmt.Sprintf("%d min", d/time.Minute) },
	})

	fmt.Println(t.Text())
	// Output: 90 min
}
