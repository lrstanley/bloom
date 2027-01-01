// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input/prompt"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and trims the spaces at the ends of its lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(strings.ReplaceAll(line, "\u00a0", " "), " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// typeIn types s. A program that routes keys with bloom's Root doesn't need it.
func typeIn(m *prompt.Model, s string) {
	for _, r := range s {
		m.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
}

func Example() {
	m := prompt.New().Badge("sonnet-5.5").Counter(prompt.Tokens).
		Modes(prompt.Mode{Name: "plan"}, prompt.Mode{Name: "edit"}).
		Attach(prompt.Attachment{Name: "trace.png"})
	typeIn(m, "Why is this slow?")
	fmt.Println(show(m, 56, 4))
	// Output:
	// ╭─ ▸ plan  edit ────────────────────────── sonnet-5.5 ─╮
	// │  ▣ trace.png ×                                       │
	// │ Why is this slow?                                    │
	// ╰─ alt+enter newline ───────── ~5 tokens ─ send enter ─╯
}

func ExampleCommands() {
	m := prompt.New().Sources(prompt.Commands(
		prompt.Item{Name: "compact", Detail: "free context", Args: []prompt.Arg{{Name: "focus", Optional: true}}},
		prompt.Item{Name: "clear", Detail: "start over"},
	)).OnSubmit(func(msg prompt.SubmitMsg) tea.Cmd {
		cmd := msg.Command()
		fmt.Printf("command %q, args %q\n", cmd.Name, cmd.Args)
		return nil
	})
	typeIn(m, "/comp")
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, nil)
	typeIn(m, "the tests")
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	// Output:
	// command "compact", args "the tests"
}

// What's suggested for an argument can depend on those before it.
func ExampleArg() {
	efforts := map[string][]prompt.Item{"opus": {{Name: "low"}, {Name: "high"}}}
	m := prompt.New().Sources(prompt.Commands(
		prompt.Item{Name: "model", Args: []prompt.Arg{
			{Name: "name", Items: []prompt.Item{{Name: "opus"}, {Name: "haiku"}}},
			{Name: "effort", Optional: true, From: func(before []string) prompt.Source {
				return prompt.Source{Items: efforts[before[0]]}
			}},
		}},
	)).OnSubmit(func(msg prompt.SubmitMsg) tea.Cmd {
		fmt.Printf("%q\n", msg.Command().Fields())
		return nil
	})
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	for _, s := range []string{"/mo", "op", "hi"} {
		typeIn(m, s)
		m.HandleKey(enter, nil)
	}
	// Output:
	// ["opus" "high"]
}

// Each source has a trigger of its own, and the message says which one a command had.
func ExampleSource() {
	cmds := prompt.Commands(prompt.Item{Name: "review"})
	cmds.Trigger, cmds.First = ":", true // such as ":review", at the start only
	m := prompt.New().Sources(
		cmds,
		prompt.Source{Trigger: "$", Title: "skills", Items: []prompt.Item{{Name: "benchmark"}, {Name: "review"}}},
		prompt.Source{Trigger: "%", Title: "variables", Items: []prompt.Item{{Name: "branch"}}},
	)
	m.SetText(":review %branch with $benchmark, then $review")
	for _, cmd := range m.Message().Commands {
		fmt.Println(cmd.Trigger, cmd.Name)
	}
	// Output:
	// : review
	// % branch
	// $ benchmark
	// $ review
}

// Messages wait while the program is busy, and go one at a time.
func ExampleModel_SetBusy() {
	m := prompt.New()
	m.OnSubmit(func(msg prompt.SubmitMsg) tea.Cmd {
		fmt.Println("working on:", msg.Text)
		return m.SetBusy(true)
	})
	m.SetText("run the tests").Submit()
	m.SetText("then open a PR").Submit()
	fmt.Println(show(m, 44, 6))
	m.SetBusy(false)
	// Output:
	// working on: run the tests
	// ╭─ queued · 1 ─────────────────────────────╮
	// │ 1 then open a PR                       × │
	// ╰──────────────────────────────────────────╯
	// ╭──────────────────────────────────────────╮
	// │                                          │
	// ╰─ alt+enter newline ─────────── stop esc ─╯
	// working on: then open a PR
}
