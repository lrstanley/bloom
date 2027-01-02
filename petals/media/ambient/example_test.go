// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient_test

import (
	"fmt"
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/media/ambient"
	"github.com/charmbracelet/x/ansi"
)

// show prints c as it's drawn without colors, where a scene is made of characters.
func show(w, h int, c bloom.Child) {
	t := style.New(style.Derive(style.Colors{}, style.DepthNone))
	lines := strings.Split(ansi.Strip(bloom.New(bloom.WithTheme(t)).Render(w, h, c)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	fmt.Println(strings.Join(lines, "\n")) //nolint:forbidigo // the output is what's tested
}

// A tree in full bloom, without colors.
func Example() {
	show(64, 20, ambient.New(ambient.Blossom))
	// Output:
	//            ==
	//       -*#+%%@@@@@#@@@%.-%*:
	//       *@@@@@@@@@@@@@@@@%@@@
	//         @@@@@@@@@@@@@@@@@@@+%%%+
	//   +%@%=.#@@@@@@@@@@@@@@@@@@@@@#%+:
	//  .%@@@%#==%%#@@@@@@@@@@@@@@@@@@@@%+
	//  #%%#@@@@%%@++@@@@@@@@*@@%@@@@@@%+
	//  +@@@@@@@@@@@@@##@@@@@%*%@@@@@@@@#:
	//   -%%%@@@@%@@@@- :@@@=   @@%#%@%%=    =.
	//    --*%+:%%=+#+%=-=@*     :.- :            :+        -
	//       :%@@#: .=.@%#-        =        :     -         .
	//       =#%@@=   -@#         +:                 =     =.
	//          +-    %@.
	//                @@         .       :                 =
	// :::::::        @@         :  :    =       -:::::::::::::+::::::+
	// :::::::*::*##*###---#---**:#:*:*:*:*::::#::*:*::::::#::+::+:::::
}

// The scene fades out around what's in front of it.
func ExampleBackdrop_Behind() {
	back := ambient.New(ambient.Plasma).Strength(1)
	show(56, 13, back.Behind(bloom.Text("Nothing here yet")))
	// Output:
	// :::::::::::::::::::--=++*#%%@@@@@@%%#*+==--::::::---====
	// ::::::::::::::::::--==+*##%@@@@@@%%#*+==-::::::---===+++
	// :::::::::::::::::--==++*#%%@@@@@%%#*+==--:::::---==+++**
	// :::::::::::::::::----==++**####**++==---::::::--==+++***
	// ::::::::::::::::::...:::::------::::..::::::::--==+++***
	// ::::::::::::::::..                    ...:::::--===+++**
	// ----::::::::--::.   Nothing here yet   ..:::::---===++++
	// ==-------------::.                    ..:::::::----===++
	// +====------------:::::::::------:::::::::::::::::-----==
	// *+++====-----========+++***#####***++====--:::::::::----
	// #**+++===========+++**##%%@@@@@@@@%%#**+==---:::::::::::
	// %##**++++=======+++***##%%@@@@@@@@@%%#**++==---:::::::::
	// %%###***+++++++++++***###%%@@@@@@@@@%%##**++==-----:::::
}

// A scene of the program's own is a function that returns the light of a pixel.
func ExampleBackdrop_Field() {
	rings := func(x, y, w, h int, t float64) (amount, hue float64) {
		d := math.Hypot(float64(x-w/2), float64(y-h/2))
		return 0.5 + 0.5*math.Sin(d/2-t*2), d / float64(w)
	}
	show(40, 10, ambient.New(ambient.Plasma).Field(rings))
	// Output:
	// %@@@%*=:.   .-=+*#%%%%%#*+=-.   .:=*%@@@
	// @@@%*=:   .-+*%@@@@@@@@@@@%*+-.   :=*%@@
	// @@%*=:   .-*#@@@@%%###%%@@@@#*-.   :=*%@
	// @@#+-.  .-+#@@@%#+--:--+#%@@@#+-.  .-+#@
	// @@#=:   :=*%@@%*=:     :=*%@@%*=:   :=#@
	// @%#=:   :=#@@@%*-.     .-*%@@@#=:   :=#%
	// @@#+:   .=*%@@@#+-:. .:-+#@@@%*=.   :+#@
	// @@%*-.   :=#%@@@%#*+++*#%@@@%#=:   .-*%@
	// @@@#+-.  .:=*%@@@@@@@@@@@@@%*=:.  .-+#@@
	// %@@@#+-.   .-=*#%@@@@@@@%#*=-.   .-+#@@@
}
