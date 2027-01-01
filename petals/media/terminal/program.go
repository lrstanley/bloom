// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/pty"
)

// Program is what runs in a terminal. [Shell] and [Exec] run a process, and [Tea] a program
// that's part of this one. Write another one for what runs elsewhere, such as on a host that's
// reached with SSH.
type Program interface {
	// Start starts it on a terminal of cols by rows cells. It's called again for each
	// restart, and never from the goroutine that the program draws in.
	Start(cols, rows int) (Session, error)
}

// Session is a [Program] that runs.
type Session interface {
	// Read reads what it writes, and returns an error once it has ended. Write writes what's
	// typed. Both can wait. They're called from goroutines of their own.
	io.ReadWriter
	// Resize tells it the size of the terminal. It must not wait.
	Resize(cols, rows int) error
	// Wait waits for it to end.
	Wait() Exit
	// Close ends it if it still runs, as closing a terminal does. It must not wait, and must
	// have Read, Write and Wait return.
	Close() error
}

// Colored is a [Session] that's told when the colors change, such as with the theme. A
// program can also ask the terminal for that, which works for any: see the package.
type Colored interface {
	Session
	// Colors tells it the new ones. It must not wait.
	Colors(c Colors)
}

// ProgramFunc is a function that's a [Program].
type ProgramFunc func(cols, rows int) (Session, error)

// Start calls fn.
func (fn ProgramFunc) Start(cols, rows int) (Session, error) { return fn(cols, rows) }

// Exit is how a program ended.
type Exit struct {
	// Code is the exit code: 0 if all went well.
	Code int
	// Err is why it couldn't be started, or why its exit code isn't known.
	Err error
}

// OK reports whether all went well.
func (e Exit) OK() bool { return e.Code == 0 && e.Err == nil }

// String returns how it ended, in a few words.
func (e Exit) String() string {
	switch {
	case e.Err != nil:
		return e.Err.Error()
	case e.Code == 0:
		return "done"
	case e.Code > 128 && e.Code < 128+65 && !windows:
		return fmt.Sprintf("ended by signal %d", e.Code-128)
	}
	return fmt.Sprintf("exit code %d", e.Code)
}

// Process is a [Program] that runs a process on a pseudo-terminal. Make one with [Shell] or
// [Exec].
type Process struct {
	name string // of the program, or "" for the user's shell
	args []string
	dir  string
	env  []string
	// login is whether the shell reads what it does at a login.
	login bool
}

// Shell returns the user's shell. On Unix, that's $SHELL, and on Windows, PowerShell, or
// without that, the command prompt.
//
// It starts as in a new window of a terminal. On macOS, that's as if the user had logged in,
// because nothing else there reads their profile.
func Shell() *Process { return &Process{login: runtime.GOOS == "darwin"} }

// Exec returns the program called name, which is looked up in $PATH, with its arguments.
func Exec(name string, args ...string) *Process {
	return &Process{name: name, args: slices.Clone(args)}
}

// Dir sets the directory it starts in. The default is that of this program.
func (p *Process) Dir(path string) *Process { p.dir = path; return p }

// Env adds variables to its environment, each as "NAME=value". The rest is that of this
// program, without what describes the terminal that it's in.
func (p *Process) Env(vars ...string) *Process { p.env = append(p.env, vars...); return p }

// Login sets whether a [Shell] starts as if the user had logged in.
func (p *Process) Login(on bool) *Process { p.login = on; return p }

// command returns the command to run.
func (p *Process) command() *exec.Cmd {
	env := append(pty.Env(os.Environ()), p.env...)
	name := p.name
	if name == "" {
		name = userShell(env)
	}
	cmd := exec.Command(name, p.args...) //nolint:gosec,noctx // It's what the program asked for, and ends with the terminal.
	cmd.Env = env
	if cmd.Dir = p.dir; p.dir != "" {
		cmd.Env = append(cmd.Env, "PWD="+p.dir)
	}
	if p.name == "" && !windows && p.login {
		cmd.Args[0] = "-" + filepath.Base(name) // as login does, which all shells know
	}
	return cmd
}

// Start implements [Program].
func (p *Process) Start(cols, rows int) (Session, error) {
	t, err := pty.Start(p.command(), cols, rows)
	if err != nil {
		return nil, err
	}
	return process{t}, nil
}

// process is a [Session] of a [Process].
type process struct{ *pty.Process }

// Wait implements [Session].
func (p process) Wait() Exit {
	code, err := p.Process.Wait()
	return Exit{Code: code, Err: err}
}

// userShell returns the user's shell.
func userShell(env []string) string {
	names := []string{pty.Lookup(env, "SHELL"), passwdShell(), "bash", "sh"}
	if windows {
		names = []string{"pwsh.exe", "powershell.exe", pty.Lookup(env, "ComSpec"), "cmd.exe"}
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return names[len(names)-1]
}

// passwdShell returns the user's shell as of /etc/passwd, for a program that isn't started
// from a shell, or "".
func passwdShell() string {
	data, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return ""
	}
	uid := strconv.Itoa(os.Getuid())
	for line := range strings.Lines(string(data)) {
		if f := strings.Split(strings.TrimSpace(line), ":"); len(f) == 7 && f[2] == uid {
			return f[6]
		}
	}
	return ""
}
