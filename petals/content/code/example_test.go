// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"github.com/charmbracelet/x/ansi"
)

const src = `package main

import "fmt"

func main() {
	fmt.Println("hello")
	return 1
}
`

func Example() {
	v := code.New(src).Title("main.go").Boxed(true).
		Bars(func(line int) code.Bar {
			if line == 5 {
				return code.Added
			}
			return code.NoBar
		}).
		Diagnostics(code.Diagnostic{
			From: bloom.Pos{Line: 6, Col: 8}, To: bloom.Pos{Line: 6, Col: 9},
			Tone: style.Danger, Message: "too many return values",
		})
	fmt.Println(trim(bloom.New().Render(54, 10, v)))
	// Output:
	// ╭─ main.go ──────────────────────────────────────────╮
	// │   1   package main                                 │
	// │   2                                                │
	// │   3   import "fmt"                                 │
	// │   4                                                │
	// │   5   func main() {                                │
	// │   6 ┃     fmt.Println("hello")                     │
	// │✗  7       return 1  ■ too many return values       │
	// │   8   }                                            │
	// ╰────────────────────────────────────────────────────╯
}

// What a file holds can't change the terminal or be hidden. It's drawn in the
// notation of vim.
func Example_unprintable() {
	v := code.New("\x1b[2Jcleared?\nif role != \"admin\u202e\" {\nzero\u200bwidth\n").HideScrollbar(true)
	fmt.Println(trim(bloom.New().Render(40, 3, v)))
	// Output:
	//  1 ^[[2Jcleared?
	//  2 if role != "admin<202e>" {
	//  3 zero<200b>width
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
