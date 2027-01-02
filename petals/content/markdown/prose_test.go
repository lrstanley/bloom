// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const proseText = "# Title\n\nSome *text* that is\nin two lines.\n\n- one\n\n- two\n\n  more of two\n\n1. first\n\n2. second\n\n" +
	"```go\nfunc main() {\n\n\tprintln(\"a\")\n}\n```\n\nAfter the code.\n\n> a quote\n>\n> goes on\n\n" +
	"| a | b |\n|---|---|\n| 1 | 2 |\n\n~~~~\n~~~\nnot the end\n~~~~\nRight after.\n\n**Bold** start.\n\n## Title\n\nThe end.\n"

func drawn(p *Prose, w int) string {
	h := p.Rows(style.Default().On(style.Background), w)
	return ansi.Strip(bloom.Render(w, h, p.Part(0, h)))
}

func whole(text string, w int) string {
	p := New("").Prose()
	p.SetText(text, true)
	return drawn(p, w)
}

func TestProseStreams(t *testing.T) {
	p := New("").Prose()
	for i := range len(proseText) {
		text := proseText[:i+1]
		p.SetText(text, false)
		if got, want := drawn(p, 40), whole(text, 40); got != want {
			t.Fatalf("after %q:\n%s\nwant:\n%s", text[max(0, i-30):], got, want)
		}
	}
	if p.cut < strings.Index(proseText, "## Title") {
		t.Errorf("read again from %d of %d", p.cut, len(proseText))
	}
	p.SetText(proseText, true)
	if got, want := drawn(p, 40), whole(proseText, 40); got != want {
		t.Errorf("done:\n%s\nwant:\n%s", got, want)
	}
}

func TestProseParts(t *testing.T) {
	p := New("").Prose()
	p.SetText(proseText, true)
	all := strings.Split(drawn(p, 40), "\n")
	for from := range all {
		for _, n := range []int{1, 5} {
			to := min(from+n, len(all))
			got := ansi.Strip(bloom.Render(40, to-from, p.Part(from, to)))
			if want := strings.Join(all[from:to], "\n"); got != want {
				t.Fatalf("rows %d to %d:\n%s\nwant:\n%s", from, to, got, want)
			}
		}
	}
}

// TestProseMark checks that as many matches are counted as are marked, and that each is on the
// row that it's said to be on, whether the text is done or still being written.
func TestProseMark(t *testing.T) {
	text := strings.Repeat(proseText, 2)
	blinks := regexp.MustCompile(`\x1b\[(\d+;)*5(;\d+)*m`)
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).On(style.Background)
	for _, word := range []string{"o", "Title", "text that is", "main", "two", "quote", "nothing"} {
		re := regexp.MustCompile("(?i)" + word)
		for _, w := range []int{20, 60} {
			for _, done := range []bool{true, false} {
				p := New("").StylesFunc(func(sc style.Scope) Styles {
					st := DefaultStyles(sc)
					st.Match, st.MatchCurrent = lipgloss.NewStyle(), lipgloss.NewStyle().Blink(true)
					return st
				}).Prose()
				p.Mark(re, 0)
				p.SetText(text, done)
				n, h := p.Count(text, re), p.Rows(sc, w)
				if (n == 0) != (word == "nothing") {
					t.Errorf("there are %d of %q", n, word)
				}
				for i := range n {
					p.Mark(re, i)
					at := -1
					for y, row := range strings.Split(bloom.Render(w, h, p.Part(0, h)), "\n") {
						if blinks.MatchString(row) {
							at = y
							break
						}
					}
					if at < 0 || at != p.RowOf(i) {
						t.Errorf("%q in %d columns: match %d of %d is on row %d, and it says %d", word, w, i, n, at, p.RowOf(i))
					}
				}
				p.Mark(re, n)
				if blinks.MatchString(bloom.Render(w, h, p.Part(0, h))) {
					t.Errorf("there are more than %d of %q", n, word)
				}
			}
		}
	}
}

