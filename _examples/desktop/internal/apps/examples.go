// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"os"
	"path/filepath"
	"runtime"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/list"
	tea "charm.land/bubbletea/v2"
)

// Self is the example that runs inside the desktop's own process.
const Self = "desktop"

// Gallery is the examples app. It lists the examples, and asks the desktop to
// run the one that's picked.
type Gallery struct{ list *list.Model }

// NewGallery returns the examples app. Its list has the focus of f while its
// window is in front.
func NewGallery(f *bloom.Focus) *Gallery {
	items := list.Items{{Key: Self, Title: Self, Detail: "in this process"}}
	for _, name := range examples(ExamplesDir()) {
		if name != Self {
			items = append(items, list.Item{Key: name, Title: name})
		}
	}
	return &Gallery{list.New(items).NoMatch("no such example").FocusFrom(f).ActivateOnDoubleClick(true).
		OnActivate(func(e list.Event) tea.Cmd { return send(RunMsg{Name: e.Key}) })}
}

// ID returns the ID of the list.
func (g *Gallery) ID() bloom.ID { return g.list.ID() }

// Update passes messages on to the list, for its filter.
func (g *Gallery) Update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	cmd, _ := g.list.Update(msg, f)
	return cmd
}

func (g *Gallery) Layout(ctx bloom.Context) bloom.Child { return onWindow(ctx, g.list) }

// ExamplesDir returns the directory of the examples' module, or "" if the
// desktop runs somewhere without their source.
func ExamplesDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..", "..")
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return ""
	}
	return dir
}

// examples returns the examples in dir, each of which is a directory with a
// command.
func examples(dir string) []string {
	if dir == "" {
		return nil
	}
	files, err := filepath.Glob(filepath.Join(dir, "*", "main.go"))
	if err != nil {
		return nil
	}
	for i, f := range files {
		files[i] = filepath.Base(filepath.Dir(f))
	}
	return files
}
