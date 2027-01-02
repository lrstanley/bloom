// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"

	"bloomfx.dev/petals/ask"
)

// Without a terminal, such as in these examples, every question is answered with its
// default, and what's drawn is plain lines.
func Example() {
	ctx := context.Background()
	q := ask.New().Output(os.Stdout)

	name, err := q.Text("Project").Default("tui-web").Ask(ctx)
	if err != nil {
		fmt.Println(err)
		return
	}
	ok, err := q.Confirm("Deploy it?").Default(true).Ask(ctx)
	if err != nil || !ok {
		return
	}
	q.Line("Production", "https://"+name+".dev")
	// Output:
	//   Project         tui-web
	//   Deploy it?      Yes
	//
	//   Production      https://tui-web.dev
}

// An answer is checked before it's taken.
func ExampleQuestion_Validate() {
	valid := regexp.MustCompile(`^[a-z-]+$`)
	_, err := ask.New().Output(os.Stdout).Text("Project").Default("Tui Web").Validate(func(s string) error {
		if !valid.MatchString(s) {
			return errors.New("only lowercase letters and dashes")
		}
		return nil
	}).Ask(context.Background())
	fmt.Println(err)
	// Output:
	// ask "Project": the default isn't valid: only lowercase letters and dashes
}

// The options can be of any type that can be compared.
func ExampleSession_Select() {
	type region struct{ code, name string }
	fra, iad := region{"fra", "Frankfurt"}, region{"iad", "Virginia"}

	got, _ := ask.New().Output(os.Stdout).Select("Region",
		ask.Option[region]{Value: fra, Label: fra.name, Detail: "Germany"},
		ask.Option[region]{Value: iad, Label: iad.name, Detail: "United States"},
	).Default(iad).Ask(context.Background())
	fmt.Println(got.code)
	// Output:
	//   Region          Virginia
	// iad
}

// With a guide, a line joins everything from the title to the end.
func ExampleSession_Look() {
	ctx := context.Background()
	q := ask.New().Output(os.Stdout).Look(ask.Guide)
	q.Title("New project")
	_, _ = q.Text("Name").Default("tui-web").Ask(ctx)
	_, _ = q.MultiSelect("Tools", ask.Options("lint", "test", "docs")...).Default([]string{"lint", "test"}).Ask(ctx)
	q.End("Ready")
	// Output:
	// ┌ New project
	// │
	// ◇ Name  tui-web
	// │
	// ◇ Tools  lint, test
	// │
	// └ Ready
}

// The first step that fails ends the others.
func ExampleSession_Steps() {
	err := ask.New().Steps(context.Background(),
		ask.Step{Label: "Build", Run: func(_ context.Context, w *ask.Work) error {
			w.Print("compiling")
			return nil
		}},
		ask.Step{Label: "Test", Run: func(context.Context, *ask.Work) error {
			return errors.New("2 tests failed")
		}},
		ask.Step{Label: "Push", Run: func(context.Context, *ask.Work) error { return nil }},
	)
	fmt.Println(err)
	// Output:
	// 2 tests failed
}
