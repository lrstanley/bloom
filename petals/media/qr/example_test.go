// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/media/qr"
	"github.com/charmbracelet/x/ansi"
)

func Example() {
	c := qr.New("BLOOM")
	fmt.Println(trim(bloom.New().Render(29, 15, c)))
	// Output:
	//     █▀▀▀▀▀█ ▀█  █ █▀▀▀▀▀█
	//     █ ███ █ █ ▀▄▀ █ ███ █
	//     █ ▀▀▀ █ ▀▀▀   █ ▀▀▀ █
	//     ▀▀▀▀▀▀▀ ▀▄█ ▀ ▀▀▀▀▀▀▀
	//     ▀▀▀█▄▄▀▄█ █ ▄▀ ▄▀▀▀ ▀
	//     ▄▀███▄▀ ▄ ▄ ██▀▀▀▀▄█▀
	//      ▀▀▀▀▀▀▀███▀ █ ▄▀▄
	//     █▀▀▀▀▀█  █▄▄▄██ ▀  ▀█
	//     █ ███ █ ▄█▄▀ ▄▀ ▄ ▀▄▀
	//     █ ▀▀▀ █ ██▄█▄▀▄ █▄▀
	//     ▀▀▀▀▀▀▀ ▀▀ ▀▀  ▀   ▀
}

func ExampleEncode() {
	m, err := qr.Encode("https://bloomfx.dev", qr.H)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("version", m.Version(), "has", m.Size(), "modules a side")
	fmt.Println("dark in the corner:", m.Dark(0, 0))
	// Output:
	// version 3 has 29 modules a side
	// dark in the corner: true
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
