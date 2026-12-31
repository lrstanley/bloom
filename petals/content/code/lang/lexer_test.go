// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/petals/content/code/syntax"
)

func TestLexer(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ name, in, text, want string }{
		{"code", "x.ts", "`a ${b + `${1}`} c`", "«string:`a »«escape:${»b «operator:+» «string:`»«escape:${»«number:1»«escape:}»«string:`»«escape:}»«string: c`»"},
		{"no end of the code", "x.ts", "`a ${b`", "«string:`a ${b`»"},
		{"prefix", "x.py", `f"{a} {{b}}" "{a}"`, "«string:f\"»«escape:{»a«escape:}»«string: »«escape:{{»«string:b»«escape:}}»«string:\"» «string:\"{a}\"»"},
		{"raw", "x.py", `r"\n" rf"\n{1}"`, "«string:r\"\\n\"» «string:rf\"\\n»«escape:{»«number:1»«escape:}»«string:\"»"},
		{"prefix over lines", "x.py", "f'''{1}\n{2}'''", "«string:f'''»«escape:{»«number:1»«escape:}»\n«escape:{»«number:2»«escape:}»«string:'''»"},
		{"placeholders", "x.rs", `"{x:?} {{"`, "«string:\"»«variable:{x:?}»«string: »«escape:{{»«string:\"»"},
		{"wide placeholders", "x.just", `a := "{{b}}"`, "a «punctuation::»«operator:=» «string:\"»«variable:{{b}}»«string:\"»"},
		{"types after names", "x.go", "func a(b p.C, d *E) f { g = h * I }", "«keyword:func» «function:a»«punctuation:(»b p«punctuation:.»«type:C»«punctuation:,» d «operator:*»«type:E»«punctuation:)» «type:f» «punctuation:{» g «operator:=» h «operator:*» I «punctuation:}»"},
		{"types before names", "x.c", "point *p = a * b;", "«type:point» «operator:*»p «operator:=» a «operator:*» b«punctuation:;»"},
		{"capitals", "x.c", "Max MAX _MAX", "«type:Max» «constant:MAX» «constant:_MAX»"},
		{"heads", "x.scm", "(a (b c) 'd)", "«punctuation:(»«function:a» «punctuation:(»«function:b» c«punctuation:)» «operator:'»d«punctuation:)»"},
		{"quotes in numbers", "x.cpp", "1'000 'a'", "«number:1'000» «string:'a'»"},
		{"transposed", "x.m", "a' + b(1)' + 'c'", "a«operator:'» «operator:+» «function:b»«punctuation:(»«number:1»«punctuation:)»«operator:'» «operator:+» «string:'c'»"},
		{"comments at the start", "x.vim", "\" a\n  \" b\necho \"c\"", "«comment:\" a»\n  «comment:\" b»\n«keyword:echo» «string:\"c\"»"},
		{"backslashes", "x.tex", `5\% \a{b} \\ % c`, "«number:5»«attribute:\\%» «attribute:\\a»«punctuation:{»b«punctuation:}» «attribute:\\\\» «comment:% c»"},
		{"an address isn't a key", "x.nginx", "a https://b", "a https«punctuation::»«operator://»b"},
		{"nested comments", "x.ml", "(* a (* b\n*) *) let", "«comment:(* a (* b»\n«comment:*) *)» «keyword:let»"},
		{"nested or not", "x.c", "/* /* */ int", "«comment:/* /* */» «type:int»"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := strings.TrimSuffix(marked(For(tt.in), tt.text), "\n"); got != tt.want {
				t.Errorf("%q is\n%s\nwant\n%s", tt.text, got, tt.want)
			}
		})
	}
}

// TestLong reads lines that open something over and over and never close it, in each
// language. If each start looks for its end up to the end of the line, that takes minutes.
func TestLong(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("it takes a while")
	}

	for _, l := range All() {
		t.Run(l.Name, func(t *testing.T) {
			t.Parallel()
			var starts []string
			for _, s := range l.Strings {
				starts = append(starts, s.Open, s.Open+s.Close, s.Open+s.Code[0], s.Open+`\u{`)
			}
			for _, b := range l.BlockComments {
				starts = append(starts, b[0], b[0]+b[1])
			}
			for _, chars := range []string{l.Variables, l.Attributes, l.Symbols, l.Keys} {
				for _, c := range chars {
					starts = append(starts, string(c), string(c)+"a", string(c)+"{", string(c)+"[", string(c)+"(")
				}
			}
			starts = append(starts, "(", "[", "{", "<", "/", "<a ", "a:", "a: [", "&a", "*a", "_a", "- ", "`", "func (", "func (a ", "a ", " ", "1", "-", ":", "<<A", "\\", "!", "#", "%", "é", "|", ">", "| 1", "> a", "~", "=", "$", "@", "'", "\"", "''", "&", "*", "_", "\t", "?", "+", ".", ",", "]", "}", ")", "</", "<!--", "-->", "---", "```", "~~~", "http://", "a@b", "\\\\")
			for _, s := range starts {
				for _, sep := range []string{"", " "} {
					began := time.Now()
					l.Line(0, strings.Repeat(s+sep, 1<<17/len(s+sep)), nil)
					if took := time.Since(began); took > 2*time.Second {
						t.Errorf("128 KB of %q take %s", s+sep, took)
					}
				}
			}
		})
	}
}

// TestNoAllocs makes sure that reading a line doesn't allocate, once there's room for it.
func TestNoAllocs(t *testing.T) {
	for name, line := range map[string]string{
		"x.go": `func a(b string) (c *D, err error) { return "x\n", 0xff } // e`, "x.ts": "const a = `b ${c + 1}` // d",
		"x.md": "Some *text* with `code` and [a link](https://x.y)", "x.html": `<a href="b">c &amp; d</a>`, "x.yaml": `a: "b" # c`,
	} {
		l, dst := For(name), make([]syntax.Token, 0, 64)
		if n := testing.AllocsPerRun(100, func() { dst, _ = l.Line(0, line, dst[:0]) }); n != 0 {
			t.Errorf("a line of %s takes %v allocations", name, n)
		}
	}
}
