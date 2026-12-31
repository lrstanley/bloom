// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// find returns the cell of the screen that s is at.
func (p *page) find(s string) (x, y int) {
	p.t.Helper()
	for y, line := range strings.Split(p.screen(), "\n") {
		if before, _, ok := strings.Cut(line, s); ok {
			return ansi.StringWidth(before), y
		}
	}
	p.t.Fatalf("%q isn't on screen:\n%s", s, p.screen())
	return 0, 0
}

func (p *page) point(x, y int) { p.take(tea.MouseMotionMsg{X: x, Y: y}); p.draw() }

func (p *page) sees(s string, want bool) {
	p.t.Helper()
	if strings.Contains(p.screen(), s) != want {
		p.t.Errorf("%q is on screen: %v, want %v:\n%s", s, !want, want, p.screen())
	}
}

func TestMouseHover(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 14, "\n\n\n\n\n\n\n\none.two\n‸\n")
	var at []bloom.Pos
	p.e.Assist(Assist{Hover: func(_ context.Context, d Doc) (string, error) {
		at = append(at, d.At)
		from := d.Text.Text(d.At.Line)[d.At.Col:]
		return "about " + from[:3], nil
	}})
	p.draw()
	x, y := p.find("two")
	p.point(x+1, y)
	p.sees("about two", true)
	if want := (bloom.Pos{Line: 8, Col: 4}); len(at) != 1 || at[0] != want {
		t.Errorf("asked about %v, want %v", at, want)
	}
	if p.e.Caret() != (bloom.Pos{Line: 9}) {
		t.Errorf("the caret moved to %v", p.e.Caret())
	}
	p.point(x+2, y) // still the same word
	if len(at) != 1 {
		t.Errorf("it was asked %d times", len(at))
	}
	// It stays while the pointer is on it, and closes once it leaves.
	bx, by := p.find("about two")
	p.point(bx, by)
	p.sees("about two", true)
	p.point(50, 12)
	p.sees("about two", false)

	ox, _ := p.find("one")
	p.point(ox, y)
	p.sees("about one", true)
	p.write("x")
	p.sees("about one", false)
	p.point(50, 12)
	p.point(ox, y)
	p.sees("about one", true)
	p.press("esc")
	p.sees("about one", false)

	n := len(at)
	p.e.MouseHover(false)
	p.draw()
	p.point(50, 12)
	p.point(ox, y)
	if len(at) != n {
		t.Error("it's asked although it's off")
	}
}

// TestHoverProblem checks that what's wrong is said under the pointer, also without an
// assistant.
func TestHoverProblem(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 14, "‸\n\n\n\n\n\n\n\none two")
	p.e.View().Diagnostics(code.Diagnostic{
		From: bloom.Pos{Line: 8, Col: 4}, To: bloom.Pos{Line: 8, Col: 7}, Message: "no such name", Source: "vet", Tone: style.Danger,
	})
	p.draw()
	x, y := p.find("two")
	p.point(x, y)
	p.sees("✗ no such name  vet", true)
	p.point(x-4, y)
	p.sees("✗ no such name  vet", false)
}

// calls says how f(a, b) is called, as a server would.
func calls(_ context.Context, d Doc, _ string) (Signatures, error) {
	before, _ := d.Line()
	i := strings.LastIndexByte(before, '(')
	if i < 0 || strings.Contains(before[i:], ")") {
		return Signatures{}, nil
	}
	return Signatures{Param: strings.Count(before[i:], ","), All: []Signature{{
		Label: "f(first int, second string)", Doc: "f does things.\n\nAnd more.",
		Params: []Param{{From: 2, To: 11}, {From: 13, To: 26, Doc: "The second one."}},
	}}}, nil
}

func TestSignatures(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 14, "\n\n\n\n\n\nf‸")
	a := names()
	a.Signatures, a.SignatureTriggers = calls, "(,"
	p.e.Assist(a)
	p.write("(")
	p.sees("f(first int, second string)", true)
	p.sees("f does things.", true)
	p.sees("And more", false)
	p.write("pr")
	p.sees("f(first int, second string)", true)
	p.sees("prefix", true) // the menu is under it
	p.press("esc")
	p.sees("prefix", false)
	p.sees("f(first int", true)
	p.write(", ")
	p.sees("The second one.", true)
	if got, ok := p.e.call.param(); !ok || got.From != 13 {
		t.Errorf("the parameter is %v", got)
	}
	p.write("x)")
	p.sees("f(first int", false)
	p.press("left")
	p.sees("f(first int", false)
	p.press("alt+shift+k")
	p.sees("f(first int", true)
	p.press("esc")
	p.sees("f(first int", false)
	p.want("\n\n\n\n\n\nf(pr, x‸)")

	// At the top there's only room under the text, where the menu is too.
	p = newPage(t, 60, 14, "f‸")
	p.e.Assist(a)
	p.write("(pr")
	p.sees("f(first int", true)
	p.sees("prefix", true)
}

func TestProse(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 14, "‸")
	for in, want := range map[string]string{
		"plain, a * b_c * d":                 "plain, a * b_c * d",
		"# Title\n\n\n---\n\nText\n\n":       "Title\n\nText",
		"**bold** and *soft* `x := 1`":       "bold and soft x := 1",
		`a \*star\* \\ 1\.2`:                 `a *star* \ 1.2`,
		"```go\nx := `a`\n\n```\nafter":      "x := `a`\n\nafter",
		"```\nnever ends":                    "never ends",
		"[text](https://example.com) (more)": "text (more)",
		"[a][b] [c] (d) ](":                  "[a][b] [c] (d) ](",
		"# not#a#title\n#either":             "not#a#title\n#either",
		"``` ```\n*\n**\n_\n[](\n`":          "*\n**\n_\n[](\n`",
	} {
		if got := ansi.Strip(p.e.prose(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	link := p.e.prose("[ok](https://example.com) [bad](file:///etc/passwd) [worse](https://a\x1b]8;;evil)")
	if !strings.Contains(link, ansi.SetHyperlink("https://example.com")) || strings.Contains(link, "file:") || strings.Contains(link, "\x1b]8;;evil") {
		t.Errorf("got %q", link)
	}
}

func FuzzProse(f *testing.F) {
	f.Add("**a** `b` [c](d) \\e _f_\n```go\ng\n```")
	e := New("")
	f.Fuzz(func(t *testing.T, s string) {
		if strings.Contains(e.prose(s), "\x1b[2J") {
			t.Error("an escape sequence got through")
		}
	})
}
