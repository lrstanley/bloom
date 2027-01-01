// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/overlay"
	"bloomfx.dev/petals/overlay/sheet"
	"github.com/charmbracelet/x/ansi"
)

// The details of a row, over the page that it's in.
func Example() {
	ui := bloom.New()
	details := sheet.New("billing").Start(24)
	details.Open()

	page := bloom.Text("api      ok\nbilling  failed\nworker   ok")
	fmt.Println(draw(ui, 40, 9, details.Attach(page, bloom.Text("Timed out after 30s on /readyz."))))
	// Output:
	// api      ok     │
	// billing  failed │  billing       esc ×
	// worker   ok     │
	//                 ┃  Timed out after 30s
	//                 ┃  on /readyz.
	//                 ┃
	//                 │
	//                 │
	//                 │
}

// A log along the bottom. The page over it stays live.
func ExampleSheet_Modal() {
	ui := bloom.New()
	logs := sheet.New("Logs").Side(bloom.Bottom).Modal(false).Look(sheet.Boxed)
	logs.Open()

	log := bloom.Text("12:04:12 WARN charge retry 2/5\n12:04:16 ERR  upstream timeout")
	fmt.Println(draw(ui, 40, 6, logs.Attach(bloom.Text("billing  v1.13  failed"), log)))
	// Output:
	// billing  v1.13  failed
	//
	// ╭─ Logs ───────────━━━───────── esc × ─╮
	// │  12:04:12 WARN charge retry 2/5      │
	// │  12:04:16 ERR  upstream timeout      │
	// ╰──────────────────────────────────────╯
}

// A commit over the release that it's in. A click on "v1.13" goes back to that.
func ExampleSheet_Over() {
	ui := bloom.New()
	release := sheet.New("v1.13").Start(34)
	commit := sheet.New("a1f3c09").Over(release)
	release.Open()
	commit.Open()

	layout := commit.Attach(release.Attach(nil, bloom.Text("3 commits")), bloom.Text("fix: retry"))
	fmt.Println(draw(ui, 40, 5, layout))
	// Output:
	//       │  v│  v1.13 › a1f3c09     esc ×
	//       ┃  3┃  fix: retry
	//       ┃   ┃
	//       ┃   ┃
	//       │   │
}

// A sheet that stays open while its form has changes that aren't saved.
func ExampleSheet_OnDismiss() {
	dirty := true
	form := sheet.New("Edit service").OnDismiss(func(overlay.Reason) bool { return !dirty })
	form.Open()
	// Ask whether to save, and call Close then.
	form.Close()
	fmt.Println(form.IsOpen())
	// Output: false
}

// draw draws c without styles, or the spaces at the ends of its lines.
func draw(ui *bloom.Root, w, h int, c bloom.Child) string {
	lines := strings.Split(ansi.Strip(ui.Render(w, h, c)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
