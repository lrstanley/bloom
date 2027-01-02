// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package plural counts things in words.
package plural

import "strconv"

// Of returns n and what, which gets an "s" unless there's one, such as "2 bindings".
func Of(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}
