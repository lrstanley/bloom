// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
)

// TestMain turns off Go workspaces, so that testdata's module loads on its
// own. If the repository is in a workspace, the workspace doesn't list that
// module.
func TestMain(m *testing.M) {
	if err := os.Setenv("GOWORK", "off"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestAnalyze(t *testing.T) {
	t.Parallel()

	prog, err := analyze("testdata/notes")
	if err != nil {
		t.Fatal(err)
	}
	if len(prog.roots) != 1 || prog.roots[0].qualified() != "main.main" {
		t.Fatalf("roots = %v, want only main.main", prog.roots)
	}
	find := func(name string) *fn {
		for _, f := range prog.all {
			if f.qualified() == name {
				return f
			}
		}
		t.Fatalf("no function %s", name)
		return nil
	}

	// An interface method calls its implementations.
	iface := find("render.Renderer.Render")
	if got := names(iface.calls); got != "Text.Render JSON.Render" && got != "JSON.Render Text.Render" {
		t.Errorf("Renderer.Render calls %q", got)
	}
	// Callees are listed in the order they first appear, with their call
	// sites.
	add := find("main.add")
	if got, want := names(add.calls), "Join New Store.Add tagsIn Println Store.Save"; got != want {
		t.Errorf("add calls %q, want %q", got, want)
	}
	tags := find("main.tagsIn")
	s := add.sites[tags][0]
	if line := add.src[s.line]; line[s.col:s.col+s.n] != "tagsIn" {
		t.Errorf("site of tagsIn is %q", line[s.col:s.col+s.n])
	}
	// The shortest path to wrap starts at main and goes through the functions
	// that lead to it. After the first index, which is a root, each one is an
	// index into the calls of the function before it.
	path := prog.pathTo(find("render.wrap"))
	var route []string
	var at *fn
	for k, i := range path {
		if k == 0 {
			at = prog.roots[i]
		} else {
			at = at.calls[i]
		}
		route = append(route, at.qualified())
	}
	if got, want := strings.Join(route, " "), "main.main main.run main.find render.Text.Render render.wrap"; got != want {
		t.Errorf("path to wrap = %q, want %q", got, want)
	}
}

// TestAnalyzeUntrusted checks two kinds of source that could mislead golens.
// A line directive changes the line numbers the parser reports, but lines
// must be the file's own. Control characters must not reach the terminal.
func TestAnalyzeUntrusted(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := "package main\n\n//line generated.go:100\n\n// main says \x1b]0;hi\x07 hello.\r\nfunc main() { helper() }\n\nfunc helper() {}\n"
	for name, s := range map[string]string{"go.mod": "module example.com/untrusted\n\ngo 1.25\n", "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prog, err := analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	main := prog.roots[0]
	if main.line != 5 || len(main.calls) != 1 || main.sites[main.calls[0]][0].line != 1 {
		t.Errorf("main at line %d, calls %v at %v", main.line, main.calls, main.sites)
	}
	for _, s := range append(main.src, main.doc) {
		if strings.ContainsAny(s, "\x1b\x07\r") {
			t.Errorf("control characters in %q", s)
		}
	}
}

func names(fs []*fn) string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.name
	}
	return strings.Join(out, " ")
}

func TestGoLens(t *testing.T) {
	t.Parallel()

	h := steep.NewHarness(t, newModel("testdata/notes"), demo.Options("golens", 110, 30, effects.Mouse())...)
	h.Wait("example.com/notes").Wait("run").Sleep(demo.Hold(900 * time.Millisecond))
	step := func(key string) { h.Key(key).Sleep(demo.Hold(280 * time.Millisecond)) }

	// Walk into run, whose callees open beside it, and down to add.
	step("right")
	step("down")
	step("right")
	h.Wait("parseArgs splits")
	for range 5 {
		step("down")
	}
	h.Wait("add saves a note")
	step("right")
	h.Wait("tagsIn")
	step("down")
	step("down")
	step("right")
	h.Wait("normalize").Sleep(400 * time.Millisecond)

	// A click selects a function anywhere in the tree.
	h.Locate(reel.Contains("normalize")).Offset(2, 0).LeftClick().Wait("normalize sorts tags").Sleep(demo.Hold(600 * time.Millisecond))
	step("left")
	step("left")
	h.Wait("add saves a note")

	// Open the code view, which marks each call of the selected callee, then
	// walk into a callee and back out.
	h.Key("enter").Wait("Called by").Sleep(demo.Hold(700 * time.Millisecond))
	for range 3 {
		step("down")
	}
	h.Key("enter").Wait("CutPrefix").Sleep(demo.Hold(800 * time.Millisecond))
	h.Key("left").Wait("strings.Join(args").Sleep(demo.Hold(700 * time.Millisecond))
	step("tab")
	h.Key("esc").WaitNot("Called by").Sleep(demo.Hold(600 * time.Millisecond))

	// Search jumps to any function by the shortest path from main. The query
	// can be a function's name alone, or include its package.
	h.Key("/").Sleep(demo.Hold(300 * time.Millisecond))
	h.Type("render.wrap", reel.Delay(120*time.Millisecond)).Wait("example.com/notes/render").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("enter").Wait("wrap breaks s").Sleep(1200 * time.Millisecond)
	h.WaitSettle().AssertSnapshot()

	h.Key("q")
	h.WaitFinished()
}
