// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex_test

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/hex"
	"github.com/charmbracelet/x/ansi"
)

var program = []byte("\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x03\x00\x3e\x00\x01\x00\x00\x00\x40\x10\x00\x00\x00\x00\x00\x00hello, bloom!")

func Example() {
	v := hex.New(program).Title("a.out").Boxed(true).
		Ranges(hex.Range{From: 0, To: 4, Label: "magic", Tone: style.Info})
	fmt.Println(trim(bloom.New().Render(80, 5, v)))
	// Output:
	// ╭─ a.out ──────────────────────────────────────────────────────── magic · 0x0 ─╮
	// │00000000  7f 45 4c 46 02 01 01 00  00 00 00 00 00 00 00 00 │ ·ELF············ │
	// │00000010  03 00 3e 00 01 00 00 00  40 10 00 00 00 00 00 00 │ ··>·····@······· │
	// │00000020  68 65 6c 6c 6f 2c 20 62  6c 6f 6f 6d 21          │ hello, bloom!    │
	// ╰──────────────────────────────────────────────────────────────────────────────╯
}

func ExampleView_Inspect() {
	v := hex.New(program).Inspect(true).HideTitle(true).Go(18)
	fmt.Println(trim(bloom.New().Render(80, 14, v)))
	// Output:
	// 00000000  7f 45 4c 46 02 01 01 00 │ ·ELF····  │ Inspector          little endian
	// 00000008  00 00 00 00 00 00 00 00 │ ········  │ offset  0x12
	// 00000010  03 00 3e 00 01 00 00 00 │ ··>·····  │ u8      62
	// 00000018  40 10 00 00 00 00 00 00 │ @·······  │ i8      62
	// 00000020  68 65 6c 6c 6f 2c 20 62 │ hello, b  │ u16     62
	// 00000028  6c 6f 6f 6d 21          │ loom!     │ i16     62
	//                                               │ u32     65598
	//                                               │ i32     65598
	//                                               │ u64     1170935903116394558
	//                                               │ i64     1170935903116394558
	//                                               │ f32     9.1922e-41
	//                                               │ f64     2.061167606301105e-230
	//                                               │ char    '>'
	//                                               │ bits    0011 1110
}

func ExampleView_Group() {
	v := hex.New(program).Group(4).HideTitle(true)
	fmt.Println(trim(bloom.New().Render(70, 3, v)))
	// Output:
	// 00000000  7f454c46 02010100  00000000 00000000 │ ·ELF············
	// 00000010  03003e00 01000000  40100000 00000000 │ ··>·····@·······
	// 00000020  68656c6c 6f2c2062  6c6f6f6d 21       │ hello, bloom!
}

func ExampleView_Format() {
	v := hex.New(program).Format(hex.Binary).HideTitle(true)
	fmt.Println(trim(bloom.New().Render(60, 4, v)))
	// Output:
	// 00000000  01111111 01000101 01001100 01000110 │ ·ELF┃
	// 00000004  00000010 00000001 00000001 00000000 │ ····
	// 00000008  00000000 00000000 00000000 00000000 │ ····
	// 0000000c  00000000 00000000 00000000 00000000 │ ····
}

// An inspector can read anything, such as the time of a file's header.
func ExampleInspector_Fields() {
	v := hex.New([]byte{0x80, 0x43, 0x6d, 0x38})
	v.Inspector().Fields(hex.Field{Label: "time", Size: 4, Read: func(b []byte, order binary.ByteOrder) string {
		return time.Unix(int64(order.Uint32(b)), 0).UTC().Format(time.DateOnly)
	}})
	fmt.Println(trim(bloom.New().Render(30, 3, v.Inspector())))
	// Output:
	// Inspector        little endian
	// offset  0x0
	// time    2000-01-01
}

func ExampleView_Find() {
	v := hex.New(program)
	if err := v.Find(hex.Query{Text: "62 6c", Bytes: true}); err != nil {
		fmt.Println(err)
		return
	}
	at, total := v.Matches()
	fmt.Printf("match %d of %d, at %d\n", at, total, v.Offset())
	// Output:
	// match 1 of 1, at 39
}

// trim returns s without styles and the spaces at the end of its lines.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
