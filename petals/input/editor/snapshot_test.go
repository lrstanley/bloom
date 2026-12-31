// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/colorprofile"
)

const src = `package main

import "fmt"

func main() {
	for i := range 3 {
		fmt.Println("hello", i)
	}
	return 1
}
`

func TestSnapshots(t *testing.T) {
	t.Parallel()
	type terminal struct {
		theme   *style.Theme
		profile colorprofile.Profile
	}
	terminals := map[string]terminal{
		"truecolor": {dark(), colorprofile.TrueColor},
		"16":        {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor":   {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
	problem := code.Diagnostic{
		From: bloom.Pos{Line: 8, Col: 8}, To: bloom.Pos{Line: 8, Col: 9}, Tone: style.Danger, Message: "too many return values",
	}
	for name, do := range map[string]func(p *page){
		"plain": func(p *page) { p.press("down") },
		"everything": func(p *page) {
			p.e.View().Boxed(true).Title("main.go").Numbers(code.Relative).Guides(code.AllGuides).
				Minimap(code.MinimapBeside).Diagnostics(problem).
				Bars(func(line int) code.Bar { return []code.Bar{code.NoBar, code.Added, code.Modified}[line%3] })
			p.e.Go(bloom.Pos{Line: 5, Col: 18})
			p.press("shift+down", "shift+down")
		},
		"completions": func(p *page) {
			p.e.Assist(names())
			p.e.Go(bloom.Pos{Line: 6, Col: 5})
			p.write(".")
		},
		"hover": func(p *page) {
			p.e.Assist(Assist{Hover: func(context.Context, Doc) (string, error) {
				return "```go\nfunc Println(a ...any)\n```\nPrintln writes a line.", nil
			}})
			p.e.Go(bloom.Pos{Line: 6, Col: 9})
			p.press("f1")
		},
		"problem": func(p *page) {
			p.e.View().Diagnostics(code.Diagnostic{
				From: bloom.Pos{Line: 6, Col: 9}, To: bloom.Pos{Line: 6, Col: 16}, Tone: style.Danger,
				Message: "undefined: fmt.Println", Source: "compiler",
			})
			p.e.Assist(Assist{Hover: func(context.Context, Doc) (string, error) { return "It has **no** `init()`.", nil }})
			p.e.Go(bloom.Pos{Line: 6, Col: 9})
			p.press("f1")
		},
		"signatures": func(p *page) {
			a := names()
			a.SignatureTriggers = "("
			a.Signatures = func(context.Context, Doc, string) (Signatures, error) {
				return Signatures{Param: 1, Active: 1, All: []Signature{{}, {
					Label: "Fprint(w io.Writer, a ...any)", Doc: "Fprint writes to w.", Params: []Param{{From: 7, To: 18}, {From: 20, To: 28}},
				}}}, nil
			}
			p.e.Assist(a)
			p.e.Go(bloom.Pos{Line: 6, Col: 8})
			p.write("(pr")
		},
		"replace": func(p *page) {
			p.press("ctrl+r")
			p.write("main")
			p.press("tab")
			p.write("start")
		},
		"ask": func(p *page) { p.press("ctrl+g"); p.write("12") },
	} {
		for term, tm := range terminals {
			for size, wh := range map[string][2]int{"wide": {76, 14}, "narrow": {34, 9}} {
				t.Run(name+"/"+term+"/"+size, func(t *testing.T) {
					t.Parallel()
					p := newThemed(t, tm.theme, tm.profile, wh[0], wh[1], "‸"+src)
					do(p)
					p.draw()
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}
