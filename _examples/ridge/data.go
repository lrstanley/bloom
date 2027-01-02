// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/ridge"
)

const (
	// limit is how many milliseconds a request may take.
	limit = 250
	// window is how many moments of the latencies there are.
	window = 24
	// requests is how many there are in each of them.
	requests = 900
)

// latencies makes up how long the requests to a service take. Most are answered from a cache,
// and the others by a database, which is now and then overloaded.
type latencies struct {
	rand *rand.Rand
	at   time.Time
	n    int
	now  *chart.Histogram
}

func newLatencies() *latencies {
	return &latencies{
		rand: rand.New(rand.NewPCG(4, 2)), //nolint:gosec // it's to be the same each time
		at:   time.Date(2026, time.May, 4, 14, 30, 0, 0, time.UTC),
		now:  chart.NewHistogram(chart.Log().Range(1, 4000).Format(milliseconds), 72),
	}
}

func milliseconds(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%.3gs", v/1000)
	}
	return fmt.Sprintf("%.3gms", v)
}

// next returns the latencies of the next moment.
func (l *latencies) next() ridge.Ridge {
	t := float64(l.n)
	busy := max(math.Sin(t/5)-0.55, 0) // how overloaded the database is
	around := func(ms, spread float64) float64 { return ms * math.Exp(l.rand.NormFloat64()*spread) }
	l.now.Reset()
	for range requests {
		switch {
		case l.rand.Float64() < busy:
			l.now.Add(around(700+300*busy, 0.3))
		case l.rand.Float64() < 0.3:
			l.now.Add(around(70+14*math.Sin(t/4), 0.28))
		default:
			l.now.Add(around(11+3*math.Sin(t/7), 0.42))
		}
	}
	l.n++
	l.at = l.at.Add(5 * time.Second)
	return ridge.Ridge{Key: l.at.String(), Label: l.at.Format(time.TimeOnly), Values: l.now.Smooth(1)}
}

// city is how warm it is somewhere, in °C.
type city struct {
	name              string
	mean, swing, vary float64
	warmest           float64 // the month
}

var cities = []city{
	{"Oslo", 7, 11, 3.6, 6.3},
	{"Lisbon", 17.5, 6.5, 2.8, 7},
	{"Sydney", 18.5, 5, 3, 0.4},
	{"Ulaanbaatar", 0, 21, 5, 6.2},
}

// months returns how warm the days of each month are, and the mean of each.
func (c city) months() (ridges []ridge.Ridge, means map[string]float64, axis chart.Scale) {
	r := rand.New(rand.NewPCG(7, 1)) //nolint:gosec // it's to be the same each time
	axis = chart.Linear().Range(-35, 45).Format(func(v float64) string { return fmt.Sprintf("%.0f°", v) })
	means = map[string]float64{}
	for month := time.January; month <= time.December; month++ {
		mean := c.mean + c.swing*math.Cos((float64(month-1)-c.warmest)*math.Pi/6)
		h := chart.NewHistogram(axis, 80)
		for range 30 * 24 {
			h.Add(mean + r.NormFloat64()*c.vary + math.Abs(r.NormFloat64())*c.vary/2)
		}
		name := month.String()
		ridges, means[name] = append(ridges, ridge.Ridge{Label: name, Values: h.Smooth(1.3)}), mean
	}
	return ridges, means, axis
}
