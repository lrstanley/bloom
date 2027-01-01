// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt_test

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/gantt"
	"bloomfx.dev/petals/control/datetime"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

func mar(d int) datetime.Date { return datetime.NewDate(2026, time.March, d) }

func apr(d int) datetime.Date { return datetime.NewDate(2026, time.April, d) }

func today() time.Time { return time.Date(2026, time.March, 29, 9, 0, 0, 0, time.Local) }

func Example() {
	m := gantt.New(
		gantt.Task{Key: "auth", Text: "Auth rewrite", Start: mar(3), End: mar(23), Progress: 1},
		gantt.Task{
			Key: "billing", Text: "Billing API", Start: mar(27), End: apr(16), Progress: 0.2,
			After: []string{"auth"},
		},
		gantt.Task{Text: "Beta launch", Start: apr(28), Milestone: true, After: []string{"billing"}},
	).Title("Platform v2").Clock(today)
	fmt.Println(trim(bloom.New(noColor).Render(84, 7, m)))
	// Output:
	//   Platform v2         March 2026                    April
	//   day week month      2      9      16     23     30     6      13     20     27
	//   ───────────────────┬───────────────────────────▾─────────────────────────────────
	// › Auth rewrite  100% │ █████████████████████╮    ┆
	//   Billing API    20% │                      ╰─▸████░░░░░░░░░░░░░░░░░╮
	//   Beta launch        │                           ┆                  ╰─────────▸◆
	//                       ┆ today Mar 29   Auth rewrite  Mar 3 → Mar 23 · 21d · 100%
}

// Tasks with a baseline also show when they were first planned.
func Example_baseline() {
	m := gantt.New(
		gantt.Task{
			Text: "Billing API", Start: mar(10), End: mar(24), Progress: 0.4,
			Baseline: datetime.NewRange(mar(3), mar(17)),
		},
		gantt.Task{Text: "Beta launch", Start: apr(3), Milestone: true, Baseline: datetime.NewRange(mar(28), mar(28))},
	).Clock(today)
	fmt.Println(trim(bloom.New(noColor).Render(70, 6, m)))
	// Output:
	//                      March 2026                    April
	//   day week month     2      9      16     23     30     6      13
	//   ──────────────────┬───────────────────────────▾────────────────────
	// › Billing API   40% │ ▁▁▁▁▁▁▁██████░░░░░░░░░    ┆
	//   Beta launch       │                          ◇┆    ◆
	//   ┆ today Mar 29   Billing API  Mar 10 → Mar 24 · 15d · 7d late · 40%
}

func ExampleModel_Look() {
	m := gantt.New(
		gantt.Task{Key: "auth", Text: "Auth rewrite", Group: "Platform", Start: mar(3), End: mar(23), Progress: 0.7},
		gantt.Task{Key: "billing", Text: "Billing API", Group: "Platform", Start: mar(27), End: apr(16), After: []string{"auth"}},
		gantt.Task{Text: "Rate limiter", Group: "Platform", Start: apr(3), End: apr(18)},
		gantt.Task{Text: "Schema migration", Group: "Data", Start: mar(9), End: apr(4), Progress: 0.5},
		gantt.Task{Text: "Beta launch", Group: "Launch", Start: apr(22), Milestone: true, After: []string{"billing"}},
	).Look(gantt.Compact).Readout(false).Clock(today)
	fmt.Println(trim(bloom.New(noColor).Render(88, 7, m)))
	// Output:
	//                   March 2026                    April                         May
	//   day week month  2      9      16     23     30     6      13     20     27     4
	//   ───────────────┬───────────────────────────▾─────────────────────────────────────────
	// › Platform       │ █Auth rewrite██░░░░░░──▸░Billing API░░░░░░░░░╮
	//                  │                           ┆    ░Rate limiter░░░
	//   Data       50% │       █Schema migration░░░░░░░░░░            │
	//   Launch         │                           ┆                  ╰───▸◆ Beta launch
}

func ExampleModel_Movable() {
	m := gantt.New(gantt.Task{Text: "Load test", Start: mar(3), End: mar(5)}).Movable(true).
		OnReschedule(func(e gantt.RescheduleMsg) tea.Cmd {
			fmt.Println(e.Text, "ends", e.End, "instead of", e.Was.To)
			return nil
		})
	m.Focus()
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt}, nil)
	// Output:
	// Load test ends 2026-03-06 instead of 2026-03-05
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
