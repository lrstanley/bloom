// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fit

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Clip cuts s to w cells, with tail at the end if it was cut, as [ansi.Method.Truncate] is
// meant to. To see whether s fits, that measures it with [ansi.GraphemeWidth] whatever the
// method, as of x/ansi v0.12.3.
func Clip(s string, w int, tail string, method ansi.Method) string {
	if method == ansi.GraphemeWidth {
		return method.Truncate(s, w, tail)
	}
	if method.StringWidth(s) <= w {
		return s
	}
	if w > 0 && ansi.StringWidth(s) <= w {
		s += strings.Repeat(" ", w) // too wide to any method
	}
	return method.Truncate(s, w, tail)
}
