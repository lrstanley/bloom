// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"
	"math/rand/v2"
	"time"

	"bloomfx.dev/petals/chart"
)

const (
	hours = 24 * 14 // how much there is at first, and how much is kept
	trend = 20      // how many hours the average is of
	steps = 12      // how many times the price moves in an hour
)

// opened is when the first hour started, on a Monday.
var opened = time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC)

// hour is how the price went in an hour, and how much was traded.
type hour struct {
	at     time.Time
	price  chart.Candle
	volume float64
}

// market makes up a price, which is the same in every run.
type market struct {
	hours []hour
	price float64
	moves int
	rand  *rand.Rand
}

func newMarket() *market {
	m := &market{price: 64, rand: rand.New(rand.NewPCG(11, 5))} //nolint:gosec // not for security
	for range hours * steps {
		m.move()
	}
	return m
}

// move moves the price once.
func (m *market) move() {
	if m.moves%steps == 0 {
		at := opened.Add(time.Duration(m.moves/steps) * time.Hour)
		c := chart.Candle{Open: m.price, High: m.price, Low: m.price, Close: m.price}
		m.hours = append(m.hours, hour{at: at, price: c})
		m.hours = m.hours[max(len(m.hours)-hours, 0):]
	}
	now := &m.hours[len(m.hours)-1]
	// More goes on in the afternoon, and less at the weekend.
	busy := 0.6 + 0.4*math.Sin(float64(now.at.Hour()-9)/24*2*math.Pi)
	if d := now.at.Weekday(); d == time.Saturday || d == time.Sunday {
		busy *= 0.5
	}
	change := m.rand.NormFloat64() * 0.28 * busy
	m.price = max(m.price+change+0.0012*(66-m.price), 1)
	c := &now.price
	c.Close, c.High, c.Low = m.price, max(c.High, m.price), min(c.Low, m.price)
	now.volume += 40 * busy * (0.5 + m.rand.Float64() + 4*math.Abs(change))
	m.moves++
}

// band returns the average price of the hours up to the i-th, and how far the price usually
// is from it.
func (m *market) band(i int) (average, off float64) {
	part := m.hours[max(i+1-trend, 0) : i+1]
	for _, h := range part {
		average += h.price.Close / float64(len(part))
	}
	for _, h := range part {
		d := h.price.Close - average
		off += d * d / float64(len(part))
	}
	return average, 2 * math.Sqrt(off)
}

// parts are those of a day, which are equally long.
var parts = []string{"night", "morning", "afternoon", "evening"}

// spread returns how much the price moved within the hours of each part of the day.
func (m *market) spread() []chart.Quartiles {
	moved := make([][]float64, len(parts))
	for _, h := range m.hours {
		part := h.at.Hour() * len(parts) / 24
		moved[part] = append(moved[part], h.price.High-h.price.Low)
	}
	boxes := make([]chart.Quartiles, len(moved))
	for i, v := range moved {
		boxes[i] = chart.QuartilesOf(v...)
	}
	return boxes
}
