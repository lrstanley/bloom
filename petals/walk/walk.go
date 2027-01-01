// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package walk

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"runtime"
	"strings"
	"sync"
)

// Skip is a set of reasons to leave files out.
type Skip uint8

// The reasons to leave a file or a directory out. Nothing in a directory that's left out is
// read.
const (
	// Hidden is for names that start with a dot.
	Hidden Skip = 1 << iota
	// Ignored is for what a .gitignore file leaves out, and for .git itself.
	Ignored
	// Attributes is for what a .gitattributes file calls generated or vendored.
	Attributes
	// Generated is for files whose first comment says that a program wrote them.
	Generated

	// Default is what most programs leave out.
	Default = Ignored
)

// Has reports whether all the reasons in other are in s.
func (s Skip) Has(other Skip) bool { return s&other == other }

// Options is what a walk finds.
type Options struct {
	// Skip is what to leave out. The zero Skip leaves out nothing.
	Skip Skip
	// Omit leaves out what it returns true for, in addition to Skip, such as a
	// directory that's too large. It can be nil. It's called from several goroutines at
	// once.
	Omit func(path string, d fs.DirEntry) bool
}

// Entry is a file or directory that was found.
type Entry struct {
	fs.DirEntry

	// Path is where it is, as [fs.FS] names it.
	Path string
	// Skip is why it would be left out, of the reasons that were looked for. It's only
	// set by [ReadDir], because [Walk] leaves such files out.
	Skip Skip
}

// ahead is how many directories are read at once. Reading one is mostly waiting for the
// system, so it's worth having more than there are processors.
var ahead = min(2*runtime.GOMAXPROCS(0), 16)

// Walk calls fn with what's in the directory root of fsys, then with what's in the
// directories in that, and so on, so the files nearest to root come first. fn gets one
// directory at a time, sorted by name. The order is the same each time.
//
// Walk returns the error that fn returns, or nil if that's [fs.SkipAll]. It also stops when
// ctx ends. It returns an error if root can't be read, and passes over other directories that
// can't be. Symbolic links are found, but not followed.
//
// It reads fsys from several goroutines at once, which the filesystems of the os, embed and
// archive/zip packages allow.
func Walk(ctx context.Context, fsys fs.FS, root string, o Options, fn func(found []Entry) error) error {
	type dir struct {
		path    string
		up      *rules
		rules   *rules
		entries []Entry
		err     error
		done    chan struct{}
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	read := func(d *dir) {
		defer close(d.done)
		if d.err = ctx.Err(); d.err == nil {
			d.entries, d.rules, d.err = list(fsys, d.path, d.up, &o)
		}
	}

	queue := []*dir{{path: root, up: above(fsys, root, o.Skip), done: make(chan struct{})}}
	for i, started := 0, 0; i < len(queue); i++ {
		for ; started < min(len(queue), i+ahead); started++ {
			d := queue[started]
			wg.Go(func() { read(d) })
		}
		d := queue[i]
		queue[i] = nil // it can be large
		<-d.done
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case d.err != nil && i == 0 && len(d.entries) == 0:
			return d.err
		case len(d.entries) == 0:
			continue
		}
		for j := range d.entries {
			if e := &d.entries[j]; e.IsDir() {
				queue = append(queue, &dir{path: e.Path, up: d.rules, done: make(chan struct{})})
			}
		}
		if err := fn(d.entries); err != nil {
			if errors.Is(err, fs.SkipAll) {
				return nil
			}
			return err
		}
	}
	return nil
}

// ReadDir returns everything in the directory dir of fsys, sorted by name. The Skip of each
// entry says which of the reasons in check there are to leave it out. That's for a program
// that shows one directory at a time, and lets the user choose. If dir could only be read in
// part, ReadDir returns that with the error.
func ReadDir(fsys fs.FS, dir string, check Skip) ([]Entry, error) {
	des, err := fs.ReadDir(fsys, dir)
	r := enter(fsys, dir, des, above(fsys, dir, check), check)
	out := make([]Entry, len(des))
	for i, d := range des {
		p := join(dir, d.Name())
		out[i] = Entry{DirEntry: d, Path: p, Skip: reasons(fsys, p, d, r, check, true)}
	}
	return out, err
}

// list returns what's in dir, without what's left out, and the rules for what's in the
// directories in it. up has the rules of the directory above.
func list(fsys fs.FS, dir string, up *rules, o *Options) ([]Entry, *rules, error) {
	des, err := fs.ReadDir(fsys, dir)
	r := enter(fsys, dir, des, up, o.Skip)
	out := make([]Entry, 0, len(des))
	for _, d := range des {
		// A filesystem can be anything, such as an archive from elsewhere. A name with a
		// slash or a ".." would lead out of the directory.
		name := d.Name()
		if name == "" || name == "." || name == ".." || strings.IndexByte(name, '/') >= 0 {
			continue
		}
		p := join(dir, name)
		if o.Omit != nil && o.Omit(p, d) || reasons(fsys, p, d, r, o.Skip, false) != 0 {
			continue
		}
		out = append(out, Entry{DirEntry: d, Path: p})
	}
	return out, r, err
}

// reasons returns which of the reasons in check there are to leave out d, which is at p. It
// stops at the first one, unless all is set.
func reasons(fsys fs.FS, p string, d fs.DirEntry, r *rules, check Skip, all bool) Skip {
	var s Skip
	name := d.Name()
	if check&Hidden != 0 && strings.HasPrefix(name, ".") {
		if s |= Hidden; !all {
			return s
		}
	}
	if check&Ignored != 0 && (name == gitDir || r.ignored(p, name, d.IsDir())) {
		if s |= Ignored; !all {
			return s
		}
	}
	if check&(Attributes|Generated) == 0 {
		return s
	}
	marked, generated := r.attributes(p, name, d.IsDir())
	if check&Attributes != 0 && marked {
		if s |= Attributes; !all {
			return s
		}
	}
	// Only a regular file is opened. A pipe or a device could hang.
	if check&Generated != 0 && generated != off && d.Type().IsRegular() && isGenerated(fsys, p) {
		s |= Generated
	}
	return s
}

// join returns the path of name in dir.
func join(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

// above returns the rules of the directories that dir is in.
func above(fsys fs.FS, dir string, check Skip) *rules {
	if dir == "." || check&^Hidden == 0 || !fs.ValidPath(dir) { // reading it says what's wrong with it
		return nil
	}
	up := path.Dir(dir)
	r := above(fsys, up, check)
	is := func(name string) fs.FileMode {
		if info, err := fs.Lstat(fsys, join(up, name)); err == nil {
			return info.Mode()
		}
		return fs.ModeIrregular
	}
	if is(gitDir)&fs.ModeIrregular == 0 {
		r = nil
	}
	return r.with(fsys, up, is(ignoreFile).IsRegular(), check&(Attributes|Generated) != 0 && is(attributesFile).IsRegular())
}

// enter returns the rules for what's in dir, which has des in it. up has those for dir itself.
func enter(fsys fs.FS, dir string, des []fs.DirEntry, up *rules, check Skip) *rules {
	if check&^Hidden == 0 {
		return nil
	}
	ignore, attributes := false, false
	for _, d := range des {
		switch name := d.Name(); {
		case len(name) < len(gitDir) || name[:len(gitDir)] != gitDir:
		case name == gitDir:
			up = nil
		case name == ignoreFile:
			ignore = d.Type().IsRegular()
		case name == attributesFile:
			attributes = check&(Attributes|Generated) != 0 && d.Type().IsRegular()
		}
	}
	return up.with(fsys, dir, ignore, attributes)
}
