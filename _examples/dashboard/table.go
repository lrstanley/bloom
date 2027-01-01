// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"strconv"
	"strings"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// request is a row of the table, with the figures of requests to one service.
type request struct {
	id, svc      int // svc is an index into services
	rps, latency int
	load         int // out of 12
}

// requests is the table of requests to each service, whose numbers change on
// every tick. It draws only the rows in sight, however many there are. The
// cursor follows the selected service, and a click on a row selects its
// service.
type requests struct {
	rows  []*request
	table *table.Model[*request]
	at    int // the service the cursor was last put on
}

func newRequests(pick func(svc int)) *requests {
	r := &requests{rows: make([]*request, 120)}
	for i := range r.rows {
		r.rows[i] = &request{id: i, svc: i % len(services)}
	}
	r.tick(0)
	right := lipgloss.Right
	r.table = table.New(
		table.NewColumn("#", func(q *request) string { return fmt.Sprintf("%04d", q.id) }).
			Tone(func(*request) style.Tone { return style.Neutral }),
		table.NewColumn("SERVICE", func(q *request) string { return services[q.svc] }).Sortable(),
		table.NewColumn("RATE", func(q *request) string { return strconv.Itoa(q.rps) + " rps" }).Align(right).
			Sort(func(a, b *request) int { return a.rps - b.rps }).
			Tone(func(*request) style.Tone { return style.Success }),
		table.NewColumn("LATENCY", func(q *request) string { return strconv.Itoa(q.latency) + "ms" }).Align(right).
			Sort(func(a, b *request) int { return a.latency - b.latency }),
		table.NewColumn("LOAD", func(q *request) string { return strings.Repeat("▪", q.load) }).
			Sort(func(a, b *request) int { return a.load - b.load }).Collapse(1),
	).Key(func(q *request) string { return strconv.Itoa(q.id) }).SetRows(r.rows).
		OnMove(func(e table.Event[*request]) tea.Cmd {
			r.at = e.Row.svc
			pick(r.at)
			return nil
		})
	// The app's keys select a service whichever pane has focus, so the table
	// takes no keys of its own. The mouse can still move its cursor.
	r.table.Blur()
	return r
}

// tick updates the numbers for the given frame.
func (r *requests) tick(frame int) {
	for i, q := range r.rows {
		q.rps = 900 + (i*37+frame)%400
		q.latency = 5 + (i*13+frame)%90
		q.load = 1 + (i+frame/8)%12
	}
	if r.table != nil {
		r.table.Refresh()
	}
}

// follow puts the cursor on the first row of service svc, unless svc is the
// service the cursor was last put on.
func (r *requests) follow(svc int) {
	if svc != r.at {
		r.at = svc
		r.table.SetCursor(strconv.Itoa(svc))
	}
}
