// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	tea "charm.land/bubbletea/v2"
)

const (
	// atOnce is how many items are matched right in Update. More than that are
	// matched in the background, so that typing never waits for it.
	atOnce = 10_000
	// chunkLen is how many items a goroutine matches at a time.
	chunkLen = 4096
)

// hit is an item that the query matched. Hits in increasing order are the
// results, best first: the bits are, from the top, how far the score is below the
// highest there can be, the length of the text, and the item's index. Sorting
// them so needs no look at the items.
type hit uint64

const (
	hitIndexBits = 32
	hitLenBits   = 12
	hitScoreBits = 64 - hitIndexBits - hitLenBits

	hitLenMax   = 1<<hitLenBits - 1
	hitScoreMax = 1<<(hitScoreBits-1) - 1
	hitScoreMin = -1 << (hitScoreBits - 1)
)

// newHit returns the hit of item i. Scores and lengths that don't fit count as
// the nearest that do.
func newHit(i, score, length int) hit {
	below := uint64(hitScoreMax - min(max(score, hitScoreMin), hitScoreMax))                                //nolint:gosec // it's never negative
	return hit(below<<(hitLenBits+hitIndexBits) | uint64(min(length, hitLenMax))<<hitIndexBits | uint64(i)) //nolint:gosec // nor are these
}

// index returns the index of the item.
func (h hit) index() int { return int(h & math.MaxUint32) } //nolint:gosec // it's 32 bits

// ranking matches the items from index from on, and puts those that match in
// order. It only reads what it has, so that it can run outside Update.
type ranking struct {
	items   []Item
	from    int
	query   string
	matcher collection.Matcher
	keep    bool // leave the results in the order of the items
}

// run returns the results, in order, using up to workers goroutines. They aren't
// complete if ctx ends first.
func (r *ranking) run(ctx context.Context, workers int) []hit {
	n := len(r.items) - r.from
	if n <= 0 {
		return nil
	}
	parts := make([][]hit, (n+chunkLen-1)/chunkLen)
	var next atomic.Int64
	work := func() {
		match := r.matcher(r.query) // each has its own, in case it has state
		var pos []int
		for ctx.Err() == nil {
			c := int(next.Add(1)) - 1
			if c >= len(parts) {
				return
			}
			parts[c], pos = r.chunk(match, r.from+c*chunkLen, pos)
		}
	}
	if workers = min(workers, len(parts)); workers <= 1 {
		work()
	} else {
		var wg sync.WaitGroup
		for range workers {
			wg.Go(work)
		}
		wg.Wait()
	}
	return mergeAll(ctx, parts)
}

// chunk returns the results among the items of the chunk that starts at from. pos
// is scratch space, which it returns to use again.
func (r *ranking) chunk(match collection.MatchFunc, from int, pos []int) (hits []hit, _ []int) {
	for i := from; i < min(from+chunkLen, len(r.items)); i++ {
		text := r.items[i].Text
		score, p, ok := match(text, pos[:0])
		pos = p
		switch {
		case !ok:
		case r.keep:
			hits = append(hits, newHit(i, 0, 0))
		default:
			hits = append(hits, newHit(i, score, len(text)))
		}
	}
	if !r.keep {
		slices.Sort(hits)
	}
	return hits, pos
}

// mergeAll merges parts, each of which is in order, two by two.
func mergeAll(ctx context.Context, parts [][]hit) []hit {
	for len(parts) > 1 && ctx.Err() == nil {
		half := make([][]hit, (len(parts)+1)/2)
		var wg sync.WaitGroup
		for i := range half {
			if 2*i+1 == len(parts) {
				half[i] = parts[2*i]
				continue
			}
			a, b := parts[2*i], parts[2*i+1]
			if len(a)+len(b) < chunkLen { // not worth a goroutine
				half[i] = merge(a, b)
				continue
			}
			wg.Go(func() { half[i] = merge(a, b) })
		}
		wg.Wait()
		parts = half
	}
	return parts[0]
}

