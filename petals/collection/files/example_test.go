// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files_test

import (
	"fmt"
	"os"
	"strings"
	"testing/fstest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/files"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show gives m what cmd reads, as a program does, and draws it without styles.
func show(m *files.Model, cmd tea.Cmd, w, h int) string {
	var run func(cmd tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}
		default:
			next, _ := m.Update(msg, bloom.Solve(w, h, m))
			run(next)
		}
	}
	run(cmd)
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, m)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// site is a filesystem in memory. An [embed.FS] or a [zip.Reader] works the same.
var site = fstest.MapFS{
	"site/index.html":     {Data: []byte("<h1>Hello</h1>\n"), Mode: 0o644},
	"site/style.css":      {Data: []byte("h1 { color: teal }\n"), Mode: 0o644},
	"site/img/logo.svg":   {Data: []byte("<svg/>\n"), Mode: 0o644},
	"site/posts/first.md": {Data: []byte("# First\n"), Mode: 0o644},
	"notes.txt":           {Data: []byte("todo\n"), Mode: 0o644},
}

// The columns are the parent, the current directory, and what's under the
// cursor.
func Example() {
	m := files.New(site).At("site")
	fmt.Println(show(m, m.Init(), 90, 6))
	// Output:
	//  / › site                                              ★ bookmarks  z jump  . hidden off
	// ▎ ▸ site/          │▎ ▸ img/                        │  ◇ logo.svg                     7 B
	//   ○ notes.txt  5 B │  ▸ posts/                      │
	//                    │  ◆ index.html            15 B  │
	//                    │  ◆ style.css             19 B  │
	//                    │                                │
}

// A picker for a dialog is a single column. Here it takes only web pages, and
// says why it doesn't take the others.
func ExampleModel_Reject() {
	m := files.New(site).At("site").Look(files.Single).
		Reject(func(e files.Entry) string {
			if e.IsDir() || strings.HasSuffix(e.Name, ".html") {
				return ""
			}
			return "not a page"
		}).
		OnPick(func(msg files.PickMsg) tea.Cmd {
			fmt.Println("picked", msg.Entries[0].Path)
			return nil
		})
	fmt.Println(show(m, m.Init(), 44, 6))
	fmt.Println(show(m, m.Reveal("site/index.html"), 44, 6) != "")
	m.Pick()
	// Output:
	//  / › site              ★ bookmarks  z jump
	// ▎ ▸ img/
	//   ▸ posts/
	//   ◆ index.html                        15 B
	//   ◆ style.css  ⊘ not a page           19 B
	//
	// true
	// picked site/index.html
}

// The icons can come from an icon font, looked up by the entry's name.
func ExampleModel_Icons() {
	m := files.New(site).At("site").Look(files.Single).
		Icons(func(e files.Entry) (string, style.Tone) {
			if e.IsDir() {
				return "D", style.Primary
			}
			return "F", style.Neutral
		})
	fmt.Println(show(m, m.Init(), 44, 5))
	// Output:
	//  / › site              ★ bookmarks  z jump
	// ▎ D img/
	//   D posts/
	//   F index.html                        15 B
	//   F style.css                         19 B
}

// DiskOf gives a browser of the whole disk, starting in a directory. Path turns
// what's picked into a path for the os package.
func ExampleDiskOf() {
	disk, at, err := files.DiskOf(os.TempDir())
	if err != nil {
		panic(err)
	}
	m := files.New(disk.FS()).Root(string(disk)).At(at)
	fmt.Println(disk.Path(m.Dir()) == os.TempDir())
	// Output: true
}

// An [os.Root] keeps the user in one directory. Neither ".." nor a symbolic link
// leads out of it.
func ExampleNew_confined() {
	root, err := os.OpenRoot(".")
	if err != nil {
		panic(err)
	}
	defer root.Close()
	m := files.New(root.FS()).Root("project").At("../../etc")
	fmt.Println(m.Dir())
	// Output: etc
}

// Text from a file, or a name, can hold escape sequences. Clean makes them
// visible, and harmless.
func ExampleClean() {
	fmt.Println(files.Clean("invoice\u202efdp.exe"))
	fmt.Println(files.Clean("\x1b[2Jgone?"))
	// Output:
	// invoice<U+202E>fdp.exe
	// ␛[2Jgone?
}
