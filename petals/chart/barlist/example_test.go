// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/barlist"
	"github.com/charmbracelet/x/ansi"
)

var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

func Example() {
	m := barlist.New(
		barlist.Item{Text: "/healthz", Value: 6240},
		barlist.Item{Text: "/api/v2/orders", Value: 18420},
		barlist.Item{Text: "/api/v2/search", Value: 12904},
		barlist.Item{Text: "/login", Value: 220},
	).Top(3)
	fmt.Println(trim(bloom.New(noColor).Render(54, 4, m)))
	// Output:
	//   1  /api/v2/orders  ████████████████████████  18,420
	//   2  /api/v2/search  ████████████████▉         12,904
	//   3  /healthz        ████████▏                  6,240
	//   Show all 4 ▾
}

func ExampleModel_Look() {
	m := barlist.New(
		barlist.Item{Text: "Chrome", Value: 62},
		barlist.Item{Text: "Safari", Value: 21},
		barlist.Item{Text: "Firefox", Value: 9},
	).Look(barlist.Thin).Max(100).Format(func(v float64) string { return fmt.Sprintf("%.0f%%", v) })
	fmt.Println(trim(bloom.New(noColor).Render(40, 6, m)))
	// Output:
	//   1  Chrome                         62%
	//      ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
	//   2  Safari                         21%
	//      ▔▔▔▔▔▔▔
	//   3  Firefox                         9%
	//      ▔▔▔
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
