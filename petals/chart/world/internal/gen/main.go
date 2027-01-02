// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command gen builds the map of package world from Natural Earth, which is in the public
// domain (https://www.naturalearthdata.com). It downloads the countries and the largest lakes
// from a pinned commit, checks them against their SHA-256, and draws them on a grid of a
// quarter of a degree. Run it with go generate from package world.
package main

import (
	"bytes"
	"cmp"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	source    = "https://raw.githubusercontent.com/nvkelso/natural-earth-vector/f1890d9f152c896d250a77557a5751a93d494776/geojson/"
	countries = "ne_50m_admin_0_countries.geojson"
	lakes     = "ne_110m_lakes.geojson"
)

var sums = map[string]string{
	countries: "3e458fc036ad0a66411f2c1e6cac49c5d7bfb81cb1123bc513b22511a2b7fdeb",
	lakes:     "eb02ecc86c82004fccbf979058bfabbbd6c2d07968c7844d38eb1c9152d2ffc9",
}

const (
	cols, rows = 1440, 720
	fine       = 5 // how many samples there are across and down a cell of the grid
)

// country is one of those on the map. Its place is where a label would be, and its size that
// of its largest part, both in degrees.
type country struct {
	code, code3, name        string
	lat, lon                 float64
	south, north, west, east float64
	area                     float64
	rings                    []ring
}

// ring is the outline of a part, as longitudes and latitudes. Holes are rings too.
type ring [][2]float64

// names replaces those that Natural Earth shortens in an unusual way.
var names = map[string]string{
	"US": "United States", "FK": "Falkland Islands", "FO": "Faroe Islands", "HM": "Heard and McDonald Islands",
	"SZ": "Eswatini", "CV": "Cape Verde", "TF": "French Southern Territories", "KN": "Saint Kitts and Nevis",
	"PM": "Saint Pierre and Miquelon", "MF": "Saint Martin", "BL": "Saint Barthélemy", "VI": "US Virgin Islands",
	"CD": "DR Congo", "GS": "South Georgia", "FM": "Micronesia", "WF": "Wallis and Futuna",
}

// apart has what has a code of its own, but is part of another country on the map, or too
// small to be on it.
var apart = []country{
	{code: "BQ", code3: "BES", name: "Caribbean Netherlands", lat: 12.18, lon: -68.26},
	{code: "CC", code3: "CCK", name: "Cocos Islands", lat: -12.17, lon: 96.83},
	{code: "CX", code3: "CXR", name: "Christmas Island", lat: -10.49, lon: 105.63},
	{code: "GF", code3: "GUF", name: "French Guiana", lat: 3.93, lon: -53.13},
	{code: "GI", code3: "GIB", name: "Gibraltar", lat: 36.14, lon: -5.35},
	{code: "GP", code3: "GLP", name: "Guadeloupe", lat: 16.27, lon: -61.55},
	{code: "MQ", code3: "MTQ", name: "Martinique", lat: 14.64, lon: -61.02},
	{code: "RE", code3: "REU", name: "Réunion", lat: -21.12, lon: 55.54},
	{code: "SJ", code3: "SJM", name: "Svalbard and Jan Mayen", lat: 78.9, lon: 17},
	{code: "TK", code3: "TKL", name: "Tokelau", lat: -9.2, lon: -171.85},
	{code: "YT", code3: "MYT", name: "Mayotte", lat: -12.83, lon: 45.17},
}

func main() {
	out := flag.String("out", "world.bin", "the file to write")
	flag.Parse()
	if err := run(context.Background(), *out); err != nil {
		slog.Error("generating the map", "error", err) //nolint:sloglint // a command's own logger.
		os.Exit(1)
	}
}

