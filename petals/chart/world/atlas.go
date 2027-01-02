// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"bytes"
	"compress/flate"
	_ "embed"
	"encoding/binary"
	"io"
	"strings"
	"sync"
)

//go:generate go run ./internal/gen

//go:embed world.bin
var packed string

// Info is what the map knows about a country.
type Info struct {
	// Code is the two letters of ISO 3166-1, such as "NL", and Code3 the three, such as "NLD".
	// Kosovo has "XK", as it does in most other places.
	Code, Code3 string
	// Name is the country's name in English.
	Name string
	// Center is about in the middle of its largest part, where a label would be.
	Center Point
}

// land is a country on the map.
type land struct {
	Info

	// Where its largest part is.
	south, north, west, east float64
}

// The grid has what's in each quarter of a degree, from the north and the west.
const (
	gridCols = 1440
	gridRows = 720

	sea   = 0 // what's in a cell of it, or a country is there, which is firstLand more than its index
	other = 1 // land of no country on the map

	firstLand = 2
)

type atlas struct {
	lands  []land
	byCode map[string]int
	grid   []uint8
}

// earth unpacks the map, once it's needed.
var earth = sync.OnceValue(func() *atlas {
	raw, err := io.ReadAll(flate.NewReader(strings.NewReader(packed)))
	if err != nil {
		panic("world: " + err.Error()) // the file is part of the program
	}
	b := bytes.NewBuffer(raw)
	size := func() int {
		n, _ := binary.ReadUvarint(b)
		return int(n) //nolint:gosec // none is large
	}
	degrees := func() float64 {
		n, _ := binary.ReadVarint(b)
		return float64(n) / 100
	}
	a := &atlas{lands: make([]land, size()), byCode: map[string]int{}, grid: make([]uint8, gridCols*gridRows)}
	for i := range a.lands {
		l := &a.lands[i]
		l.Code, l.Code3 = string(b.Next(2)), string(b.Next(3))
		l.Name = string(b.Next(size()))
		l.Center = Point{Lat: degrees(), Lon: degrees()}
		l.south, l.north, l.west, l.east = degrees(), degrees(), degrees(), degrees()
		a.byCode[l.Code], a.byCode[l.Code3] = i, i
	}
	for i := 0; i < len(a.grid); {
		id, _ := b.ReadByte()
		for range size() {
			a.grid[i] = id
			i++
		}
	}
	return a
})

// find returns the index of the country with a code, or -1.
func (a *atlas) find(code string) int {
	if i, ok := a.byCode[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return i
	}
	return -1
}

// at returns what's at a place. The longitude may be outside of ±180.
func (a *atlas) at(lat, lon float64) uint8 {
	y := min(max(int((90-lat)*(gridRows/180)), 0), gridRows-1)
	x := int((lon+540)*(gridCols/360)) % gridCols
	return a.grid[y*gridCols+x]
}

// Countries returns every country that the map knows, by their codes, for example for a
// picker.
func Countries() []Info {
	lands := earth().lands
	out := make([]Info, len(lands))
	for i := range lands {
		out[i] = lands[i].Info
	}
	return out
}

// Find returns the country with a code of two or three letters, in upper or lower case.
func Find(code string) (Info, bool) {
	a := earth()
	if i := a.find(code); i >= 0 {
		return a.lands[i].Info, true
	}
	return Info{}, false
}
