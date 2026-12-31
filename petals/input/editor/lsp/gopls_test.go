// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// TestGopls uses a real server, if there is one.
func TestGopls(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("gopls"); err != nil || testing.Short() {
		t.Skip("there's no gopls, or no time for it")
	}
	dir := t.TempDir()
	const text = "package main\n\nimport \"fmt\"\n\nfunc main() {\n   fmt.Println(greet(\"世界\"))\n\tvar unused int\n}\n"
	for name, s := range map[string]string{
		"go.mod":   "module example.com/a\n\ngo 1.21\n",
		"main.go":  text,
		"greet.go": "package main\n\n// greet says hello.\nfunc greet(name string) string { return name }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Start(Config{Command: []string{"gopls"}, Dir: dir, Env: []string{"GOPROXY=off", "GOTOOLCHAIN=local"}, Options: map[string]any{"semanticTokens": true}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f := s.Open(filepath.Join(dir, "main.go"), "go")
	e := editor.New(text)
	messages(t, f.Init(), func(msg tea.Msg) (tea.Cmd, bool) {
		cmd, _ := e.Update(msg, nil)
		cmd = tea.Batch(cmd, f.Update(msg, e))
		for _, d := range e.View().Problems() {
			if strings.Contains(d.Message, "unused") && d.From == (bloom.Pos{Line: 6, Col: 5}) {
				return nil, false
			}
		}
		return cmd, true
	})
	a, at := f.Assist(), docOf(e.Buffer(), bloom.Pos{Line: 5, Col: 17})
	if got, hoverErr := a.Hover(t.Context(), at); hoverErr != nil || !strings.Contains(got, "greet says hello") {
		t.Errorf("hover: %q and %v", got, hoverErr)
	}
	want := editor.Location{Path: filepath.Join(dir, "greet.go"), At: bloom.Pos{Line: 3, Col: 5}}
	if got, defErr := a.Definition(t.Context(), at); defErr != nil || !slices.Contains(got, want) {
		t.Errorf("definition: %v and %v", got, defErr)
	}
	items, err := a.Complete(t.Context(), docOf(e.Buffer(), bloom.Pos{Line: 5, Col: 9}), "")
	if err != nil || !slices.ContainsFunc(items, func(c editor.Completion) bool { return c.Label == "Println" }) {
		t.Errorf("complete: %d items and %v", len(items), err)
	}
	sigs, err := a.Signatures(t.Context(), docOf(e.Buffer(), bloom.Pos{Line: 5, Col: 21}), "")
	if err != nil || len(sigs.All) != 1 || sigs.All[0].Label != "greet(name string) string" || len(sigs.All[0].Params) != 1 || sigs.All[0].Params[0].To != 17 {
		t.Errorf("signatures: %+v and %v", sigs, err)
	}
	tokens, err := a.Tokens(t.Context(), docOf(e.Buffer(), bloom.Pos{}))
	if err != nil || len(tokens) < 6 || !slices.Contains(tokens[5], syntax.Token{Start: 15, End: 20, Kind: syntax.Function}) {
		t.Errorf("tokens: %v and %v", tokens, err)
	}
	edits, err := a.Format(t.Context(), at)
	if err != nil {
		t.Fatal(err)
	}
	e.Edit(edits...)
	if !strings.Contains(e.Text(), "\n\tfmt.Println(greet(\"世界\"))\n") {
		t.Errorf("formatted: %q", e.Text())
	}
}