func run(ctx context.Context, out string) error {
	lands, err := read(ctx, countries)
	if err != nil {
		return err
	}
	waters, err := read(ctx, lakes)
	if err != nil {
		return err
	}
	all, others := gather(lands)
	grid := draw(all, others, waters)
	all = append(all, apart...)
	body := encode(all, grid)
	slog.Info("map", "countries", len(all), "bytes", len(body)) //nolint:sloglint // a command's own logger.
	return os.WriteFile(out, body, 0o644)                       //nolint:gosec // a source file.
}

type feature struct {
	Properties struct {
		Code     string  `json:"ISO_A2_EH"`
		Code3    string  `json:"ISO_A3_EH"`
		Name     string  `json:"NAME"`
		NameLong string  `json:"NAME_LONG"`
		LabelX   float64 `json:"LABEL_X"`
		LabelY   float64 `json:"LABEL_Y"`
	} `json:"properties"`
	Geometry struct {
		Type        string   `json:"type"`
		Coordinates outlines `json:"coordinates"`
	} `json:"geometry"`
}

// outlines has the rings of a polygon, or of several.
type outlines []any

// rings returns the outlines of f.
func (f *feature) rings() (out []ring) {
	var walk func(v any)
	walk = func(v any) {
		list, _ := v.([]any)
		if len(list) == 0 {
			return
		}
		if at, ok := list[0].([]any); ok && len(at) > 0 {
			if _, flat := at[0].(float64); flat {
				r := make(ring, 0, len(list))
				for _, p := range list {
					xy, _ := p.([]any)
					x, _ := xy[0].(float64)
					y, _ := xy[1].(float64)
					r = append(r, [2]float64{x, y})
				}
				out = append(out, r)
				return
			}
		}
		for _, v := range list {
			walk(v)
		}
	}
	walk([]any(f.Geometry.Coordinates))
	return out
}

func read(ctx context.Context, name string) ([]feature, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source+name, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", name, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != sums[name] {
		return nil, fmt.Errorf("%s: checksum %x isn't the expected one", name, sum)
	}
	var file struct {
		Features []feature `json:"features"`
	}
	if err = json.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return file.Features, nil
}

// gather returns the countries by their code, and the outlines of land without one.
func gather(fs []feature) (all []country, others []ring) {
	at := map[string]int{}
	for i := range fs {
		f := &fs[i]
		p, rings := &f.Properties, f.rings()
		if len(p.Code) != 2 {
			others = append(others, rings...)
			continue
		}
		j, ok := at[p.Code]
		if !ok {
			j, at[p.Code] = len(all), len(all)
			all = append(all, country{code: p.Code, code3: p.Code3, name: nameOf(f), lat: p.LabelY, lon: p.LabelX})
		}
		c := &all[j]
		c.rings = append(c.rings, rings...)
		for _, r := range rings {
			if a := r.area(); a > c.area {
				c.area = a
				c.south, c.north, c.west, c.east = r.bounds()
			}
		}
	}
	slices.SortFunc(all, func(a, b country) int { return cmp.Compare(a.code, b.code) })
	return all, others
}

func nameOf(f *feature) string {
	p := &f.Properties
	if name, ok := names[p.Code]; ok {
		return name
	}
	if strings.Contains(p.Name, ".") {
		return p.NameLong
	}
	return p.Name
}

func (r ring) area() float64 {
	sum := 0.0
	for i, a := range r {
		b := r[(i+1)%len(r)]
		sum += (a[0]*b[1] - b[0]*a[1]) * math.Cos(a[1]*math.Pi/180)
	}
	return math.Abs(sum / 2)
}

func (r ring) bounds() (south, north, west, east float64) {
	south, north, west, east = 90, -90, 180, -180
	for _, p := range r {
		west, east = min(west, p[0]), max(east, p[0])
		south, north = min(south, p[1]), max(north, p[1])
	}
	return south, north, west, east
}

// The cells of the grid without a country. The others are 2 more than its index.
const (
	sea   = 0
	other = 1
	first = 2
)

