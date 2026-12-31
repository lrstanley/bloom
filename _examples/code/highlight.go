// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"

	"bloomfx.dev/petals/content/code/syntax"
)

// logHighlighter highlights the lines of a log. It reads a line at a time, so only those
// in sight are read, however long the log is.
type logHighlighter struct{}

func (logHighlighter) Line(_ syntax.State, line string, dst []syntax.Token) ([]syntax.Token, syntax.State) {
	at := 0
	for i, word := range strings.SplitAfterN(line, " ", 4) {
		end := at + len(strings.TrimRight(word, " "))
		kind := syntax.Plain
		switch {
		case i == 0:
			kind = syntax.Comment
		case i == 1 && word != "DEBUG ":
			kind = syntax.Keyword
		case strings.HasPrefix(word, "GET ") || strings.HasPrefix(word, "POST "):
			kind = syntax.Function
		}
		if kind != syntax.Plain {
			dst = append(dst, syntax.Token{Start: at, End: end, Kind: kind})
		}
		at += len(word)
	}
	return dst, 0
}
