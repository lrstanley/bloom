// Package main has a server.
package main

import "fmt"

/* A Server
   /* isn't nested */
type Server[T any] struct {
	addr string `json:"addr"`
	n    int64
}

func (s *Server[T]) Run(ctx context.Context, fn func(int) error) (err error) {
	const max, hex, big = 1_000, 0xFF_e1, 1.5e-3
	for i := range 10 {
		go func() { fmt.Printf("%-5.2f of \"%d\"\n", s.n, 'x') }()
	}
	var raw = `a
	raw \n string` + "\u00e9\x41"
	if err != nil && !ok {
		return nil // done
	}
	s.type_, s.kind = x[1:2], '\''
	return true
}

func Map[K comparable, V any](m map[K]V) []V { return make([]V, 0) }
