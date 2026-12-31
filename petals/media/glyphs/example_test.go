// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/media/glyphs"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without styles, and trims the spaces at the end of each line.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// A picker of what boxes and charts are drawn with.
func Example() {
	box, _ := glyphs.Block("Box Drawing")
	blocks, _ := glyphs.Block("Block Elements")
	picker := glyphs.New(box, blocks).Title("Characters").Boxed(true)
	picker.SetCursor("┃")
	fmt.Println(show(picker, 53, 16))
	// Output:
	// ╭─ Characters ──────────────────────────────────────╮
	// │ Box Drawing  Block Elements                       │
	// │Box Drawing                                        ┃
	// │ ─  ━  │  ┃  ┄  ┅  ┆  ┇  ┈  ┉  ┊  ┋  ┌  ┍  ┎  ┏  ┐ ┃
	// │ ┑  ┒  ┓  └  ┕  ┖  ┗  ┘  ┙  ┚  ┛  ├  ┝  ┞  ┟  ┠  ┡ ┃
	// │ ┢  ┣  ┤  ┥  ┦  ┧  ┨  ┩  ┪  ┫  ┬  ┭  ┮  ┯  ┰  ┱  ┲ ┃
	// │ ┳  ┴  ┵  ┶  ┷  ┸  ┹  ┺  ┻  ┼  ┽  ┾  ┿  ╀  ╁  ╂  ╃ ┃
	// │ ╄  ╅  ╆  ╇  ╈  ╉  ╊  ╋  ╌  ╍  ╎  ╏  ═  ║  ╒  ╓  ╔ ┃
	// │ ╕  ╖  ╗  ╘  ╙  ╚  ╛  ╜  ╝  ╞  ╟  ╠  ╡  ╢  ╣  ╤  ╥ ┃
	// │ ╦  ╧  ╨  ╩  ╪  ╫  ╬  ╭  ╮  ╯  ╰  ╱  ╲  ╳  ╴  ╵  ╶ │
	// │ ╷  ╸  ╹  ╺  ╻  ╼  ╽  ╾  ╿                         │
	// │                                                   │
	// │╭───╮ BOX DRAWINGS HEAVY VERTICAL                  │
	// ││ ┃ │ U+2503 · e2 94 83 · 1 cell                   │
	// │╰───╯ enter pick · y copy                          │
	// ╰───────────────────────────────────────────────────╯
}

// A program can have a set of its own icons. They're found by their keywords too.
func ExampleModel_Look() {
	icons := glyphs.New(glyphs.Set{Name: "Icons", Glyphs: []glyphs.Glyph{
		{Text: "✓", Name: "check", Keywords: "done ok"},
		{Text: "✗", Name: "cross", Keywords: "error failed"},
		{Text: "▲", Name: "warning", Keywords: "alert"},
	}}).Look(glyphs.Named).NameWidth(12)
	icons.Filter("error")
	fmt.Println(show(icons, 40, 4))
	// Output:
	// / error                           1 of 3
	//  ✓ check      ✗ cross      ▲ warning
	//
	//
	//   ✗ cross               U+2717 · 1 cell
}

// Insert gives a glyph to the input that has the focus.
func ExampleInsert() {
	picker := glyphs.New(glyphs.Symbols()...).OnPick(func(e glyphs.Event) tea.Cmd {
		fmt.Println("picked", e.Glyph.Name)
		return glyphs.Insert(e.Glyph)
	})
	picker.Filter("black star")
	cmd, _ := picker.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	fmt.Printf("%#v\n", cmd())
	// Output:
	// picked BLACK STAR
	// tea.PasteMsg{Content:"★"}
}

func ExampleBlock() {
	arrows, _ := glyphs.Block("Arrows")
	for _, g := range arrows.Glyphs[:3] {
		fmt.Println(g.Text, g.CodePoints(), g.Bytes(), g.Name)
	}
	// Output:
	// ← U+2190 e2 86 90 LEFTWARDS ARROW
	// ↑ U+2191 e2 86 91 UPWARDS ARROW
	// → U+2192 e2 86 92 RIGHTWARDS ARROW
}

// Emoji are found by what people call them, and come in the skin tone picked.
func ExampleEmoji() {
	picker := glyphs.New(glyphs.Emoji()...).OnlyMatches(true).SetTone(glyphs.ToneMedium)
	for _, search := range []string{"rofl", "wave", "+1"} {
		g, _ := picker.Filter(search).Cursor()
		fmt.Println(g.Text, g.Name)
	}
	// Output:
	// 😆 grinning squinting face
	// 👋🏽 waving hand: medium skin tone
	// 👍🏽 thumbs up: medium skin tone
}
