// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // The names of the protocol are clearest where they're used.
package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Config says which language server to run.
type Config struct {
	// Command is the server's program and its arguments, such as "gopls", or
	// "typescript-language-server" and "--stdio".
	Command []string
	// Dir is the folder of the project. The default is the working directory.
	Dir string
	// Env are more variables for the program's environment, such as "GOFLAGS=-mod=mod".
	Env []string
	// Options are the server's own, as its documentation has them. They're sent as it
	// starts, and again if it asks for its configuration.
	Options map[string]any
	// Stderr gets what the server logs. By default, that's dropped.
	Stderr io.Writer
	// Notify is run for what the server says on its own, such as
	// "window/showMessage". It runs in another goroutine, one at a time, and the server
	// waits for it.
	Notify func(method string, params json.RawMessage)
}

// Server is a language server that runs. Several files can be open in it. All of its
// methods can be used from any goroutine.
type Server struct {
	cfg  Config
	conn *conn
	cmd  *exec.Cmd

	ready chan struct{} // closed once it's known what the server can do
	err   error         // why it can't be used, once ready is closed
	can   abilities

	mu    sync.Mutex
	files map[string]*File // by their URI

	closing sync.Once
	ended   chan struct{} // closed once the program has ended
}

// Start runs a language server. It returns once the program runs, and requests wait until
// it's ready.
func Start(cfg Config) (*Server, error) {
	if len(cfg.Command) == 0 {
		return nil, errors.New("lsp: there's no command to run")
	}
	cmd := exec.Command(cfg.Command[0], cfg.Command[1:]...) //nolint:gosec,noctx // It's what the program asked for, and Close ends it.
	cmd.Dir, cmd.Stderr = cfg.Dir, cfg.Stderr
	cmd.Env = append(os.Environ(), cfg.Env...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	err = cmd.Start()
	if err != nil {
		return nil, err
	}
	s := connect(cfg, pipes{out, in})
	s.cmd = cmd
	go func() {
		<-s.conn.done // all of its output was read
		_ = cmd.Wait()
		close(s.ended)
	}()
	return s, nil
}

// Connect uses a language server that already runs, for example one that listens on a
// socket. It ignores [Config.Command]. Closing the server closes rw.
func Connect(rw io.ReadWriteCloser, cfg Config) *Server {
	s := connect(cfg, rw)
	go func() { <-s.conn.done; close(s.ended) }()
	return s
}

// Local uses a language server that's a part of the program, such as one for a language
// that only the program has. serve reads requests from conn and writes the answers there,
// as it would with the input and output of a program of its own. It runs in another
// goroutine until the server is closed, which has conn return [io.EOF].
//
// Use it for a server that's written already, with any library for that. For something
// new, the functions of an [editor.Assist] take less.
func Local(serve func(conn io.ReadWriteCloser) error, cfg Config) *Server {
	here, there := net.Pipe()
	go func() {
		_ = serve(there)
		_ = there.Close()
	}()
	return Connect(here, cfg)
}

func connect(cfg Config, rw io.ReadWriteCloser) *Server {
	if dir, err := filepath.Abs(cfg.Dir); err == nil {
		cfg.Dir = dir
	}
	s := &Server{cfg: cfg, ready: make(chan struct{}), ended: make(chan struct{}), files: map[string]*File{}}
	s.conn = newConn(rw, s.handle)
	go s.conn.run()
	go func() {
		s.err = s.initialize()
		close(s.ready)
	}()
	return s
}

// pipes are a program's output and input.
type pipes struct {
	io.ReadCloser

	in io.WriteCloser
}

func (p pipes) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p pipes) Close() error { return errors.Join(p.in.Close(), p.ReadCloser.Close()) }

// startWait is how long a server can take to start.
const startWait = time.Minute

func (s *Server) initialize() error {
	ctx, cancel := context.WithTimeout(context.Background(), startWait)
	defer cancel()
	root := uriOf(s.cfg.Dir)
	var res initialized
	err := s.conn.call(ctx, "initialize", map[string]any{
		"processId":             os.Getpid(),
		"clientInfo":            map[string]string{"name": "bloom"},
		"rootUri":               root,
		"workspaceFolders":      []any{map[string]string{"uri": root, "name": filepath.Base(s.cfg.Dir)}},
		"initializationOptions": s.cfg.Options,
		"capabilities":          capabilities,
	}, &res)
	if err != nil {
		return err
	}
	s.can = res.Capabilities.abilities()
	return s.conn.notify("initialized", struct{}{})
}

// wait waits until the server is ready.
func (s *Server) wait(ctx context.Context) error {
	select {
	case <-s.ready:
		return s.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Call sends any request to the server, such as "textDocument/documentSymbol", and puts
// the answer in result, as [json.Unmarshal] does. It blocks, so use it in a command.
func (s *Server) Call(ctx context.Context, method string, params, result any) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	return s.conn.call(ctx, method, params, result)
}

// handle answers the server's own requests.
func (s *Server) handle(method string, params json.RawMessage) (any, *Error) {
	switch method {
	case "textDocument/publishDiagnostics":
		var p published
		if json.Unmarshal(params, &p) == nil {
			s.mu.Lock()
			f := s.files[p.URI]
			s.mu.Unlock()
			if f != nil {
				f.published(p)
			}
		}
		return nil, nil
	case "workspace/configuration":
		var p struct {
			Items []struct{} `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items))
		for i := range out {
			out[i] = s.cfg.Options
		}
		return out, nil
	case "workspace/workspaceFolders", "client/registerCapability", "client/unregisterCapability", "window/workDoneProgress/create",
		"workspace/semanticTokens/refresh":
		return nil, nil
	case "workspace/applyEdit":
		return map[string]any{"applied": false, "failureReason": "this editor doesn't change files for a server"}, nil
	}
	if s.cfg.Notify != nil {
		s.cfg.Notify(method, params)
	}
	return nil, &Error{Code: codeNoMethod, Message: "there's no method " + method}
}

// closeWait is how long a server can take to end before it's killed.
const closeWait = 2 * time.Second

// Close ends the server, and waits for that, though not for long.
func (s *Server) Close() error {
	s.closing.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), closeWait)
		defer cancel()
		asked := make(chan struct{})
		go func() { // a server that hangs doesn't read either
			defer close(asked)
			if s.wait(ctx) == nil && s.conn.call(ctx, "shutdown", nil, nil) == nil {
				_ = s.conn.notify("exit", nil)
			}
		}()
		select {
		case <-asked:
		case <-ctx.Done():
		}
		if s.cmd == nil {
			_ = s.conn.rw.Close()
			<-s.ended
			return
		}
		select {
		case <-s.ended:
		case <-ctx.Done():
			_ = s.cmd.Process.Kill()
			_ = s.conn.rw.Close()
			<-s.ended
		}
	})
	return nil
}

// uriOf returns a file's path as a URI.
func uriOf(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/ on Windows
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// pathOf returns the path of a URI, or the URI itself if it's not that of a file.
func pathOf(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return uri
	}
	p := u.Path
	if len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}
