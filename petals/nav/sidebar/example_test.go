// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/nav/sidebar"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ui is used by the examples. Its motion is off, so the sidebar folds at once.
var ui = bloom.New(bloom.WithTheme(
	style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off)),
))

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func items() []sidebar.Item[string] {
	return []sidebar.Item[string]{
		{Value: "overview", Label: "Overview", Icon: "⌂"},
		{Value: "deploys", Label: "Deployments", Icon: "▲", Badge: "3", Tone: style.Info},
		{Value: "services", Label: "Services", Icon: "◇", Open: true, Items: []sidebar.Item[string]{
			{Value: "api"},
			{Value: "worker", Badge: "down", Tone: style.Danger},
		}},
	}
}

func Example() {
	s := sidebar.New(sidebar.Section[string]{Title: "WORKSPACE", Items: items()})
	s.SetValue("deploys")

	page := bloom.Text(" " + s.Item(s.Value()).Label)
	fmt.Println(trim(ui.Render(80, 6, s.Beside(page))))
	// Output:
	//   WORKSPACE               │ Deployments
	//   ⌂ Overview           1  │
	// ▌ ▲ Deployments      3 2  │
	//   ◇ Services ▾            │
	//   │ api                   │
	//   │ worker          down  │
}

// The rail has only the icons.
func ExampleSidebar_SetRail() {
	s := sidebar.New(sidebar.Section[string]{Items: items()}).SetRail(true)
	s.SetValue("worker")

	fmt.Println(trim(ui.Render(80, 3, s.Beside(bloom.Text(" worker")))))
	// Output:
	//   ⌂  │ worker
	//   ▲³ │
	// ▌ ◇• │
}

// Changing an item changes what the sidebar shows.
func ExampleSidebar_Item() {
	s := sidebar.New(sidebar.Section[string]{Items: items()})
	s.Item("deploys").Badge = ""
	s.Item("worker").Label = "worker-2"

	fmt.Println(trim(ui.Render(26, 5, s)))
	// Output:
	//   ⌂ Overview           1
	//   ▲ Deployments        2
	//   ◇ Services ▾
	//   │ api
	//   │ worker-2        down
}

func ExampleSidebar_OnGo() {
	s := sidebar.New(sidebar.Section[string]{Items: items()}).
		OnGo(func(msg sidebar.GoMsg[string]) tea.Cmd {
			fmt.Println("go to", msg.Value)
			return nil
		})
	s.Go("api")
	s.Next()
	// Output:
	// go to api
	// go to worker
}

// Content of the program's goes among the items, and above and below them.
func ExampleDraw() {
	usage := func(in sidebar.State) bloom.Child {
		if in.Rail {
			return nil
		}
		return bloom.Text("  ██████░░░░ 61%")
	}
	s := sidebar.New(
		sidebar.Section[string]{Title: "WORKSPACE", Items: items()[:2]},
		sidebar.Section[string]{Title: "STORAGE", Items: []sidebar.Item[string]{sidebar.Block[string](usage)}},
		sidebar.Section[string]{Title: "ENGINES", Items: []sidebar.Item[string]{sidebar.Note[string]("loading…")}},
	).Footer(func(in sidebar.State) bloom.Child {
		return bloom.Text("  alice").Style(in.Styles.Note)
	})

	fmt.Println(trim(ui.Render(26, 11, s)))
	// Output:
	//   WORKSPACE
	//   ⌂ Overview           1
	//   ▲ Deployments      3 2
	//
	//   STORAGE
	//   ██████░░░░ 61%
	//
	//   ENGINES
	//   loading…
	//
	//   alice
}

// A long section shows its first few items, and the filter finds the others.
func ExampleSection_peek() {
	var engines []sidebar.Item[string]
	for _, name := range []string{"billing", "cubbyhole", "kv", "pki", "ssh", "transit"} {
		engines = append(engines, sidebar.Item[string]{Value: name})
	}
	engines[4].Badge, engines[4].Tone = "sealed", style.Danger
	s := sidebar.New(sidebar.Section[string]{Title: "ENGINES", Items: engines, Peek: 2})
	fmt.Println(trim(ui.Render(26, 4, s)))

	s.Filter("ss")
	fmt.Println(trim(ui.Render(26, 2, s)))
	// Output:
	//   ENGINES
	//   billing              1
	//   cubbyhole            2
	//   ▾ 4 more             •
	//   ENGINES
	//   ssh           sealed 5
}
