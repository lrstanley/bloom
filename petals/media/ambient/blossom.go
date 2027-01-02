// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"math"
	"math/rand/v2"

	"bloomfx.dev/petals/internal/blend"
)

// The hues of [Blossom]: that of the wood, and those of the petals, from the darkest to the
// palest.
const (
	wood       = 0
	petalsFrom = 0.5
)

// grown is how many seconds the tree takes to be in full bloom.
const grown = 13

// tree is the tree of [Blossom]. Its sizes are parts of the height of the scene, from the foot
// of the trunk, with y going up. Times are in seconds.
type tree struct {
	seed  uint32
	limbs []limb
	buds  []bud
}

// limb is a straight piece of wood, which grows from one end to the other.
type limb struct {
	x, y, dx, dy  float64
	width         float64
	starts, takes float64
}

// bud is where there are blossoms, once they open.
type bud struct{ x, y, size, opens float64 }

// newTree grows a tree. It's the same one for the same seed.
func newTree(seed uint32) *tree {
	t := &tree{seed: seed}
	rng := rand.New(rand.NewPCG(uint64(seed), 7)) //nolint:gosec // a tree, not a secret.
	t.grow(rng, 0, 0, math.Pi/2+0.1, 0.21, 0.05, 0, 0)
	return t
}

// grow adds a branch that starts at x, y and at time at, and those that grow out of it. depth
// is how many it grows out of itself.
func (t *tree) grow(rng *rand.Rand, x, y, angle, length, width, at float64, depth int) {
	const pieces, deepest = 5, 6
	takes := 1.5 * math.Pow(0.9, float64(depth)) / pieces
	for i := range pieces {
		angle += (rng.Float64() - 0.5) * 0.42
		// Gravity pulls at thin ones, and light at all of them.
		angle += 0.05 * math.Cos(angle) * float64(3-depth)
		l := length / pieces
		b := limb{x: x, y: y, dx: l * math.Cos(angle), dy: l * math.Sin(angle), width: width, starts: at, takes: takes}
		t.limbs = append(t.limbs, b)
		x, y, at, width = x+b.dx, y+b.dy, at+takes, width*0.94
		if depth >= 3 {
			t.buds = append(t.buds, bud{
				x: x + (rng.Float64()-0.5)*0.07, y: y + (rng.Float64()-0.5)*0.07,
				size: 0.006 + 0.017*rng.Float64(), opens: at + 1.2 + 2.5*rng.Float64(),
			})
		}
		if depth > 0 && depth < deepest-1 && i == 2 && rng.Float64() < 0.5 {
			side := 0.7 + 0.3*rng.Float64()
			if rng.IntN(2) == 0 {
				side = -side
			}
			t.grow(rng, x, y, angle+side, length*0.6, width*0.55, at, depth+2)
		}
	}
	if depth >= deepest {
		return
	}
	spread := 0.34 + 0.3*rng.Float64()
	t.grow(rng, x, y, angle+spread, length*(0.68+0.16*rng.Float64()), width*0.7, at, depth+1)
	t.grow(rng, x, y, angle-spread*1.1, length*(0.68+0.16*rng.Float64()), width*0.7, at, depth+1)
}

