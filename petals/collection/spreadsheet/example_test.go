// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/spreadsheet"
	"github.com/charmbracelet/x/ansi"
)

func budget() *spreadsheet.Sheet {
	return spreadsheet.NewSheet(
		[]string{"Item", "Each", "Count", "Cost"},
		[]string{"Lamp", "24.5", "2", "=B2*C2"},
		[]string{"Chair", "120", "4", "=B3*C3"},
		[]string{"Total", "", "", "=SUM(D2:D3)"},
	)
}

func Example() {
	v := spreadsheet.New(budget()).Title("budget").Boxed(true).Freeze(1, 1).Go(spreadsheet.At("D4"))
	fmt.Println(trim(bloom.New().Render(52, 9, v)))
	// Output:
	// ╭─ budget ─────────────────────────────────────────╮
	// │ D4    fx =SUM(D2:D3)                             ┃
	// │     │    A     │    B     │    C     │    D      │
	// │─────┼──────────┼──────────┼──────────┼───────────│
	// │   1 │ Item     │     Each │    Count │     Cost  │
	// │   2 │ Lamp     │     24.5 │        2 │       49  │
	// │   3 │ Chair    │      120 │        4 │      480  │
	// │   4 │ Total    │          │          │      529  │
	// ╰──────────────────────────────────────────────────╯
}

func ExampleView_Look() {
	v := spreadsheet.New(budget()).Look(spreadsheet.Zebra).HideBar(true).HideStatus(true).HideScrollbar(true)
	fmt.Println(trim(bloom.New().Render(46, 5, v)))
	// Output:
	//          A         B         C         D     E
	//    1  Item      Each      Count     Cost
	//    2  Lamp          24.5         2        49
	//    3  Chair          120         4       480
	//    4  Total                              529
}

func ExampleView_Select() {
	d2, d3 := spreadsheet.At("D2"), spreadsheet.At("D3")
	v := spreadsheet.New(budget()).Select(spreadsheet.Range{From: d2, To: d3})
	s := v.Stats()
	fmt.Println(v.Selection(), s.Sum, s.Avg())
	// Output: D2:D3 529 264.5
}

// A sheet can be used without a view, too.
func ExampleSheet() {
	s := budget()
	total := spreadsheet.At("D4")
	fmt.Println(s.Text(total), "is", s.Value(total))
	s.Set(spreadsheet.At("C2"), "10")
	fmt.Println(s.Text(total), "is", s.Value(total))
	// Output:
	// =SUM(D2:D3) is 529
	// =SUM(D2:D3) is 725
}

// A program can have functions of its own for formulas.
func ExampleSheet_Func() {
	s := budget().Func("vat", func(args []spreadsheet.Arg) spreadsheet.Value {
		if len(args) != 1 {
			return spreadsheet.Fail("#VALUE!", "VAT takes a price")
		}
		price, err := args[0].Value().Float()
		if err != nil {
			return spreadsheet.Value{Kind: spreadsheet.Failed, Err: err}
		}
		return spreadsheet.NumberOf(price * 0.2)
	})
	s.Set(spreadsheet.At("E4"), "=VAT(D4)")
	fmt.Println(s.Value(spreadsheet.At("E4")))
	// Output: 105.8
}

func ExampleView_Format() {
	v := spreadsheet.New(budget()).HideBar(true).HideStatus(true).HideScrollbar(true).Freeze(0, 1)
	// Two digits after the point, but not for a count.
	money, count := spreadsheet.Decimals(2, ","), spreadsheet.Decimals(0, ",")
	v.Format(func(at spreadsheet.Ref, n float64) string {
		if at.Col == 2 {
			return count(at, n)
		}
		return money(at, n)
	})
	fmt.Println(trim(bloom.New().Render(50, 6, v)))
	// Output:
	//      │    A     │    B     │    C     │    D
	// ─────┼──────────┼──────────┼──────────┼───────────
	//    1 │ Item     │     Each │    Count │     Cost
	//    2 │ Lamp     │    24.50 │        2 │    49.00
	//    3 │ Chair    │   120.00 │        4 │   480.00
	//    4 │ Total    │          │          │   529.00
}

// trim returns s without styles and the spaces at the end of its lines.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
