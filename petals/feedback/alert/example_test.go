// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/alert"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ui is used by the examples. Its motion is off, so alerts show and go at once.
var ui = bloom.New(bloom.WithTheme(
	style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off)),
))

func Example() {
	a := alert.New("Deploy failed").
		Text("Image pull backoff on web-api-7d9f. Check the registry.").
		Tone(style.Danger).
		Action("Retry", key.New("deploy.retry", "retry", "r"), func() tea.Cmd {
			return nil // deploy again
		})

	fmt.Println(trim(ui.Render(44, 4, a)))
	// Output:
	// ▌ ✗ Deploy failed
	// ▌   Image pull backoff on web-api-7d9f.
	// ▌   Check the registry.
	// ▌    Retry r
}

func ExampleAlert_Look() {
	fmt.Println(trim(ui.Render(48, 7, bloom.Column(
		alert.New("Maintenance tonight").Text("writes are paused").Look(alert.Banner).Dismissible(true),
		alert.New("Token expires in 2 days").Tone(style.Warning).Look(alert.Bordered),
		alert.New("Saved").Text("12:04").Tone(style.Success).Look(alert.Line),
	).Gap(1))))
	// Output:
	//  i Maintenance tonight · writes are paused    ×
	//
	// ╭──────────────────────────────────────────────╮
	// │ ! Token expires in 2 days                    │
	// ╰──────────────────────────────────────────────╯
	//
	// ✓ Saved · 12:04
}

// A hidden alert leaves neither room nor a gap when its slot is placed.
func ExampleAlert_Slot() {
	a := alert.New("Heads up").Dismissible(true)
	page := func() bloom.Child {
		return bloom.Column(bloom.Text("title"), a.Slot(), bloom.Text("content")).Gap(1)
	}
	fmt.Println(trim(ui.Render(24, 5, page())))
	a.Dismiss()
	fmt.Println(trim(ui.Render(24, 3, page())))
	// Output:
	// title
	//
	// ▌ i Heads up          ×
	//
	// content
	// title
	//
	// content
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
