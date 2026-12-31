// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vim

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"bloomfx.dev/bloom"
)

// edits are the keys pressed in a text, and what they leave. Neovim does the same for
// all of them.
var edits = []struct{ text, keys, want string }{
	// Motions.
	{"‸one two.three four", "w", "one ‸two.three four"},
	{"‸one two.three four", "3w", "one two.‸three four"},
	{"‸one two.three four", "2W", "one two.three ‸four"},
	{"one two.three fo‸ur", "b", "one two.three ‸four"},
	{"one two.three fo‸ur", "3b", "one two‸.three four"},
	{"one two.three fo‸ur", "B", "one two.three ‸four"},
	{"‸one two.three four", "2e", "one tw‸o.three four"},
	{"one two.three fo‸ur", "ge", "one two.thre‸e four"},
	{"one\n\n  ‸two", "b", "one\n‸\n  two"},
	{"on‸e\n\n  two", "w", "one\n‸\n  two"},
	{"on‸e\n\n  two", "2w", "one\n\n  ‸two"},
	{"  o‸ne", "0", "‸  one"},
	{"  on‸e", "^", "  ‸one"},
	{"‸one\ntwo", "$", "on‸e\ntwo"},
	{"‸one\ntwo", "2$", "one\ntw‸o"},
	{"one tw‸o  ", "g_", "one tw‸o  "},
	{"onetwo‸\none\n\nonetwo", "jjj", "onetwo\none\n\nonetw‸o"},
	{"on‸e\no\nonetwo", "$jj", "one\no\nonetw‸o"},
	{"a\n  b‸\nc", "gg", "‸a\n  b\nc"},
	{"‸a\n  b\n  c", "G", "a\n  b\n  ‸c"},
	{"‸a\n  b\n  c", "2G", "a\n  ‸b\n  c"},
	{"‸a b a b a", "fb", "a ‸b a b a"},
	{"‸a b a b a", "2fb", "a b a ‸b a"},
	{"‸a b a b a", "tb", "a‸ b a b a"},
	{"‸a b a b a", "tb;", "a b a‸ b a"},
	{"a b a b ‸a", "Fb", "a b a ‸b a"},
	{"a b a b ‸a", "Tb;", "a b‸ a b a"},
	{"a b a b ‸a", "Fb,", "a b a ‸b a"},
	{"‸a (b [c] d) e", "%", "a (b [c] d‸) e"},
	{"a (b [c] d‸) e", "%", "a ‸(b [c] d) e"},
	{"‸a\nb\n\nc\nd\n\ne", "}", "a\nb\n‸\nc\nd\n\ne"},
	{"‸a\nb\n\nc\nd\n\ne", "2}", "a\nb\n\nc\nd\n‸\ne"},
	{"a\nb\n\nc\n‸d", "{", "a\nb\n‸\nc\nd"},
	{"a ‸b\n  c", "+", "a b\n  ‸c"},
	{"  a\n  ‸c", "-", "  ‸a\n  c"},
	// Operators.
	{"‸one two three", "dw", "‸two three"},
	{"‸one two three", "2dw", "‸three"},
	{"‸one two three", "d2w", "‸three"},
	{"one ‸two\nthree", "dw", "one‸ \nthree"},
	{"one ‸two three", "db", "‸two three"},
	{"one ‸two three", "de", "one ‸ three"},
	{"one ‸two three", "d$", "one‸ "},
	{"one ‸two three", "D", "one‸ "},
	{"one ‸two three", "d0", "‸two three"},
	{"one\nt‸wo\nthree", "dd", "one\n‸three"},
	{"one\nt‸wo", "dd", "‸one"},
	{"‸one", "dd", "‸"},
	{"‸one\ntwo\nthree\nfour", "2dd", "‸three\nfour"},
	{"‸one\ntwo\nthree\nfour", "dj", "‸three\nfour"},
	{"one\ntwo\nthree\nfo‸ur", "dk", "one\n‸two"},
	{"one\nt‸wo\nthree", "dG", "‸one"},
	{"one\nt‸wo\nthree", "dgg", "‸three"},
	{"‸a b c", "dfb", "‸ c"},
	{"‸a b c", "dtb", "‸b c"},
	{"‸f(a, b) c", "d%", "‸ c"},
	{"f(a, b‸) c", "d%", "f‸ c"},
	{"‸a\nb\n\nc", "d}", "‸\nc"},
	{"a ‸b\nb\n\nc", "d}", "a‸ \n\nc"},
	{"on‸e two", "x", "on‸ two"},
	{"one tw‸o", "3x", "one t‸w"},
	{"on‸e two", "X", "o‸e two"},
	{"‸one two", "cwx<esc>", "‸x two"},
	{"‸one  two", "cwx<esc>", "‸x  two"},
	{"‸one two three", "c2wx<esc>", "‸x three"},
	{"one‸ two", "cwx<esc>", "one‸xtwo"},
	{"\ton‸e\ntwo", "ccx<esc>", "\t‸x\ntwo"},
	{"one t‸wo", "Cx<esc>", "one t‸x"},
	{"o‸ne", "sx<esc>", "o‸xe"},
	{"\ton‸e", "Sx<esc>", "\t‸x"},
	{"‸one\ntwo", ">>", "\t‸one\ntwo"},
	{"\t\t‸one\n\ttwo", "2<<", "\t‸one\ntwo"},
	{"‸One tWo", "gUw", "‸ONE tWo"},
	{"‸One tWo", "g~~", "‸oNE TwO"},
	{"One t‸Wo", "guu", "‸one two"},
	{"‸one two", "~~", "ON‸e two"},
	{"o‸ne", "10~", "oN‸E"},
	// Text objects.
	{"one tw‸o three", "diw", "one ‸ three"},
	{"one tw‸o three", "daw", "one ‸three"},
	{"one two thr‸ee", "daw", "one tw‸o"},
	{"one ‸ two", "diw", "one‸two"},
	{"one ‸ two", "daw", "on‸e"},
	{"one t‸wo.three", "daW", "on‸e"},
	{"‸one two three four", "d2aw", "‸three four"},
	{`f("a ‸b", "c")`, `di"`, `f("‸", "c")`},
	{`f("a ‸b", "c")`, `da"`, `f(‸, "c")`},
	{`‸f("a b", "c")`, `ci"x<esc>`, `f("‸x", "c")`},
	{"f(a, (‸b), c)", "di(", "f(a, (‸), c)"},
	{"f(a, (‸b), c)", "2di(", "f(‸)"},
	{"f(a, (‸b), c)", "da(", "f(a, ‸, c)"},
	{"f(a, ‸(b), c)", "dib", "f(a, (‸), c)"},
	{"if {\n\ta‸\n\tb\n}", "di{", "if {\n‸}"},
	{"if {\n\ta‸\n\tb\n}", "da{", "if‸ "},
	{"if {\n\ta‸\n\tb\n}", "ciBx<esc>", "if {\n\t‸x\n}"},
	{"a[‸b]", "ci]c<esc>", "a[‸c]"},
	{"a\n\nb‸\nc\n\n\nd", "dip", "a\n\n‸\n\nd"},
	{"a\n\nb‸\nc\n\n\nd", "dap", "a\n\n‸d"},
	// Typing.
	{"o‸ne", "ix<esc>", "o‸xne"},
	{"o‸ne", "ax<esc>", "on‸xe"},
	{"on‸e", "ax<esc>", "one‸x"},
	{"  on‸e", "Ix<esc>", "  ‸xone"},
	{"o‸ne", "Ax<esc>", "one‸x"},
	{"\to‸ne\ntwo", "ox<esc>", "\tone\n\t‸x\ntwo"},
	{"\to‸ne\ntwo", "Ox<esc>", "\t‸x\n\tone\ntwo"},
	{"‸one", "3ix<esc>", "xx‸xone"},
	{"‸one", "3ab c<esc>", "ob cb cb ‸cne"},
	{"‸one", "ia b<ctrl+w>c<esc>", "a ‸cone"},
	{"‸one two", "Rxyz<backspace>!<esc>", "xy‸! two"},
	{"‸one", "Rfourty<esc>", "fourt‸y"},
	{"o‸ne", "rx", "o‸xe"},
	{"o‸ne", "2rx", "ox‸x"},
	{"o‸ne", "5rx", "o‸ne"},
	{"o‸ne", "r<enter>", "o\n‸e"},
	// Copying.
	{"‸one two", "yiwP", "on‸eone two"},
	{"‸one two", "ywwp", "one tone‸ wo"},
	{"one\nt‸wo\nthree", "yyp", "one\ntwo\n‸two\nthree"},
	{"one\nt‸wo\nthree", "yyP", "one\n‸two\ntwo\nthree"},
	{"one\nt‸wo", "yyp", "one\ntwo\n‸two"},
	{"one\nt‸wo\nthree", "ddp", "one\nthree\n‸two"},
	{"‸one\ntwo", "yy3p", "one\n‸one\none\none\ntwo"},
	{"‸one two", "dwwp", "twoone‸ "},
	{"‸one\ntwo", "yjGp", "one\ntwo\n‸one\ntwo"},
	{"‸ab", "xp", "b‸a"},
	{"‸one two", `"ayiww"byiw"aP`, "one on‸etwo"},
	{"‸one two", `"ayiww"Ayiw$"ap`, "one twoonetw‸o"},
	{"‸one two", `yiww"_diw"0P`, "oneon‸e "},
	// Joining, and numbers.
	{"o‸ne\n   two\nthree", "J", "one‸ two\nthree"},
	{"o‸ne\n   two\nthree", "3J", "one two‸ three"},
	{"o‸ne\n   two", "gJ", "one‸   two"},
	{"f(‸a\n)", "J", "f(a‸)"},
	{"‸a 9 b", "<ctrl+a>", "a 1‸0 b"},
	{"‸a -9 b", "10<ctrl+a>", "a ‸1 b"},
	{"‸a 0x0f", "<ctrl+a>", "a 0x1‸0"},
	{"‸a 10", "<ctrl+x>", "a ‸9"},
	// Selecting.
	{"o‸ne two", "vld", "o‸ two"},
	{"one t‸wo", "vbd", "one ‸o"},
	{"one ‸two three", "ved", "one ‸ three"},
	{"o‸ne\ntwo\nthree", "Vjd", "‸three"},
	{"o‸ne\ntwo\nthree", "vjd", "o‸o\nthree"},
	{"o‸ne\ntwo\nthree", "v$d", "o‸two\nthree"},
	{"o‸ne\ntwo\nthree", "vjcx<esc>", "o‸xo\nthree"},
	{"o‸ne\ntwo", "Vcx<esc>", "‸x\ntwo"},
	{"one tw‸o three", "viwd", "one ‸ three"},
	{"one tw‸o three", "vawd", "one ‸three"},
	{"f(a, ‸b)", "vi(d", "f(‸)"},
	{"if {\n\ta‸\n\tb\n}", "vi{d", "if {\n‸}"},
	{"o‸ne two", "veyP", "on‸ene two"},
	{"‸one two", "yiwwviwp", "one on‸e"},
	{"‸one two", "yiwwviwpbP", "one tw‸oone"},
	{"one\nt‸wo\nthree", "yyjVp", "one\ntwo\n‸two"},
	{"on‸e two", "vlohd", "o‸two"},
	{"o‸ne", "veU", "o‸NE"},
	{"o‸ne\ntwo", "vjrx", "o‸xx\nxxo"},
	{"‸one\ntwo", "Vj>", "\t‸one\n\ttwo"},
	{"‸one\ntwo\nthree", "VjJ", "one‸ two\nthree"},
	{"o‸ne\ntwo\nthree", "<ctrl+v>jld", "‸o\nt\nthree"},
	{"o‸ne\ntwo\nthree", "<ctrl+v>jjIx<esc>", "o‸xne\ntxwo\ntxhree"},
	{"o‸ne\ntwo\nthree", "<ctrl+v>jjAx<esc>", "o‸nxe\ntwxo\nthxree"},
	{"o‸ne\ntwo\nthree", "<ctrl+v>jj$Ax<esc>", "o‸nex\ntwox\nthreex"},
	{"o‸ne\ntwo\nthree", "<ctrl+v>jcx<esc>", "o‸xe\ntxo\nthree"},
	{"o‸ne\ntwo\nthree", "v<esc>jgvd", "o‸e\ntwo\nthree"},
	// Undoing and repeating.
	{"‸one two three", "dwu", "‸one two three"},
	{"‸one two three", "dwdwuu<ctrl+r>", "‸two three"},
	{"‸one", "ofour<esc>u", "‸one"},
	{"‸one two three", "dw.", "‸three"},
	{"‸one two three", "cwx<esc>w.", "x ‸x three"},
	{"‸one\ntwo", "A;<esc>j.", "one;\ntwo‸;"},
	{"‸one\ntwo", "ox<esc>.", "one\nx\n‸x\ntwo"},
	{"‸a b c d e f", "xx2.", "‸c d e f"},
	{"‸one two three", "dw2.", "‸"},
	{"‸onetwo\nonetwo", "vlldj0.", "two\n‸two"},
	{"‸one\ntwo\nthree\nfour", "Vj>jj.", "\tone\n\ttwo\n\t‸three\n\tfour"},
	{"‸a b\na b\na b", "qaxA;<esc>j0q@a", " b;\n b;\n‸a b"},
	{"‸a b\na b\na b", "qaxj0q@a@@", " b\n b\n‸ b"},
	{"‸one two three\nfour five", "dwj0vly0.", "two three\n‸five"},
	{"‸one two\nthree\nfour", "xjVyj.", "ne two\nthree\n‸our"},
	{"‸one\ntwo", "i1<esc>jvy.", "1one\n‸1two"},
	{"‸abcd\nefgh", "xqa.qj0@a", "cd\n‸fgh"},
	{"‸a\nb", "iZ<esc>qa.qj0@a", "ZZa\n‸Zb"},
	{"‸ABCDEFGH\nIJKLMNOP", "x0vlluj0.", "bcdEFGH\n‸ijkLMNOP"},
	{"\t‸a {\n\t\tb {", "o<enter>foo<esc>j.", "\ta {\n\n\t\tfoo\n\t\tb {\n\n\t\t\tfo‸o"},
	{"a {‸", "o}<esc>.", "a {\n}\n‸}"},
	{"‸abcdefghijklmno", "2x3.", "‸fghijklmno"},
	{"‸abcdefghijklmnopqrst", "10x3.", "‸nopqrst"},
	{"‸abcdefgh", "r5l2.", "55‸5defgh"},
	{"‸one two", "viwr<tab>", "‸\t\t\t two"},
	{"‸abc", "A<ctrl+t>x<ctrl+u><esc>", "\tab‸c"},
	{"‸one\none", "qa:s/one/two/<enter>jq@a", "two\n‸two"},
	{"‸a one\nb one\nc one", "qa/one<enter>xq@a", "a ne\nb ‸ne\nc one"},
	{"‸one\none", "qa:<esc>xq@a", "‸e\none"},
	// Marks.
	{"o‸ne\ntwo\nthree", "maGd'a", "‸"},
	{"o‸ne\ntwo\nthree", "maG`ax", "o‸e\ntwo\nthree"},
	{"o‸ne\ntwo\nthree", "maGd`a", "‸o\nthree"},
	// Commands.
	{"‸one\ntwo\nthree", ":3<enter>x", "one\ntwo\n‸hree"},
	{"‸one\ntwo\nthree", ":2,3d<enter>", "‸one"},
	{"‸one one\none", ":s/one/x/<enter>", "‸x one\none"},
	{"‸one one\none", ":%s/one/x/g<enter>", "x x\n‸x"},
	{"‸one one\none", ":%s/n/(&)/<enter>", "o(n)e one\n‸o(n)e"},
	{"‸a/b", `:s/\//-/<enter>`, "‸a-b"},
	{"‸b\nc\na", ":%sort<enter>", "‸a\nb\nc"},
	{"‸b\nc\na", ":2,$join<enter>", "b\n‸c a"},
	{"‸one\ntwo\nthree", "Vj:d<enter>", "‸three"},
	// Searching.
	{"‸one two one", "*x", "one two ‸ne"},
	{"one two o‸ne two one", "#x", "‸ne two one two one"},
}

