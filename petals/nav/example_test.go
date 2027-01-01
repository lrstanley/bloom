// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav_test

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// show returns c as drawn, without its styles or the spaces at the ends of
// its lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// Tabs over a page. The ] and [ keys and the digits switch them, wherever
// the focus is.
func Example() {
	pages := nav.NewTabs(
		nav.Tab[string]{Value: "services", Label: "Services"},
		nav.Tab[string]{Value: "deploys", Label: "Deploys", Badge: "3", Tone: style.Warning},
		nav.Tab[string]{Value: "logs", Label: "Logs"},
	).OnChange(func(msg nav.TabMsg[string]) tea.Cmd {
		fmt.Println("showing", msg.Value)
		return nil
	})

	// Only a program that routes keys itself needs to pass them on. One that
	// routes them with Root.Key doesn't.
	pages.HandleKey(tea.KeyPressMsg{Code: ']', Text: "]"})
	pages.HandleKey(tea.KeyPressMsg{Code: '3', Text: "3"})
	fmt.Println(show(pages, 40, 2))
	// Output:
	// showing deploys
	// showing logs
	//  Services  Deploys 3  Logs
	// ─────────────────────━━━━━━─────────────
}

// Every look with the second tab active, except the ones for a border and
// a sidebar.
func ExampleTabsStylesFor() {
	sc := style.Default().Scope
	tabs := []nav.Tab[int]{{Value: 1, Label: "Services"}, {Value: 2, Label: "Deploys"}, {Value: 3, Label: "Logs"}}
	for _, look := range []nav.TabsLook{nav.Underline, nav.Pill, nav.CompactPill, nav.Folder, nav.Powerline} {
		t := nav.NewTabs(tabs...).Styles(nav.TabsStylesFor(sc, look, style.Primary)).Select(1)
		fmt.Println(show(t, 36, 3))
	}
	// Output:
	//  Services  Deploys  Logs
	// ──────────━━━━━━━━━─────────────────
	//  Services   Deploys   Logs
	// Services  Deploys  Logs
	//              ╭─────────╮
	//    Services  │ Deploys │  Logs
	// ─────────────╯         ╰────────────
	//  Services   Deploys  Logs
}

// Tabs on a box's border.
func ExampleTabsStylesFor_onBorder() {
	sc := style.Default().Scope
	views := nav.NewTabs(
		nav.Tab[string]{Value: "all"},
		nav.Tab[string]{Value: "kv"},
		nav.Tab[string]{Value: "pki"},
	).Styles(nav.TabsStylesFor(sc, nav.OnBorder, style.Primary)).Select(1)
	box := bloom.Box(lipgloss.NewStyle().Border(lipgloss.RoundedBorder()), bloom.Text("kv/app/db")).
		Edge(bloom.Top, bloom.Start, views)
	fmt.Println(show(box, 24, 3))
	// Output:
	// ╭─ all [kv] pki ───────╮
	// │kv/app/db             │
	// ╰──────────────────────╯
}

// Tabs down a sidebar that isn't tall enough to show them all.
func ExampleTabsStylesFor_vertical() {
	sc := style.Default().Scope
	settings := nav.NewTabs(
		nav.Tab[string]{Value: "general", Label: "General"},
		nav.Tab[string]{Value: "network", Label: "Network", Badge: "2", Tone: style.Danger},
		nav.Tab[string]{Value: "storage", Label: "Storage"},
		nav.Tab[string]{Value: "billing", Label: "Billing"},
		nav.Tab[string]{Value: "about", Label: "About"},
	).Styles(nav.TabsStylesFor(sc, nav.Vertical, style.Primary))
	fmt.Println(show(settings, 16, 4))
	// Output:
	// ▌ General
	//   Network     2
	//   Storage
	//   ↓ 2
}

