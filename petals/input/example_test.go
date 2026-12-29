// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and trims the spaces at the ends of its
// lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// typeText types s into in one key at a time, as a program that routes keys
// itself does.
func typeText(in *input.Text, s string) {
	for _, r := range s {
		in.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
}

// A field for a port takes at most five digits and counts them. Its value is
// checked when it's submitted.
func Example() {
	port := input.NewText().Label("Port").Restrict(unicode.IsDigit).Limit(5).Counter(true).
		Validate(func(v string) error {
			if n, _ := strconv.Atoi(v); n < 1 || n > 65535 {
				return errors.New("must be between 1 and 65535")
			}
			return nil
		})

	typeText(port, "80a80-0")
	fmt.Println(port.Value(), port.Err())
	port.Check() // as a form does when it's submitted
	fmt.Println(show(port, 40, 2))
	// Output:
	// 80800 must be between 1 and 65535
	// Port  80800                       5/5 ✗
	//      must be between 1 and 65535
}

// Ghost text completes what's typed, and tab accepts it.
func ExampleComplete() {
	cmd := input.NewText().Prefix("$").Suggest(input.Complete("git status", "git switch main"))
	typeText(cmd, "git sw")
	fmt.Println(show(cmd, 40, 1))
	cmd.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, nil)
	fmt.Println(cmd.Value())
	// Output:
	//  $ git switch main                [tab]
	// git switch main
}

// Each look frames the field differently. A boxed field has its label on its
// border.
func ExampleStylesFor() {
	sc := style.Default().Scope
	for _, look := range []input.Look{input.Inset, input.Boxed, input.Underline, input.Inline} {
		in := input.NewText().Styles(input.StylesFor(sc, look)).Label("Branch").
			Clearable(true).SetValue("feat/petals")
		in.Blur()
		fmt.Println(show(in, 32, 3))
	}
	// Output:
	// Branch  feat/petals           ×
	// ╭─ Branch ─────────────────────╮
	// │ feat/petals                × │
	// ╰──────────────────────────────╯
	// Branch feat/petals             ×
	//        ─────────────────────────
	// Branch feat/petals             ×
}

// typeArea types s into a one key at a time, with enter for a newline.
func typeArea(a *input.Area, s string) {
	for _, r := range s {
		msg := tea.KeyPressMsg{Code: r, Text: string(r)}
		if r == '\n' {
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		}
		a.HandleKey(msg, nil)
	}
}

// A commit message has a box with its label and counter on the border. It
// grows from 2 rows to 4 as it's typed, and its lines wrap at words.
func ExampleArea() {
	msg := input.NewArea().Styles(input.StylesFor(style.Default().Scope, input.Boxed)).
		Label("Commit message").Rows(2, 4).Limit(500).Counter(true)
	msg.Blur()
	fmt.Println(show(msg, 40, 6))

	msg.Focus()
	typeArea(msg, "fix(router): keep the trailing slash\n\nCompare cleaned paths.")
	fmt.Println(show(msg, 40, 6))
	// Output:
	// ╭─ Commit message ───────────── 0/500 ─╮
	// │                                      │
	// │                                      │
	// ╰──────────────────────────────────────╯
	// ╭─ Commit message ──────────── 60/500 ─╮
	// │ fix(router): keep the trailing       │
	// │ slash                                │
	// │                                      │
	// │ Compare cleaned paths.               │
	// ╰──────────────────────────────────────╯
}

// Line numbers and a prompt go before each row. Only a line's first row has
// a number.
func ExampleArea_LineNumbers() {
	quote := input.NewArea().Rows(1, 4).LineNumbers(true).Prompt("> ").
		SetValue("Keyboard first,\nmouse equal: anything that looks clickable is.")
	quote.Blur()
	fmt.Println(show(quote, 36, 4))
	// Output:
	//  1 > Keyboard first,
	//  2 > mouse equal: anything that
	//    > looks clickable is.
}

