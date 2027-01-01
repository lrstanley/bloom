// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// Notepad is the notes app, which edits a file. What's typed goes to the disk
// at once, so there's nothing to save.
type Notepad struct {
	file string
	edit *editor.Editor
}

// NewNotepad returns an editor of file on disk d, which doesn't have to be
// there yet. It has the focus of f while its window is in front.
func NewNotepad(d *Disk, file string, f *bloom.Focus) *Notepad {
	text := d.Read(file)
	l := lang.Detect(file, text)
	n := &Notepad{file: file}
	n.edit = editor.New(text).Language(l).FocusFrom(f).
		Assist(editor.Assist{Complete: editor.CompleteWords}).
		OnChange(func() tea.Cmd { return d.Write(file, n.edit.Text()) })
	if prose := l == lang.Text || isMarkdown(file); prose {
		n.edit.Assist(editor.Assist{}).View().Numbers(code.NoNumbers).Wrap(true)
	}
	return n
}

// ID returns the ID of the editor.
func (n *Notepad) ID() bloom.ID { return n.edit.ID() }

// Init starts the editor's highlighter.
func (n *Notepad) Init() tea.Cmd { return n.edit.Init() }

// Update passes messages on to the editor.
func (n *Notepad) Update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	cmd, _ := n.edit.Update(msg, f)
	return cmd
}

// Menu returns what the menu of the window has for the file.
func (n *Notepad) Menu() []menu.Item {
	if !isMarkdown(n.file) {
		return nil
	}
	return []menu.Item{{Label: "Read", Run: func() tea.Cmd { return send(OpenMsg{File: n.file}) }}}
}

func (n *Notepad) Layout(ctx bloom.Context) bloom.Child { return onWindow(ctx, n.edit) }
