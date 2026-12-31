// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vim

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/petals/content/code/lang"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// page is a program that shows an editor with the keys of vim.
type page struct {
	t    *testing.T
	ui   *bloom.Root
	e    *editor.Editor
	k    *Keys
	w, h int
	got  []tea.Msg
}

// newPage returns a page with the text, in which ‸ is before the character that the
// caret is on.
func newPage(t *testing.T, content string) *page {
	t.Helper()
	p := &page{t: t, k: New(), w: 60, h: 12, ui: bloom.New()}
	before, _, _ := strings.Cut(content, "‸")
	p.e = editor.New(strings.Replace(content, "‸", "", 1)).Keys(p.k).OnPaste(nil).Language(lang.Go)
	p.draw()
	p.e.Go(pos{Line: strings.Count(before, "\n"), Col: len(before) - strings.LastIndexByte(before, '\n') - 1})
	p.draw()
	return p
}

func (p *page) draw() string {
	p.ui.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
	return p.ui.View(p.e).Content
}

// content returns the text with the caret marked.
func (p *page) content() string {
	lines := strings.Split(p.e.Buffer().String(), "\n")
	at := p.e.Caret()
	lines[at.Line] = lines[at.Line][:at.Col] + "‸" + lines[at.Line][at.Col:]
	return strings.Join(lines, "\n")
}

func (p *page) screen() string { return ansi.Strip(p.draw()) }

func typeName(v any) string { return fmt.Sprintf("%T", v) }

func stringOf(v any) string { return fmt.Sprint(v) }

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

var named = regexp.MustCompile(`^<(esc|enter|tab|space|backspace|delete|left|right|up|down|home|end|pgup|pgdown|(?:ctrl|alt|shift)\+[^>]+)>`)

// press presses keys, written as in vim: "dw", "<esc>" or "<ctrl+v>".
func (p *page) press(keys string) *page {
	for keys != "" {
		if m := named.FindStringSubmatch(keys); m != nil {
			strokes, err := key.Parse(m[1])
			if err != nil {
				p.t.Fatal(err)
			}
			p.take(strokes[0].Msg())
			keys = keys[len(m[0]):]
		} else {
			r, n := utf8.DecodeRuneInString(keys)
			p.take(tea.KeyPressMsg{Code: r, Text: string(r)})
			keys = keys[n:]
		}
		p.draw()
	}
	return p
}