// A code goes in a cell for each digit. Pasting fills them all at once, which
// submits the code. One that's wrong is turned away.
func ExamplePIN() {
	var code *input.PIN
	code = input.NewPIN(6).Look(input.Boxed).Group(3).
		OnSubmit(func(msg input.SubmitMsg) tea.Cmd {
			fmt.Println("submitted", msg.Value)
			return code.Reject(errors.New("wrong code"))
		})

	code.HandleKey(tea.KeyPressMsg{Code: '4', Text: "4"})
	fmt.Println(show(code, 40, 3))
	code.Update(tea.PasteMsg{Content: "482-917"})
	fmt.Println(show(code, 40, 4))
	// Output:
	// ╭─╮ ╭─╮ ╭─╮   ╭─╮ ╭─╮ ╭─╮
	// │4│ │ │ │ │ – │ │ │ │ │ │
	// ╰─╯ ╰─╯ ╰─╯   ╰─╯ ╰─╯ ╰─╯
	// submitted 482917
	// ╭─╮ ╭─╮ ╭─╮   ╭─╮ ╭─╮ ╭─╮
	// │4│ │8│ │2│ – │9│ │1│ │7│ ✗
	// ╰─╯ ╰─╯ ╰─╯   ╰─╯ ╰─╯ ╰─╯
	// wrong code
}

// A password shows a dot for each character while it's typed, and then a mask
// that's the same for every value. It shows for a few seconds once it's
// revealed. The meter rates a new one.
func ExampleSecret() {
	pass := input.NewSecret().Look(input.Boxed).Label("Password").Strength(input.EstimateStrength)
	for _, r := range "Tr0ub4dor&3xk" {
		pass.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	fmt.Println(show(pass, 40, 4))
	pass.HandleKey(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}, nil)
	fmt.Println(show(pass, 40, 4))
	pass.Blur()
	fmt.Println(show(pass, 40, 4))
	// Output:
	// ╭─ Password ───────────────────────────╮
	// │ ●●●●●●●●●●●●●                 ○ show │
	// ╰──────────────────────────────────────╯
	// ▰▰▰▰▱ strong
	// ╭─ Password ───────────────────────────╮
	// │ Tr0ub4dor&3xk           ◔ 5s  ◉ hide │
	// ╰──────────────────────────────────────╯
	// ▰▰▰▰▱ strong
	// ╭─ Password ───────────────────────────╮
	// │ ●●●●●●●●●●●●                  ○ show │
	// ╰──────────────────────────────────────╯
	// ▰▰▰▰▱ strong
}

// A number steps with keys and buttons, and stays within its bounds. What's
// typed can be past them until the edit ends.
func ExampleNumber() {
	timeout := input.NewNumber().Min(0).Max(5000).Step(50).Thousands(",").Suffix("ms").
		OnChange(func(msg input.NumberChangeMsg) tea.Cmd {
			fmt.Println("changed to", msg.Value)
			return nil
		}).
		SetValue(1250)
	fmt.Println(show(timeout, 40, 1))

	timeout.HandleKey(tea.KeyPressMsg{Code: tea.KeyUp}, nil)
	timeout.HandleKey(tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}, nil)
	for _, r := range "9000" {
		timeout.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	fmt.Println(show(timeout, 40, 1))
	timeout.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	fmt.Println(show(timeout, 40, 1))
	// Output:
	//  −  1,250 ms  +
	// changed to 1300
	// changed to 1800
	// changed to 9
	// changed to 90
	// changed to 900
	// changed to 5000
	//  −  9000 ms   +
	//  −  5,000 ms  +
}

// The buttons go on both sides of the number, on the field's border, or
// nowhere.
func ExampleNumber_Stepper() {
	for _, s := range []input.Stepper{input.Sides, input.Stacked, input.Arrows, input.Bare} {
		n := input.NewNumber().Look(input.Boxed).Stepper(s).Label("Scale").Min(0).Max(4).Step(0.05).SetValue(0.75)
		n.Blur()
		fmt.Println(show(n, 40, 3))
	}
	// Output:
	// ╭─ Scale ────╮
	// │ −  0.75  + │
	// ╰────────────╯
	// ╭─ Scale ─ ▲ ╮
	// │ 0.75       │
	// ╰───────── ▼ ╯
	// ╭─ Scale ──╮
	// │ ‹ 0.75 › │
	// ╰──────────╯
	// ╭─ Scale ─╮
	// │ 0.75  ↕ │
	// ╰─────────╯
}
