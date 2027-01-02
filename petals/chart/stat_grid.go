// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"slices"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// leastTile is the least width of a tile in a [StatGrid] by default. A trend needs about
// as much.
const leastTile = 18

// StatGrid lays out stats in as many columns as fit, for the top of a dashboard. Make one
// with [NewStatGrid].
//
//	╭─ Uptime ─────────────── 30 days ─╮╭─ Requests ────╮╭─ Errors ──────╮
//	│ ┌─┐ ┌─┐   ┌─┐ ┌─┐                ││ 1.24M ▲ 8%    ││ 0.31% ▼ 12%   │
//	│ └─┤ └─┤   └─┤ ├─┤                ││ █▇▇▇▇▇▇▇▇▇ 7d ││ █▇▇█▇▄▄▄▂▂ 7d │
//	│ ╶─┘ ╶─┘ . ╶─┘ └─┘ %              │╰───────────────╯╰───────────────╯
//	│                                  │╭─ Latency ─────╮╭─ Signups ─────╮
//	│ ▲ 0.02 pts vs last 30d           ││ 142ms ▲ 18%   ││ 318 ▲ 3.9%    │
//	│ ▅▅▅▃▃▃▃▃▂▂▂▄▄▅▅▅▆▆▇▇▇████▅▅▆▆▆▆▆ ││ ▂▄▄▆▆▆███▆ 7d ││ ██▆▆▇▇████ 7d │
//	╰──────────────────────────────────╯╰───────────────╯╰───────────────╯
//
// The columns are equally wide. A [StatLarge] takes two of them, with two rows of others
// beside it. If four tiles don't fit on a row, they're on two rows of two, and not three
// and one.
//
// It's as high as its tiles. With less height than that, large tiles are drawn as compact
// ones, and then all of them on one row each.
type StatGrid struct {
	tiles       []*Stat
	gapX, gapY  int
	least, most int
}

// NewStatGrid returns a grid of tiles, in order.
func NewStatGrid(tiles ...*Stat) *StatGrid { return new(StatGrid).Set(tiles...) }

// Set replaces the tiles.
func (g *StatGrid) Set(tiles ...*Stat) *StatGrid { g.tiles = slices.Clone(tiles); return g }

// Gap sets how many cells are between columns, and how many rows between rows. The default
// is none, since most tiles have a frame. Tiles on one row each have at least two cells
// between them.
func (g *StatGrid) Gap(x, y int) *StatGrid { g.gapX, g.gapY = max(x, 0), max(y, 0); return g }

// MinWidth sets how wide a column is at least. Set it for live values, whose widths
// change. By default, it's as wide as the values and labels need, and at least 18 cells.
func (g *StatGrid) MinWidth(cells int) *StatGrid { g.least = max(cells, 0); return g }

// Columns sets how many columns there are at most. Zero, the default, is for no limit.
func (g *StatGrid) Columns(most int) *StatGrid { g.most = max(most, 0); return g }

// Update passes msg to every tile, and reports whether one of them used it.
func (g *StatGrid) Update(msg tea.Msg) (tea.Cmd, bool) {
	var cmds []tea.Cmd
	used := false
	for _, t := range g.tiles {
		cmd, ok := t.Update(msg)
		cmds, used = append(cmds, cmd), used || ok
	}
	return tea.Batch(cmds...), used
}

// smaller returns look, or most if that's smaller.
func (l StatLook) smaller(most StatLook) StatLook {
	if l == StatInline || most == StatLarge {
		return l
	}
	return most
}

// Layout implements [bloom.Child].
func (g *StatGrid) Layout(ctx bloom.Context) bloom.Child {
	if len(g.tiles) == 0 {
		return nil
	}
	var rows []bloom.Child
	var size bloom.Size
	for _, look := range [...]StatLook{StatLarge, StatCompact, StatInline} {
		if rows, size = g.arrange(ctx, look); size.H <= ctx.Height() {
			break
		}
	}
	return statRows{bloom.Column(rows...).Gap(g.gapY), size}
}

// statRows are the rows of a [StatGrid], whose size is known without laying out the tiles.
type statRows struct {
	rows bloom.Child
	size bloom.Size
}

// Layout implements [bloom.Child].
func (r statRows) Layout(bloom.Context) bloom.Child { return r.rows }

// Measure implements [bloom.Measurer].
func (r statRows) Measure(bloom.Size) bloom.Size { return r.size }

// gap returns the cells between columns of tiles no larger than look.
func (g *StatGrid) gap(look StatLook) int {
	if slices.ContainsFunc(g.tiles, func(t *Stat) bool { return t.look.smaller(look) == StatInline }) {
		return max(g.gapX, 2) // no frame sets them apart
	}
	return g.gapX
}

