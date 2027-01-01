// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"strings"
	"time"
)

// Readme is the document that is open when the desktop starts.
const Readme = "README.md"

// NotesFile is the file that the notes app opens.
const NotesFile = "notes.txt"

// written is when the files on a new disk were last modified.
var written = time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC)

// docs holds the text of each file on a new disk.
var docs = map[string]string{
	Readme: `# desktop

Every window here is a **layer** of one bloom overlay. Its place and size are a
rectangle in the model, so a window stays wherever it's dropped.

> [!TIP]
> Right click anything for its menu: a title bar, a button on the taskbar, a
> file, an icon, or the wallpaper.

## Windows

Drag a title bar to move a window, and the ◢ in its corner to resize it. Against
the left or right edge of the screen it snaps to that half, and against the top
it fills the desktop, as it does with a double click on its title.

| Key | What it does |
| --- | --- |
| tab | next window |
| arrows | move the window, or resize it with shift |
| f, m, w | maximize, minimize, close |
| shift+f10 | the window's menu |
| 1 to 6 | open an app |
| q | log out |

An editor or a terminal takes these keys while you type in it. Press ` + "`ctrl+\\`" + `
to give them back to the desktop, and enter to type again.

## Files

The disk is in memory, so change what you like. What's typed is saved at once,
and shows wherever else the file is open. Some to start with:

- [todo.md](todo.md), what's left to do
- [poems/haiku.txt](poems/haiku.txt), about windows
- [src/hello.go](src/hello.go), a program with its colors
`,
	"todo.md": `# To do

- [x] drag windows by their title bars
- [x] keep them where they are dropped
- [x] snap to the edges of the screen
- [x] give everything a menu
- [ ] water the plants
- [ ] write a window manager in a terminal
`,
	NotesFile: `Anything typed here is kept until the desktop shuts down.

`,
	"poems/haiku.txt": `windows drift and stack
a title bar, held and moved
the cells remember

dropped against the edge
half the screen is suddenly
all that it needs
`,
	"poems/lorem.txt": strings.Repeat(
		"Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua.\n", 24),
	"src/hello.go": `package main

import "fmt"

// petals are what a flower is made of.
var petals = []string{"❀", "✿", "❁"}

func main() {
	for i, p := range petals {
		fmt.Printf("%d: hello, %s\n", i+1, p)
	}
}
`,
	"src/bloom.sh": `#!/bin/sh
# Opens a flower, slowly.
for petal in "·" "✿" "❀"; do
	printf '\r%s' "$petal"
	sleep 1
done
echo
`,
}
