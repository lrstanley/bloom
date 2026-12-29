// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"path"
	"strings"

	"bloomfx.dev/petals/collection"
)

// globs are patterns for the names of files, in lower case.
type globs []string

func newGlobs(patterns []string) globs {
	var g globs
	for _, p := range patterns {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			g = append(g, p)
		}
	}
	return g
}

// shows reports whether the file called name matches one of the patterns, or
// there are none. A pattern that isn't valid matches only itself.
func (g globs) shows(name string) bool {
	if len(g) == 0 {
		return true
	}
	name = strings.ToLower(name)
	for _, p := range g {
		if ok, err := path.Match(p, name); ok || err != nil && p == name {
			return true
		}
	}
	return false
}

// matcher matches names with the patterns in query, if it has any, such as
// "*.go *.mod". Otherwise it matches as [collection.Fuzzy] does.
func matcher(query string) collection.MatchFunc {
	if !strings.ContainsAny(query, "*?") {
		return collection.Fuzzy(query)
	}
	g := newGlobs(strings.Fields(query))
	return func(text string, pos []int) (int, []int, bool) {
		return 0, pos, g.shows(path.Base(text)) // Base leaves out a directory's slash
	}
}
