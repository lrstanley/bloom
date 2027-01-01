// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package walk lists the files of a project. It reads directories in parallel, and leaves
// out what a person looking for a file doesn't want to see, such as build output. The
// petals that list files use it: [bloomfx.dev/petals/collection/files], and the menu of
// [bloomfx.dev/petals/input/prompt]. To have a [bloomfx.dev/petals/collection/finder] find
// files, give it what a walk returns:
//
//	cmd := m.finder.Load(func(ctx context.Context, send func(...finder.Item)) error {
//		return walk.Walk(ctx, fsys, ".", walk.Options{Skip: walk.Default}, func(found []walk.Entry) error {
//			for _, e := range found {
//				if !e.IsDir() {
//					send(finder.Item{Text: e.Path})
//				}
//			}
//			return nil
//		})
//	})
//
// # What's left out
//
// Each [Skip] is one reason to leave a file out, and they can be combined:
//
//	walk.Hidden      its name starts with a dot
//	walk.Ignored     a .gitignore file says so
//	walk.Attributes  a .gitattributes file says that it's generated or vendored
//	walk.Generated   the comment at its top says that it's generated
//
// [Default] is Ignored. A program can let the user turn one on or off with the ^
// operator:
//
//	m.skip ^= walk.Ignored
//
// The first three cost next to nothing. Generated opens every file to read its first few
// lines, so a walk takes several times as long with it.
//
// # Git's files
//
// Ignored and Attributes read the .gitignore and .gitattributes files in each directory, and
// in those above it, as far as the filesystem goes. A directory with a .git in it is a
// repository of its own, which the files above it don't affect. They don't need a repository,
// so they work for any directory. The user's own git configuration and .git/info/exclude
// aren't read, and neither are files that git already tracks told apart: a tracked file that
// matches a pattern is left out too.
//
// Attributes looks for linguist-generated and linguist-vendored, which GitHub also uses. A
// file for which linguist-generated is off isn't taken for a generated one by Generated
// either, whatever it says at its top.
//
// Three things that git knows aren't known here: classes such as [[:digit:]] in a pattern, a "!"
// before an attribute, which has git forget it, and a .gitattributes file that takes files out
// of a directory that one further up covers with "/**". That directory isn't read at all.
package walk
