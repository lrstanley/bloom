// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/syntax"
	tea "charm.land/bubbletea/v2"
)

// names is an assistant that knows a few names.
func names() Assist {
	return Assist{
		Triggers: ".",
		Complete: func(_ context.Context, _ Doc, trigger string) ([]Completion, error) {
			if trigger == "." {
				return []Completion{{Label: "Println", Detail: "func(a ...any)", Doc: "Println writes a line.", Kind: syntax.Function}}, nil
			}
			return []Completion{
				{Label: "printLine", Kind: syntax.Function},
				{Label: "print", Insert: "print()", Kind: syntax.Function, Also: []bloom.Edit{{Text: "import x\n"}}},
				{Label: "prefix", Kind: syntax.Variable},
				{Label: "other"},
			}, nil
		},
		Hover: func(_ context.Context, _ Doc) (string, error) {
			return "```go\nfunc f()\n```\nf does \x1b[31mnothing.", nil
		},
		Definition: func(_ context.Context, d Doc) ([]Location, error) {
			switch d.At.Line {
			case 0:
				return []Location{{At: bloom.Pos{Line: 1, Col: 2}}}, nil
			case 1:
				return []Location{{Path: "b.go", At: bloom.Pos{Line: 9}}}, nil
			}
			return nil, errors.New("the server is not ready")
		},
		Format: func(_ context.Context, _ Doc) ([]bloom.Edit, error) {
			return []bloom.Edit{{From: bloom.Pos{}, To: bloom.Pos{Col: 2}}}, nil
		},
	}
}

func TestComplete(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "‸")
	p.e.Assist(names())
	p.write("pr")
	if !p.e.Completing() {
		t.Fatal("typing a word doesn't open the menu")
	}
	if s := p.screen(); !strings.Contains(s, "prefix") || strings.Contains(s, "other") {
		t.Errorf("the menu doesn't have what matches:\n%s", s)
	}
	p.write("il") // "printLine" by its letters
	if s := p.screen(); !strings.Contains(s, "printLine") || strings.Contains(s, "prefix") {
		t.Errorf("the menu wasn't narrowed:\n%s", s)
	}
	p.press("enter")
	p.want("printLine‸")
	if p.e.Completing() {
		t.Error("the menu is still open")
	}

	// One that has edits elsewhere is undone as one.
	p = newPage(t, 60, 12, "‸")
	p.e.Assist(names())
	p.write("print")
	p.press("tab")
	p.want("import x\nprint()‸")
	p.press("ctrl+z")
	p.want("print‸")

	// A trigger opens it without a word.
	p = newPage(t, 80, 12, "fmt‸")
	p.e.Assist(names())
	p.write(".")
	if s := p.screen(); !strings.Contains(s, "Println func(a ...any)") || !strings.Contains(s, "Println writes a line.") {
		t.Errorf("the menu isn't there:\n%s", s)
	}
	p.press("esc")
	if p.e.Completing() {
		t.Error("esc doesn't close the menu")
	}
	p.want("fmt.‸")
}

func TestMenuKeysAndMouse(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "p‸")
	p.e.Assist(names())
	p.press("ctrl+space", "down", "down", "down", "up")
	if got := p.e.complete.at; got != 2 {
		t.Errorf("the item %d is selected, want 2", got)
	}
	p.press("up", "up", "up")
	if got := p.e.complete.at; got != len(p.e.complete.shown)-1 {
		t.Errorf("going up from the first went to %d", got)
	}
	for y, line := range strings.Split(p.screen(), "\n") {
		if strings.Contains(line, "prefix") {
			p.take(tea.MouseClickMsg{X: 6, Y: y, Button: tea.MouseLeft})
			break
		}
	}
	p.want("prefix‸")
}

func TestStaleAnswers(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "p‸")
	p.e.Assist(names())
	late := p.e.Complete()
	msg := late()
	p.press("left") // the caret isn't there anymore
	p.take(msg)
	if p.e.Completing() {
		t.Error("the menu opened where the caret was before")
	}
	stopped := make(chan struct{})
	p.e.Assist(Assist{Hover: func(ctx context.Context, _ Doc) (string, error) {
		<-ctx.Done()
		close(stopped)
		return "", ctx.Err()
	}})
	cmd := p.e.Hover()
	go cmd()
	p.press("right")
	<-stopped
}

func TestHover(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "\n\n\n\n\n\nf‸()")
	p.e.Assist(names())
	p.press("f1")
	s := p.screen()
	if !strings.Contains(s, "func f()") || !strings.Contains(s, "f does") || strings.Contains(s, "```") {
		t.Errorf("it doesn't say what f is:\n%s", s)
	}
	if strings.Contains(p.draw(), "\x1b[31mnothing") {
		t.Error("an escape sequence got through")
	}
	p.press("left")
	if strings.Contains(p.screen(), "func f()") {
		t.Error("it's still there after the caret moved")
	}
}

func TestDefinition(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "o‸ne\ntwo\nthree")
	p.e.Assist(names())
	p.press("f12")
	p.want("one\ntw‸o\nthree")
	p.press("f12")
	want := OpenMsg{ID: p.e.ID(), Path: "b.go", At: bloom.Pos{Line: 9}}
	if !slices.Contains(p.got, tea.Msg(want)) {
		t.Errorf("it didn't ask to open b.go: %v", p.got)
	}
	p.press("down", "f12")
	if !strings.Contains(p.screen(), "the server is not ready") {
		t.Errorf("it doesn't show the error:\n%s", p.screen())
	}
}

func TestFormat(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "  on‸e")
	p.e.Assist(names())
	p.press("alt+shift+f")
	p.want("on‸e")
	cmd := p.e.Format()
	p.write("x")
	p.run(cmd) // its edits are for the text before
	p.want("onx‸e")
}

func TestChangedIsTold(t *testing.T) {
	t.Parallel()
	var told []string
	p := newPage(t, 60, 12, "a‸")
	p.e.Assist(Assist{Changed: func(_ context.Context, d Doc) error {
		told = append(told, d.String())
		return nil
	}})
	p.run(p.e.Init())
	p.write("b")
	if want := []string{"a\n", "ab\n"}; !slices.Equal(told, want) {
		t.Errorf("it was told %q, want %q", told, want)
	}
}

func TestDiagnosticsMove(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "‸one two")
	rev := p.e.Buffer().Rev()
	p.write("a\n")
	d := code.Diagnostic{From: bloom.Pos{Col: 4}, To: bloom.Pos{Col: 7}, Tone: style.Danger, Message: "no such name"}
	p.e.DiagnosticsAt("test", rev, d)
	ds := p.e.View().Problems()
	if want := (bloom.Pos{Line: 1, Col: 4}); len(ds) != 1 || ds[0].From != want {
		t.Fatalf("the problem is at %v, want %v", ds, want)
	}
	if s := p.screen(); !strings.Contains(s, "one two  ■ no such name") || !strings.Contains(s, "✗ 1") {
		t.Errorf("it isn't shown:\n%s", s)
	}
	p.press("f8")
	p.want("a\none ‸two")
}

func TestCompleteWords(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "far\nnear nearly\nnea‸\nnearby")
	got, err := CompleteWords(t.Context(), p.e.doc(), "")
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, c := range got {
		labels = append(labels, c.Label)
	}
	if want := []string{"near", "nearly", "nearby", "far"}; !slices.Equal(labels, want) {
		t.Errorf("got %q, want %q", labels, want)
	}
}
