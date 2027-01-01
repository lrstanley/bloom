// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"strings"

	"bloomfx.dev/petals/content/diff"
)

// samples returns what changed in a small server.
func samples() []diff.File {
	image := diff.File{Old: "web/logo.png", New: "web/logo.png", Binary: true}
	return []diff.File{
		diff.Compare("server/server.go", "server/server.go", serverText, changed(
			serverText,
			"\"log\"\n\t\"net/http\"\n", "\"log/slog\"\n\t\"net/http\"\n",
			"\tlog.Printf(\"listening on %s\", s.addr)\n", "\tslog.Info(\"listening\", \"addr\", s.addr)\n",
			"\tctx := context.Background()\n\tif err := s.http.Shutdown(ctx); err != nil {\n\t\tlog.Fatal(err)\n\t}\n",
			"\tctx, cancel := context.WithTimeout(ctx, 10*time.Second)\n\tdefer cancel()\n\tif err := s.http.Shutdown(ctx); err != nil {\n\t\treturn fmt.Errorf(\"shutdown: %w\", err)\n\t}\n",
			"func (s *Server) Shutdown() error {", "func (s *Server) Shutdown(ctx context.Context) error {",
		)),
		diff.Compare("", "server/retry.go", "", retryText),
		diff.Compare("docs/setup.md", "docs/install.md", docsText, changed(
			docsText,
			"# Setup", "# Install",
			"You need Go 1.22 or later, and a database.", "You need Go 1.27 or later, a database, and about five minutes.",
		)),
		image,
	}
}

// changed returns s with each text in pairs replaced by the one after it.
func changed(s string, pairs ...string) string { return strings.NewReplacer(pairs...).Replace(s) }

const serverText = `// Package server serves the payments API.
package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"
)

// Server handles requests until it's shut down.
type Server struct {
	addr string
	http *http.Server
	done chan struct{}
}

// New returns a server that listens on addr.
func New(addr string, h http.Handler) *Server {
	return &Server{
		addr: addr,
		http: &http.Server{Addr: addr, Handler: h, ReadTimeout: 5 * time.Second},
		done: make(chan struct{}),
	}
}

// Run serves requests. It returns once the server was shut down.
func (s *Server) Run() error {
	log.Printf("listening on %s", s.addr)
	if err := s.http.ListenAndServe(); err != http.ErrServerClosed {
		return fmt.Errorf("serve: %w", err)
	}
	<-s.done
	return nil
}

// Shutdown waits for the requests that are being handled, and stops the server.
func (s *Server) Shutdown() error {
	defer close(s.done)
	ctx := context.Background()
	if err := s.http.Shutdown(ctx); err != nil {
		log.Fatal(err)
	}
	return nil
}

// Healthy reports whether the server answers.
func (s *Server) Healthy() bool {
	res, err := http.Get("http://" + s.addr + "/healthz")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK
}
`

const retryText = `package server

import (
	"context"
	"time"
)

// retry calls fn until it works, up to n times, and waits longer each time.
func retry(ctx context.Context, n int, fn func() error) (err error) {
	for i := range n {
		if err = fn(); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond << i):
		}
	}
	return err
}
`

const docsText = `# Setup

You need Go 1.22 or later, and a database.

Create the tables first, and then start the server:

    payments migrate
    payments serve
`
