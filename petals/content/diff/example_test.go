// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/diff"
	"github.com/charmbracelet/x/ansi"
)

const before = `package main

import "fmt"

func main() {
	name := "world"
	fmt.Println("hello", name)
}
`

const after = `package main

import "fmt"

func main() {
	name := "bloom"
	name += "!"
	fmt.Println("hello", name)
}
`

func Example() {
	v := diff.New(diff.Compare("main.go", "main.go", before, after)).
		Actions(diff.Stage(), diff.Revert()).Boxed(true)
	fmt.Println(trim(bloom.New().Render(64, 12, v)))
	// Output:
	// ╭─ main.go ──────────────────────────────────────────── +2 −1 ─╮
	// │ ⋯ 2 unchanged lines                                          │
	// │▎▾ @@ -3,6 +3,7 @@ func main()              stage s  revert r │
	// │  3  3   import "fmt"                                         │
	// │  4  4                                                        │
	// │  5  5   func main() {                                        │
	// │  6    -     name := "world"                                  │
	// │     6 +     name := "bloom"                                  │
	// │     7 +     name += "!"                                      │
	// │  7  8       fmt.Println("hello", name)                       │
	// │  8  9   }                                                    │
	// ╰──────────────────────────────────────────────────────────────╯
}

func Example_split() {
	v := diff.New(diff.Compare("main.go", "main.go", before, after)).Mode(diff.Split)
	fmt.Println(trim(bloom.New().Render(76, 11, v)))
	// Output:
	// main.go                                                                +2 −1
	//  ⋯ 2 unchanged lines
	// ▎▾ @@ -3,6 +3,7 @@ func main()
	//   3   import "fmt"                   │  3   import "fmt"
	//   4                                  │  4
	//   5   func main() {                  │  5   func main() {
	//   6 -     name := "world"            │  6 +     name := "bloom"
	//                                      │  7 +     name += "!"
	//   7       fmt.Println("hello", name) │  8       fmt.Println("hello", name)
	//   8   }                              │  9   }
	//                                      │
}

// The patch of one hunk is what git apply needs to stage it.
func ExampleFile_Patch() {
	f := diff.CompareContext("main.go", "main.go", before, after, 1)
	fmt.Print(f.Patch(0))
	// Output:
	// diff --git a/main.go b/main.go
	// --- a/main.go
	// +++ b/main.go
	// @@ -5,3 +5,4 @@ func main()
	//  func main() {
	// -	name := "world"
	// +	name := "bloom"
	// +	name += "!"
	//  	fmt.Println("hello", name)
}

func ExampleParse() {
	files, err := diff.Parse(`diff --git a/old.txt b/new.txt
similarity index 90%
rename from old.txt
rename to new.txt
--- a/old.txt
+++ b/new.txt
@@ -1,2 +1,3 @@
 one
-two
+2
+3
`)
	if err != nil {
		fmt.Println(err)
		return
	}
	for i := range files {
		added, removed := files[i].Stat()
		fmt.Printf("%s: %s, +%d -%d\n", files[i].Name(), files[i].Status(), added, removed)
	}
	// Output:
	// new.txt: renamed, +2 -1
}

// trim returns s without styles and the spaces at the end of its lines.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