// Closable tabs. The owner removes a tab when asked to close it.
func ExampleTabs_OnClose() {
	files := nav.NewTabs(
		nav.Tab[string]{Value: "main.go", Closable: true},
		nav.Tab[string]{Value: "go.mod", Closable: true, Modified: true},
		nav.Tab[string]{Value: "README.md", Closable: true},
	)
	files.OnClose(func(msg nav.CloseMsg[string]) tea.Cmd {
		files.Remove(msg.Index)
		return nil
	})
	fmt.Println(show(files, 40, 1))
	files.HandleKey(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	fmt.Println(show(files, 40, 1))
	// Output:
	//  main.go ×  go.mod ●  README.md ×
	//  go.mod ●  README.md ×
}

// The path to a service. As it gets narrower, the crumbs in the middle fold into
// a "…".
func ExampleBreadcrumbs() {
	path := nav.NewBreadcrumbs(
		nav.Crumb[string]{Value: "acme"},
		nav.Crumb[string]{Value: "payments"},
		nav.Crumb[string]{Value: "production"},
		nav.Crumb[string]{Value: "gw", Label: "api-gateway"},
	).OnGo(func(msg nav.CrumbMsg[string]) tea.Cmd {
		fmt.Println("going to", msg.Value, "on level", msg.Index)
		return nil
	})
	for _, w := range []int{50, 40, 30} {
		fmt.Println(show(path, w, 1))
	}
	path.Up()
	// Output:
	//  acme › payments › production › api-gateway
	//  acme › … › production › api-gateway
	//  acme › … › api-gateway
	// going to production on level 2
}

// A crumb whose siblings can be switched to, from the menu that its "▾" opens.
func ExampleCrumb_siblings() {
	environments := func() []nav.Crumb[string] {
		return []nav.Crumb[string]{{Value: "staging"}, {Value: "production"}, {Value: "canary"}}
	}
	path := nav.NewBreadcrumbs(
		nav.Crumb[string]{Value: "acme"},
		nav.Crumb[string]{Value: "production", Siblings: environments},
	)
	path.Focus()
	path.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	fmt.Println(show(path, 30, 7))
	// Output:
	//  acme › production ▾
	//        ╭───────────────╮
	//        │    staging    │
	//        │▎ ✓ production │
	//        │    canary     │
	//        ╰───────────────╯
}

// The steps of a deploy. The program goes through them with Next, and marks the
// step that fails.
func ExampleStepper() {
	steps := nav.NewStepper(
		nav.Step{Label: "Source"},
		nav.Step{Label: "Build"},
		nav.Step{Label: "Secrets", Optional: true},
		nav.Step{Label: "Review"},
	).OnChange(func(msg nav.StepMsg) tea.Cmd {
		fmt.Println("from", msg.From, "to", msg.Index)
		return nil
	})

	steps.Next()
	steps.Steps()[1].State = nav.StepError
	fmt.Println(steps.StateOf(0) == nav.StepDone, steps.StateOf(1) == nav.StepError)

	steps.Next() // it works the second time
	steps.Skip()
	fmt.Println(steps.StateOf(2) == nav.StepSkipped, steps.Finished())
	// Output:
	// from 0 to 1
	// true true
	// from 1 to 2
	// from 2 to 3
	// true false
}

// Every look on its second step.
func ExampleStepperStylesFor() {
	sc := style.Default().Scope
	for _, look := range nav.StepperLooks() {
		steps := nav.NewStepper(
			nav.Step{Label: "Source", Detail: "main"},
			nav.Step{Label: "Build", Detail: "go build"},
			nav.Step{Label: "Secrets", Optional: true},
		).Styles(nav.StepperStylesFor(sc, look, style.Primary)).Select(1)
		fmt.Println(show(steps, 44, 5))
		fmt.Println()
	}
	// Output:
	//  ✓ ━━━━━━━━━━━━━━━ 2 ───────────────(3)
	// Source            Build             Secrets?
	//
	// ●━━━━━◉─────○  step 2 of 3
	//
	// ✓ Source ━━━━ ◉ Build ──── ○ Secrets?
	//
	// ✓ Source
	// ┃ main
	// ◉ Build
	// │ go build
	// ○ Secrets optional
}

// Pages of 25 items each. The program shows those of the current one.
func ExamplePaginator() {
	hosts := make([]string, 288)
	for i := range hosts {
		hosts[i] = fmt.Sprintf("host-%03d", i+1)
	}
	pages := nav.NewPaginator(len(hosts)).SetSize(25).OnChange(func(msg nav.PageMsg) tea.Cmd {
		fmt.Println("from page", msg.From+1, "to", msg.Index+1)
		return nil
	})

	pages.Next()
	pages.Go(6)
	from, to := pages.Bounds()
	fmt.Println(hosts[from], "to", hosts[to-1])
	fmt.Println(show(pages, 60, 1))
	// Output:
	// from page 1 to 2
	// from page 2 to 7
	// host-151 to host-175
	//  ‹ prev  1  …  5  6  7  8   9   …  12  next ›
}

// The footer of a table, with how many rows a page has and which ones it shows.
func ExamplePaginator_Sizes() {
	pages := nav.NewPaginator(288).SetSize(25).Select(4).
		Look(nav.PaginatorCompact).Sizes(10, 25, 50).Range(nav.PageRange)
	fmt.Println(show(pages, 60, 1))

	// The first row of the page stays in sight.
	pages.SetSize(10)
	fmt.Println(show(pages, 60, 1))
	// Output:
	// Rows  25 ▾    101–125 of 288    ‹  5 / 12 ›
	// Rows  10 ▾    101–110 of 288    ‹ 11 / 29 ›
}

// Every look, on the third page of five.
func ExamplePaginatorStylesFor() {
	sc := style.Default().Scope
	for _, look := range nav.PaginatorLooks() {
		pages := nav.NewPaginator(5).Select(2).Styles(nav.PaginatorStylesFor(sc, look, style.Primary))
		fmt.Println(show(pages, 60, 1))
	}
	// Output:
	// ‹ prev  1  2  3  4  5  next ›
	// ○ ○ ● ○ ○
	//  ‹ 3 / 5 ›
}

// An editor's status bar. As it gets narrower, its segments are shortened,
// and those with the lowest weight are left out.
func ExampleStatusBar() {
	status := nav.NewStatusBar().Left(
		nav.Segment{Text: "NORMAL", Short: "N", Tone: style.Primary, Badge: true, Weight: 3},
		nav.Segment{Text: "main"},
		nav.Segment{Text: "nav/statusbar.go", Short: "statusbar.go", MinWidth: 12, Weight: 2},
	).Right(
		nav.Segment{Text: "Ln 142, Col 8", Short: "142:8", Weight: 1},
		nav.Segment{Text: "utf-8"},
	)
	for _, w := range []int{64, 48, 30} {
		fmt.Println(show(status, w, 1))
	}
	// Output:
	//  NORMAL  main │ nav/statusbar.go          Ln 142, Col 8 │ utf-8
	//  NORMAL  main │ nav/statusbar.go  142:8 │ utf-8
	//  N  statusbar.go        142:8
}

// Key hints on a status bar, from the bindings in effect. The hints give way
// before the other segments do.
func ExampleStatusBar_keyHints() {
	ui := bloom.New(bloom.WithFocusKeys(bloom.FocusKeyMap{}))
	hints := help.NewBar(ui)
	status := nav.NewStatusBar().
		Left(nav.Segment{Child: hints, MinWidth: 10}).
		Right(nav.Segment{Text: "3 services"})

	noop := func() tea.Cmd { return nil }
	page := bloom.Column(status).Keys(
		key.Do(key.New("app.open", "open", "enter"), noop),
		key.Do(key.New("app.filter", "filter", "/"), noop),
		key.Do(key.New("app.quit", "quit", "q").WithWeight(1), noop),
	)
	for _, w := range []int{50, 38} {
		fmt.Println(strings.TrimRight(ansi.Strip(ui.Render(w, 1, page)), " "))
	}
	// Output:
	//  enter open · / filter · q quit        3 services
	//  enter open · q quit · …   3 services
}

// The time left in a session, for a segment of a status bar.
func ExampleNewCountdown() {
	ttl := nav.NewCountdown(time.Now().Add(28*time.Minute + 30*time.Second))
	seg := nav.Segment{Text: "ttl " + ttl.Text()}
	if ttl.Left() < time.Hour {
		seg.Tone = style.Warning
	}
	fmt.Println(show(nav.NewStatusBar().Left(seg), 20, 1))
	// Output:
	//  ttl 28m
}

// Two panes, with a divider that the user can move.
func ExampleSplit() {
	files := bloom.Text("cmd/\ninternal/\ngo.mod").NoWrap()
	editor := bloom.Text("package main\n\nfunc main() {}").NoWrap()
	split := nav.NewSplit(files, editor).Start(0.4).Min(8, 12)
	fmt.Println(show(split, 31, 5))
	fmt.Println()

	// The ratio that the user chose, when the program runs again.
	split.SetRatio(0.5)
	fmt.Println(show(split, 31, 5))
	// Output:
	// cmd/        │package main
	// internal/   ┃
	// go.mod      ┃func main() {}
	//             ┃
	//             │
	//
	// cmd/           │package main
	// internal/      ┃
	// go.mod         ┃func main() {}
	//                ┃
	//                │
}

// A split in a pane of another one, for three panes.
func ExampleSplit_nested() {
	right := nav.NewSplit(bloom.Text("editor"), bloom.Text("terminal")).Stacked(true)
	split := nav.NewSplit(bloom.Text("files"), right).Start(0.3)
	fmt.Println(show(split, 31, 9))
	// Output:
	// files    │editor
	//          │
	//          │
	//          ┃
	//          ┃─────────━━━─────────
	//          ┃terminal
	//          │
	//          │
	//          │
}
