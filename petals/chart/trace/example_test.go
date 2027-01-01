// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace_test

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/trace"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const ms = time.Millisecond

var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

// cart is a request that looks up each item by itself.
func cart() []trace.Span {
	spans := []trace.Span{
		{Key: "get", Lane: "api", Name: "GET /cart", Duration: 200 * ms},
		{Key: "cart", Parent: "get", Lane: "db", Name: "SELECT cart", Start: 10 * ms, Duration: 50 * ms},
		{Key: "render", Parent: "get", Lane: "api", Name: "render", Start: 160 * ms, Duration: 35 * ms},
	}
	for i := range 40 {
		spans = append(spans, trace.Span{
			Parent: "get", Lane: "db", Name: "SELECT item", Start: 70*ms + time.Duration(i)*2*ms, Duration: 2 * ms,
		})
	}
	return spans
}

func Example() {
	m := trace.New(cart()...)
	fmt.Println(trim(bloom.New(noColor).Render(72, 7, m)))
	// Output:
	// ┊0s             ┊50ms            ┊100ms          ┊150ms
	// ▾ api █GET /cart░░░░░░░░░░███░░░░░░░░░░░░░░░░░░░░░░░░░░░███░░░░░░░200ms█
	//       ┊               ┊                ┊               ┊  ▊█render████▍
	//   db  ┊  ▎█SELECT cart███▊   ▓SELECT item ×40██████████▒
	// 200ms ██████████████████████████████████████████████████████████████████
	// api GET /cart                                  200ms at 0s · 35ms itself
}

func ExampleModel_Look() {
	m := trace.New(cart()...).Look(trace.Flame).Overview(false).Readout(false)
	fmt.Println(trim(bloom.New(noColor).Render(72, 7, m)))
	// Output:
	// ┊0s               ┊50ms             ┊100ms            ┊150ms
	// ░GET /cart░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░███████200ms█
	// █SELECT item ×40███████80ms█▉█SELECT cart█████▉█render█████▍
}

// Steps of a build each have a row.
func ExampleModel_Look_waterfall() {
	m := trace.New(
		trace.Span{Key: "ci", Name: "build", Duration: 90 * time.Second},
		trace.Span{Parent: "ci", Name: "restore cache", Duration: 8 * time.Second},
		trace.Span{Parent: "ci", Name: "compile", Start: 8 * time.Second, Duration: 30 * time.Second},
		trace.Span{Parent: "ci", Name: "test", Start: 38 * time.Second, Duration: 52 * time.Second, Tone: style.Danger},
	).Look(trace.Waterfall).Overview(false)
	fmt.Println(trim(bloom.New(noColor).Render(72, 7, m)))
	// Output:
	// ┊0s               ┊30s              ┊1m
	// ▾ build           ░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░1m30s░
	//     restore cache █8s█▊             ┊                 ┊
	//     compile       ┊   ▊█████████████30s█▊             ┊
	//     ✗ test        ┊                 ┊   ▊███████████████████████████52s█
	// build                                            1m30s at 0s · 0s itself
}

func ExampleModel_OnMove() {
	m := trace.New(cart()...).OnMove(func(e trace.MoveMsg) tea.Cmd {
		fmt.Printf("%s ran %d times, and took %v\n", e.Name, e.Count, e.Total)
		return nil
	})
	m.Focus()
	m.HandleKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	// Output:
	// SELECT item ran 40 times, and took 80ms
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
