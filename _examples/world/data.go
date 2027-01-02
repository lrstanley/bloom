// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"
	"math/rand/v2"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/world"
)

// users is how many people use the service in each country, in thousands, and how much that
// changed since last month, in percent.
var users = []struct {
	code   string
	n      float64
	change float64
}{
	{"US", 4210, 3},
	{"IN", 3120, 21},
	{"BR", 1740, 12},
	{"DE", 1380, -4},
	{"GB", 1190, -7},
	{"JP", 1105, 2},
	{"FR", 980, 1},
	{"ID", 870, 26},
	{"CA", 742, 4},
	{"KR", 615, -2},
	{"MX", 590, 14},
	{"AU", 512, 5},
	{"ES", 468, 2},
	{"IT", 441, -5},
	{"NL", 402, 3},
	{"TR", 377, 9},
	{"PL", 351, 6},
	{"NG", 318, 31},
	{"AR", 274, -12},
	{"SE", 231, 1},
	{"ZA", 214, 8},
	{"EG", 190, 17},
	{"VN", 176, 23},
	{"KE", 132, 28},
	{"CO", 121, 11},
	{"NO", 98, 0},
	{"CL", 91, 4},
	{"SG", 84, 7},
	{"NZ", 76, 3},
	{"MA", 52, 15},
}

// region is a data center, with the countries near it.
type region struct {
	world.Place

	name, countries string
}

var regions = []region{
	{world.Place{Lat: 39.04, Lon: -77.49, Text: "iad", Detail: "88ms"}, "North America", "US CA MX"},
	{world.Place{Lat: 50.11, Lon: 8.68, Text: "fra", Detail: "24ms"}, "Europe", "DE GB FR ES IT NL PL SE NO"},
	{world.Place{Lat: 1.35, Lon: 103.82, Text: "sin", Detail: "131ms", Tone: style.Warning, Shape: chart.Triangle}, "Asia", "IN JP KR ID VN SG"},
	{world.Place{Lat: -23.55, Lon: -46.63, Text: "gru", Detail: "61ms"}, "South America", "BR AR CO CL"},
	{world.Place{Lat: -33.87, Lon: 151.21, Text: "syd", Detail: "47ms"}, "Oceania", "AU NZ"},
}

// backbone is what the regions are joined with.
var backbone = []world.Arc{
	{From: regions[0].Point, To: regions[1].Point},
	{From: regions[1].Point, To: regions[2].Point},
	{From: regions[0].Point, To: regions[3].Point},
	{From: regions[2].Point, To: regions[4].Point},
}

// request returns one from a country to the region that's the nearest to it. There are more
// where there are more users.
func request(r *rand.Rand) world.Arc {
	total := 0.0
	for _, u := range users {
		total += u.n
	}
	at := r.Float64() * total
	code := users[0].code
	for _, u := range users {
		if code = u.code; at < u.n {
			break
		}
		at -= u.n
	}
	from, _ := world.Find(code)
	to, least := regions[0], math.Inf(1)
	for _, g := range regions {
		lon := math.Abs(g.Lon - from.Center.Lon)
		if far := math.Hypot(g.Lat-from.Center.Lat, min(lon, 360-lon)); far < least {
			to, least = g, far
		}
	}
	return world.Arc{From: from.Center, To: to.Point, Tone: style.Info}
}
