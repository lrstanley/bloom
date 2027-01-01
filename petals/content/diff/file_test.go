// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"errors"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	t.Parallel()
	nums := func(from, to int, skip ...int) string {
		var b strings.Builder
		for i := from; i <= to; i++ {
			if !slices.Contains(skip, i) {
				b.WriteString(strconv.Itoa(i) + "\n")
			}
		}
		return b.String()
	}
	tests := []struct {
		name          string
		before, after string
		context       int
		want          string
	}{
		{"same", "a\n", "a\n", 3, ""},
		{"empty", "", "", 3, ""},
		{"created", "", "a\nb\n", 3, "@@ -0,0 +1,2 @@\n+a\n+b\n"},
		{"deleted", "a\nb\n", "", 3, "@@ -1,2 +0,0 @@\n-a\n-b\n"},
		{"changed", "a\nb\nc\n", "a\nB\nc\n", 3, "@@ -1,3 +1,3 @@ a\n a\n-b\n+B\n c\n"},
		{"no context", "a\nb\nc\n", "a\nc\n", 0, "@@ -2 +1,0 @@ a\n-b\n"},
		{
			"newline", "a\nb", "a\nb\n", 3,
			"@@ -1,2 +1,2 @@ a\n a\n-b\n\\ No newline at end of file\n+b\n",
		},
		{
			"one hunk", nums(1, 12), nums(1, 12, 3, 10), 3,
			"@@ -1,12 +1,10 @@\n 1\n 2\n-3\n 4\n 5\n 6\n 7\n 8\n 9\n-10\n 11\n 12\n",
		},
		{
			"two hunks", nums(1, 13), nums(1, 13, 3, 11), 3,
			"@@ -1,6 +1,5 @@\n 1\n 2\n-3\n 4\n 5\n 6\n@@ -8,6 +7,5 @@\n 8\n 9\n 10\n-11\n 12\n 13\n",
		},
		{
			"section", "func f() {\n\ta\n\tb\n\tc\n\td\n\te\n}\n", "func f() {\n\ta\n\tb\n\tc\n\td\n\tE\n}\n", 1,
			"@@ -5,3 +5,3 @@ func f()\n \td\n-\te\n+\tE\n }\n",
		},
		{
			// The new function has its own closing brace, not that of the one before.
			"slides", "func a() {\n\tx\n}\n\nfunc c() {\n\tx\n}\n",
			"func a() {\n\tx\n}\n\nfunc b() {\n\tx\n}\n\nfunc c() {\n\tx\n}\n", 1,
			"@@ -4,2 +4,6 @@ func a()\n \n+func b() {\n+\tx\n+}\n+\n func c() {\n",
		},
		{
			"slides up", "a() {\n  if x {\n    y\n  }\n}\n", "a() {\n  if w {\n    y\n  }\n  if x {\n    y\n  }\n}\n", 1,
			"@@ -1,2 +1,5 @@ a()\n a() {\n+  if w {\n+    y\n+  }\n   if x {\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := CompareContext("f", "f", tt.before, tt.after, tt.context)
			_, got, _ := strings.Cut(f.Patch(), "+++ b/f\n")
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			if before, after, ok := f.Text(); before != tt.before || after != tt.after || !ok {
				t.Errorf("Text() = %q, %q, %v", before, after, ok)
			}
		})
	}
}

