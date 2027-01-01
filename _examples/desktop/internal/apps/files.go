// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"path"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/popup"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection/files"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// fileKeys are what the files app adds to the keys of its browser. They act on
// the file under the cursor.
type fileKeys struct{ Edit, New, Delete key.Binding }

var defaultFileKeys = key.Register(fileKeys{
	Edit:   key.New("file.edit", "edit", "e"),
	New:    key.New("file.new", "new file", "n"),
	Delete: key.New("file.delete", "delete", "delete"),
})

// Browser is the files app. It browses the disk, and asks the desktop to open
// the file that's picked. A right click has what else can be done with a file.
type Browser struct {
	disk  *Disk
	files *files.Model
}

// NewBrowser returns the files app. Its list has the focus of f while its
// window is in front.
func NewBrowser(d *Disk, f *bloom.Focus) *Browser {
	b := &Browser{disk: d}
	k := defaultFileKeys
	b.files = files.New(d).Root("disk").FocusFrom(f).
		OnPick(func(msg files.PickMsg) tea.Cmd { return send(OpenMsg{File: msg.Entries[0].Path}) }).
		Keys(
			key.Do(k.Edit, b.edit),
			key.Do(k.New, b.create),
			key.Do(k.Delete, b.remove),
		)
	return b
}

// ID returns the ID of the browser.
func (b *Browser) ID() bloom.ID { return b.files.ID() }

// Init starts reading the disk.
func (b *Browser) Init() tea.Cmd { return b.files.Init() }

// Update passes messages on to the browser, and reads the disk again after a
// change.
func (b *Browser) Update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	cmd, _ := b.files.Update(msg, f)
	if _, ok := msg.(DiskMsg); ok {
		return tea.Batch(cmd, b.files.Refresh())
	}
	return cmd
}

func (b *Browser) Layout(ctx bloom.Context) bloom.Child {
	// The press of a right click moves the cursor to the file under the
	// pointer, so by the release the menu is about that one.
	return onWindow(ctx, b.files).On(popup.On(b.menu))
}

// menu returns the items for what's under the cursor.
func (b *Browser) menu() []menu.Item {
	k := defaultFileKeys
	create := menu.Item{Label: "New file", Binding: k.New, Run: b.create}
	e, ok := b.files.Cursor()
	switch {
	case !ok:
		return []menu.Item{create}
	case e.IsDir():
		return []menu.Item{
			menu.Heading(e.Label()),
			{Label: openLabel, Run: func() tea.Cmd { return b.files.Go(e.Path) }},
			menu.Separator(),
			create,
		}
	}
	return []menu.Item{
		menu.Heading(e.Label()),
		{Label: openLabel, Run: b.files.Pick},
		{Label: "Edit", Binding: k.Edit, Run: b.edit},
		{Label: "Duplicate", Run: b.duplicate},
		menu.Separator(),
		create,
		menu.Separator(),
		{Label: "Delete", Binding: k.Delete, Danger: true, Run: b.remove},
	}
}

// file returns the path of the file under the cursor. ok is false if there is
// none, or if it's a directory.
func (b *Browser) file() (name string, ok bool) {
	e, ok := b.files.Cursor()
	return e.Path, ok && !e.IsDir()
}

func (b *Browser) edit() tea.Cmd {
	name, ok := b.file()
	if !ok {
		return nil
	}
	return send(EditMsg{File: name})
}

// create makes an empty file in the directory that shows, and opens it.
func (b *Browser) create() tea.Cmd {
	name := b.disk.Unused(path.Join(b.files.Dir(), "untitled.txt"))
	return tea.Sequence(b.disk.Write(name, ""), b.files.Reveal(name), send(EditMsg{File: name}))
}

func (b *Browser) duplicate() tea.Cmd {
	name, ok := b.file()
	if !ok {
		return nil
	}
	ext := path.Ext(name)
	dup := b.disk.Unused(strings.TrimSuffix(name, ext) + "-copy" + ext)
	return tea.Sequence(b.disk.Write(dup, b.disk.Read(name)), b.files.Reveal(dup))
}

func (b *Browser) remove() tea.Cmd {
	name, ok := b.file()
	if !ok {
		return nil
	}
	text := b.disk.Read(name)
	return tea.Batch(b.disk.Remove(name), send(DeletedMsg{File: name, Text: text}))
}
