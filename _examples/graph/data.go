// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/chart/graph"
)

// job is a step of the pipeline. It starts once all that it needs are done.
type job struct {
	name, group string
	needs       []string
	takes       int // seconds
	ends        graph.Status
}

// The jobs that several others need, and the groups.
const (
	first  = "checkout"
	lint   = "lint"
	tests  = "tests"
	builds = "build"
)

// jobs are in an order in which each is after what it needs.
var jobs = []job{
	{name: first, takes: 3},
	{name: lint, needs: []string{first}, takes: 12},
	{name: "unit", group: tests, needs: []string{first}, takes: 21},
	{name: "race", group: tests, needs: []string{first}, takes: 34},
	{name: "fuzz", group: tests, needs: []string{first}, takes: 30, ends: graph.Warning},
	{name: "coverage", group: tests, needs: []string{"unit", "race", "fuzz"}, takes: 4},
	{name: "linux", group: builds, needs: []string{first}, takes: 18},
	{name: "macos", group: builds, needs: []string{first}, takes: 27},
	{name: "windows", group: builds, needs: []string{first}, takes: 31},
	{name: "package", needs: []string{lint, "coverage", "linux", "macos", "windows"}, takes: 9},
	{name: "docs", needs: []string{lint}, takes: 14},
	{name: "deploy staging", needs: []string{"package"}, takes: 12},
	{name: "smoke test", needs: []string{"deploy staging"}, takes: 10, ends: graph.Failed},
	{name: "production", needs: []string{"smoke test"}, takes: 15},
}

// wiring returns the edges between the jobs.
func wiring() (out []graph.Edge) {
	for _, j := range jobs {
		for _, n := range j.needs {
			out = append(out, graph.Edge{From: n, To: j.name})
		}
	}
	return out
}

// pipeline returns the jobs as they are some seconds into the run, and whether that's over.
// Flaky is whether some go wrong.
func pipeline(at int, flaky bool) (nodes []graph.Node, groups []graph.Group, over bool) {
	type run struct {
		end    int
		status graph.Status
	}
	runs := map[string]run{}
	took := map[string][2]int{} // how many jobs there are in a group, and when the last is done
	over = true
	for _, j := range jobs {
		start, blocked := 0, false
		for _, n := range j.needs {
			start = max(start, runs[n].end)
			blocked = blocked || runs[n].status == graph.Failed || runs[n].status == graph.Skipped
		}
		r := run{end: start + j.takes, status: graph.OK}
		if flaky && j.ends != graph.None {
			r.status = j.ends
		}
		detail := strconv.Itoa(j.takes) + "s"
		switch {
		case blocked:
			r.end, r.status, detail = start, graph.Skipped, "skipped"
			if at < start {
				r.status, detail = graph.Queued, "waiting"
			}
		case at < start:
			r.status, detail = graph.Queued, "waiting"
		case at < r.end:
			r.status, detail = graph.Running, strconv.Itoa(at-start)+"s"
		}
		over = over && r.status != graph.Queued && r.status != graph.Running
		runs[j.name] = r
		nodes = append(nodes, graph.Node{Text: j.name, Detail: detail, Status: r.status, Group: j.group})
		if j.group != "" {
			g := took[j.group]
			took[j.group] = [2]int{g[0] + 1, max(g[1], r.end)}
		}
	}
	for _, name := range []string{tests, builds} {
		g := took[name]
		detail := strconv.Itoa(g[0]) + " jobs · " + strconv.Itoa(min(max(at-jobs[0].takes, 0), g[1]-jobs[0].takes)) + "s"
		groups = append(groups, graph.Group{Key: name, Detail: detail})
	}
	return nodes, groups, over
}

// services are programs, and what each calls.
var services = []struct {
	name, about string
	status      graph.Status
	calls       string
}{
	{"gateway", "4.1k requests a second", graph.OK, "auth users orders catalog search"},
	{"auth", "1.9k requests a second", graph.OK, "redis users"},
	{"users", "820 requests a second", graph.OK, "postgres"},
	{"orders", "p99 is 1.4s, over its budget", graph.Warning, "postgres billing kafka"},
	{"billing", "95 requests a second", graph.OK, "postgres stripe"},
	{"catalog", "2.2k requests a second", graph.OK, "postgres redis"},
	{"search", "no answer for 3 minutes", graph.Failed, "elastic catalog"},
	{"mailer", "waits for kafka", graph.Queued, "kafka"},
	{"postgres", "214 connections", graph.OK, ""},
	{"redis", "hits 96% of the time", graph.OK, ""},
	{"kafka", "moves partitions", graph.Running, ""},
	{"elastic", "a node is down", graph.Failed, ""},
	{"stripe", "outside", graph.None, ""},
}

func mesh() (nodes []graph.Node, edges []graph.Edge) {
	for _, s := range services {
		nodes = append(nodes, graph.Node{Text: s.name, Detail: s.about, Status: s.status})
		for to := range strings.FieldsSeq(s.calls) {
			edges = append(edges, graph.Edge{From: s.name, To: to})
		}
	}
	return nodes, edges
}

// counts returns how many edges go to a node, and how many go from it.
func counts(edges []graph.Edge, key string) (to, from int) {
	for _, e := range edges {
		if e.To == key {
			to++
		}
		if e.From == key {
			from++
		}
	}
	return to, from
}

// next returns the one after v in all.
func next[T comparable](all []T, v T) T { return all[(slices.Index(all, v)+1)%len(all)] }