func TestBinary(t *testing.T) {
	t.Parallel()
	if f := Compare("f", "f", "\x00a", "\x00b"); !f.Binary || len(f.Hunks) != 0 {
		t.Errorf("got %+v, want a binary file", f)
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	for want, f := range map[Status]File{
		Modified: {Old: "a", New: "a"},
		Created:  {New: "a"},
		Deleted:  {Old: "a"},
		Renamed:  {Old: "a", New: "b"},
		Copied:   {Old: "a", New: "b", Copied: true},
	} {
		if got := f.Status(); got != want {
			t.Errorf("%+v is %v, want %v", f, got, want)
		}
	}
	if got := Status(9).String(); got != "status(9)" {
		t.Errorf("got %q", got)
	}
}

const gitPatch = `From 0123456 Mon Sep 17 00:00:00 2001
Subject: [PATCH] things

--- is not a name here
---
 main.go | 2 +-

diff --git a/main.go b/main.go
index 83db48f..bf269f4 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,3 @@ package main
 one
-two
+Two
 three
@@ -10 +10,2 @@
-ten
\ No newline at end of file
+ten
+eleven
diff --git a/old name.go b/new name.go
similarity index 100%
rename from old name.go
rename to new name.go
diff --git "a/caf\303\251.txt" "b/caf\303\251.txt"
new file mode 100755
index 0000000..e69de29
diff --git a/gone b/gone
deleted file mode 100644
index e69de29..0000000
--- a/gone
+++ /dev/null
@@ -1 +0,0 @@
--- a line that looks like a name
diff --git a/x.png b/x.png
index 1..2 100644
Binary files a/x.png and b/x.png differ
diff --git a/run.sh b/run.sh
old mode 100644
new mode 100755
--
2.50.0
`

func TestParse(t *testing.T) {
	t.Parallel()
	files, err := Parse(gitPatch)
	if err != nil {
		t.Fatal(err)
	}
	want := []File{
		{Old: "main.go", New: "main.go", OldMode: "100644", NewMode: "100644", Hunks: []Hunk{
			{Old: 1, New: 1, Section: "package main", Lines: []Line{
				{Text: "one"},
				{Op: Removed, Text: "two"},
				{Op: Added, Text: "Two"},
				{Text: "three"},
			}},
			{Old: 10, New: 10, Lines: []Line{
				{Op: Removed, Text: "ten", NoNewline: true},
				{Op: Added, Text: "ten"},
				{Op: Added, Text: "eleven"},
			}},
		}},
		{Old: "old name.go", New: "new name.go"},
		{New: "café.txt", NewMode: "100755"},
		{Old: "gone", OldMode: "100644", Hunks: []Hunk{
			{Old: 1, Lines: []Line{{Op: Removed, Text: "-- a line that looks like a name"}}},
		}},
		{Old: "x.png", New: "x.png", OldMode: "100644", NewMode: "100644", Binary: true},
		{Old: "run.sh", New: "run.sh", OldMode: "100644", NewMode: "100755"},
	}
	equal(t, files, want)
}

func equal(t *testing.T, got, want []File) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d files, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		same := slices.EqualFunc(g.Hunks, w.Hunks, func(a, b Hunk) bool {
			return a.Old == b.Old && a.New == b.New && a.Section == b.Section && slices.Equal(a.Lines, b.Lines)
		})
		g.Hunks, w.Hunks = nil, nil
		g.text, w.text = nil, nil
		if !same || g.Name() != w.Name() || g.Old != w.Old || g.New != w.New || g.OldMode != w.OldMode ||
			g.NewMode != w.NewMode || g.Copied != w.Copied || g.Binary != w.Binary {
			t.Errorf("file %d:\ngot  %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestParseNames(t *testing.T) {
	t.Parallel()
	const hunk = "@@ -1 +1 @@\n-a\n+b\n"
	for _, tt := range []struct{ name, patch, before, after string }{
		{"plain", "--- x.go\t2026-01-01 00:00:00\n+++ y.go\t2026-01-01\n" + hunk, "x.go", "y.go"},
		{"unix", "--- a/x\n+++ b/x\n" + hunk, "x", "x"},
		{"crlf", "--- a/x\r\n+++ b/x\r\n@@ -1 +1 @@\r\n-a\r\n+b\r\n", "x", "x"},
		{"mnemonic", "diff --git i/x w/x\n--- i/x\n+++ w/x\n" + hunk, "x", "x"},
		{"no prefix", "diff --git x/y x/y\n--- x/y\n+++ x/y\n" + hunk, "x/y", "x/y"},
		{"same directory", "--- a/x\n+++ a/x\n" + hunk, "a/x", "a/x"},
		{"spaces", "diff --git a/x y b/x y\nold mode 1\nnew mode 2\n", "x y", "x y"},
		{"quotes", `diff --git "a/\"\t" b/x` + "\ncopy from \"\\\"\\t\"\ncopy to x\n", "\"\t", "x"},
		{"last quoted", `diff --git a/x "b/\\"` + "\n", "x", `\`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			files, err := Parse(tt.patch)
			if err != nil || len(files) != 1 {
				t.Fatalf("got %d files, %v", len(files), err)
			}
			if f := files[0]; f.Old != tt.before || f.New != tt.after {
				t.Errorf("got %q and %q, want %q and %q", f.Old, f.New, tt.before, tt.after)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	const names = "--- a/x\n+++ b/x\n"
	for name, patch := range map[string]string{
		"cut off":  names + "@@ -1,3 +1,3 @@\n a\n",
		"not one":  names + "@@ -1,2 +1,2 @@\n a\n?\n",
		"too many": names + "@@ -1,2 +1 @@\n a\n b\n",
		"head":     names + "@@ -1,x +1 @@\n a\n",
		"huge":     names + "@@ -1,99999999999 +1 @@\n a\n",
		"combined": "diff --cc x\n@@@ -1,2 -1,2 +1,3 @@@\n",
	} {
		if files, err := Parse(patch); err == nil {
			t.Errorf("%s: got %+v, want an error", name, files)
		}
	}
	if files, err := Parse("nothing\n@@ -1 +1 @@\nhere\n"); err != nil || len(files) != 0 {
		t.Errorf("got %+v, %v, want no files", files, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(gitPatch)
	f.Add("--- a\n+++ b\n@@ -1 +1 @@\n-a\n+b\n")
	f.Add("diff --git ")
	f.Add("diff --git \"a/\\3\" \"b/\\\n")
	f.Fuzz(func(t *testing.T, patch string) {
		files, err := Parse(patch)
		if err != nil {
			return
		}
		for i := range files {
			one := files[i].Patch()
			if one == "" && len(files[i].Hunks) == 0 {
				continue // nothing changed
			}
			again, bad := Parse(one)
			if bad != nil || len(again) != 1 {
				t.Fatalf("%q was written as %q, which has %d files: %v", patch, one, len(again), bad)
			}
			if a, b := files[i].Hunks, again[0].Hunks; len(a) != len(b) {
				t.Fatalf("%q has %d hunks, and %d after it was written", patch, len(a), len(b))
			}
		}
	})
}

func TestWithOld(t *testing.T) {
	t.Parallel()
	files, err := Parse("--- a/x\n+++ b/x\n@@ -2 +2,2 @@\n-b\n+B\n+B\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := files[0].Text(); ok {
		t.Error("the file has all of its text without being given it")
	}
	f, err := files[0].WithOld("a\nb\nc\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, after, ok := f.Text(); !ok || after != "a\nB\nB\nc\n" {
		t.Errorf("Text() = %q, %v", after, ok)
	}
	for _, text := range []string{"", "a\n", "a\nx\n", "a\nb"} {
		if _, bad := files[0].WithOld(text); !errors.Is(bad, ErrMismatch) {
			t.Errorf("WithOld(%q) = %v, want ErrMismatch", text, bad)
		}
	}
}

// edited returns a text of n lines, and one with some of them changed.
func edited(rnd *rand.Rand, n int) (before, after string) {
	var a, b strings.Builder
	line := func() string { return strings.Repeat("\t", rnd.IntN(3)) + strconv.Itoa(rnd.IntN(12)) + "\n" }
	for range n {
		s := line()
		a.WriteString(s)
		switch rnd.IntN(12) {
		case 0:
		case 1:
			b.WriteString(line())
		case 2:
			b.WriteString(s + line() + line())
		default:
			b.WriteString(s)
		}
	}
	before, after = a.String(), b.String()
	if rnd.IntN(4) == 0 {
		before = strings.TrimSuffix(before, "\n")
	}
	if rnd.IntN(4) == 0 {
		after = strings.TrimSuffix(after, "\n")
	}
	return before, after
}

func TestRevert(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		before, after := edited(rnd, 60)
		f := CompareContext("f", "f", before, after, rnd.IntN(4))
		for n := len(f.Hunks); n > 0; n-- {
			f = f.Revert(rnd.IntN(n))
			// What's left has to be a patch that makes the text the file now has.
			got, err := f.WithOld(before)
			if err != nil {
				t.Fatal(err)
			}
			_, want, _ := f.Text()
			if _, text, _ := got.Text(); text != want || len(f.Hunks) != n-1 {
				t.Fatalf("got %d hunks and %q, want %d and %q", len(f.Hunks), text, n-1, want)
			}
		}
		if _, text, _ := f.Text(); text != before {
			t.Fatalf("without its hunks, the text is %q, want %q", text, before)
		}
	}
	f := Compare("f", "f", "a\n", "b\n")
	if got := f.Revert(5); len(got.Hunks) != 1 {
		t.Error("a hunk that isn't there was reverted")
	}
}

// TestGit applies patches of some of the hunks with git, and undoes them.
func TestGit(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	dir := t.TempDir()
	git := func(stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(stdin)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_DIR=", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
		cmd.Env = slices.DeleteFunc(cmd.Env, func(s string) bool {
			return strings.HasPrefix(s, "GIT_DIR=") || strings.HasPrefix(s, "GIT_INDEX_FILE=")
		})
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s\n%s", args, err, out, stdin)
		}
		return string(out)
	}
	git("", "init", "-q")
	rnd := rand.New(rand.NewPCG(3, 4))
	for i := range 25 {
		name := []string{"plain.txt", "a name", "caf\u00e9 \"x\".txt"}[i%3]
		before, after := edited(rnd, 80)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		git("", "add", "-A")
		f := Compare(name, name, before, after)
		var hunks []int
		want := f
		for h := range slices.Backward(f.Hunks) {
			if rnd.IntN(2) == 0 {
				want = want.Revert(h)
			} else {
				hunks = append(hunks, h)
			}
		}
		if len(hunks) == 0 {
			continue
		}
		patch := f.Patch(hunks...)
		git(patch, "apply", "--cached")
		_, text, _ := want.Text()
		if got := git("", "show", ":"+name); got != text {
			t.Fatalf("git made\n%s\nwant\n%s\nfrom\n%s", got, text, patch)
		}
		git(patch, "apply", "--cached", "--reverse")
		if got := git("", "show", ":"+name); got != before {
			t.Fatalf("git undid it to\n%s\nwant\n%s", got, before)
		} // What git says changed has to read back as the same texts.
		if err := os.WriteFile(filepath.Join(dir, name), []byte(after), 0o644); err != nil {
			t.Fatal(err)
		}
		files, err := Parse(git("", "diff", "--", name))
		if err != nil || len(files) != 1 || files[0].Name() != name {
			t.Fatalf("got %+v, %v", files, err)
		}
		if f, err = files[0].WithOld(before); err != nil {
			t.Fatal(err)
		}
		if _, got, _ := f.Text(); got != after {
			t.Fatalf("got %q from git's patch, want %q", got, after)
		}
	}
	// A new file, a deleted one, one with another name, and one with another mode.
	created := Compare("", "dir/new", "", "a\nb\n")
	git(created.Patch(), "apply", "--cached")
	if got := git("", "show", ":dir/new"); got != "a\nb\n" {
		t.Errorf("the new file is %q", got)
	}
	moved := Compare("dir/new", "dir/newer", "a\nb\n", "a\nc\n")
	moved.OldMode, moved.NewMode = "100644", "100755"
	git(moved.Patch(), "apply", "--cached")
	if got := git("", "ls-files", "-s", "dir"); !strings.HasPrefix(got, "100755") || !strings.HasSuffix(got, "\tdir/newer\n") {
		t.Errorf("the renamed file is %q", got)
	}
	deleted := Compare("dir/newer", "", "a\nc\n", "")
	deleted.OldMode = "100755"
	git(deleted.Patch(), "apply", "--cached")
	if got := git("", "ls-files", "dir"); got != "" {
		t.Errorf("git still has %q", got)
	}
}

// A patch can say anything about the lines of the new text.
func TestWrongNumbers(t *testing.T) {
	t.Parallel()
	files, err := Parse("--- a/x.go\n+++ b/x.go\n@@ -2 +100 @@\n-b\n+B\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = files[0].WithOld("a\nb\nc\nd\n"); !errors.Is(err, ErrMismatch) {
		t.Errorf("got %v, want %v", err, ErrMismatch)
	}
}

// A hunk with lines starts at one, and the first is line 1.
func TestNoLineZero(t *testing.T) {
	t.Parallel()
	if _, err := Parse("--- a/x\n+++ b/x\n@@ -2 +0 @@\n-b\n+B\n"); err == nil {
		t.Error("a hunk starts at line 0")
	}
}

// A file without changes isn't in a patch, which git wouldn't read then.
func TestNothingToPatch(t *testing.T) {
	t.Parallel()
	for name, f := range map[string]File{
		"same":    Compare("a", "a", "one\n", "one\n"),
		"created": Compare("", "a", "", "one\n"),
		"deleted": Compare("a", "", "one\n", ""),
	} {
		if len(f.Hunks) > 0 {
			if f.Patch() == "" {
				t.Errorf("%s: there's no patch", name)
			}
			f = f.Revert(0)
		}
		if got := f.Patch(); got != "" || f.Name() != "a" || f.Status() != Modified {
			t.Errorf("%s: it's %v %q, with the patch %q", name, f.Status(), f.Name(), got)
		}
	}
}
