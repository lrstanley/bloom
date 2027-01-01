// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"cmp"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/walk"
)

// Entry is a file or a directory of the filesystem.
type Entry struct {
	// Path is where the entry is, as [fs.FS] names it: separated by slashes,
	// and relative to the root of the filesystem, which is ".". Name is the
	// last part of it.
	//
	// Both are as the filesystem gives them, and may hold control characters.
	// Use [Entry.Label] to show an entry.
	Path, Name string
	// Mode, Size and ModTime are those of the file. For a symbolic link, they
	// are those of the file it leads to.
	Mode    fs.FileMode
	Size    int64
	ModTime time.Time
	// Link is where a symbolic link leads, as it's written in the link. It is
	// empty for anything else, and for a link that can't be read.
	Link string
	// Err is why the entry can't be used, for example because it's a link that
	// leads nowhere. It is empty for an entry that can.
	Err string
	// Skip is why the entry may not show (see [Model.Skip]). [walk.Attributes] and
	// [walk.Generated] are only looked for once the browser leaves such files out.
	Skip walk.Skip
}

// IsDir reports whether the entry is a directory, or a link to one.
func (e Entry) IsDir() bool { return e.Mode.IsDir() }

// Hidden reports whether the entry's name starts with a dot.
func (e Entry) Hidden() bool { return strings.HasPrefix(e.Name, ".") }

// Label returns the entry's name for showing on screen. Control characters,
// and those that reorder or hide text, are replaced with something that can be
// seen, so that a name can't pass for another. A directory ends in a slash.
func (e Entry) Label() string {
	if e.IsDir() {
		return Clean(e.Name) + "/"
	}
	return Clean(e.Name)
}

// same reports whether e is still the entry o was, with the same contents as
// far as can be told without reading them.
func (e Entry) same(o *Entry) bool {
	return e.Path == o.Path && e.Mode == o.Mode && e.Size == o.Size && e.ModTime.Equal(o.ModTime) && e.Err == o.Err
}

// ByName orders entries by name, ignoring case. Numbers in names are compared
// by their value, so "file9" goes before "file10".
func ByName(a, b Entry) int { return cmp.Or(natural(a.Name, b.Name), cmp.Compare(a.Name, b.Name)) }

// BySize orders entries by size, the largest first.
func BySize(a, b Entry) int { return cmp.Or(cmp.Compare(b.Size, a.Size), ByName(a, b)) }

// ByTime orders entries by when they were last modified, the latest first.
func ByTime(a, b Entry) int { return cmp.Or(b.ModTime.Compare(a.ModTime), ByName(a, b)) }

// sorted sorts entries by order, with the directories first.
func sorted(entries []Entry, order func(a, b Entry) int) {
	slices.SortStableFunc(entries, func(a, b Entry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return -1
			}
			return 1
		}
		return order(a, b)
	})
}

// natural compares two names without case, and runs of digits by value.
func natural(a, b string) int {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			x, y := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if c := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		if c := cmp.Compare(lower(a[0]), lower(b[0])); c != 0 {
			return c
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// readDir reads the directory dir. It follows the links in it one step, to say
// what they lead to, and looks for the reasons in check to leave them out. Of
// those, only [walk.Generated] opens the files. If some of the entries could be
// read before it failed, it returns them with the error.
func readDir(fsys fs.FS, dir string, order func(a, b Entry) int, check walk.Skip) ([]Entry, error) {
	des, err := walk.ReadDir(fsys, dir, check)
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		if e, ok := readEntry(fsys, dir, de.DirEntry); ok {
			e.Skip = de.Skip
			out = append(out, e)
		}
	}
	sorted(out, order)
	return out, err
}

// readEntry returns the entry of de, which is in dir. It returns false if the
// entry is gone.
func readEntry(fsys fs.FS, dir string, de fs.DirEntry) (Entry, bool) {
	e := Entry{Path: join(dir, de.Name()), Name: de.Name(), Mode: de.Type()}
	// A filesystem can be anything, such as an archive from elsewhere. A name
	// with a slash or a ".." would lead out of the directory it's listed in.
	if strings.Contains(e.Name, "/") || e.Name == "." || !fs.ValidPath(e.Name) {
		e.Err = "its name can't be used"
		return e, true
	}
	info, err := de.Info()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return e, false
	case err != nil:
		e.Err = safe.Reason(err)
		return e, true
	}
	if e.Mode&fs.ModeSymlink != 0 {
		e.Link, _ = fs.ReadLink(fsys, e.Path) // it only says more about the link
		if info, err = fs.Stat(fsys, e.Path); err != nil {
			e.Err = "broken link"
			if !errors.Is(err, fs.ErrNotExist) {
				e.Err = safe.Reason(err)
			}
			return e, true
		}
	}
	e.Mode, e.Size, e.ModTime = info.Mode(), info.Size(), info.ModTime()
	return e, true
}

// join returns the path of name in dir. It doesn't clean the name, so that a
// ".." in it isn't followed.
func join(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

// rooted returns p as a path of an [fs.FS]. It can start with a slash, and
// can't lead out of the root.
func rooted(p string) string {
	if p = strings.TrimPrefix(path.Clean("/"+p), "/"); p == "" {
		return "."
	}
	return p
}

// within reports whether p is dir, or is somewhere inside it.
func within(dir, p string) bool {
	return dir == "." || p == dir || strings.HasPrefix(p, dir+"/")
}

// kind says what a file that isn't a regular one is.
func kind(mode fs.FileMode) string {
	switch {
	case mode&fs.ModeNamedPipe != 0:
		return "named pipe"
	case mode&fs.ModeSocket != 0:
		return "socket"
	case mode&fs.ModeDevice != 0:
		return "device"
	}
	return "special file"
}
