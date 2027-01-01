// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat_test

import (
	"encoding/json"
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/diff"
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

func Example() {
	m := chat.New().SetMessages(
		chat.Message{Role: chat.User, Parts: []chat.Part{chat.Text("Is anything failing?")}},
		chat.Message{Role: chat.Assistant, Name: "claude", Parts: []chat.Part{
			chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go test ./...", Output: "ok  \tserver\nok  \tlayer"},
			chat.Text("No, all tests pass."),
		}},
	)
	fmt.Println(show(m, 50, 12))
	// Output:
	// ▌ you
	// ▌ Is anything failing?
	//
	// ▌ claude
	// │ ▾ ✓ Bash go test ./...
	// │   │ ok      server
	// │   │ ok      layer
	// │
	// │ No, all tests pass.
}

// An agent's message comes in bit by bit.
func ExampleModel_Start() {
	m := chat.New()
	reply := m.Start(chat.Message{Role: chat.Assistant, Name: "claude"})
	call := reply.Call(chat.Tool{Kind: chat.Edit, Name: "Edit", Arg: "main.go"})
	call.Diff(diff.Compare("main.go", "main.go", "wait(1)\n", "wait(2)\n"))
	call.Done("")
	reply.Write("It waits ")
	reply.Write("for both now.")
	reply.Done()
	fmt.Println(show(m, 40, 10))
	fmt.Println()
	fmt.Println(reply.Text())
	// Output:
	// ▌ claude
	// │ ▾ ✓ Edit main.go  +1 −1
	// │     1    - wait(1)
	// │        1 + wait(2)
	// │
	// │ It waits for both now.
	//
	// It waits for both now.
}

// Users differ in how much they want to see. The options can come from their settings.
func ExampleModel_SetOptions() {
	opts := chat.DefaultOptions()
	settings := `{"tools": "brief", "toolsBy": {"run": "preview", "read": "hidden"}, "lines": 2, "effects": "still"}`
	if err := json.Unmarshal([]byte(settings), &opts); err != nil {
		fmt.Println(err)
	}
	m := chat.New().SetOptions(opts).SetMessages(chat.Message{Role: chat.Assistant, Parts: []chat.Part{
		chat.Tool{Kind: chat.Read, Name: "Read", Arg: "main.go"},
		chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "seq 9", Output: "1\n2\n3\n4\n5\n6\n7\n8\n9\n"},
		chat.Tool{Kind: chat.Delegate, Name: "Task", Arg: "review it", Output: "It's fine."},
	}})
	fmt.Println(show(m, 40, 10))
	// Output:
	// ▌ assistant
	// │ ▾ ✓ Bash seq 9
	// │   │ … 7 earlier lines
	// │   │ 8
	// │   │ 9
	// │
	// │ ▸ ✓ Task review it
}

// A search also finds what's folded. In a program, Update is given every message, and returns
// what looks for the matches.
func ExampleModel_Find() {
	opts := chat.DefaultOptions()
	opts.Tools, opts.Effects = chat.Brief, chat.Still
	m := chat.New().SetOptions(opts).SetMessages(
		chat.Message{Role: chat.User, Parts: []chat.Part{chat.Text("Is anything failing?")}},
		chat.Message{Role: chat.Assistant, Parts: []chat.Part{
			chat.Tool{Kind: chat.Run, Name: "Bash", Arg: "go test ./...", Output: "ok  \tserver\nFAIL\tlayer"},
			chat.Text("Yes, the tests of the layers fail."),
		}},
	)
	show(m, 40, 12)
	if err := m.Find(code.Query{Text: "FAIL"}); err != nil {
		fmt.Println(err)
	}
	for cmd, _ := m.Update(nil, nil); cmd != nil; {
		cmd, _ = m.Update(cmd(), nil)
	}
	fmt.Println(m.Matches())
	fmt.Println(show(m, 40, 12))
	// Output:
	// 1 1
	// ▌ you
	// ▌ Is anything failing?
	//
	// ▌ assistant
	// │ ▾ ✓ Bash go test ./...
	// │   │ ok      server
	// │   │ FAIL    layer
	// │
	// │ Yes, the tests of the layers fail.
}

// What's copied goes to the terminal's clipboard, unless the program does something else
// with it.
func ExampleModel_OnCopy() {
	m := chat.New().OnCopy(func(text string) tea.Cmd { fmt.Printf("%q\n", text); return nil })
	m.Add(chat.Message{Role: chat.Assistant, Parts: []chat.Part{chat.Text("Use `go vet`.\n\n- it's fast")}})
	m.HandleKey(tea.KeyPressMsg{Code: 'y', Text: "y"}, nil)
	// Output:
	// "Use `go vet`.\n\n- it's fast"
}
