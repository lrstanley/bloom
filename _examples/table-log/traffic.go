// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import "time"

// request is a row of the table.
type request struct {
	id     int
	at     time.Time
	method string
	path   string
	status int
	took   time.Duration
}

// traffic makes up requests. It makes the same ones each time, so that the
// example's test does too.
type traffic struct {
	n    int
	at   time.Time
	seed uint32
}

const get = "GET"

var routes = []struct {
	method, path string
	took         time.Duration
}{
	{get, "/v1/projects", 18 * time.Millisecond},
	{get, "/v1/projects/bloom/builds", 42 * time.Millisecond},
	{"POST", "/v1/builds", 130 * time.Millisecond},
	{get, "/healthz", time.Millisecond},
	{get, "/v1/builds/7f3a/logs", 64 * time.Millisecond},
	{"PATCH", "/v1/projects/bloom", 55 * time.Millisecond},
	{get, "/v1/users/me", 9 * time.Millisecond},
	{"DELETE", "/v1/builds/19c2", 38 * time.Millisecond},
	{get, "/v1/search?q=petals", 210 * time.Millisecond},
}

// rand returns a number from 0 up to n.
func (t *traffic) rand(n int) int {
	t.seed = t.seed*1664525 + 1013904223
	return int(t.seed>>16) % n
}

// burst returns how many requests come in next: mostly a few, and at times
// many at once.
func (t *traffic) burst() int {
	if t.rand(12) == 0 {
		return 14
	}
	return t.rand(3)
}

// next returns the next request.
func (t *traffic) next() *request {
	if t.n == 0 {
		t.at = time.Date(2026, time.March, 9, 14, 0, 0, 0, time.UTC)
	}
	t.n++
	t.at = t.at.Add(time.Duration(5+t.rand(240)) * time.Millisecond)
	r := routes[t.rand(len(routes))]
	req := &request{id: t.n, at: t.at, method: r.method, path: r.path, status: 200}
	req.took = r.took + time.Duration(t.rand(1+int(r.took/time.Millisecond)))*time.Millisecond
	switch roll := t.rand(100); {
	case roll < 3:
		req.status, req.took = 503, req.took+2*time.Second
	case roll < 9:
		req.status = 404
	case r.method == "POST":
		req.status = 201
	case r.method == "DELETE":
		req.status = 204
	}
	return req
}
