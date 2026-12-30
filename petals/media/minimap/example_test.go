// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/media/minimap"
	"github.com/charmbracelet/x/ansi"
)

const src = `package main

import "fmt"

func main() {
	for i := range 3 {
		if err := greet(i); err != nil {
			fmt.Println("greet:", err)
		}
	}
}

// greet says hello, unless there's no one there.
func greet(i int) error {
	if i == 0 {
		return errors.New("no one there")
	}
	fmt.Println("hello", i)
	return nil
}`

func Example() {
	buf := bloom.NewBuffer(src)
	var pos bloom.ViewportPos // in the model

	overview := minimap.New(buf, "text", &pos).Columns(60).SetMarks(
		minimap.Marks{Name: "errors", Tone: style.Danger, Lines: []int{15}},
	)
	fmt.Println(trim(bloom.New().Render(54, 6, bloom.Row(
		bloom.Fill(bloom.Viewport(buf).ID("text").At(pos)),
		bloom.Auto(overview),
	))))
	// Output:
	// package main                                ┃⠭⠅
	//                                             ┃⠙⢿⣶⣤⣤⠄
	// import "fmt"                                 ⠔⠁
	//                                              ⠻⣿⣛⣋⣉⡉⠁ ✗
	// func main() {                                ⡸⠶⠒⠂
	//     for i := range 3 {
}

func ExampleMap_Legend() {
	buf := bloom.NewBuffer(src)
	overview := minimap.New(buf, "text", &bloom.ViewportPos{}).SetMarks(
		minimap.Marks{Name: "matches", Tone: style.Primary, Lines: []int{4, 13}},
		minimap.Marks{Name: "errors", Tone: style.Danger, Lines: []int{15}},
	)
	fmt.Println(trim(bloom.New().Render(20, 1, overview.Legend())))
	// Output:
	//  ◆2 ✗1
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
