// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/input/editor/lsp"
	tea "charm.land/bubbletea/v2"
)

// openedMsg brings a file that was read, to go to a place in it.
type openedMsg struct {
	at   editor.Location
	text string
	err  error
}

// start runs a language server in the current directory.
func start(command []string) (*lsp.Server, error) {
	config := lsp.Config{Command: command}
	if filepath.Base(command[0]) == "gopls" {
		// It only says what the names are if it's told to.
		config.Options = map[string]any{"semanticTokens": true}
	}
	return lsp.Start(config)
}

// serve has the language server look at a file.
func (m *model) serve(f *file) {
	if m.server != nil {
		f.known = m.server.Open(f.path, serverName(f.path)).With(editor.Assist{Complete: editor.CompleteWords})
	}
}

// goTo shows a place in a file, which is read first unless it's open.
func (m *model) goTo(at editor.Location) tea.Cmd {
	for i, f := range m.files {
		if f.path == at.Path && f.edit != nil {
			f.edit.Go(at.At)
			return tea.Batch(m.show(i), f.focus())
		}
	}
	return func() tea.Msg {
		data, err := os.ReadFile(at.Path)
		return openedMsg{at: at, text: string(data), err: err}
	}
}

// opened shows a file that was read. One that isn't in the current directory, such as one
// of the standard library, can't be changed.
func (m *model) opened(msg openedMsg) tea.Cmd {
	if msg.err != nil {
		m.cur().edit.Note(msg.err.Error(), style.Danger)
		return nil
	}
	f := m.edited(filepath.Base(msg.at.Path), msg.at.Path, msg.text)
	dir, err := os.Getwd()
	rel, relErr := filepath.Rel(dir, f.path)
	f.fixed = err != nil || relErr != nil || !filepath.IsLocal(rel)
	m.serve(f)
	f.edit.Go(msg.at.At)
	cmds := []tea.Cmd{f.edit.Init(), m.show(len(m.files) - 1), f.focus()}
	if f.known != nil {
		cmds = append(cmds, f.known.Init())
	}
	return tea.Batch(cmds...)
}

// closed closes a file that was opened from another, unless it has changes.
func (m *model) closed(i int) tea.Cmd {
	f := m.files[i]
	if f.edit.Modified() {
		f.edit.Note("it has changes that aren't saved", style.Warning)
		return m.show(i)
	}
	var cmd tea.Cmd
	if f.known != nil {
		cmd = f.known.Close()
	}
	m.files = append(m.files[:i:i], m.files[i+1:]...)
	at := m.at
	if at >= i {
		at = max(at-1, 0)
	}
	return tea.Batch(cmd, m.show(at), m.files[at].focus())
}

// colorable reports whether the text has a language that the option for the colors can
// find.
func (f *file) colorable() bool { return f.lang != nil && f.lang != lang.Text }

// serverName returns what a language server calls the language of a file.
func serverName(name string) string {
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	if s, ok := map[string]string{"py": "python", "rs": "rust", "js": "javascript", "ts": "typescript", "sh": "shellscript"}[ext]; ok {
		return s
	}
	return ext
}
