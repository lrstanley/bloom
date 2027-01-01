// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"
)

const stackGo = `package layer

// Stack holds the layers that are open, with the last one on top.
type Stack struct {
	layers []Layer
}

// Push opens l over the rest.
func (s *Stack) Push(l Layer) {
	l.Z, l.Open = len(s.layers), true
	s.layers = append(s.layers, l)
}

// Pop closes the layer on top.
func (s *Stack) Pop() (Layer, bool) {
	if len(s.layers) == 0 {
		return Layer{}, false
	}
	top := s.layers[len(s.layers)-1]
	s.layers = s.layers[:len(s.layers)-1]
	return top, true
}
`

const readme = `# Bloom

Bloom lays out terminal programs as a tree of nodes.

## Use it

    go get bloomfx.dev/bloom

Layers, focus, and the mouse work without any arithmetic.
`

// slow is a filesystem that takes a moment to list a directory, as a disk does.
type slow struct{ fstest.MapFS }

// ReadDir implements [fs.ReadDirFS].
func (s slow) ReadDir(name string) ([]fs.DirEntry, error) {
	time.Sleep(25 * time.Millisecond)
	return s.MapFS.ReadDir(name)
}

// project returns the files of a project, in memory.
func project() fs.FS {
	fsys := fstest.MapFS{
		"README.md":           {Data: []byte(readme)},
		"layer/stack.go":      {Data: []byte(stackGo)},
		"layer/stack_test.go": {Data: []byte(source("layer", "stack_test"))},
	}
	dirs := strings.Fields("anim api canvas cmd/serve docs fx input key layer layout mouse nav render server style text theme tree web/api widget")
	names := strings.Fields("bench button cell clip color cursor doc event focus frame grid hover list logger restack rows scroll size span table tokens")
	for _, dir := range dirs {
		for _, sub := range []string{"", "/internal", "/testdata/start"} {
			for _, name := range names {
				pkg := dir[strings.LastIndexByte(dir, '/')+1:]
				fsys[dir+sub+"/"+name+".go"] = &fstest.MapFile{Data: []byte(source(pkg, name))}
			}
		}
	}
	return slow{fsys}
}

// source returns some Go for a file with the given name.
func source(pkg, name string) string {
	typ := strings.ToUpper(name[:1]) + name[1:]
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n// %s is a part of the %s package.\ntype %[2]s struct {\n\tname string\n\tsize int\n}\n", pkg, typ, pkg)
	for _, field := range []string{"Name string", "Size int"} {
		what, kind, _ := strings.Cut(field, " ")
		fmt.Fprintf(&b, "\n// %s returns the %s of v.\nfunc (v *%s) %[1]s() %[4]s { return v.%[2]s }\n", what, strings.ToLower(what), typ, kind)
	}
	return b.String()
}
