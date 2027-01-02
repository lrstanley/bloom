// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/world"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The examples have no colors, so that the countries are shaded by their values.
var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

func show(w, h int, c bloom.Child) string {
	lines := strings.Split(ansi.Strip(bloom.New(noColor).Render(w, h, c)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func Example() {
	users := world.New(
		world.Country{Code: "US", Value: 4200},
		world.Country{Code: "BR", Value: 2600},
		world.Country{Code: "DE", Value: 1800},
		world.Country{Code: "IN", Value: 3900},
		world.Country{Code: "AU", Value: 700},
	).Caption("users")
	fmt.Println(show(70, 18, users))
	// Output:
	//                 · ··············            ···      ·
	//           ·····················      ··      ·  · ··········  ··
	// ··██████··········· ··· ········     ·································
	//    █████················ ··      ·· ·································
	//           ···············        ···▒▒·························
	//           ███████████            ······························
	//            █████████            ·················██········ ·
	//              ··· ·   ·         ·················████······
	//                ···· ··         ···············   ██   ··  ·
	//                     ····▓       ·············         · ·· ·
	//                    ··▓▓▓▓▓▓▓▓        ······           ····· ····
	//                     ··▓▓▓▓▓▓         ······ ·              ░░░░
	//                      ····▓▓          ····· ··            ░░░░░░░░
	//                      ····▓            ···                ░░░░░░░░
	//                     ····                                      ░░     ·
	//                     ··                                             ·
	//
	// users  0 ░░░░▒▒▒▒▓▓▓▓████ 4200
}

// Places have their names beside them, and an arc goes the shortest way from one to the other.
func ExampleModel_SetArcs() {
	frankfurt, virginia := world.Point{Lat: 50.1, Lon: 8.7}, world.Point{Lat: 39, Lon: -77.5}
	m := world.New().SetPlaces(
		world.Place{Point: frankfurt, Text: "fra"},
		world.Place{Point: virginia, Text: "iad"},
	).SetArcs(world.Arc{From: virginia, To: frankfurt}).
		ZoomTo(world.Point{Lat: 45, Lon: -35}, 2.5)
	fmt.Println(show(64, 14, m))
	// Output:
	// ··················     ···············                 ······
	// ············· ·······   ············ ····           ············
	// ····················     ·····       ····        ···············
	// ········     ········      ··               ··   ······ ········
	// ············ ··········      ⢀⣀⣀⣀⠤⠤⠤⠤⠤⠤⠤⠤⣀⣀⣀⣀··   ··············
	// ······················⢀⣀⠤⠒⠒⠉⠉⠁             · ⠉⠉⠑⠒⠤●·fra·········
	// ··················⣀⠤⠒⠊⠁··                    ···················
	// ···············⣀⠔⠊⠁·                       ················ ····
	// ·············●⠊iad                         ····   · ····· ······
	// ···············                            ·········       · ···
	// ·············                             ······················
	// ······     ··                           ························
	//  ·····   · ···                          ························
	//   ········   ····                       ························
}

// A globe shows half of the earth, with a place in the middle.
func ExampleModel_Look() {
	m := world.New(world.Country{Code: "EG", Value: 3}, world.Country{Code: "ZA", Value: 1}).
		Look(world.Globe).ZoomTo(world.Point{Lat: 10, Lon: 20}, 1).Legend(false)
	fmt.Println(show(40, 20, m))
	// Output:
	//            ⣀⡠⠔⠒⠊⠉⠉⠉⠉⠉⠉⠉⠉⠑⠒⠢⢄⣀
	//         ⣀⠔⠉····    ··········⠉⠢⣀
	//       ⡠⠋·     ·· ···············⠙⢄
	//     ⡤⠊         ···················⠑⢤
	//   ⢀⠜        ························⠣⡀
	//  ⢠⠋         ······· · ···············⠙⡄
	// ⢀⠎        ············██··············⠱⡀
	// ⡸        ·············███·······  ··· ·⢇
	// ⡇       ························   ··  ⢸
	// ⡇       ······················      ·· ⢸
	// ⡇        ·····················         ⢸
	// ⡇···            ·············          ⢸
	// ⢱···            ···········            ⡎
	// ⠈⢆··             ··········  ·        ⡰⠁
	//  ⠘⡄·             ·············       ⢠⠃
	//   ⠈⢢              ····▒▒·  ··       ⡔⠁
	//     ⠓⢄             ▒▒▒▒▒          ⡠⠚
	//       ⠑⣄                        ⣠⠊
	//         ⠉⠢⣄                  ⣀⠔⠉
	//            ⠉⠑⠢⠤⢄⣀⣀⣀⣀⣀⣀⣀⣀⡠⠤⠔⠊⠉
}

func ExampleModel_OnActivate() {
	m := world.New(world.Country{Code: "NL", Value: 12}).OnActivate(func(e world.ActivateMsg) tea.Cmd {
		fmt.Println("open", e.Country.Name)
		return nil
	})
	m.Focus()
	m.SetCursor("nl")
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Output:
	// open Netherlands
}

func ExampleFind() {
	c, ok := world.Find("nld")
	fmt.Println(c.Name, c.Code, ok)
	// Output:
	// Netherlands NL true
}
