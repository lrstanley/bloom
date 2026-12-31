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
)

// finder is an assistant that runs in the program, and has something to say about a word.
func finder(word string) Assist {
	return Assist{
		Triggers: word[:1],
		Check: func(_ context.Context, d Doc) (out []code.Diagnostic, _ error) {
			for i, line := range d.Text.Lines() {
				if at := strings.Index(line, word); at >= 0 {
					out = append(out, code.Diagnostic{From: bloom.Pos{Line: i, Col: at}, To: bloom.Pos{Line: i, Col: at + len(word)}, Tone: style.Warning, Message: word})
				}
			}
			return out, nil
		},
		Tokens: func(_ context.Context, d Doc) ([][]syntax.Token, error) {
			out := make([][]syntax.Token, d.Text.Len())
			for i, line := range d.Text.Lines() {
				if at := strings.Index(line, word); at >= 0 {
					out[i] = []syntax.Token{{Start: at, End: at + len(word), Kind: syntax.Type}}
				}
			}
			return out, nil
		},
		Complete: func(context.Context, Doc, string) ([]Completion, error) { return []Completion{{Label: word}}, nil },
		Hover: func(_ context.Context, d Doc) (string, error) {
			if before, _ := d.Line(); strings.Contains(before, word) {
				return "about " + word, nil
			}
			return "", errors.New("not " + word)
		},
	}
}

func (p *page) problems() string {
	var out []string
	for _, d := range p.e.View().Problems() {
		out = append(out, d.Message)
	}
	return strings.Join(out, " ")
}

func TestCheck(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 6, "a bad day‸")
	plain := p.draw()
	p.e.Assist(finder("bad"))
	p.run(p.e.Init())
	if p.problems() != "bad" || p.draw() == plain {
		t.Errorf("at first, it says %q", p.problems())
	}
	p.write("\nbad")
	if p.problems() != "bad bad" {
		t.Errorf("after a change, it says %q", p.problems())
	}
	p.press("ctrl+z", "ctrl+z", "ctrl+z")
	// What another found stays.
	p.e.DiagnosticsAt("build", p.e.Buffer().Rev(), code.Diagnostic{Message: "broken"})
	p.run(p.e.Assist(finder("day")).Init())
	if got := p.problems(); got != "broken day" {
		t.Errorf("with another assistant, it says %q", got)
	}
	p.e.Assist(Assist{})
	if p.problems() != "broken" {
		t.Errorf("without one, it says %q", p.problems())
	}
	p.e.Assist(Assist{Check: func(context.Context, Doc) ([]code.Diagnostic, error) { return nil, errors.New("out of order") }})
	p.run(p.e.Init())
	if !strings.Contains(p.screen(), "out of order") {
		t.Errorf("the error isn't shown:\n%s", p.screen())
	}
}

func TestJoin(t *testing.T) {
	t.Parallel()
	b := bloom.NewBuffer("one two")
	d := Doc{Text: b.Snapshot(), At: bloom.Pos{Col: 7}}
	broken := Assist{Hover: func(context.Context, Doc) (string, error) { return "", errors.New("broken") }}
	a, ctx := Join(finder("two"), Assist{}, broken, finder("one")), t.Context()
	if a.Triggers != "to" || a.Changed != nil || a.Definition != nil || a.Format != nil {
		t.Errorf("it has what none of them has, or the triggers %q", a.Triggers)
	}
	ds, err := a.Check(ctx, d)
	if err != nil || len(ds) != 2 || ds[0].Message != "two" {
		t.Errorf("problems: %v and %v", ds, err)
	}
	items, err := a.Complete(ctx, d, "")
	if err != nil || len(items) != 2 || items[1].Label != "one" {
		t.Errorf("completions: %v and %v", items, err)
	}
	lines, err := a.Tokens(ctx, d)
	if want := []syntax.Token{{Start: 4, End: 7, Kind: syntax.Type}, {Start: 0, End: 3, Kind: syntax.Type}}; err != nil || !slices.Equal(lines[0], want) {
		t.Errorf("tokens: %v and %v", lines, err)
	}
	if s, e := a.Hover(ctx, d); s != "about two" || e != nil {
		t.Errorf("hover: %q and %v", s, e)
	}
	d.At.Col = 3
	if s, e := a.Hover(ctx, d); s != "about one" || e != nil {
		t.Errorf("hover: %q and %v", s, e)
	}
	d.At.Col = 0
	if _, e := a.Hover(ctx, d); e == nil || !strings.Contains(e.Error(), "broken") {
		t.Errorf("hover without an answer: %v", e)
	}
}
