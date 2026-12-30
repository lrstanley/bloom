// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control/transfer"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show prints c in w by h cells, without its styles.
func show(w, h int, c bloom.Child) {
	for line := range strings.Lines(ansi.Strip(bloom.Render(w, h, c))) {
		fmt.Println(strings.TrimRight(line, " \n")) //nolint:forbidigo // the output is what's tested
	}
}

func Example() {
	formatters := transfer.New(list.Strings("gofumpt", "golines", "prettier", "ruff", "shfmt")).
		Titles("Available", "Enabled").
		SetValue([]string{"gofumpt"}).
		OnChange(func(msg transfer.ChangeMsg) tea.Cmd {
			fmt.Println("enabled:", strings.Join(msg.Value, ", "))
			return nil
		})

	// The user marks the first two items, and moves them across.
	for _, k := range []tea.KeyPressMsg{
		{Code: tea.KeySpace, Text: " "}, {Code: tea.KeyDown}, {Code: tea.KeySpace, Text: " "}, {Code: tea.KeyRight},
	} {
		formatters.HandleKey(k, nil)
	}
	show(58, 8, formatters)
	// Output:
	// enabled: gofumpt, golines, prettier
	// ╭─ Available ────── 0/2 ─╮      ╭─ Enabled ──────── 0/3 ─╮
	// │▎ [ ] ruff              │  >   │  [ ] gofumpt           │
	// │  [ ] shfmt             │  >>  │▎ [ ] golines           │
	// │                        │      │  [ ] prettier          │
	// │                        │  <   │                        │
	// │                        │  <<  │                        │
	// │                        │      │                        │
	// ╰────────────────────────╯      ╰────────────────────────╯
}

func ExampleModel_SourceOrder() {
	languages := transfer.New(list.Items{
		list.Heading("Systems"),
		{Title: "C"},
		{Title: "Go"},
		list.Heading("Web"),
		{Title: "CSS"},
		{Title: "HTML"},
	}).SourceOrder(true).SetValue([]string{"HTML", "Go"})
	show(58, 7, languages)
	fmt.Println(languages.Value())
	// Output:
	// ╭─ Available ────── 0/2 ─╮      ╭─ Chosen ───────── 0/2 ─╮
	// │  Systems               │  >   │  Systems               │
	// │▎ [ ] C                 │  >>  │▎ [ ] Go                │
	// │  Web                   │      │  Web                   │
	// │  [ ] CSS               │  <   │  [ ] HTML              │
	// │                        │  <<  │                        │
	// ╰────────────────────────╯      ╰────────────────────────╯
	// [Go HTML]
}

func ExampleModel_StackBelow() {
	sizes := transfer.New(list.Strings("S", "M", "L", "XL")).SetValue([]string{"M"})
	show(28, 11, sizes) // narrower than the default of 54
	// Output:
	// ╭─ Available ──────── 0/3 ─╮
	// │▎ [ ] S                   │
	// │  [ ] L                   │
	// │  [ ] XL                  │
	// ╰──────────────────────────╯
	//      ↓   ↓↓     ↑   ↑↑
	// ╭─ Chosen ─────────── 0/1 ─╮
	// │▎ [ ] M                   │
	// │                          │
	// │                          │
	// ╰──────────────────────────╯
}