// TestProseBlocks checks that each of the blocks of code that came in at once has its own code,
// whatever the text was cut into.
func TestProseBlocks(t *testing.T) {
	t.Parallel()
	p := New("").Prose()
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).On(style.Background)
	text := ""
	for _, s := range []string{"```go\n", "first()\n```\n\n```go\n", "second()\n\n\n```\n\n```go\n", strings.Repeat("a", 50) + "\rb\n\nthird()\n", "```\n"} {
		text += s
		p.SetText(text, false)
		whole := New("").Prose()
		whole.SetText(text, true)
		h := p.Rows(sc, 40)
		if want := whole.Rows(sc, 40); h != want {
			t.Errorf("%q has %d rows, want %d", text, h, want)
		}
		if got, want := bloom.Render(40, h, p.Part(0, h)), bloom.Render(40, h, whole.Part(0, h)); got != want {
			t.Errorf("%q came in as\n%s\nwant\n%s", text, got, want)
		}
	}
}

// What's copied from code is what's in the document, however it's drawn.
func TestCopyCode(t *testing.T) {
	code := "func main() {\n\tif true {\n\t\tprintln(\"a long line that has to be wrapped somewhere\")\n\t}\n}"
	ui := bloom.New()
	v := New("Before.\n\n```go\n" + code + "\n```\n\nAfter.").HideScrollbar(true)
	ui.Render(30, 20, bloom.Box(ui.Theme().Text(), v).ID("all").Selectable())
	ui.SelectAll("all")
	got, _ := ui.Selection()
	if want := "Before.\n\n" + code + "\n\nAfter."; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func BenchmarkProseStream(b *testing.B) {
	var long strings.Builder
	for i := range 400 {
		fmt.Fprintf(&long, "## Part %d\n\nSome *text* with `code` in it, and more that goes on for a while.\n\n```go\nfunc f%d() int {\n\treturn %d\n}\n```\n\n", i, i, i)
	}
	sc := style.Default().On(style.Background)
	for _, kind := range []string{"added to", "read again"} {
		b.Run(kind, func(b *testing.B) {
			p := New("").Prose()
			p.SetText(long.String(), false)
			p.Rows(sc, 80)
			text := long.String()
			for i := 0; b.Loop(); i++ {
				if text += "word "; i%50 == 49 {
					text = long.String()
				}
				p.SetText(text, kind == "read again")
				p.Rows(sc, 80)
			}
		})
	}
}

// BenchmarkProsePart is how long a screen of a text that's very long takes, and a word that's
// added to it.
func BenchmarkProsePart(b *testing.B) {
	code := "```go\n" + strings.Repeat("func f(a, b int) int { return a + b } // and so on\n", 5000)
	for name, text := range map[string]string{
		"paragraphs": strings.Repeat("Some *text* with `code` in it, and more that goes on for a while, until it wraps in most terminals.\n\n", 10_000),
		"code":       code,
		"list":       strings.Repeat("- an *item* of a list\n", 5000),
		"table":      "| a | b |\n|---|---|\n" + strings.Repeat("| one *cell* | another |\n", 1000),
	} {
		draw := func(ui *bloom.Root, p *Prose, at int) {
			p.Rows(ui.Theme().On(style.Background), 100)
			ui.Render(102, 40, bloom.Column(p.Part(at, at+40)))
		}
		b.Run(name+"/still", func(b *testing.B) {
			ui, p := bloom.New(), New("").Prose()
			p.SetText(text, true)
			for b.Loop() {
				draw(ui, p, 500)
			}
		})
		b.Run(name+"/written", func(b *testing.B) {
			ui, p := bloom.New(), New("").Prose()
			p.SetText(text, false)
			n := p.Rows(ui.Theme().On(style.Background), 100)
			draw(ui, p, n-40)
			for b.Loop() {
				text += "word "
				p.SetText(text, false)
				draw(ui, p, n-40)
			}
		})
	}
}

// TestProseRules checks that a text that starts with a line across is all there. Only a file
// has data at its start.
func TestProseRules(t *testing.T) {
	const text = "---\n\nThe first needle.\n\n---\n\nThe second needle.\n"
	if got := whole(text, 40); strings.Count(got, "needle") != 2 {
		t.Errorf("some of it is missing:\n%s", got)
	}
	p := New("").Prose()
	for i := range len(text) {
		p.SetText(text[:i+1], false)
		if got, want := drawn(p, 40), whole(text[:i+1], 40); got != want {
			t.Fatalf("after %q:\n%s\nwant:\n%s", text[:i+1], got, want)
		}
	}
	if n := p.Count(text, regexp.MustCompile("needle")); n != 2 {
		t.Errorf("it has %d matches", n)
	}
}
