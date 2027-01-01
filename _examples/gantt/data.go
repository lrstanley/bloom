// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/gantt"
	"bloomfx.dev/petals/control/datetime"
)

func on(month time.Month, day int) datetime.Date { return datetime.NewDate(2026, month, day) }

// The keys of the tasks.
const (
	auth     = "auth"
	billing  = "billing"
	limiter  = "limiter"
	schema   = "schema"
	backfill = "backfill"
	load     = "load"
	docs     = "docs"
	beta     = "beta"
	ga       = "ga"
)

// roadmap returns the tasks of the release, some of which are later than planned.
func roadmap() []gantt.Task {
	const (
		platform = "Platform"
		storage  = "Data"
		launch   = "Launch"
	)
	return []gantt.Task{
		{
			Key: auth, Text: "Auth rewrite", Group: platform, Tone: style.Success,
			Start: on(time.March, 3), End: on(time.March, 23), Progress: 1,
			Baseline: datetime.Range{From: on(time.March, 2), To: on(time.March, 20)},
		},
		{
			Key: billing, Text: "Billing API", Group: platform, After: []string{auth},
			Start: on(time.March, 26), End: on(time.April, 15), Progress: 0.2,
			Baseline: datetime.Range{From: on(time.March, 23), To: on(time.April, 10)},
		},
		{
			Key: limiter, Text: "Rate limiter", Group: platform, After: []string{schema},
			Start: on(time.April, 4), End: on(time.April, 19),
			Baseline: datetime.Range{From: on(time.April, 4), To: on(time.April, 19)},
		},
		{
			Key: schema, Text: "Schema migration", Group: storage, Tone: style.Info,
			Start: on(time.March, 9), End: on(time.March, 31), Progress: 0.9,
			Baseline: datetime.Range{From: on(time.March, 9), To: on(time.March, 27)},
		},
		{
			Key: backfill, Text: "Backfill old invoices", Group: storage, Tone: style.Info,
			After: []string{schema}, Start: on(time.April, 3), End: on(time.April, 12),
			Baseline: datetime.Range{From: on(time.April, 1), To: on(time.April, 10)},
		},
		{
			Key: load, Text: "Load test", Group: storage, Tone: style.Info,
			After: []string{backfill}, Start: on(time.April, 22), End: on(time.May, 4),
			Baseline: datetime.Range{From: on(time.April, 15), To: on(time.April, 27)},
		},
		{
			Key: docs, Text: "Docs & examples", Group: launch, Tone: style.Warning,
			Start: on(time.April, 9), End: on(time.April, 27), Progress: 0.1,
			Baseline: datetime.Range{From: on(time.April, 9), To: on(time.April, 27)},
		},
		{
			Key: beta, Text: "Beta launch", Group: launch, Tone: style.Warning, Milestone: true,
			After: []string{limiter, billing}, Start: on(time.April, 28),
			Baseline: datetime.Range{From: on(time.April, 22), To: on(time.April, 22)},
		},
		{
			Key: ga, Text: "General availability", Group: launch, Tone: style.Danger, Milestone: true,
			After: []string{load}, Start: on(time.May, 9),
			Baseline: datetime.Range{From: on(time.May, 4), To: on(time.May, 4)},
		},
	}
}

// owners has who works on each task.
var owners = map[string]string{
	auth: "mara", billing: "jonas", limiter: "mara", schema: "priya", backfill: "priya",
	load: "tomas", docs: "ines", beta: "ines", ga: "jonas",
}
