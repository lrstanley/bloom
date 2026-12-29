// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay_test

import (
	"fmt"
	"image"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A popover placed a cell away from its button, with an arrow that points at
// the button across the gap.
func ExampleFloat_Attach() {
	ui := bloom.New()
	pop := overlay.New(ui, "deploy").Side(bloom.Bottom, bloom.Center).Gap(1).Arrow(true)
	pop.Open()

	button := bloom.Text("[deploy]").ID("deploy").On(on.Press(pop.Toggle))
	card := bloom.Column(bloom.Text("api → prod-eu-1"), bloom.Text("last: 2h ago"))
	layout := bloom.Column(bloom.Fixed(1, bloom.Row(bloom.Fixed(8, nil), bloom.Auto(pop.Attach(button, card)))))

	fmt.Println(trim(ui.Render(28, 6, layout)))
	// Output:
	//         [deploy]
	//            │
	//    ╭───────┴───────╮
	//    │api → prod-eu-1│
	//    │last: 2h ago   │
	//    ╰───────────────╯
}

// A context menu in the app's own overlay. Its top-left corner is where the
// user right clicked.
func ExampleFloat_At() {
	ui := bloom.New()
	menu := overlay.New(ui, "files").Side(bloom.BottomRight, bloom.Start)
	// Where on.RightClickAt reported the click, relative to the list
	// of files.
	at := image.Pt(3, 1)
	menu.At(image.Rectangle{Min: at, Max: at}).Open()

	files := bloom.Column(bloom.Text("go.mod"), bloom.Text("main.go"), bloom.Text("view.go")).ID("files")
	items := bloom.Column(bloom.Text("Open"), bloom.Text("Rename"), bloom.Text("Delete"))
	layout := bloom.Overlay(files, menu.Layer(items))

	fmt.Println(trim(ui.Render(16, 6, layout)))
	// Output:
	// go.mod
	// mai╭──────╮
	// vie│Open  │
	//    │Rename│
	//    │Delete│
	//    ╰──────╯
}

// A popover below the button that opens it, whose arrow points at the button.
func ExamplePopover() {
	ui := bloom.New()
	filter := overlay.NewPopover()
	button := control.NewButton("Filter").OnPress(filter.Toggle)
	button.Press() // as a click does

	fields := bloom.Column(bloom.Text("(•) open"), bloom.Text("( ) merged"))
	fmt.Println(trim(ui.Render(20, 5, filter.Attach(button, fields))))
	// Output:
	//  Filter
	// ╭──▲─────────╮
	// │ (•) open   │
	// │ ( ) merged │
	// ╰────────────╯
}

// A hover card opens while the pointer rests on what it's attached to, above it
// if there's room.
func ExampleNewHoverCard() {
	ui := bloom.New()
	card := overlay.NewHoverCard()
	card.Open() // as resting the pointer on it does
	profile := bloom.Column(bloom.Text("Ana"), bloom.Text("Maintainer"))
	layout := bloom.Column(
		bloom.Fixed(4, nil),
		bloom.Row(bloom.Auto(bloom.Text("assigned to ")), bloom.Auto(card.Attach(bloom.Text("@ana"), profile))),
	)

	fmt.Println(trim(ui.Render(28, 5, layout)))
	// Output:
	//             ╭────────────╮
	//             │ Ana        │
	//             │ Maintainer │
	//             ╰▼───────────╯
	// assigned to @ana
}

// One hover card for every row of a list. It is open for one of them at a time.
func ExamplePopover_For() {
	ui := bloom.New()
	card := overlay.NewHoverCard().Side(bloom.Right, bloom.Center)
	card.For("ben").Open() // as resting the pointer on Ben does

	var rows []bloom.Child
	for _, name := range []string{"ana", "ben", "cam"} {
		// The card's content is built only for the row it is open for.
		profile := bloom.LayoutFunc(func(bloom.Context) bloom.Child {
			return bloom.Text("all about " + name)
		})
		rows = append(rows, bloom.Fixed(1, card.For(name).Attach(bloom.Text("@"+name), profile)))
	}
	fmt.Println(trim(ui.Render(24, 3, bloom.Column(rows...))))
	fmt.Println("open for", card.Key())
	// Output:
	// @ana╭───────────────╮
	// @ben◀ all about ben │
	// @cam╰───────────────╯
	// open for ben
}

// A question before something that can't be undone. It starts on the button that
// backs out.
func ExampleDialog() {
	ui := bloom.New()
	discard := overlay.NewDialog(ui, "Discard changes?").
		Tone(style.Warning).
		Text("Unsaved edits in 3 files.").
		Detail("This can't be undone.").
		Action("Discard", key.New("discard.yes", "discard", "d"), func(overlay.AnswerMsg) tea.Cmd {
			fmt.Println("discarded")
			return nil
		})
	discard.Open()

	page := bloom.Text("the rest of the screen")
	fmt.Println(trim(ui.Render(36, 10, discard.Attach(page))))
	ui.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	// Output:
	// the rest of the screen
	//   ╭─ Discard changes? ──────────╮
	//   │                             │
	//   │  Unsaved edits in 3 files.  │
	//   │  This can't be undone.      │
	//   │                             │
	//   │   Cancel esc    Discard d   │
	//   │                             │
	//   ╰─────────────────────────────╯
	//
	// discarded
}

// A dialog that asks for a name.
func ExampleDialog_Input() {
	ui := bloom.New()
	rename := overlay.NewDialog(ui, "Rename file").
		Detail("New name for config.yaml").
		Input(input.NewText().SetValue("config.yaml")).
		Action("Rename", key.Binding{}, func(a overlay.AnswerMsg) tea.Cmd {
			fmt.Println("renamed to", a.Value)
			return nil
		})
	rename.Open()

	page := bloom.Text("the rest of the screen")
	fmt.Println(trim(ui.Render(42, 11, rename.Attach(page))))
	rename.Submit() // as enter does
	// Output:
	// the rest of the screen
	//   ╭─ Rename file ──────────────────────╮
	//   │                                    │
	//   │  New name for config.yaml          │
	//   │                                    │
	//   │   config.yaml                      │
	//   │                                    │
	//   │       Cancel esc    Rename enter   │
	//   │                                    │
	//   ╰────────────────────────────────────╯
	//
	// renamed to config.yaml
}

// trim returns s without its styles or the spaces at the ends of its lines.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