// drawBlossom draws a tree that grows until it's in full bloom, and the wind that takes its
// petals across the screen.
func drawBlossom(f *field, t float64, seed uint32) {
	if f.tree == nil || f.tree.seed != seed {
		f.tree = newTree(seed)
	}
	w, h := float64(f.w), float64(f.h)
	// It's to one side where there's room, as the middle is for what's in front.
	footX, footY := max(w*0.2, min(w/2, h*0.4)), h*0.95
	ground := func(x float64) float64 { return footY + 0.03*h*(noise(x/h*2.5, 0, 0, seed)-0.3) }

	for x := range f.w {
		top := ground(float64(x))
		for y := max(int(top), 0); y < f.h; y++ {
			f.cover(x, y, 0.3-0.2*(float64(y)-top)/(h-top+1), wood)
		}
	}
	for _, b := range f.tree.limbs {
		p := clamp((t - b.starts) / b.takes)
		if p == 0 {
			continue
		}
		// A limb is as thick as it is old.
		thick := b.width * h * (0.45 + 0.55*clamp((t-b.starts)/(grown-3)))
		steps := int(math.Hypot(b.dx, b.dy)*h*p*1.5) + 1
		for i := range steps + 1 {
			k := p * float64(i) / float64(steps)
			f.disc(footX+(b.x+b.dx*k)*h, footY-(b.y+b.dy*k)*h, thick/2, 0.8, wood)
		}
	}
	for i, b := range f.tree.buds {
		open := blend.Smoothstep((t - b.opens) / 2.2)
		if open == 0 {
			continue
		}
		breeze := 0.5 * math.Sin(t*0.9+b.x*9)
		// Those on top are paler, and a gust makes them shimmer.
		high := clamp((b.y - 0.35) / 0.45)
		shine := 0.5 + 0.5*math.Sin(t*0.7-b.x*8+hash(i, 0, seed)*2)
		f.disc(footX+b.x*h+breeze, footY-b.y*h, b.size*h*open, 0.45+0.35*high+0.2*hash(i, 1, seed),
			petalsFrom+(1-petalsFrom)*clamp(0.55*hash(i, 2, seed)+0.3*high+0.25*shine))
	}
	f.petals(t, footX, footY, ground, seed)
}

// petals draws those that the wind takes, and those that are on the ground already.
func (f *field) petals(t, footX, footY float64, ground func(x float64) float64, seed uint32) {
	w, h, buds := float64(f.w), float64(f.h), f.tree.buds
	for i := range f.w*f.h/130 + 8 {
		fall := 7 + 7*hash(i, 1, seed)
		in, turn := cycle(t/fall + hash(i, 2, seed))
		b := buds[int(hash(i, turn, seed+3)*float64(len(buds)))]
		if since := t - in*fall; since < b.opens+1.5 {
			continue // it wasn't open yet
		}
		drift := 0.25 + 0.75*hash(i, turn, seed+4)
		x := footX + b.x*h + (w-footX)*drift*1.15*in*(0.6+0.4*in) + 0.03*h*math.Sin(t*1.7+float64(i))
		from, to := footY-b.y*h, ground(x)
		y := from + (to-from)*in*(0.55+0.45*in) + 0.025*h*math.Sin(t*2.3+float64(2*i))
		if y >= to {
			continue
		}
		// It turns as it falls, and is thin from the side.
		flat := 0.55 + 0.45*math.Sin(t*(2+2*hash(i, 5, seed))+float64(i))
		f.dot(x, y, (0.5+0.9*flat)*min((1-in)*6, 1), petalsFrom+(1-petalsFrom)*flat)
	}
	for i := range f.w / 2 {
		x := footX + (w-footX)*math.Pow(hash(i, 7, seed), 1.5)*1.1 - 0.25*h*hash(i, 8, seed)
		landed := clamp((t - grown + 2 - 25*hash(i, 9, seed)) / 2)
		f.cover(int(x), int(ground(x))+int(2*hash(i, 10, seed)), 0.7*landed, petalsFrom+(1-petalsFrom)*hash(i, 11, seed))
	}
}

// disc draws a filled circle with a soft edge. One that's smaller than a pixel is fainter.
func (f *field) disc(x, y, r, amount, hue float64) {
	if r < 0.5 {
		amount, r = amount*max(r*2, 0.35), 0.5
	}
	for py := floor(y - r); py <= floor(y+r); py++ {
		for px := floor(x - r); px <= floor(x+r); px++ {
			d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
			f.cover(px, py, amount*clamp(r+0.5-d), hue)
		}
	}
}
