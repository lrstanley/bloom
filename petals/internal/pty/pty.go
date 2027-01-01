// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package pty runs a process on a pseudo-terminal: a Unix one, or a ConPTY on Windows.
package pty

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

// grace is how long a process has to exit once its terminal is gone, before it's killed.
const grace = 2 * time.Second

// Process is a process on a pseudo-terminal of its own.
type Process struct {
	*PTY

	cmd    *exec.Cmd
	exited chan struct{} // closed once it has
	err    error         // why waiting for it failed, set before exited is closed
	close  sync.Once
}

// Start runs cmd on a pseudo-terminal of cols by rows cells.
func Start(cmd *exec.Cmd, cols, rows int) (*Process, error) {
	t, err := open(cols, rows)
	if err != nil {
		return nil, err
	}
	err = t.start(cmd)
	if err != nil {
		return nil, err
	}
	p := &Process{PTY: t, cmd: cmd, exited: make(chan struct{})}
	go func() {
		defer close(p.exited)
		// How it exited is told by its state.
		if failed := wait(cmd); failed != nil && !errors.As(failed, new(*exec.ExitError)) {
			p.err = failed
		}
	}()
	return p, nil
}

// Wait waits for the process to exit, and returns its exit code. If a signal ended it, that's
// 128 and the signal's number, as in a shell.
func (p *Process) Wait() (code int, err error) {
	<-p.exited
	if p.cmd.ProcessState == nil {
		return -1, p.err
	}
	return status(p.cmd.ProcessState), p.err
}

// Close hangs up the terminal, which ends most programs, and kills those that go on for more
// than a moment. It doesn't wait for that.
func (p *Process) Close() error {
	var err error
	p.close.Do(func() {
		select {
		case <-p.exited: // another process can have its number by now
		default:
			hangup(p.cmd)
			go func() {
				select {
				case <-p.exited:
				case <-time.After(grace):
					_ = kill(p.cmd)
				}
			}()
		}
		err = p.PTY.Close()
	})
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}