// merge returns what's in a and b, which are in order, in order. It changes
// neither, but can return one of them if the other is empty.
func merge(a, b []hit) []hit {
	switch {
	case len(a) == 0:
		return b
	case len(b) == 0:
		return a
	}
	out := make([]hit, 0, len(a)+len(b))
	for len(a) > 0 && len(b) > 0 {
		if a[0] <= b[0] {
			out, a = append(out, a[0]), a[1:]
		} else {
			out, b = append(out, b[0]), b[1:]
		}
	}
	return append(append(out, a...), b...)
}

// rankedMsg has the results of matching in the background.
type rankedMsg struct {
	id   bloom.ID
	seq  int
	of   *ranking
	hits []hit
}

// rematch matches all items to the query again. The results on screen stay until
// there are new ones.
func (m *Model) rematch() tea.Cmd {
	m.cancelMatch()
	m.stale = false
	if m.term() == "" {
		m.asked, m.match = "", nil
		return m.show(m.all())
	}
	return m.matchFrom(0, nil)
}

// matchNew matches the items that came since the last time.
func (m *Model) matchNew() tea.Cmd {
	switch {
	case m.stopMatch != nil:
		return nil // once that's done
	case m.stale || m.asked != m.term():
		return m.rematch() // it's matched another way now
	case m.match == nil:
		return m.show(m.all())
	}
	return m.matchFrom(len(m.shown.items), m.shown.hits)
}

// matchFrom matches the items from index from on, and adds them to hits.
func (m *Model) matchFrom(from int, hits []hit) tea.Cmd {
	r := &ranking{items: m.items, from: from, query: m.term(), matcher: m.matcher, keep: m.keepOrder}
	if len(r.items)-from <= atOnce {
		return m.took(r, merge(hits, r.run(context.Background(), 1)))
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.stopMatch = cancel
	id, seq := m.id, m.matchSeq
	return func() tea.Msg {
		defer cancel()
		found := merge(hits, r.run(ctx, runtime.GOMAXPROCS(0)))
		if ctx.Err() != nil {
			return nil
		}
		return rankedMsg{id, seq, r, found}
	}
}

// cancelMatch stops matching in the background. What it still sends is dropped.
func (m *Model) cancelMatch() {
	m.matchSeq++
	if m.stopMatch != nil {
		m.stopMatch()
	}
	m.stopMatch, m.picking = nil, false
}

// took takes the results of r.
func (m *Model) took(r *ranking, hits []hit) tea.Cmd {
	m.asked, m.match = r.query, r.matcher(r.query)
	return m.show(&results{items: r.items, hits: hits})
}

// matched handles what was matched in the background.
func (m *Model) matched(msg rankedMsg) tea.Cmd {
	picking := m.picking
	m.stopMatch, m.picking = nil, false
	cmds := []tea.Cmd{m.took(msg.of, msg.hits)}
	if picking { // enter was pressed for these
		cmds = append(cmds, m.Pick())
	}
	if len(msg.of.items) < len(m.items) {
		cmds = append(cmds, m.matchNew())
	}
	return tea.Batch(cmds...)
}

// results is the source of the rows.
type results struct {
	items   []Item
	hits    []hit
	all     bool // every item is a result, in order, and hits is empty
	reverse bool
}

// Flat tells the collection that no item has others in it, or is inert, so that it
// doesn't go through them all to find out.
func (r *results) Flat() bool { return true }

// Len implements [collection.Source].
func (r *results) Len() int {
	if r.all {
		return len(r.items)
	}
	return len(r.hits)
}

// index returns the index in items of the item in row j.
func (r *results) index(j int) int {
	if r.reverse {
		j = r.Len() - 1 - j
	}
	if r.all {
		return j
	}
	return r.hits[j].index()
}

// Item implements [collection.Source].
func (r *results) Item(j int) collection.Item {
	it := &r.items[r.index(j)]
	return collection.Item{Key: it.key(), Text: it.Text}
}
