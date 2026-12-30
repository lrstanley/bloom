// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input_test

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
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

// Up brings back the values submitted before, and down returns to the text that
// wasn't submitted yet. The program can save the history.
func ExampleHistory() {
	history := input.NewHistory("status", "diff").Limit(100)
	cmd := input.NewText().History(history)
	cmd.OnSubmit(func(input.SubmitMsg) tea.Cmd { cmd.SetValue(""); return nil })

	typeText(cmd, "log")
	cmd.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	typeText(cmd, "comm")
	for _, k := range []rune{tea.KeyUp, tea.KeyUp, tea.KeyDown, tea.KeyDown} {
		cmd.HandleKey(tea.KeyPressMsg{Code: k}, nil)
		fmt.Println(cmd.Value())
	}
	fmt.Println(history.Values())
	// Output:
	// log
	// diff
	// log
	// comm
	// [status diff log]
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

// A date can be typed with any separators or none, or pasted. Its value is
// always in the same form.
func ExampleMasked() {
	date := input.NewMasked(input.DateMask()).Label("Date")
	fmt.Println(show(date, 32, 1))
	for _, r := range "2026/2/" {
		date.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	fmt.Printf("%s, value %q\n", show(date, 32, 1), date.Value())

	date.Update(tea.PasteMsg{Content: "20261128"}, nil)
	date.HandleKey(tea.KeyPressMsg{Code: tea.KeyUp}, nil)
	fmt.Println(date.Value())
	// Output:
	// Date  yyyy-mm-dd
	// Date  2026-02-dd, value ""
	// 2026-11-29
}

// A mask can be written as a template. Here, a rack's unit is given a range,
// so that it's checked and can be stepped.
func ExampleTemplate() {
	mask := input.Template(`AAA-\U99`)
	mask.Segments[0].Map = unicode.ToUpper
	unit := &mask.Segments[1]
	unit.Name, unit.Low, unit.High, unit.Pad = "unit", 1, 48, true

	rack := input.NewMasked(mask).SetValue("fra 7")
	fmt.Println(rack.Value(), rack.Segments(), rack.Err())
	fmt.Println(rack.SetValue("fra-u52").Err())
	// Output:
	// FRA-U07 [FRA 07] <nil>
	// unit must be 01–48
}

// Most fixed formats need no more than a template. Pasted text takes on the
// mask's own spaces and punctuation.
func ExampleTemplate_formats() {
	for _, f := range []struct{ template, pasted string }{
		{"(999) 999-9999", "555.123.4567"},
		{"9999 9999 9999 9999", "4242424242424242"},
		{"*****-*****-*****", "7G2KQ 9XB4T M3PLW"},
		{`\S\N-AA999999`, "sn-QX004217"},
	} {
		fmt.Println(input.NewMasked(input.Template(f.template)).SetValue(f.pasted).Value())
	}
	// Output:
	// (555) 123-4567
	// 4242 4242 4242 4242
	// 7G2KQ-9XB4T-M3PLW
	// SN-QX004217
}

// A layout of the time package sets the order of the segments and how
// they're written. Here, typing "n" is enough for Nov, and "p" for PM.
func ExampleTimeMask() {
	const layout = "02 Jan 2006, 03:04 PM"
	start := input.NewMasked(input.TimeMask(layout))
	for _, r := range "28n2026230p" {
		start.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	fmt.Println(start.Value())

	start.Update(tea.PasteMsg{Content: "2026-12-01T16:45:00Z"}, nil)
	at, err := time.Parse(layout, start.Value())
	fmt.Println(start.Value(), at.Hour(), err)
	// Output:
	// 28 Nov 2026, 02:30 PM
	// 01 Dec 2026, 04:45 PM 16 <nil>
}

// A segment with choices takes only those. Its Default is used while it's
// left empty.
func ExampleSegment_choices() {
	size := input.NewMasked(input.Mask{Segments: []input.Segment{
		{Name: "size", Slots: input.SlotDigit, Width: 4, MinWidth: 1, After: " ", Low: 1, High: 1023},
		{Name: "unit", Choices: []string{"KiB", "MiB", "GiB"}, Default: "MiB"},
	}})
	fmt.Println(size.SetValue("512").Value())
	fmt.Println(size.SetValue("2g").Value())
	// Output:
	// 512 MiB
	// 2 GiB
}

// Validate checks the value as a whole, once every segment is filled in. Here,
// it checks the last digit of a card number.
func ExampleMasked_Validate() {
	luhn := func(value string) error {
		sum, double := 0, false
		for i := len(value) - 1; i >= 0; i-- {
			if value[i] == ' ' {
				continue
			}
			d := int(value[i] - '0')
			if double {
				d *= 2
			}
			sum += d/10 + d%10
			double = !double
		}
		if sum%10 != 0 {
			return errors.New("check the number")
		}
		return nil
	}
	card := input.NewMasked(input.Template("9999 9999 9999 9999")).Validate(luhn)
	fmt.Println(card.SetValue("4242 4242 4242 4242").Err())
	fmt.Println(card.SetValue("4242 4242 4242 4241").Err())
	// Output:
	// <nil>
	// check the number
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

// A long paste becomes a chip, and so does a file that the program attaches. The
// value has the lines pasted, and the chips hold the files.
func ExampleArea_InsertChip() {
	msg := input.NewArea().Rows(1, 4).FoldPastes(10, 1000)
	typeArea(msg, "Is ")
	msg.Update(tea.PasteMsg{Content: strings.Repeat("panic: nil map\n", 48)}, nil)
	typeArea(msg, " in ")
	msg.InsertChip(textedit.Chip{Label: "report.pdf", Data: "/tmp/report.pdf"}, nil)
	typeArea(msg, "?")
	// Chips have spaces that don't break.
	fmt.Println(strings.ReplaceAll(show(msg, 64, 4), "\u00a0", " "))

	fmt.Println(strings.Count(msg.Value(), "\n"), "lines")
	for _, c := range msg.Editor().Chips() {
		if path, ok := c.Data.(string); ok {
			fmt.Println("attached", path)
		}
	}
	// Output:
	//  Is  Pasted text · 48 lines  in  report.pdf ?
	// 48 lines
	// attached /tmp/report.pdf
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

// An editable is plain text until enter, f2 or a double click starts an edit.
// It stays open while the new value isn't valid.
func ExampleEditable() {
	port := input.NewEditable().Look(input.Inline).Label("Port").Width(8).SetValue("8080").
		Validate(func(s string) error {
			if n, err := strconv.Atoi(s); err != nil || n < 1 || n > 65535 {
				return errors.New("1-65535")
			}
			return nil
		}).
		OnSubmit(func(msg input.SubmitMsg) tea.Cmd {
			fmt.Println("submitted", msg.Value)
			return nil
		})
	press := func(keys ...tea.KeyPressMsg) {
		for _, k := range keys {
			port.HandleKey(k, nil)
		}
		fmt.Println(show(port, 60, 1))
	}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	fmt.Println(show(port, 60, 1))
	press(enter)
	press(tea.KeyPressMsg{Code: '1', Text: "1"}, enter)
	press(tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace}, enter)
	// Output:
	// Port 8080 ✎
	// Port 8080      [enter] ✓  [esc] ✗
	// Port 80801     ✗ 1-65535  [enter] ✓  [esc] ✗
	// submitted 808
	// Port 808 ✎
}

// A new value can be saved in the background. A spinner shows until it is.
func ExampleEditable_SaveWith() {
	write := func(name string) error { return os.WriteFile("name.txt", []byte(name), 0o600) }

	name := input.NewEditable().SetValue("api-gateway").SaveWith(write).
		OnSubmit(func(msg input.SubmitMsg) tea.Cmd {
			return tea.Println("renamed to ", msg.Value) // it's saved by now
		})
	fmt.Println(name.Value())
	// Output: api-gateway
}