func TestEdits(t *testing.T) {
	t.Parallel()
	for _, tc := range edits {
		t.Run(tc.keys+" in "+tc.text, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, tc.text)
			before := p.e.Text()
			p.press(tc.keys)
			if got := p.content(); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
			if p.k.mode != Normal {
				t.Errorf("it's in the mode %v", p.k.mode)
			}
			for p.e.Undo() {
			}
			if got := p.e.Text(); got != before {
				t.Errorf("after undoing it: %q, want %q", got, before)
			}
		})
	}
}

func TestSetNumbers(t *testing.T) {
	t.Parallel()
	p := newPage(t, "‸\ta")
	p.press(":set ts=2 so=3<enter>")
	if got := p.e.Buffer().TabWidth(); got != 2 {
		t.Errorf("a tab is %d wide", got)
	}
	p.press(":set ts=x<enter>")
	if s := p.screen(); !strings.Contains(s, "not a number") {
		t.Errorf("got\n%s", s)
	}
}

// TestScroll scrolls with the wheel, which the caret goes along with in each mode.
func TestScroll(t *testing.T) {
	t.Parallel()
	for keys, mode := range map[string]Mode{"$": Normal, "i": Insert, "v": Visual, "V": VisualLine} {
		p := newPage(t, "‸"+strings.Repeat("abc\n", 60))
		p.press(keys)
		for range 5 {
			p.run(p.ui.View(p.e).OnMouse(tea.MouseWheelMsg{X: 10, Y: 3, Button: tea.MouseWheelDown}))
		}
		p.draw()
		top := p.e.View().Pos().Line
		if at := p.e.Caret(); at.Line != top || top == 0 || at.Col == 3 {
			t.Errorf("after %q, the caret is at %v, and the top is %d", keys, at, top)
		}
		if p.k.mode != mode {
			t.Errorf("after %q, the mode is %v", keys, p.k.mode)
		}
		if keys == "V" {
			p.press("d")
			if p.e.Buffer().Len() != 60-top-1 {
				t.Errorf("%d lines are left after those down to %d are gone", p.e.Buffer().Len(), top)
			}
		}
	}
}

// TestBlockShown checks that what a block shows as selected is what it works on.
func TestBlockShown(t *testing.T) {
	t.Parallel()
	for _, keys := range []string{"<ctrl+v>jjl", "<ctrl+v>jj$", "jjl<ctrl+v>kk", "<ctrl+v>jjlo", "<ctrl+v>jjl<esc>"} {
		t.Run(keys, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, "a‸bcd\n\n\tx\nabcd").press(keys)
			got := p.draw()
			var rs []bloom.Range
			if p.k.mode.visual() {
				rs = p.k.selected(p.e)
			}
			p.e.View().Selected(rs...)
			if want := p.draw(); got != want {
				t.Errorf("got\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// TestBlockCut checks a block whose first line a program takes away.
func TestBlockCut(t *testing.T) {
	t.Parallel()
	p := newPage(t, "one\ntwo\nthree\nfour\n‸five").press("<ctrl+v>kkkk")
	p.e.Edit(bloom.Edit{From: pos{Line: 1, Col: 3}, To: pos{Line: 4, Col: 4}})
	p.draw()
	if got, want := p.press("Ix<esc>").e.Buffer().String(), "xone\nxtwo"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
