// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package ask

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

// flush drops what was typed in the terminal r that hasn't been read. Nothing is lost if
// it can't.
func flush(r io.Reader) {
	f, ok := r.(*os.File)
	if !ok {
		return
	}
	read := int32(1) // FREAD: what's to be read, and not what's to be written
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCFLUSH, uintptr(unsafe.Pointer(&read)))
}
