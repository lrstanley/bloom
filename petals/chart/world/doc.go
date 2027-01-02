// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package world shows the earth, for what differs from country to country, such as where the
// users of a service are, and for what goes on between places, such as the requests of its
// data centers.
//
//	m.users = world.New(
//		world.Country{Code: "US", Value: 4200},
//		world.Country{Code: "DE", Value: 1800},
//	).Caption("users").FocusFrom(&m.focus)
//
// The [Model] fills the room it's given. The pointer shows what a country is called and its
// value, and the arrows go from one to the next. The wheel zooms in around the pointer, and a
// drag moves the map.
//
// # Countries
//
// A [Country] has a code of two or three letters, and a value, which says what color it is,
// along those of [Model.Ramp]. [Model.Scale] sets how: where a few countries have most of it,
// [bloomfx.dev/petals/chart.Log] shows the others better. If some values are below zero, such
// as for a change, the colors go two ways from there. A country with a [Country.Tone] has that
// color instead, for example where something is down.
//
// One that's too small to see is a dot anyway if it has a value. [Countries] returns all that
// there are, and [Find] the one with a code, with where it is.
//
// # Places and arcs
//
// A [Place] is a mark, such as for a city, with its name if there's room. An [Arc] goes from one
// place to another, the shortest way around the earth:
//
//	m.users.SetPlaces(
//		world.Place{Point: frankfurt, Text: "fra", Detail: "12ms"},
//		world.Place{Point: virginia, Text: "iad", Detail: "down", Tone: style.Danger},
//	).SetArcs(world.Arc{From: virginia, To: frankfurt})
//
// For what happens now, [Model.Ping] has a ring grow from a place, and [Model.Send] a light go
// along an arc. Each shows once, for as long as it takes:
//
//	case requestMsg: // in Update
//		return m, m.users.Send(world.Arc{From: msg.from, To: frankfurt})
//
// # Looks
//
// [Model.Look] draws the earth [Flat], with all of it at once, or as a [Globe], which a drag
// turns. [Model.Night] darkens where the sun is down.
//
// [Model.Show] flies to some countries, such as those of a region, and [Model.FlyTo] to a place.
// [Model.ZoomTo] is there at once.
//
// [Model.Marker] sets the dots that it's drawn with. Where colors can't be mixed, as with 16
// of them or none, countries are shaded by their value: ░▒▓█. With
// [bloomfx.dev/petals/chart.ASCII], all of it is drawn in that.
//
// # Beside other petals
//
// The map sends a [MoveMsg] and an [ActivateMsg], or runs [Model.OnMove] and
// [Model.OnActivate]. [Model.SetCursor] does the same from code, and sends nothing, so a list
// of countries beside the map can follow it and lead it.
//
// # Keys
//
// While it has focus, the map handles these keys (see [KeyMap]):
//
//	world.left      left         go to the nearest country or place that way (also h)
//	world.right     right        (also l)
//	world.up        up           (also k)
//	world.down      down         (also j)
//	world.first     home         go to the country with the highest value
//	world.last      end          go to the one with the lowest
//	world.next      .            go to the next lower value
//	world.prev      ,            go to the next higher value
//	world.zoom-in   +            zoom in (also =)
//	world.zoom-out  -            zoom out (also _)
//	world.reset     0            show all of it
//	world.west      shift+left   move the map, or turn the globe (also H)
//	world.east      shift+right  (also L)
//	world.north     shift+up     (also K)
//	world.south     shift+down   (also J)
//	world.open      enter        activate the country or the place (also space)
//	world.clear     esc          point at nothing
//
// They go to the countries with a value, and to the places. Without any, they go to all
// countries. A double click shows all of the earth, like 0.
//
// # The map
//
// The map is from Natural Earth, which is in the public domain, at a quarter of a degree.
// Borders are where Natural Earth has them, which is as they are in fact. Places without a code
// in ISO 3166-1 are land that belongs to no country here.
package world
