// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Disk is the desktop's disk. It's in memory, so the desktop can change files
// without touching those of the user, and starts over with the same ones.
//
// The apps read it while the desktop changes it, so a change replaces the
// whole filesystem instead of altering the one that is being read.
type Disk struct {
	mu    sync.RWMutex
	files fstest.MapFS
}

// NewDisk returns a disk with the files in docs.go.
func NewDisk() *Disk {
	d := &Disk{files: fstest.MapFS{}}
	for name, text := range docs {
		d.files[name] = &fstest.MapFile{Data: []byte(text), Mode: 0o644, ModTime: written}
		if dir := path.Dir(name); dir != "." {
			// Without an entry of its own, a directory goes with its last file.
			d.files[dir] = &fstest.MapFile{Mode: fs.ModeDir | 0o755, ModTime: written}
		}
	}
	return d
}

// now returns the files as they are. They don't change anymore.
func (d *Disk) now() fstest.MapFS {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.files
}

// change replaces the files with a copy that fn has changed.
func (d *Disk) change(fn func(files fstest.MapFS)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	files := maps.Clone(d.files)
	fn(files)
	d.files = files
}

// Open implements [fs.FS].
func (d *Disk) Open(name string) (fs.File, error) { return d.now().Open(name) }

// Has reports whether there is a file called name.
func (d *Disk) Has(name string) bool { return d.now()[name] != nil }

// Read returns the text of file name, or "" if it isn't there.
func (d *Disk) Read(name string) string {
	if f := d.now()[name]; f != nil {
		return string(f.Data)
	}
	return ""
}

// Write gives file name the text, and makes the file if it isn't there.
func (d *Disk) Write(name, text string) tea.Cmd {
	d.change(func(files fstest.MapFS) {
		files[name] = &fstest.MapFile{Data: []byte(text), Mode: 0o644, ModTime: time.Now()}
	})
	return changed
}

// Remove removes file name.
func (d *Disk) Remove(name string) tea.Cmd {
	d.change(func(files fstest.MapFS) { delete(files, name) })
	return changed
}

// Unused returns name if no file has it. Otherwise it returns name with a
// number before its extension, the first that is free.
func (d *Disk) Unused(name string) string {
	files, ext := d.now(), path.Ext(name)
	for n, free := 2, name; ; n++ {
		if files[free] == nil {
			return free
		}
		free = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), n, ext)
	}
}

// DiskMsg tells the apps that a file on the disk changed.
type DiskMsg struct{}

func changed() tea.Msg { return DiskMsg{} }
