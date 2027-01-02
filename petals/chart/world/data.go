// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
)

// Point is a place on earth, in degrees. Lat is from -90 in the south to 90 in the north,
// and Lon from -180 in the west to 180 in the east.
type Point struct{ Lat, Lon float64 }

func (p Point) finite() bool {
	return !math.IsNaN(p.Lat) && !math.IsInf(p.Lat, 0) && !math.IsNaN(p.Lon) && !math.IsInf(p.Lon, 0)
}

// Country is a country with a value, which colors it.
type Country struct {
	// Code is its code in ISO 3166-1, of two or three letters, such as "NL" or "NLD". One that
	// the map doesn't know isn't shown (see [Find]).
	Code string
	// Name is what it's called, which is the name in English if it's empty.
	Name string
	// Value is how much there is of something. If it isn't a number, there are no data.
	Value float64
	// Tone gives it a color that means something, whatever its value, such as
	// [style.Danger] for a region that's down.
	Tone style.Tone
}

// Place is somewhere with a mark, such as a city or a data center.
type Place struct {
	Point

	// Text is its name, which is beside it if there's room (see [Model.ShowLabels]). Detail
	// is more about it, for the box beside it once it's pointed at.
	Text, Detail string
	// Tone is its color, and Shape what it's drawn as. The default is a circle in the color
	// of the text.
	Tone  style.Tone
	Shape chart.Shape
}

// Arc joins two places with a line that goes the shortest way around the earth. It's faint
// at the first, so that it shows which way it goes.
type Arc struct {
	From, To Point
	Tone     style.Tone
}

// Spot is what's pointed at.
type Spot struct {
	// Country is the one that's there, with what it's called. Its Code, of two letters, is
	// empty if there's none. Without data, its Value isn't a number.
	Country Country
	// Place is the one that's there, if AtPlace is set.
	Place   Place
	AtPlace bool
}

// same reports whether s and o are the same place or country.
func (s *Spot) same(o *Spot) bool {
	if s.AtPlace || o.AtPlace {
		return s.AtPlace == o.AtPlace && s.Place == o.Place
	}
	return s.Country.Code == o.Country.Code
}

// has reports whether the country has something to show. Without a code, the program said
// nothing about it.
func (c *Country) has() bool {
	return c.Code != "" && (c.Tone != style.Neutral || !math.IsNaN(c.Value) && !math.IsInf(c.Value, 0))
}
