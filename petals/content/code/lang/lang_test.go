// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code/syntax"
	"getsteep.dev/steep/snapshot"
)

// marked returns text with each token as «kind:text».
func marked(l *Language, text string) string {
	var out strings.Builder
	var state syntax.State
	var tokens []syntax.Token
	for line := range strings.SplitSeq(text, "\n") {
		tokens, state = l.Line(state, line, tokens[:0])
		at := 0
		for _, t := range tokens {
			out.WriteString(line[at:t.Start])
			fmt.Fprintf(&out, "«%s:%s»", t.Kind, line[t.Start:t.End])
			at = t.End
		}
		out.WriteString(line[at:] + "\n")
	}
	return out.String()
}

// TestSamples has a file for each language in testdata/samples.
func TestSamples(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("testdata/samples/*")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[*Language]bool{Text: true}
	for _, path := range files {
		data, failed := os.ReadFile(path)
		if failed != nil {
			t.Fatal(failed)
		}
		l := For(strings.TrimSuffix(path, ".sample")) // for names that mean something to other tools
		seen[l] = true
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, marked(l, strings.TrimSuffix(string(data), "\n")))
		})
	}
	for _, l := range All() {
		if !seen[l] {
			t.Errorf("there's no sample of %s", l.Name)
		}
	}
}

// check fails if the tokens of line aren't in order and in it, or if reading it again gives
// something else.
func check(t *testing.T, l *Language, prev syntax.State, line string) syntax.State {
	t.Helper()
	tokens, state := l.Line(prev, line, nil)
	at := 0
	for _, tok := range tokens {
		if tok.Start < at || tok.End <= tok.Start || tok.End > len(line) || tok.Kind == syntax.Plain {
			t.Fatalf("%s: from %x, the tokens of %q are wrong: %v", l.Name, prev, line, tokens)
		}
		at = tok.End
	}
	again, same := l.Line(prev, line, nil)
	if same != state || !reflect.DeepEqual(tokens, again) {
		t.Fatalf("%s: from %x, %q isn't always read the same", l.Name, prev, line)
	}
	return state
}

func FuzzLine(f *testing.F) {
	files, _ := filepath.Glob("testdata/samples/*")
	for i, l := range All() {
		f.Add(i, uint64(0), "\"\\")
		f.Add(i, uint64(1), "<<A 'b' ${ /*")
		f.Add(i, ^uint64(0), "a: |")
		for _, path := range files {
			if For(strings.TrimSuffix(path, ".sample")) == l {
				data, _ := os.ReadFile(path)
				f.Add(i, uint64(0), string(data))
			}
		}
	}
	f.Fuzz(func(t *testing.T, which int, state uint64, text string) {
		langs := All()
		l := langs[(which%len(langs)+len(langs))%len(langs)]
		prev := syntax.State(state)
		for line := range strings.SplitSeq(text, "\n") {
			prev = check(t, l, prev, line)
		}
	})
}

// TestEverywhere reads each sample as each language, and from any place in it.
func TestEverywhere(t *testing.T) {
	t.Parallel()

	files, _ := filepath.Glob("testdata/samples/*")
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range All() {
			var prev syntax.State
			for line := range strings.SplitSeq(string(data), "\n") {
				check(t, l, 0, line)
				for i := 0; i < len(line); i += 3 {
					check(t, l, prev, line[i:])
				}
				prev = check(t, l, prev, line)
			}
		}
	}
}

func TestFor(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]*Language{
		"main.go": Go, "/src/a/b.rs": Rust, `C:\src\Program.cs`: CSharp, "Dockerfile": Dockerfile, "Dockerfile.dev": Dockerfile,
		"Makefile": Makefile, "README.MD": Markdown, "x.C": C, "x.R": R, "app.component.tsx": TypeScript, ".bashrc": Shell,
		"nginx.conf": Find("nginx"), "app.conf": INI, "go.mod": Find("gomod"), "a.gradle": Find("groovy"), "requirements-dev.txt": Find("pip"), "a.txt": Text, "noext": Text, "": Text, "x.unknown": Text, "[": Text,
	} {
		if got := For(name); got != want {
			t.Errorf("%q is in %s, want %s", name, got.Name, want.Name)
		}
	}
	for text, want := range map[string]*Language{
		"#!/bin/sh\necho": Shell, "#!/usr/bin/env python3": Python, "#!/usr/bin/env -S node --x": JavaScript, "#!/usr/bin/python3.12": Python,
		"<?xml version=\"1.0\"?>": XML, "<!DOCTYPE html>": HTML, "#!/usr/bin/awk -f": Find("awk"), "hello": Text, "": Text, "#!": Text, "diff --git a/x b/x": Diff,
	} {
		if got := Detect("script", text); got != want {
			t.Errorf("%q is in %s, want %s", text, got.Name, want.Name)
		}
	}
	if Detect("main.go", "#!/bin/sh") != Go {
		t.Error("the name doesn't come first")
	}
	if Find("JS") != JavaScript || Find("nothing") != Text {
		t.Error("a language isn't found by its name")
	}
}

// TestNames makes sure that no name means two languages.
func TestNames(t *testing.T) {
	t.Parallel()

	names, files := map[string]string{}, map[string]string{}
	for _, l := range All() {
		if l.Name != strings.ToLower(l.Name) {
			t.Errorf("%s isn't in lower case", l.Name)
		}
		for _, n := range append([]string{l.Name}, l.Aliases...) {
			if of, ok := names[n]; ok {
				t.Errorf("%s is both %s and %s", n, of, l.Name)
			}
			names[n] = l.Name
		}
		for _, n := range l.Files {
			if of, ok := files[n]; ok {
				t.Errorf("%s is both %s and %s", n, of, l.Name)
			}
			files[n] = l.Name
			if _, err := filepath.Match(n, ""); err != nil {
				t.Errorf("%s: %v", n, err)
			}
		}
		if l != Text && len(l.Files) == 0 {
			t.Errorf("%s has no files", l.Name)
		}
		if k := len(l.Strings); k > whichMax || len(l.BlockComments) > whichMax {
			t.Errorf("%s has too many strings", l.Name)
		}
		for _, words := range []string{l.Keywords, l.Types, l.Constants, l.Functions} {
			list := strings.Fields(words)
			slices.Sort(list)
			if n := len(list); len(slices.Compact(list)) != n {
				t.Errorf("%s has a word twice", l.Name)
			}
		}
	}
}

// TestOwn is the example of the package's documentation.
func TestOwn(t *testing.T) {
	t.Parallel()

	own := &Language{
		Name: "own", Files: []string{"*.own"}, LineComment: ";",
		Strings: []String{{Open: `"`, Close: `"`}}, Keys: "=", Sections: true,
	}
	const want = "«heading:[a]»\n«tag:b» «operator:=» «string:\"c\"» «comment:; d»\n"
	if got := marked(own, "[a]\nb = \"c\" ; d"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
