// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build unix

package pty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/charmbracelet/x/xpty"
)

// PTY is a pseudo-terminal.
type PTY struct {
	unix *xpty.UnixPty
	// master is a copy of the master that Go's poller watches, for reading and writing. The
	// one that's opened is in blocking mode, where closing it ends neither a read that waits
	// nor a write to a program that doesn't read. It's kept for resizing.
	master *os.File
}

func open(cols, rows int) (*PTY, error) {
	p, err := xpty.NewUnixPty(cols, rows)
	if err != nil {
		return nil, err
	}
	master, err := pollable(p.Master())
	if err != nil {
		return nil, errors.Join(err, p.Close())
	}
	return &PTY{unix: p, master: master}, nil
}

// pollable returns a copy of f that Go's poller watches, and that doesn't block. They're the
// same open file, so f doesn't from then on either.
func pollable(f *os.File) (*os.File, error) {
	syscall.ForkLock.RLock()
	fd, err := syscall.Dup(int(f.Fd()))
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	if err = syscall.SetNonblock(fd, true); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	c := os.NewFile(uintptr(fd), f.Name())
	if err = c.SetDeadline(time.Time{}); err != nil { // only what the poller watches has one
		_ = c.Close()
		return nil, fmt.Errorf("the poller can't watch the terminal: %w", err)
	}
	return c, nil
}

// Read reads what the process writes.
func (p *PTY) Read(b []byte) (int, error) { return p.master.Read(b) }

// Write writes to the process, as if b was typed.
func (p *PTY) Write(b []byte) (int, error) { return p.master.Write(b) }

// Resize sets the size of the terminal, in cells, and tells the process.
func (p *PTY) Resize(cols, rows int) error { return p.unix.Resize(cols, rows) }

// start starts cmd in a session of its own that the terminal controls. If it fails, the
// terminal is closed.
func (p *PTY) start(cmd *exec.Cmd) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid, cmd.SysProcAttr.Setctty, cmd.SysProcAttr.Ctty = true, true, 0
	if err := p.unix.Start(cmd); err != nil {
		return errors.Join(err, p.master.Close(), p.unix.Close())
	}
	// With this end open here too, reading wouldn't end when the process exits.
	_ = p.unix.Slave().Close()
	return nil
}

// Close closes the terminal, which hangs up on the processes that run on it. It ends the reads
// and the writes that wait.
func (p *PTY) Close() error { return errors.Join(p.master.Close(), p.unix.Master().Close()) }

// hangup tells the process, and those in its group, that the terminal is gone. Closing that
// only tells the ones in the foreground.
func hangup(cmd *exec.Cmd) { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP) }

func kill(cmd *exec.Cmd) error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

func wait(cmd *exec.Cmd) error { return cmd.Wait() }

func status(ps *os.ProcessState) int {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ps.ExitCode()
}
