// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor_test

import (
	"context"
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/input/editor"
	"github.com/charmbracelet/x/ansi"
)

func Example() {
	e := editor.New("package main\n\nfunc main() {\n}\n").Language(lang.For("main.go"))
	e.View().HideScrollbar(true)
	e.MoveTo(bloom.Pos{Line: 2, Col: 13}, false)
	e.Newline()
	e.Insert(`println("hello")`)
	fmt.Println(trim(bloom.New().Render(30, 7, e)))
	fmt.Println(e.Modified())
	// Output:
	//  1 package main
	//  2
	//  3 func main() {
	//  4     println("hello")
	//  5 }
	//
	//                           4:21
	// true
}

// Several edits can be made at once, and undone together.
func ExampleEditor_Edit() {
	e := editor.New("one two")
	e.Edit(
		bloom.Edit{From: bloom.Pos{Col: 0}, To: bloom.Pos{Col: 3}, Text: "1"},
		bloom.Edit{From: bloom.Pos{Col: 4}, To: bloom.Pos{Col: 7}, Text: "2"},
	)
	fmt.Println(e.Buffer())
	e.Undo()
	fmt.Println(e.Buffer())
	// Output:
	// 1 2
	// one two
}

// An assistant can be as simple as a list of names.
//
//nolint:testableexamples // It takes a program to press keys in.
func ExampleEditor_Assist() {
	editor.New("").Assist(editor.Assist{
		Complete: func(context.Context, editor.Doc, string) ([]editor.Completion, error) {
			return []editor.Completion{
				{Label: "server.port", Detail: "number"},
				{Label: "server.host", Detail: "text"},
			}, nil
		},
	}).View().Numbers(code.NoNumbers)
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
