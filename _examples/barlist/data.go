// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/barlist"
)

// routes returns the routes of the server, with how often each was requested so far.
func routes() []barlist.Item {
	return []barlist.Item{
		{Text: "/api/v2/orders", Value: 18420},
		{Text: "/api/v2/search", Value: 16904},
		{Text: "/api/v2/users/{id}", Value: 15511},
		{Text: "/healthz", Value: 12240},
		{Text: "/api/v2/carts/{id}/items", Value: 11820},
		{Text: "/assets/app.js", Value: 9433},
		{Text: "/api/v2/payments", Value: 8207, Tone: style.Danger},
		{Text: "/login", Value: 7310},
		{Text: "/assets/app.css", Value: 6982},
		{Text: "/api/v2/users/{id}/sessions", Value: 4145},
		{Text: "/metrics", Value: 2880},
		{Text: "/api/v1/orders", Value: 1204, Tone: style.Warning},
		{Text: "/robots.txt", Value: 312},
		{Text: "/favicon.ico", Value: 97},
	}
}

// clientsOf returns how much of the requests of a route each client makes, in percent.
func clientsOf(route string) []barlist.Item {
	names := []string{"web", "ios", "android", "partner-api", "crawler", "curl"}
	parts, total := make([]float64, len(names)), 0.0
	for i := range parts {
		seed := 0
		for _, r := range route {
			seed = (seed*31 + int(r) + i*7) % 97
		}
		parts[i] = 1 + math.Pow(float64(seed)/12, 2)
		total += parts[i]
	}
	items := make([]barlist.Item, len(names))
	for i, name := range names {
		items[i] = barlist.Item{Text: name, Value: parts[i] / total * 100}
	}
	return items
}
