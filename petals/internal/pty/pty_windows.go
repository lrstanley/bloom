// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package pty

import (
	"context"
	"os"
	"os/exec"

	"github.com/charmbracelet/x/xpty"
)

// PTY is a ConPTY.
type PTY struct{ con *xpty.ConPty }

func open(cols, rows int) (*PTY, error) {
	p, err := xpty.NewConPty(cols, rows)
	if err != nil {
		return nil, err
	}
	return &PTY{con: p}, nil
}

// Read reads what the process writes.
func (p *PTY) Read(b []byte) (int, error) { return p.con.Read(b) }

// Write writes to the process, as if b was typed.
func (p *PTY) Write(b []byte) (int, error) { return p.con.Write(b) }

// Resize sets the size of the terminal, in cells, and tells the process.
func (p *PTY) Resize(cols, rows int) error { return p.con.Resize(cols, rows) }

// start starts cmd on the terminal. If it fails, the terminal is closed.
func (p *PTY) start(cmd *exec.Cmd) error {
	if err := p.con.Start(cmd); err != nil {
		_ = p.con.Close()
		return err
	}
	return nil
}

// Close closes the terminal, which ends the processes that run on it, and the reads and the
// writes that wait.
func (p *PTY) Close() error { return p.con.Close() }

func hangup(*exec.Cmd) {} // closing the terminal does that

func kill(cmd *exec.Cmd) error { return cmd.Process.Kill() }

// wait waits for cmd, which wasn't started with its own Start.
func wait(cmd *exec.Cmd) error { return xpty.WaitProcess(context.Background(), cmd) }

func status(ps *os.ProcessState) int { return ps.ExitCode() }
