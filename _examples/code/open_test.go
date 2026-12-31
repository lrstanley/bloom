// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input/editor"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
)

// TestOpen checks that going to a definition in another file opens it once, and that one
// from elsewhere can't be changed.
func TestOpen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "b.go")
	if err := os.WriteFile(path, []byte("package b\n\nfunc B() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newModel(false)
	m.edited("a.go", "/src/a.go", "package a\n")
	m.show(0)
	to := editor.Location{Path: path, At: bloom.Pos{Line: 2, Col: 5}}
	for range 2 {
		if cmd := m.goTo(to); len(m.files) == 1 {
			m.Update(cmd())
		}
		if len(m.files) != 2 || m.cur().path != path || m.cur().edit.Caret() != to.At || !m.cur().edit.IsReadOnly() {
			t.Fatalf("%d files are open, with %q at %v", len(m.files), m.cur().path, m.cur().edit.Caret())
		}
		m.back()
		if m.cur().name != "a.go" || m.cur().edit.IsReadOnly() {
			t.Fatalf("it went back to %s", m.cur().name)
		}
	}
	m.closed(1)
	if len(m.files) != 1 || m.back() != nil {
		t.Error("the file is still open")
	}
	m.Update(openedMsg{err: os.ErrNotExist})
	if len(m.files) != 1 {
		t.Error("a file that isn't there was opened")
	}
}

// TestTabsFocus checks that the text of a file has the focus once its tab was clicked, or
// a key switched to it.
func TestTabsFocus(t *testing.T) {
	t.Parallel()
	h := steep.NewHarness(t, newModel(false).samples(), steep.WithWindowSize(120, 20))
	h.Wait("package server").Locate(reel.Contains("alerts.rules")).LeftClick()
	h.Wait("disk-almost-full").Type("typed").Wait("typed// Who")
	h.Key("ctrl+pgup").Wait("package server").Type("also").Wait("alsopackage server")
}
