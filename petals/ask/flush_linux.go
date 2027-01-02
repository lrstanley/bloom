// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
)

// flush drops what was typed in the terminal r that hasn't been read. Nothing is lost if
// it can't.
func flush(r io.Reader) {
	f, ok := r.(*os.File)
	if !ok {
		return
	}
	request := uintptr(0x540b) // TCFLSH, which package syscall doesn't have everywhere
	switch {
	case strings.HasPrefix(runtime.GOARCH, "mips"):
		request = 0x5407
	case strings.HasPrefix(runtime.GOARCH, "ppc64"):
		request = 0x2000741f
	}
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), request, syscall.TCIFLUSH)
}
