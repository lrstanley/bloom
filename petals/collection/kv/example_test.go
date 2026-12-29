// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/kv"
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

// A status has a mark and a tone, and a note after it. A secret is masked, and
// has a button that reveals it.
func Example() {
	details := kv.New(
		kv.Heading("Deployment"),
		kv.Item{Label: "status", Value: "running", Mark: "●", Tone: style.Success, Note: "since 3d ago"},
		kv.Item{Label: "image", Value: "ghcr.io/acme/api-gateway:2.4.1"},
		kv.Item{Label: "endpoint", Value: "https://api.acme.dev", Tone: style.Info},
		kv.Heading("Access"),
		kv.Item{Label: "api key", Value: "acme_51Hq8Lx9Zd", Secret: true},
		kv.Item{Label: "labels", Badges: kv.Tags("team:core", "pci")},
	)
	fmt.Println(show(details, 36, 7))
	// Output:
	// Deployment ─────────────────────────
	// status    ● running  since 3d ago
	// image     ghcr.io/acme/api-gateway:…
	// endpoint  https://api.acme.dev
	// Access ─────────────────────────────
	// api key   ••••••••••••  ○ show
	// labels    [team:core] [pci]
}

// With two columns, the items go down the first one and then down the next. In a
// narrower pane, they're in one.
func ExampleModel_Columns() {
	details := kv.New(
		kv.Item{Label: "region", Value: "eu-west-1"},
		kv.Item{Label: "owner", Value: "mara"},
		kv.Item{Label: "uptime", Value: "3d 4h"},
		kv.Item{Label: "restarts", Value: "0"},
	).Columns(2).ColumnWidth(20)
	fmt.Println(show(details, 44, 2))
	fmt.Println()
	fmt.Println(show(details, 30, 4))
	// Output:
	// region    eu-west-1     uptime    3d 4h
	// owner     mara          restarts  0
	//
	// region    eu-west-1
	// owner     mara
	// uptime    3d 4h
	// restarts  0
}

// The labels can line up at the right, next to their values.
func ExampleModel_Look() {
	details := kv.New(
		kv.Item{Label: "region", Value: "eu-west-1"},
		kv.Item{Label: "restarts", Value: "0"},
	).Look(kv.LabelsRight)
	fmt.Println(show(details, 24, 2))
	// Output:
	//   region  eu-west-1
	// restarts  0
}

// OnCopy replaces what copying does, here to log the key of the value too.
func ExampleModel_OnCopy() {
	details := kv.New(
		kv.Item{Label: "created", Value: "Oct 02", Copy: "2026-10-02T09:14:00Z"},
	).OnCopy(func(k, value string) tea.Cmd {
		fmt.Println("copied", k, "as", value)
		return tea.SetClipboard(value)
	})
	details.Copy("created") // as a click on it does
	fmt.Println(show(details, 30, 1))
	// Output:
	// copied created as 2026-10-02T09:14:00Z
	// created  Oct 02  ✓ copied
}
