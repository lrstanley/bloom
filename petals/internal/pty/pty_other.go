// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build !unix && !windows

package pty

import (
	"errors"
	"os"
	"os/exec"
)

// PTY is for systems without pseudo-terminals, where there's never one.
type PTY struct{}

func open(int, int) (*PTY, error) { return nil, errors.ErrUnsupported }

// Read fails.
func (*PTY) Read([]byte) (int, error) { return 0, errors.ErrUnsupported }

// Write fails.
func (*PTY) Write([]byte) (int, error) { return 0, errors.ErrUnsupported }

// Resize fails.
func (*PTY) Resize(int, int) error { return errors.ErrUnsupported }

// Close does nothing.
func (*PTY) Close() error { return nil }

func (*PTY) start(*exec.Cmd) error { return errors.ErrUnsupported }

func hangup(*exec.Cmd) {}

func kill(*exec.Cmd) error { return errors.ErrUnsupported }

func wait(*exec.Cmd) error { return errors.ErrUnsupported }

func status(ps *os.ProcessState) int { return ps.ExitCode() }