// columns returns how many columns there are, and how wide all of them are. The rows are as few
// as can be, and then as full.
func (g *StatGrid) columns(ctx bloom.Context, look StatLook) (cols, w int) {
	gapX := g.gap(look)
	least, units, rows := leastTile, 0, 1
	if look == StatInline {
		least = 1
	}
	for _, t := range g.tiles {
		own := t.look.smaller(look)
		need := 0
		if g.least == 0 {
			need = t.least(t.styles.Ref(ctx), own, ctx.WidthMethod())
		}
		if own == StatLarge {
			need = (need - gapX + 1) / 2
			units, rows = units+3, 2
		}
		units++
		least = max(least, need)
	}
	if g.least > 0 {
		least = g.least
	}
	if w = ctx.Width(); w >= unlimited {
		n := (units + rows - 1) / rows
		if g.most > 0 {
			n = min(n, max(g.most, rows)) // a large tile is two columns wide
		}
		w = n*(least+gapX) - gapX
	}
	most := max((w+gapX)/(least+gapX), 1)
	if g.most > 0 {
		most = min(most, g.most)
	}
	rows = max(rows, (units+most-1)/most)
	return (units + rows - 1) / rows, w
}

// arrange returns the rows of the grid with no tile larger than look, and the size of all
// of them.
func (g *StatGrid) arrange(ctx bloom.Context, look StatLook) (rows []bloom.Child, size bloom.Size) {
	gapX := g.gap(look)
	cols, w := g.columns(ctx, look)
	h := 0
	// span returns how wide n columns are from the one at. The first ones have the cells
	// that are left over, as in a [bloom.Grid].
	span := func(at, n int) int {
		room := max(w-(cols-1)*gapX, 0)
		extra := min(max(room%cols-at, 0), n)
		return n*(room/cols) + extra + (n-1)*gapX
	}
	isLarge := func(t *Stat) bool { return t.look.smaller(look) == StatLarge }
	height := func(t *Stat, w int) int {
		return t.plan(t.styles.Ref(ctx), t.look.smaller(look), w, unlimited, ctx.WidthMethod()).height
	}
	// small returns tiles in n columns, w cells wide.
	small := func(tiles []*Stat, n, w int) (bloom.Child, int) {
		// Unlike a [bloom.Grid], this has the sizes already, so no tile is laid out only to measure it.
		lines, total := make([]bloom.Child, 0, (len(tiles)+n-1)/n), 0
		room := max(w-(n-1)*gapX, 0)
		for line := range slices.Chunk(tiles, n) {
			slots, most := make([]bloom.Child, len(line)), 0
			for i, t := range line {
				wide := room / n
				if i < room%n {
					wide++
				}
				slots[i] = bloom.Fixed(wide, statTile{t, t.look.smaller(look)})
				most = max(most, height(t, wide))
			}
			if total += most; len(lines) > 0 {
				total += g.gapY
			}
			lines = append(lines, bloom.Fill(bloom.Row(slots...).Gap(gapX)).Min(most))
		}
		return bloom.Column(lines...).Gap(g.gapY), total
	}
	add := func(c bloom.Child, high int) {
		if h += high; len(rows) > 0 {
			h += g.gapY
		}
		rows = append(rows, bloom.Fixed(high, c))
	}

	for left := g.tiles; len(left) > 0; {
		larges := 0
		for larges < len(left) && isLarge(left[larges]) && (larges+1)*2 <= max(cols, 2) {
			larges++
		}
		if larges == 0 {
			n := slices.IndexFunc(left, isLarge)
			if n < 0 {
				n = len(left)
			}
			add(small(left[:n], cols, w))
			left = left[n:]
			continue
		}
		// What's beside them has two rows in the columns that are left, or if there's
		// nothing, they have all of the room.
		beside := left[larges:]
		n := max(cols-2*larges, 0)
		if end := slices.IndexFunc(beside, isLarge); end >= 0 {
			beside = beside[:end]
		}
		beside = beside[:min(len(beside), 2*n)]
		parts, high := make([]bloom.Child, 0, larges+1), 0
		for i, t := range left[:larges] {
			wide := min(span(2*i, 2), w)
			slot := bloom.Fixed(wide, statTile{t, StatLarge})
			if len(beside) == 0 {
				slot = bloom.Fill(statTile{t, StatLarge})
				wide = (w - (larges-1)*gapX) / larges
			}
			parts, high = append(parts, slot), max(high, height(t, wide))
		}
		if len(beside) > 0 {
			c, most := small(beside, min(n, (len(beside)+1)/2), span(2*larges, n))
			parts, high = append(parts, bloom.Fill(c)), max(high, most)
		}
		add(bloom.Row(parts...).Gap(gapX), high)
		left = left[larges+len(beside):]
	}
	return rows, bloom.Size{W: w, H: h}
}
