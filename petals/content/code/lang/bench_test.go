// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code/syntax"
)

// BenchmarkText highlights whole texts: a short file of each kind, the same one repeated up
// to a megabyte, and one that's a single line of that length.
func BenchmarkText(b *testing.B) {
	for _, file := range []string{"main.go", "app.ts", "main.c", "main.py", "README.md", "page.html", "main.css", "values.yaml", "data.json"} {
		data, err := os.ReadFile(filepath.Join("testdata", "samples", file))
		if err != nil {
			b.Fatal(err)
		}
		text := string(data)
		long := strings.Repeat(text, 1<<20/len(text)+1)
		b.Run("small/"+file, func(b *testing.B) { benchmark(b, file, text) })
		b.Run("large/"+file, func(b *testing.B) { benchmark(b, file, long) })
		b.Run("line/"+file, func(b *testing.B) { benchmark(b, file, oneLine(long)) })
	}
}

// oneLine puts a text on a single line, like a minified file. It leaves out the lines that
// would hide the rest, such as those with a comment up to their end.
func oneLine(text string) string {
	var out strings.Builder
	for line := range strings.Lines(text) {
		if s := strings.TrimSpace(line); s != "" && !strings.Contains(s, "//") && !strings.ContainsAny(s[:1], "#%-`>|") && !strings.Contains(s, " #") {
			out.WriteString(s)
			out.WriteByte(' ')
		}
	}
	return out.String()
}

// BenchmarkWorst has single lines of 64 KB that open something over and over, and never close
// it. Reading them takes as long as any other text, unless each start looks for its end.
func BenchmarkWorst(b *testing.B) {
	for name, of := range map[string][2]string{
		"receiver": {"x.go", "func ("}, "variable": {"x.sh", "${a "}, "code": {"x.ts", "`${"}, "pattern": {"x.js", "= /["},
		"comment": {"x.rs", "/*"}, "attribute": {"x.rs", "#[a"}, "link": {"x.md", "[a]("}, "emphasis": {"x.md", "**a "},
		"ticks": {"x.md", "` `` "}, "tag": {"x.html", "<a b="}, "script": {"x.html", "<script></script>"}, "auto": {"x.md", "<a "}, "square": {"x.md", "[a"}, "entity": {"x.html", "&a"}, "flow": {"x.yaml", "{a: ["}, "block": {"x.yaml", "a | "},
		"nested": {"x.jl", "#= "}, "heredoc": {"x.sh", "<<A "}, "escape": {"x.js", `"\u{`},
	} {
		b.Run(name, func(b *testing.B) { benchmark(b, of[0], strings.Repeat(of[1], 1<<16/len(of[1]))) })
	}
}

func benchmark(b *testing.B, file, text string) {
	b.Helper()
	l := For(file)
	if l == Text {
		b.Fatal(file, "isn't known")
	}
	lines := strings.Split(text, "\n")
	dst := make([]syntax.Token, 0, 1<<10)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		var state syntax.State
		for _, line := range lines {
			dst, state = l.Line(state, line, dst[:0])
		}
	}
}
