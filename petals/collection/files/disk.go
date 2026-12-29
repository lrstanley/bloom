// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Disk is a volume of this machine, for a browser that can go anywhere on it.
// It is the path of the volume's root, which is "/", or on Windows a drive such
// as `C:\`. Get one with [DiskOf].
//
// To keep the user inside one directory, use [os.Root] instead (see the package
// documentation).
type Disk string

// DiskOf returns the volume that p is on, and where p is on it, for
// [Model.At]. p is a path as the os package takes it. It doesn't have to exist.
func DiskOf(p string) (d Disk, at string, err error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", "", err
	}
	d = Disk(filepath.VolumeName(abs) + string(filepath.Separator))
	at, err = d.Name(abs)
	return d, at, err
}

// FS returns the volume's files.
func (d Disk) FS() fs.FS { return os.DirFS(string(d)) }

// Name returns where p is on the volume, as an [Entry] names it. p is a path as
// the os package takes it.
func (d Disk) Name(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(string(d), abs)
	if err != nil {
		return "", err
	}
	if rel = filepath.ToSlash(rel); !fs.ValidPath(rel) {
		return "", fmt.Errorf("files: %s isn't on %s", p, d)
	}
	return rel, nil
}

// Path returns the path of name, the Path of an [Entry], for the os package.
func (d Disk) Path(name string) string { return filepath.Join(string(d), filepath.FromSlash(name)) }
