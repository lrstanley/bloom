// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline_test

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/timeline"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without styles, and trims the spaces at the end of each line.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// now is when the examples take place.
var now = time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return now.Add(-d) }

func events() []timeline.Event {
	return []timeline.Event{
		{Time: ago(2 * time.Minute), Actor: "ana", Action: "merged", Target: "#412", Note: "retry on 5xx", Tone: style.Primary},
		{
			Time: ago(5 * time.Minute), Actor: "ci", Action: "failed on", Target: "main", Tone: style.Danger,
			Body: "TestRefund timed out after 30s\nretry 2 of 3 · runner-eu-4",
		},
		{Time: ago(26 * time.Hour), Actor: "ana", Action: "assigned", Target: "#409", Note: "to marek"},
	}
}

// Events go under the day they happened on. The first line of an event's body
// shows, with an arrow if there's more of it.
func Example() {
	feed := timeline.New(events()...).
		Zone(time.UTC).Clock(func() time.Time { return now }).
		More("load 20 more")
	fmt.Println(show(feed, 60, 8))
	// Output:
	//   Today      ╷
	// ▎ 2m ago     ◆  ana merged #412 retry on 5xx
	//   5m ago     ●  ci failed on main
	//              │  ▸ TestRefund timed out after 30s
	//   Yesterday  │
	//   1d ago     ○  ana assigned #409 to marek
	//              ↓  load 20 more
}

// In a wide window, the events can go on both sides of the rail. Space expands
// one to all of its details.
func ExampleModel_Look() {
	feed := timeline.New(events()...).
		Zone(time.UTC).Clock(func() time.Time { return now }).
		Look(timeline.Alternating)
	feed.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	feed.HandleKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, nil)
	fmt.Println(show(feed, 80, 8))
	// Output:
	//                                Today  ╷
	//                                2m ago  ◆  ana merged #412 retry on 5xx
	// ▎                   ci failed on main  ●  5m ago
	// ▎    TestRefund timed out after 30s ▾  │
	// ▎        retry 2 of 3 · runner-eu-4    │
	//                             Yesterday  │
	//                                1d ago  ○  ana assigned #409 to marek
}

// The row at the end asks the program for more events. Append adds them, and More
// with no text removes the row once there are none left.
func ExampleModel_OnMore() {
	feed := timeline.New(events()...).
		Zone(time.UTC).Clock(func() time.Time { return now }).
		More("load older").
		OnMore(func() tea.Cmd {
			fmt.Println("loading")
			return nil // a command that reads the next page
		})
	feed.LoadMore()
	fmt.Println(feed.Loading())

	feed.Append(timeline.Event{Time: ago(23 * 24 * time.Hour), Actor: "marek", Action: "opened", Target: "#405"}).More("")
	fmt.Println(feed.Loading())
	fmt.Println(show(feed, 60, 10))
	// Output:
	// loading
	// true
	// false
	//   Today      ╷
	// ▎ 2m ago     ◆  ana merged #412 retry on 5xx
	//   5m ago     ●  ci failed on main
	//              │  ▸ TestRefund timed out after 30s
	//   Yesterday  │
	//   1d ago     ○  ana assigned #409 to marek
	//   22 Jun     │
	//   3w ago     ○  marek opened #405
}

func ExampleAgo() {
	for _, d := range []time.Duration{20 * time.Second, 5 * time.Minute, 30 * time.Hour, 20 * 24 * time.Hour} {
		fmt.Println(timeline.Ago(now.Add(-d), now))
	}
	fmt.Println(timeline.Ago(now.Add(time.Hour), now))
	// Output:
	// now
	// 5m ago
	// 1d ago
	// 2w ago
	// in 1h
}
