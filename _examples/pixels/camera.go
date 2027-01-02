// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"

	"bloomfx.dev/bloom/on"
)

// idleTurn is how fast the camera goes around the scene by itself, in radians a
// second.
const idleTurn = 0.5

// camera goes around the scene, and looks at its middle.
type camera struct {
	yaw, pitch, zoom float64
	turn, tilt       float64 // how fast yaw and pitch change, a second
}

// step turns the camera for dt seconds. A throw wears off, down to idleTurn.
func (c *camera) step(dt float64) {
	c.look(c.turn*dt, c.tilt*dt)
	left := math.Exp(-1.5 * dt)
	c.turn = idleTurn + (c.turn-idleTurn)*left
	c.tilt *= left
}

// look turns the camera, which stops short of the poles.
func (c *camera) look(yaw, pitch float64) {
	c.yaw += yaw
	c.pitch = min(max(c.pitch+pitch, -1.5), 1.5)
}

// zoomBy zooms out by n notches of the wheel, or in if n is negative.
func (c *camera) zoomBy(n int) { c.zoom = min(max(c.zoom*math.Pow(0.93, float64(n)), 0.4), 3) }

// hand is the pointer as it drags the scene around.
type hand struct {
	holds bool
	x, y  int // where it was at the last event
}

// drag turns c along with the pointer. Once the button is up, c goes on as fast
// as it was last turned.
func (h *hand) drag(e on.Event, c *camera) {
	if h.holds && !e.Done && !e.Canceled {
		yaw, pitch := float64(e.X-h.x)*0.04, float64(e.Y-h.y)*0.08
		c.look(yaw, pitch)
		c.turn, c.tilt = yaw*25, pitch*25
	}
	h.holds, h.x, h.y = !e.Done && !e.Canceled, e.X, e.Y
}

// view is what a camera sees, with its angles worked out. The light goes along
// with the camera.
type view struct {
	sinYaw, cosYaw, sinPitch, cosPitch float64

	focal float64
	light vec // the direction it comes from
}

func (c *camera) view() view {
	v := view{focal: 2.1 * c.zoom}
	v.sinYaw, v.cosYaw = math.Sincos(-c.yaw)
	v.sinPitch, v.cosPitch = math.Sincos(c.pitch)
	v.light = v.rotate(vec{-0.55, 0.55, 0.62}.unit())
	return v
}

// rotate turns p from how the camera sees it to how it is in the scene.
func (v view) rotate(p vec) vec {
	p.y, p.z = p.y*v.cosPitch+p.z*v.sinPitch, p.z*v.cosPitch-p.y*v.sinPitch
	p.x, p.z = p.x*v.cosYaw+p.z*v.sinYaw, p.z*v.cosYaw-p.x*v.sinYaw
	return p
}

// ray is a line of sight. dir has a length of one.
type ray struct{ from, dir vec }

// at returns the point of r at distance d.
func (r ray) at(d float64) vec { return r.from.add(r.dir.mul(d)) }

// ray returns the line of sight through x, y, which are 0 in the middle, and 1 at
// the nearest edge.
func (v view) ray(x, y float64) ray {
	return ray{v.rotate(vec{0, 0, 3.4}), v.rotate(vec{x, y, -v.focal}.unit())}
}
