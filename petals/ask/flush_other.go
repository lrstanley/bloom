// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd

package ask

import "io"

// flush does nothing. On Windows, Bubble Tea drops what was typed when it starts to read from
// stdin. Elsewhere, such as on illumos, it's kept.
func flush(io.Reader) {}
