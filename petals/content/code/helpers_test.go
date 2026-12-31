// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

const src = `package main

import "fmt"

/* greet says hello,
   unless there's no one there. */
func greet(i int) error {
	if i == 0 {
		return errors.New("no one\tthere")
	}
	fmt.Println("hello", i)

	return nil
}
`

// words is a small highlighter, which knows words, strings, numbers and comments.
type words struct{ lines int }

const inComment syntax.State = 1

func (h *words) Line(prev syntax.State, line string, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	h.lines++
	kinds := map[string]syntax.Kind{
		"package": syntax.Keyword, "import": syntax.Keyword, "func": syntax.Keyword, "if": syntax.Keyword,
		"return": syntax.Keyword, "int": syntax.Type, "error": syntax.Type, "nil": syntax.Constant,
	}
	word := func(c byte) bool { return c == '_' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' }
	for i := 0; i < len(line); {
		j := i + 1
		kind := syntax.Plain
		switch c := line[i]; {
		case prev == inComment || strings.HasPrefix(line[i:], "/*"):
			kind, j = syntax.Comment, len(line)
			prev = inComment
			if k := strings.Index(line[i:], "*/"); k >= 0 {
				j, prev = i+k+2, 0
			}
		case c == '"':
			kind = syntax.String
			for j < len(line) && line[j-1:j+1] != `"` && line[j] != '"' {
				j++
			}
			j = min(j+1, len(line))
		case c >= '0' && c <= '9':
			kind = syntax.Number
		case word(c):
			for j < len(line) && word(line[j]) {
				j++
			}
			kind = kinds[line[i:j]]
			if kind == syntax.Plain && j < len(line) && line[j] == '(' {
				kind = syntax.Function
			}
		case strings.IndexByte("(){}.,", c) >= 0:
			kind = syntax.Punctuation
		}
		if kind != syntax.Plain {
			dst = append(dst, syntax.Token{Start: i, End: j, Kind: kind})
		}
		i = j
	}
	return dst, prev
}

// whole is words for all of a text at once.
func whole(calls *int) syntax.Whole {
	return func(_ context.Context, text string) [][]syntax.Token {
		*calls++
		var out [][]syntax.Token
		var state syntax.State
		for line := range strings.SplitSeq(text, "\n") {
			var toks []syntax.Token
			toks, state = new(words).Line(state, line, nil)
			out = append(out, toks)
		}
		return out
	}
}

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, a light one, one with 16 colors, and
// one without any.
func terminals() map[string]terminal {
	page := func(bg, fg string, cs ...string) *style.Theme {
		c := style.Colors{Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), Paint: true}
		for i, s := range []style.Slot{style.Red, style.Green, style.Yellow, style.Blue, style.Magenta, style.Cyan} {
			c.ANSI[s] = lipgloss.Color(cs[i])
		}
		return style.New(style.Derive(c, style.DepthTrue))
	}
	return map[string]terminal{
		"truecolor": {page("#1a1b26", "#c0caf5", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff"), colorprofile.TrueColor},
		"light":     {page("#fafafa", "#202020", "#c62828", "#2e7d32", "#b26a00", "#1565c0", "#7b1fa2", "#00838f"), colorprofile.TrueColor},
		"16":        {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor":   {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
}

// page is a program that shows a view.
type page struct {
	ui    *bloom.Root
	v     *View
	focus bloom.Focus
	w, h  int
	got   []tea.Msg
}

func newPage(tm terminal, w, h int, text string) *page {
	p := &page{w: w, h: h, v: New(text).Highlighter(&words{})}
	p.ui = bloom.New(bloom.WithTheme(tm.theme), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	p.v.FocusFrom(&p.focus).Focus()
	return p
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.v).Content
}

func (p *page) rows() []string { return strings.Split(plain(p.draw()), "\n") }

// take gives the program a message, and what it leads to.
func (p *page) take(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, cmd := range msg {
			p.run(cmd)
		}
		return
	}
	if !strings.HasPrefix(fmt.Sprintf("%T", msg), "bloom.") { // the root's own
		p.got = append(p.got, msg)
	}
	cmd := p.ui.Update(msg)
	own, _ := p.v.Update(msg, p.ui.Frame())
	p.run(cmd)
	p.run(own)
}

func (p *page) run(cmd tea.Cmd) {
	if cmd != nil {
		p.take(cmd())
	}
}

func (p *page) press(keys ...string) {
	for _, k := range keys {
		strokes, err := key.Parse(k)
		if err != nil {
			panic(err)
		}
		p.take(strokes[0].Msg())
		p.draw()
	}
}

// click clicks a cell of the screen.
func (p *page) click(x, y int, mod tea.KeyMod) {
	at := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft, Mod: mod}
	for _, msg := range []tea.MouseMsg{tea.MouseClickMsg(at), tea.MouseReleaseMsg(at)} {
		v := p.ui.View(p.v)
		p.run(v.OnMouse(msg))
	}
	p.draw()
}

func (p *page) sent(t *testing.T) tea.Msg {
	t.Helper()
	if len(p.got) == 0 {
		t.Fatal("nothing was sent")
	}
	return p.got[len(p.got)-1]
}

func plain(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func problems() []Diagnostic {
	return []Diagnostic{
		{From: bloom.Pos{Line: 8, Col: 9}, To: bloom.Pos{Line: 8, Col: 15}, Tone: style.Danger, Message: "undefined: errors", Source: "compiler"},
		{From: bloom.Pos{Line: 2, Col: 7}, To: bloom.Pos{Line: 2, Col: 12}, Tone: style.Warning, Message: "\"fmt\" could be shorter"},
		{From: bloom.Pos{Line: 6, Col: 11}, To: bloom.Pos{Line: 6, Col: 12}, Tone: style.Neutral, Message: "i is short"},
	}
}

func colorIs(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	r1, g1, b1, _ := a.RGBA()
	r2, g2, b2, _ := b.RGBA()
	return slices.Equal([]uint32{r1 >> 8, g1 >> 8, b1 >> 8}, []uint32{r2 >> 8, g2 >> 8, b2 >> 8})
}
