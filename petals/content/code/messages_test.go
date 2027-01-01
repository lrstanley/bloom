// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

func TestMessagesBelow(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 40, 14, "func f() {\n\tone()\n\ttwo()\n}\n\nlast\n")
	p.v.MessagesBelow(true).Diagnostics(
		Diagnostic{From: bloom.Pos{Line: 1, Col: 1}, To: bloom.Pos{Line: 1, Col: 4}, Tone: style.Danger, Message: "one isn't a function that exists anywhere in the package", Source: "vet", Code: "E1"},
		Diagnostic{From: bloom.Pos{Line: 1, Col: 4}, To: bloom.Pos{Line: 1, Col: 6}, Tone: style.Info, Message: "first\nsecond"},
		Diagnostic{From: bloom.Pos{Line: 5}, To: bloom.Pos{Line: 5, Col: 4}, Message: "at the end"},
		Diagnostic{From: bloom.Pos{Line: 2}, To: bloom.Pos{Line: 2, Col: 4}, Tone: style.Warning},
	)
	find := func(s string) int {
		t.Helper()
		rows := p.rows()
		for y, row := range rows {
			if strings.Contains(row, s) {
				return y
			}
		}
		t.Fatalf("%q isn't in\n%s", s, strings.Join(rows, "\n"))
		return 0
	}
	one, two := find("one()"), find("two()")
	if find("└ one isn't") != one+1 || find("(vet E1)") >= find("└ first") || find("second") != two-1 {
		t.Errorf("the messages aren't all below their line:\n%s", strings.Join(p.rows(), "\n"))
	}
	if find("at the end") != find("last")+1 {
		t.Error("the message of the last line isn't below it")
	}

	// They move with their line, in the view that's given before the next frame too.
	p.v.Buffer().Insert(bloom.Pos{}, "// A comment.\n")
	vp, _ := p.v.Viewport(p.ui.Frame())
	at, _ := vp.CellOf(bloom.Pos{Line: 3})
	p.draw()
	if find("two()") != two+1 || at.Y != two+1 {
		t.Errorf("after an edit the line is on row %d, and was said to be on %d", find("two()"), at.Y)
	}
	// Those of lines that are folded away aren't shown.
	p.v.Folding(true).FoldLines(1, 4)
	if s := strings.Join(p.rows(), "\n"); strings.Contains(s, "└ one") || !strings.Contains(s, "└ at the end") {
		t.Errorf("the messages of the fold are shown, or not those after it:\n%s", s)
	}
}

func TestMessagesBelowCaret(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 40, 10, "one\ntwo\nthree")
	sel := bloom.Range{}
	p.v.Caret(&sel, nil).MessagesBelow(true).Messages(CaretMessages).Diagnostics(
		Diagnostic{Message: "first"}, Diagnostic{From: bloom.Pos{Line: 1}, Message: "second"})
	if s := p.draw(); !strings.Contains(s, "first") || strings.Contains(s, "second") {
		t.Errorf("the messages aren't those of the caret's line:\n%s", plain(s))
	}
	sel.Head.Line = 1
	if s := p.draw(); strings.Contains(s, "first") || !strings.Contains(s, "second") {
		t.Errorf("the messages didn't follow the caret:\n%s", plain(s))
	}
}

// Go's messages have lines that start with a tab.
func TestMessagesBelowTabs(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 40, 10, "f(1)\n")
	p.v.MessagesBelow(true).Diagnostics(Diagnostic{Message: "not enough arguments\n\thave (int)"})
	if s := strings.Join(p.rows(), "\n"); !strings.Contains(s, "      have (int)") {
		t.Errorf("the tab isn't a space:\n%s", s)
	}
}
