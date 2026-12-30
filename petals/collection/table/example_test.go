// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table_test

import (
	"fmt"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and trims the spaces at the ends of its
// lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

type fruit struct {
	Name   string
	Color  string
	Weight int
}

func fruits() []fruit {
	return []fruit{
		{"apple", "red", 180},
		{"banana", "yellow", 120},
		{"cherry", "red", 8},
		{"lime", "green", 60},
	}
}

func grams(f fruit) string { return strconv.Itoa(f.Weight) + "g" }

// Each column reads its value from a row, and defines its header, cells and
// footer.
func Example() {
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }),
		table.NewColumn("COLOR", func(f fruit) string { return f.Color }),
		table.NewColumn("WEIGHT", grams).Align(lipgloss.Right).Footer(func(rows []fruit) string {
			n := 0
			for _, f := range rows {
				n += f.Weight
			}
			return strconv.Itoa(n) + "g"
		}),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits()).Footer(true)
	fmt.Println(show(t, 36, 9))
	// Output:
	//   NAME    COLOR   WEIGHT
	// ───────────────────────────────────
	// ▎ apple   red       180g
	//   banana  yellow    120g
	//   cherry  red         8g
	//   lime    green      60g
	//
	// ───────────────────────────────────
	//   4 rows            368g
}

// A column sorts by its values, or by a comparison of its own. The header
// marks the column the rows are sorted by.
func ExampleModel_SortBy() {
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }).Sortable(),
		table.NewColumn("WEIGHT", grams).Align(lipgloss.Right).Sort(func(a, b fruit) int {
			return a.Weight - b.Weight
		}),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits())
	t.SortBy(1, true)
	fmt.Println(show(t, 24, 6))
	// Output:
	//   NAME    WEIGHT ▼
	// ───────────────────────
	// ▎ apple       180g
	//   banana      120g
	//   lime         60g
	//   cherry        8g
}

// When the columns don't fit, those that can collapse are left out first.
func ExampleColumn_Collapse() {
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }),
		table.NewColumn("COLOR", func(f fruit) string { return f.Color }).Collapse(1),
		table.NewColumn("WEIGHT", grams).Align(lipgloss.Right),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits())
	fmt.Println(show(t, 20, 6))
	// Output:
	//   NAME    WEIGHT
	// ───────────────────
	// ▎ apple     180g
	//   banana    120g
	//   cherry      8g
	//   lime       60g
}

// Each group of rows goes under a heading, in the order the groups first
// appear.
func ExampleModel_GroupBy() {
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }),
		table.NewColumn("WEIGHT", grams).Align(lipgloss.Right),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits()).
		GroupBy(func(f fruit) string { return f.Color })
	fmt.Println(show(t, 24, 9))
	// Output:
	//     NAME    WEIGHT
	// ───────────────────────
	//   ▾ red · 2
	// ▎   apple     180g
	//     cherry      8g
	//   ▾ yellow · 1
	//     banana    120g
	//   ▾ green · 1
	//     lime       60g
}

// Rows can have other rows inside them, which the first column draws as a
// tree.
func ExampleModel_Children() {
	inside := map[string][]fruit{
		"citrus": {{"lime", "green", 60}, {"orange", "orange", 140}},
		"berry":  {{"cherry", "red", 8}},
	}
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }),
		table.NewColumn("COLOR", func(f fruit) string { return f.Color }),
	).Key(func(f fruit) string { return f.Name }).
		Children(func(f fruit) []fruit { return inside[f.Name] }).
		Guides(collection.GuideRounded).
		SetRows([]fruit{{Name: "citrus"}, {Name: "berry"}, {Name: "apple", Color: "red"}})
	t.SetExpanded("citrus", true)
	fmt.Println(show(t, 24, 7))
	// Output:
	//   NAME        COLOR
	// ───────────────────────
	// ▎ ▾ citrus
	//   ├── lime    green
	//   ╰── orange  orange
	//   ▸ berry
	//     apple     red
}

