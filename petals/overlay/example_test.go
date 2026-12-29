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
