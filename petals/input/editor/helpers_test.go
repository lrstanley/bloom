// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// page is a program that shows an editor.
type page struct {
	t     *testing.T
	ui    *bloom.Root
	e     *Editor
	focus bloom.Focus
	w, h  int
	got   []tea.Msg
}

func dark() *style.Theme {
	c := style.Colors{Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true}
	for s, hex := range map[style.Slot]string{ //nolint:exhaustive // The others are made from these.
		style.Red: "#f7768e", style.Green: "#9ece6a", style.Yellow: "#e0af68",
		style.Blue: "#7aa2f7", style.Magenta: "#bb9af7", style.Cyan: "#7dcfff",
	} {
		c.ANSI[s] = lipgloss.Color(hex)
	}
	return style.New(style.Derive(c, style.DepthTrue))
}

// newPage returns a page with the text, in which ‸ is the caret, and « the start of the
// selection.
func newPage(t *testing.T, w, h int, text string) *page {
	t.Helper()
	return newThemed(t, dark(), colorprofile.TrueColor, w, h, text)
}

func newThemed(t *testing.T, th *style.Theme, pr colorprofile.Profile, w, h int, text string) *page {
	t.Helper()
	p := &page{t: t, w: w, h: h}
	plain, sel := marked(text)
	p.e = New(plain).FocusFrom(&p.focus).OnPaste(nil)
	p.ui = bloom.New(bloom.WithTheme(th), bloom.WithFocus(&p.focus))
	p.ui.Update(tea.ColorProfileMsg{Profile: pr})
	p.e.Focus()
	p.e.Select(sel)
	p.draw()
	return p
}

func marked(text string) (string, bloom.Range) {
	pos := func(s string) bloom.Pos {
		return bloom.Pos{Line: strings.Count(s, "\n"), Col: len(s) - strings.LastIndexByte(s, '\n') - 1}
	}
	drop := strings.NewReplacer("‸", "", "«", "")
	var sel bloom.Range
	if before, _, ok := strings.Cut(text, "‸"); ok {
		sel = caretAt(pos(drop.Replace(before)))
	}
	if before, _, ok := strings.Cut(text, "«"); ok {
		sel.Anchor = pos(drop.Replace(before))
	}
	return drop.Replace(text), sel
}

// text returns the text with the caret and the selection marked.
func (p *page) text() string {
	sel := p.e.Selection()
	lines := strings.Split(p.e.Buffer().String(), "\n")
	put := func(at bloom.Pos, s string) { l := lines[at.Line]; lines[at.Line] = l[:at.Col] + s + l[at.Col:] }
	switch {
	case sel.Empty():
		put(sel.Head, "‸")
	case sel.Head.Before(sel.Anchor):
		put(sel.Anchor, "«")
		put(sel.Head, "‸")
	default:
		put(sel.Head, "‸")
		put(sel.Anchor, "«")
	}
	return strings.Join(lines, "\n")
}

func (p *page) want(text string) {
	p.t.Helper()
	if got := p.text(); got != text {
		p.t.Errorf("got:\n%s\nwant:\n%s", got, text)
	}
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.e).Content
}

func (p *page) screen() string {
	lines := strings.Split(ansi.Strip(p.draw()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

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
	p.got = append(p.got, msg)
	cmd := p.ui.Update(msg)
	own, _ := p.e.Update(msg, p.ui.Frame())
	p.run(cmd)
	p.run(own)
}

func (p *page) run(cmd tea.Cmd) {
	if cmd != nil {
		p.take(cmd())
	}
}

// press presses keys, such as "ctrl+z". Those that aren't one are typed.
func (p *page) press(keys ...string) {
	for _, k := range keys {
		strokes, err := key.Parse(k)
		if err != nil {
			p.t.Fatal(err)
		}
		p.take(strokes[0].Msg())
		p.draw()
	}
}

func (p *page) write(s string) {
	for _, r := range s {
		switch r {
		case '\n':
			p.press("enter")
		default:
			p.take(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	p.draw()
}
