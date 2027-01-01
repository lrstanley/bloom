// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package apps

import (
	"path"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/markdown"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// Reader is the app that shows a Markdown file as it's meant to be read. It
// follows the file while that is edited in another window.
type Reader struct {
	disk *Disk
	file string
	view *markdown.View
}

// NewReader returns a reader of file on disk d. It has the focus of f while
// its window is in front.
func NewReader(d *Disk, file string, f *bloom.Focus) *Reader {
	r := &Reader{disk: d, file: file}
	// f maximizes a window, so here it doesn't go down a page as well.
	keys := markdown.DefaultKeyMap()
	keys.PageDown = keys.PageDown.WithKeys("pgdown", "space")
	r.view = markdown.New(d.Read(file)).FocusFrom(f).KeyMap(keys).OnLink(r.follow)
	return r
}

// follow opens the file that a link goes to. The terminal itself opens the
// links to the web.
func (r *Reader) follow(l markdown.LinkMsg) tea.Cmd {
	if to := path.Join(path.Dir(r.file), l.URL); r.disk.Has(to) {
		return send(OpenMsg{File: to})
	}
	return nil
}

// ID returns the ID of the view.
func (r *Reader) ID() bloom.ID { return r.view.ID() }

// Update passes messages on to the view, and shows the file again after a
// change.
func (r *Reader) Update(msg tea.Msg, f *bloom.Frame) tea.Cmd {
	if _, ok := msg.(DiskMsg); ok {
		if text := r.disk.Read(r.file); text != r.view.Text() {
			r.view.Refresh(text)
		}
	}
	cmd, _ := r.view.Update(msg, f)
	return cmd
}

// Menu returns what the menu of the window has for the file.
func (r *Reader) Menu() []menu.Item {
	return []menu.Item{{Label: "Edit", Run: func() tea.Cmd { return send(EditMsg{File: r.file}) }}}
}

func (r *Reader) Layout(ctx bloom.Context) bloom.Child { return onWindow(ctx, r.view) }

// isMarkdown reports whether file opens in a reader.
func isMarkdown(file string) bool { return strings.EqualFold(path.Ext(file), ".md") }
