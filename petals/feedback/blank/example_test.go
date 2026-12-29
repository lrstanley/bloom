// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/feedback/blank"
	"github.com/charmbracelet/x/ansi"
)

// draw prints c as plain text.
func draw(w, h int, c bloom.Child) {
	for line := range strings.SplitSeq(ansi.Strip(bloom.Render(w, h, c)), "\n") {
		fmt.Println(strings.TrimRight(line, " ")) //nolint:forbidigo // the output is what's tested
	}
}

func Example() {
	draw(40, 10, blank.New(blank.Empty, "No pipelines yet").
		Text("Pipelines run your builds and deploys on every push.").
		Action("New pipeline", key.New("app.new", "new", "n"), nil))
	// Output:
	//                 ┌╌╌╌╌╌┐
	//                 ╎  +  ╎
	//                 └╌╌╌╌╌┘
	//
	//             No pipelines yet
	// Pipelines run your builds and deploys on
	//               every push.
	//
	//              New pipeline n
}

func ExampleSlate_Details() {
	s := blank.New(blank.Failed, "Couldn't load runs").
		Action("Retry", key.New("app.retry", "retry", "r"), nil).
		Details("GET /runs: context deadline exceeded")
	draw(44, 12, s.SetOpen(true)) // as d and a click on the button do
	// Output:
	//                    ┏━━━┓
	//                    ┃ ! ┃
	//                    ┗━━━┛
	//
	//              Couldn't load runs
	//
	//            Retry r   ▾ Details d
	//
	//   ╭──────────────────────────────────────╮
	//   │ GET /runs: context deadline exceeded │
	//   ╰──────────────────────────────────────╯
}

// A small pane has room for one row.
func ExampleSlate_Look() {
	draw(44, 2, bloom.Column(
		blank.New(blank.Empty, "No runs yet").Look(blank.Compact).
			Action("new", key.New("app.new", "new", "n"), nil),
		blank.New(blank.Failed, "Couldn't load").Look(blank.Compact).
			Action("retry", key.New("app.retry", "retry", "r"), nil),
	))
	// Output:
	// ∅ No runs yet · new n
	// ✗ Couldn't load · retry r
}
