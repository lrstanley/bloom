// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"math"
	"math/rand/v2"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/treemap"
)

// random returns numbers that are the same each time.
func random(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // it's made up
}

func dir(name string, in ...treemap.Item) treemap.Item { return treemap.Item{Text: name, Children: in} }

func file(name string, size float64) treemap.Item { return treemap.Item{Text: name, Value: size} }

// files returns n files of about size bytes in all, a few of which are most of it. Their
// names are made with format, from a number.
func files(r *rand.Rand, n int, size float64, format string) []treemap.Item {
	out := make([]treemap.Item, n)
	total := 0.0
	for i := range out {
		v := math.Exp(r.NormFloat64() * 1.4)
		out[i] = file(fmt.Sprintf(format, i+1), v)
		total += v
	}
	for i := range out {
		out[i].Value *= size / total
	}
	return out
}

// disk returns what's in a home directory.
func disk() treemap.Item {
	r := random(4)
	const mb, gb = 1e6, 1e9
	return dir("~/",
		dir("videos/",
			dir("trips/", files(r, 24, 21*gb, "trip-%02d.mp4")...),
			dir("screencasts/", files(r, 60, 6*gb, "cast-%03d.mkv")...),
			file("wedding.mov", 9.4*gb),
		),
		dir("photos/",
			dir("2024/", files(r, 5200, 9*gb, "IMG_%04d.heic")...),
			dir("2025/", files(r, 7100, 12*gb, "IMG_%04d.heic")...),
			dir("2026/", files(r, 3900, 8*gb, "IMG_%04d.heic")...),
		),
		dir("code/",
			dir("bloom/", dir("docs/", files(r, 90, 300*mb, "page-%02d.webp")...), dir(".git/", files(r, 400, 900*mb, "pack-%03d")...)),
			dir("web/", dir("node_modules/", files(r, 21000, 2.6*gb, "module-%05d.js")...), dir("dist/", files(r, 40, 240*mb, "chunk-%02d.js")...)),
			dir("ray/", dir("target/", files(r, 2600, 7.5*gb, "libray-%04d.rlib")...), dir("scenes/", files(r, 12, 1.1*gb, "scene-%02d.exr")...)),
		),
		dir(".cache/",
			dir("go-build/", files(r, 6000, 5.2*gb, "%06x-d")...),
			dir("browser/", files(r, 3400, 1.9*gb, "f_%05x")...),
			dir("thumbnails/", files(r, 900, 200*mb, "%05x.png")...),
		),
		dir("music/", files(r, 640, 6.1*gb, "track-%03d.flac")...),
		dir("vms/", file("debian.qcow2", 8.8*gb), file("windows.qcow2", 17.2*gb), file("freebsd.qcow2", 3.1*gb)),
		dir("documents/", files(r, 340, 1.3*gb, "scan-%03d.pdf")...),
		file("backup.tar.zst", 4.9*gb),
		file("notes.md", 41_000),
	)
}

// company is a tile of the market. Its change is that of the day, as a share.
type company struct {
	name          string
	value, change float64
}

type sector struct {
	name      string
	companies []company
}

// market has made-up companies.
type market struct {
	r       *rand.Rand
	sectors []sector
}

func newMarket() *market {
	m := &market{r: random(9)}
	for _, s := range []struct {
		name  string
		worth float64
		names []string
	}{
		{"Software", 3100, []string{"NIMB", "ORCD", "PLUM", "FERN", "TIDE", "KELP", "MOSS"}},
		{"Chips", 2400, []string{"WAFR", "QUAD", "ETCH", "FLUX", "OHMS"}},
		{"Health", 1500, []string{"VITA", "HELX", "CURA", "DOSE", "PULS", "MEND"}},
		{"Energy", 1100, []string{"VOLT", "GUST", "SOLR", "HYDR", "PEAT"}},
		{"Finance", 1300, []string{"COIN", "VALT", "LEDG", "TRST", "BRKR"}},
		{"Retail", 800, []string{"CART", "SHLF", "BAGS", "SNAX", "TOTE"}},
	} {
		out := sector{name: s.name}
		for i, name := range s.names {
			share := math.Pow(0.62, float64(i)) * (0.8 + 0.4*m.r.Float64()) * 0.38
			out.companies = append(out.companies, company{name, s.worth * share, m.r.NormFloat64() * 0.018})
		}
		m.sectors = append(m.sectors, out)
	}
	return m
}

// trade moves the prices.
func (m *market) trade() {
	for i := range m.sectors {
		mood := m.r.NormFloat64() * 0.003
		for j := range m.sectors[i].companies {
			c := &m.sectors[i].companies[j]
			by := mood + m.r.NormFloat64()*0.006
			c.change += by - c.change*0.05
			c.value *= 1 + by
		}
	}
}

// most is the change with the strongest color.
const most = 0.04

// item returns the market with a ratio of a half for no change.
func (m *market) item() treemap.Item {
	out := treemap.Item{Text: "Market"}
	for _, s := range m.sectors {
		in := treemap.Item{Text: s.name}
		for _, c := range s.companies {
			ratio := min(max(0.5+c.change/most/2, 0), 1)
			in.Children = append(in.Children, treemap.Item{Text: c.name, Value: c.value, Ratio: ratio})
		}
		out.Children = append(out.Children, in)
	}
	return out
}

// percent writes the change that a ratio stands for.
func percent(ratio float64) string { return fmt.Sprintf("%+.1f%%", (ratio-0.5)*2*most*100) }

// volumes returns the disks of a cluster, with a tone by how full they are.
func volumes() treemap.Item {
	r := random(3)
	out := treemap.Item{Text: "Storage"}
	for _, n := range []struct {
		name  string
		disks []string
	}{
		{"db-1", []string{"postgres", "wal", "backups"}},
		{"db-2", []string{"postgres", "wal"}},
		{"media", []string{"originals", "thumbs", "uploads"}},
		{"logs", []string{"loki", "traces", "archive"}},
		{"build", []string{"cache", "artifacts", "registry"}},
	} {
		in := treemap.Item{Text: n.name}
		for i, d := range n.disks {
			used := 0.25 + 0.73*r.Float64()
			tone := style.Success
			switch {
			case used > 0.9:
				tone = style.Danger
			case used > 0.72:
				tone = style.Warning
			}
			size := []float64{2, 4, 8}[r.IntN(3)] * 1e12 / float64(i+1)
			in.Children = append(in.Children, treemap.Item{Text: d, Value: size, Ratio: used, Tone: tone})
		}
		out.Children = append(out.Children, in)
	}
	return out
}