// draw returns the grid, with what most of each cell is, from the north and the west.
func draw(all []country, others []ring, waters []feature) []uint8 {
	many := make([]uint8, cols*rows*fine*fine)
	fill(many, others, other)
	for i := range all {
		fill(many, all[i].rings, uint8(first+i)) //nolint:gosec // there are fewer than 254.
	}
	for i := range waters {
		fill(many, waters[i].rings(), sea)
	}
	grid := make([]uint8, cols*rows)
	most := make([]int, len(all)) // the cell that has the most of each country, and how much
	best := make([]int, len(all))
	had := make([]bool, len(all))
	for i := range grid {
		var n [256]int
		x0, y0 := i%cols*fine, i/cols*fine
		for y := y0; y < y0+fine; y++ {
			for _, v := range many[y*cols*fine+x0:][:fine] {
				n[v]++
			}
		}
		id, land := sea, 0
		for v, dots := range n[:first+len(all)] {
			if v < other {
				continue
			}
			land += dots
			if dots > n[id] || id == sea && dots > 0 {
				id = v
			}
			if c := v - first; c >= 0 && dots > best[c] {
				best[c], most[c] = dots, i
			}
		}
		if land*2 >= fine*fine {
			grid[i] = uint8(id) //nolint:gosec // it's less than 256.
			if id >= first {
				had[id-first] = true
			}
		}
	}
	for i := range all { // every country is somewhere
		if !had[i] {
			if best[i] == 0 {
				most[i] = int((90-all[i].lat)*rows/180)*cols + int((all[i].lon+180)*cols/360)
			}
			grid[most[i]] = uint8(first + i) //nolint:gosec // as above.
		}
	}
	return grid
}

// fill draws what's inside an odd number of rings.
func fill(many []uint8, rings []ring, v uint8) {
	w, h := cols*fine, rows*fine
	cuts := make([][]float64, h)
	for _, r := range rings {
		for i, a := range r {
			b := r[(i+1)%len(r)]
			if a[1] < b[1] {
				a, b = b, a
			}
			y0, y1 := (90-a[1])*float64(h)/180-0.5, (90-b[1])*float64(h)/180-0.5
			for y := max(int(math.Ceil(y0)), 0); float64(y) < y1 && y < h; y++ {
				at := a[0] + (b[0]-a[0])*(float64(y)-y0)/(y1-y0)
				cuts[y] = append(cuts[y], (at+180)*float64(w)/360-0.5)
			}
		}
	}
	for y, xs := range cuts {
		slices.Sort(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			for x := max(int(math.Ceil(xs[i])), 0); float64(x) <= xs[i+1] && x < w; x++ {
				many[y*w+x] = v
			}
		}
	}
}

// encode returns the file: how many countries there are, each with its codes, its name and
// its places in hundredths of a degree, and then the runs of the same cell in the grid. All
// numbers are varints, and all of it is compressed.
func encode(all []country, grid []uint8) []byte {
	b := binary.AppendUvarint(nil, uint64(len(all)))
	for i := range all {
		c := &all[i]
		b = append(b, c.code...)
		b = append(b, c.code3...)
		b = binary.AppendUvarint(b, uint64(len(c.name)))
		b = append(b, c.name...)
		if c.area == 0 {
			c.south, c.north, c.west, c.east = c.lat, c.lat, c.lon, c.lon
		}
		for _, v := range []float64{c.lat, c.lon, c.south, c.north, c.west, c.east} {
			b = binary.AppendVarint(b, int64(math.Round(v*100)))
		}
	}
	for i := 0; i < len(grid); {
		n := 1
		for i+n < len(grid) && grid[i+n] == grid[i] {
			n++
		}
		b = append(b, grid[i])
		b = binary.AppendUvarint(b, uint64(n)) //nolint:gosec // it's at least 1.
		i += n
	}
	var out bytes.Buffer
	zw, _ := flate.NewWriter(&out, flate.BestCompression)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return out.Bytes()
}