// Rows can open to show more than their columns have room for.
func ExampleModel_Detail() {
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }),
		table.NewColumn("WEIGHT", grams).Align(lipgloss.Right),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits()).
		Openable(func(f fruit) bool { return f.Weight > 50 }).
		Detail(func(f fruit) bloom.Child {
			return bloom.Text("A " + f.Color + " fruit.\nTen weigh " + strconv.Itoa(f.Weight*10) + "g.")
		}).Open("banana", true)
	fmt.Println(show(t, 26, 8))
	// Output:
	//     NAME    WEIGHT
	// ─────────────────────────
	// ▎ ▸ apple     180g
	//   ▾ banana    120g
	//   │ A yellow fruit.
	//   │ Ten weigh 1200g.
	//     cherry      8g
	//   ▸ lime       60g
}

// With a cell cursor, e edits the cell. Enter hands the new value to the
// program, which stores it.
func ExampleModel_Edit() {
	rows := fruits()
	t := table.New(
		table.NewColumn("NAME", func(f *fruit) string { return f.Name }),
		table.NewColumn("COLOR", func(f *fruit) string { return f.Color }).Editable(nil),
	).Key(func(f *fruit) string { return f.Name }).Cursor(table.CursorCell)
	ptrs := make([]*fruit, len(rows))
	for i := range rows {
		ptrs[i] = &rows[i]
	}
	t.SetRows(ptrs).SetCursorColumn(1)
	t.OnEdit(func(e table.EditMsg[*fruit]) tea.Cmd {
		e.Row.Color = e.Value
		t.Refresh()
		return nil
	})
	t.HandleKey(tea.KeyPressMsg{Code: 'e', Text: "e"}, nil)
	for _, r := range "-green" {
		t.HandleKey(tea.KeyPressMsg{Code: r, Text: string(r)}, nil)
	}
	t.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	fmt.Println(rows[0].Color)
	// Output:
	// red-green
}

// With its own scrollbar hidden, the table reports where its rows are
// scrolled to, so the program can show that its own way.
func ExampleModel_Scrolled() {
	t := table.New(
		table.NewColumn("NAME", func(f fruit) string { return f.Name }),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits()).HideScrollbar(true)
	ui := bloom.New()
	ui.Render(20, 4, t)
	t.ScrollTo(2, ui.Frame())
	ui.Render(20, 4, t)
	if v, ok := t.Scrolled(ui.Frame()); ok {
		fmt.Printf("rows %d-%d of %d\n", v.First+1, v.First+v.Visible, v.Count)
	}
	// Output:
	// rows 3-4 of 4
}

// A program can draw the table its own way, from its parts. The table still
// sorts, selects, scrolls and handles its keys. The handlers of each part
// make it work with the mouse.
func ExampleModel_Parts() {
	t := table.New(
		table.NewColumn("name", func(f fruit) string { return f.Name }).Sortable(),
		table.NewColumn("weight", grams).Align(lipgloss.Right).
			Sort(func(a, b fruit) int { return a.Weight - b.Weight }),
	).Key(func(f fruit) string { return f.Name }).SetRows(fruits()).SortBy(1, true)

	plain := lipgloss.NewStyle()
	view := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p := t.Parts(ctx, table.Sizes{Gutter: 3, Gap: 2, Sort: 1})
		titles := p.Line(nil, nil, func(h table.Header[fruit]) bloom.Child {
			title := h.Title
			if h.Sorted {
				title += map[bool]string{false: "↑", true: "↓"}[h.Desc]
			}
			return bloom.Text(title).Style(plain.Align(h.Align)).On(h.Handlers()...)
		})
		rows := p.Rows(func(r table.Row[fruit]) bloom.Child {
			mark := ""
			if r.Cursor {
				mark = "=>"
			}
			return p.Line(bloom.Text(mark), bloom.Text("·"), func(h table.Header[fruit]) bloom.Child {
				c := r.Cell(h.Column)
				return bloom.Text(c.Value).Style(plain.Align(h.Align)).On(c.Handlers()...)
			})
		})
		return p.Box(plain, bloom.Column(bloom.Fixed(1, titles), bloom.Fill(rows)))
	})
	fmt.Println(show(view, 24, 5))
	// Output:
	//    name    weight↓
	// => apple ·    180g
	//    banana·    120g
	//    lime  ·     60g
	//    cherry·      8g
}
