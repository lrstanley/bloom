// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"
	"math/rand/v2"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/heatmap"
	"bloomfx.dev/petals/content/timeline"
	"bloomfx.dev/petals/control/datetime"
)

// today is the last day of the year of commits.
var today = datetime.NewDate(2026, time.October, 14)

// random returns numbers that are the same each time.
func random(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // it's made up
}

// year returns the commits of each day in the year up to today, and how many there are.
func year() (days *heatmap.Days, total float64) {
	r := random(8)
	days = heatmap.NewDays(datetime.Range{From: today.AddMonths(-12), To: today}, func(d datetime.Date) float64 {
		busy := 3.5 + 3*math.Sin(float64(d.In(time.UTC).YearDay())/29)
		if day := d.Weekday(); day == time.Saturday || day == time.Sunday {
			busy /= 4
		}
		n := math.Floor(r.ExpFloat64() * busy)
		total += n
		return n
	})
	return days, total
}

// commitsOn returns the commits of the day of c, the newest first.
func commitsOn(c heatmap.Cell) []timeline.Event {
	r := random(uint64(c.Date.Sub(datetime.Date{Year: 2025, Month: 1, Day: 1}))) //nolint:gosec // it's after that
	kinds := []struct {
		name string
		tone style.Tone
	}{{"feat", style.Success}, {"fix", style.Warning}, {"docs", style.Info}, {"test", style.Neutral}, {"perf", style.Secondary}}
	parts := []string{"chart", "table", "tree", "list", "form", "toast", "layout", "focus"}
	notes := []string{"keep the cursor in sight", "draw only what changed", "follow the theme", "say why it's off", "wrap long labels"}

	at := c.Date.In(time.UTC).Add(19 * time.Hour)
	out := make([]timeline.Event, int(c.Value))
	for i := range out {
		k := kinds[r.IntN(len(kinds))]
		at = at.Add(-time.Duration(5+r.IntN(40)) * time.Minute)
		out[i] = timeline.Event{
			Time: at, Actor: "ana", Action: "pushed", Target: k.name + "(" + parts[r.IntN(len(parts))] + ")",
			Note: notes[r.IntN(len(notes))], Tone: k.tone,
		}
	}
	return out
}

const (
	minutes = 45  // how many columns of the services there are
	most    = 900 // the most requests a second
)

// services measures how many requests each of a few services has.
type services struct {
	names  []string
	values [][]float64
	n      int
}

func newServices() *services {
	s := &services{names: []string{"api", "auth", "billing", "images", "mail", "search", "sessions", "web"}}
	s.values = make([][]float64, len(s.names))
	for range minutes {
		s.measure()
	}
	return s
}

// measure adds a minute, and drops the oldest.
func (s *services) measure() {
	at := float64(s.n)
	for i := range s.values {
		pace := 0.05 + 0.021*float64(i%5)
		v := 0.45 + 0.33*math.Sin(at*pace+float64(i)*2) + 0.18*math.Sin(at*pace*4.3+float64(i))
		s.values[i] = append(s.values[i], most*min(max(v, 0), 1))
		if drop := len(s.values[i]) - minutes; drop > 0 {
			s.values[i] = s.values[i][drop:]
		}
	}
	s.n++
}

func (s *services) matrix() *heatmap.Matrix {
	start := time.Date(2026, time.October, 14, 9, 0, 0, 0, time.UTC)
	rows, columns := make([]heatmap.Row, len(s.names)), make([]string, minutes)
	for i, name := range s.names {
		rows[i] = heatmap.Row{Label: name, Values: s.values[i]}
	}
	for i := range columns {
		// Only round times have a label, so that they move along with their columns.
		if at := start.Add(time.Duration(s.n-minutes+i) * time.Minute); at.Minute()%5 == 0 {
			columns[i] = at.Format("15:04")
		}
	}
	return heatmap.NewMatrix(rows...).Columns(columns...)
}

// metrics returns how much each pair of metrics goes up and down together, from -1 to 1.
func metrics() *heatmap.Matrix {
	names := []string{"requests", "latency", "errors", "cpu", "memory", "cache hits", "queue"}
	r := random(5)
	// Each depends on two things that nobody measures.
	hidden := make([][2]float64, len(names))
	for i := range hidden {
		at := r.Float64() * 2 * math.Pi
		hidden[i] = [2]float64{math.Cos(at), math.Sin(at)}
	}
	rows := make([]heatmap.Row, len(names))
	for y, name := range names {
		rows[y].Label = name
		for x := range names {
			rows[y].Values = append(rows[y].Values, hidden[x][0]*hidden[y][0]+hidden[x][1]*hidden[y][1])
		}
	}
	return heatmap.NewMatrix(rows...).Columns(names...)
}
