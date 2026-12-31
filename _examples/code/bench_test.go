// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/content/code/syntax/chroma"
	"bloomfx.dev/petals/content/code/syntax/crayon"
	"bloomfx.dev/petals/content/code/syntax/glint"
)

// BenchmarkHighlighters compares the highlighters that the panel switches between. Each reads
// a short file, the same one repeated up to 256 KB, and one that's a single line of that
// length. To see them side by side:
//
//	go test -run - -bench Highlighters -count 8 . > all.txt
//	benchstat -col /with -row .name,/size,/file all.txt
func BenchmarkHighlighters(b *testing.B) {
	for _, name := range []string{"main.go", "app.ts", "main.py", "data.json", "page.html", "README.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "petals", "content", "code", "lang", "testdata", "samples", name))
		if err != nil {
			b.Fatal(err)
		}
		small := string(data)
		large := strings.Repeat(small, 1<<18/len(small)+1)
		var line strings.Builder
		for l := range strings.Lines(large) { // without those that would hide the rest
			if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "//") && !strings.ContainsAny(l[:1], "#%-`>|") && !strings.Contains(l, " #") {
				line.WriteString(l + " ")
			}
		}
		for _, text := range []struct{ size, text string }{{"small", small}, {"large", large}, {"line", line.String()}} {
			for _, with := range []struct {
				name string
				h    syntax.Highlighter
			}{{"lang", lang.For(name)}, {"glint", glint.For(name)}, {"crayon", crayon.For(name)}, {"chroma", chroma.For(name)}} {
				b.Run("size="+text.size+"/file="+name+"/with="+with.name, func(b *testing.B) { highlight(b, with.h, text.text) })
			}
		}
	}
}

func highlight(b *testing.B, h syntax.Highlighter, text string) {
	b.Helper()
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	lines := strings.Split(text, "\n")
	var tokens []syntax.Token
	for b.Loop() {
		if whole, ok := h.(syntax.Whole); ok {
			whole(b.Context(), text)
			continue
		}
		var state syntax.State
		for _, line := range lines {
			tokens, state = h.Line(state, line, tokens[:0])
		}
	}
}
