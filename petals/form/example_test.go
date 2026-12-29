// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form_test

import (
	"errors"
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/input"
	"github.com/charmbracelet/x/ansi"
)

// show returns s without its styles, and without the spaces at the ends of its
// lines.
func show(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// A form that fills in a struct. The fields start with what's in it.
func Example() {
	svc := struct {
		Name   string
		Port   int
		Public bool
	}{Name: "api", Port: 8080}

	f := form.New(
		form.Field("Name", input.NewText()).Bind(&svc.Name).Required(),
		form.Field("Port", input.NewNumber().Min(1).Max(65535)).Bind(&svc.Port).Help("Above 1023, unless it runs as root."),
		form.Field("Public", control.NewSwitch("")).Bind(&svc.Public),
	).Title("New service").SubmitLabel("Create")

	fmt.Println(show(bloom.Render(56, 12, f)))
	// Output:
	// New service
	//
	//   Name*   api
	//
	//   Port    −  8080   +
	//          Above 1023, unless it runs as root.
	//
	// Public   ○───
	//
	//                              Cancel esc   Create ctrl+s
}

// Each section of a wizard is a page.
func ExampleForm_Wizard() {
	var name, domain string
	f := form.New(
		form.Section("Basics", form.Field("Name", input.NewText()).Bind(&name).Required()),
		form.Section("Network", form.Field("Domain", input.NewText()).Bind(&domain)),
	).Title("New service").Wizard(true)

	fmt.Println(show(bloom.Render(56, 10, f)))
	// Output:
	// New service                                  step 1 of 2
	//
	// ◉ Basics ──── ○ Network
	//
	//   Name*
	//
	//                                Cancel esc   Next pgdown
}

// A field can be checked against another one.
func ExampleRow_Validate() {
	password, again := "hunter2", "hunter3"
	repeat := form.Field("Again", input.NewSecret()).Bind(&again).Validate(func() error {
		if again != password {
			return errors.New("the passwords differ")
		}
		return nil
	})
	form.New(form.Field("Password", input.NewSecret()).Bind(&password), repeat)

	fmt.Println(repeat.Err())
	// Output:
	// the passwords differ
}

// An error can be put at the field that caused it, for example one that a server
// returned.
func ExampleAt() {
	name := "api"
	f := form.New(form.Field("Name", input.NewText()).Bind(&name)).CancelLabel("")
	f.SetErr(form.At(&name, errors.New("already taken")))

	fmt.Println(show(bloom.Render(40, 6, f)))
	// Output:
	// Name ▌ api                            ✗
	//      ▌already taken
	//
	//                           Submit ctrl+s
}
