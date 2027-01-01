// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"math/rand/v2"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/trace"
)

const (
	us = time.Microsecond
	ms = time.Millisecond
)

// recorder makes the spans of a trace that never ran.
type recorder struct {
	spans []trace.Span
	rng   *rand.Rand
	// at is the time in each of the calls that are running, and in has the keys of them.
	at []time.Duration
	in []string
}

func newRecorder() *recorder {
	return &recorder{rng: rand.New(rand.NewPCG(4, 2)), at: []time.Duration{0}, in: []string{""}} //nolint:gosec // it's always the same
}

// work lets the call that's running take about d itself.
func (r *recorder) work(d time.Duration) {
	r.at[len(r.at)-1] += time.Duration(float64(d) * (0.6 + 0.8*r.rng.Float64()))
}

// call runs fn as a call, and waits for it. What's in fn is what it does.
func (r *recorder) call(lane, name string, tone style.Tone, fn func()) {
	n := len(r.at) - 1
	r.at[n] = r.fork(lane, name, tone, r.at[n], fn)
}

// leaf is a call that makes none itself.
func (r *recorder) leaf(lane, name string, d time.Duration) {
	r.call(lane, name, style.Neutral, func() { r.work(d) })
}

// fork runs fn as a call that starts at a time, and returns when it ends.
func (r *recorder) fork(lane, name string, tone style.Tone, start time.Duration, fn func()) time.Duration {
	i, k := len(r.spans), fmt.Sprintf("%016x", r.rng.Uint64())
	r.spans = append(r.spans, trace.Span{Key: k, Parent: r.in[len(r.in)-1], Lane: lane, Name: name, Start: start, Tone: tone})
	r.at, r.in = append(r.at, start), append(r.in, k)
	fn()
	end := r.at[len(r.at)-1]
	r.at, r.in = r.at[:len(r.at)-1], r.in[:len(r.in)-1]
	r.spans[i].Duration = end - start
	return end
}

// together runs calls at the same time, and waits for all of them.
func (r *recorder) together(fns ...func()) {
	n := len(r.at) - 1
	start, last := r.at[n], r.at[n]
	for _, fn := range fns {
		r.at[n] = start
		fn()
		last = max(last, r.at[n])
	}
	r.at[n] = last
}

// checkout is a request that's too slow, because it looks up each item in the cart by itself.
func checkout() []trace.Span {
	r := newRecorder()
	r.call("gateway", "GET /api/checkout", style.Neutral, func() {
		r.work(2 * ms)
		r.call("auth", "verify session", style.Neutral, func() {
			r.work(900 * us)
			r.leaf("redis", "GET session", 300*us)
			r.leaf("auth", "check signature", 4*ms)
		})
		r.work(ms)
		r.call("checkout", "prepare order", style.Neutral, func() {
			r.work(6 * ms)
			r.leaf("postgres", "SELECT cart", 18*ms)
			r.leaf("postgres", "SELECT cart_items", 42*ms)
			r.work(4 * ms)
			r.call("pricing", "price items", style.Neutral, func() {
				r.work(3 * ms)
				for i := range 420 {
					r.call("pricing", "price item", style.Neutral, func() {
						r.work(120 * us)
						r.leaf("redis", "GET discount", 130*us)
						r.leaf("postgres", "SELECT price WHERE sku = ?", 1700*us)
						if i%9 == 0 {
							r.leaf("pricing", "convert currency", 400*us)
						}
					})
				}
				r.work(5 * ms)
			})
			r.together(
				func() {
					r.call("inventory", "reserve stock", style.Neutral, func() {
						r.work(5 * ms)
						for range 6 {
							r.call("inventory", "reserve batch", style.Neutral, func() {
								r.work(2 * ms)
								r.leaf("postgres", "UPDATE stock", 21*ms)
							})
						}
						r.leaf("postgres", "COMMIT", 14*ms)
					})
				},
				func() {
					r.call("shipping", "quote shipping", style.Neutral, func() {
						r.work(8 * ms)
						r.leaf("shipping", "POST rates.parcel.example", 96*ms)
						r.leaf("shipping", "choose rate", 3*ms)
					})
				},
				func() {
					r.call("checkout", "recommend", style.Neutral, func() {
						r.work(2 * ms)
						for range 24 {
							r.leaf("redis", "GET related", 900*us)
							r.work(400 * us)
						}
						r.leaf("checkout", "rank", 31*ms)
					})
				},
			)
			r.work(7 * ms)
			r.call("payments", "create payment", style.Neutral, func() {
				r.work(3 * ms)
				r.call("payments", "POST bank.example/v1/intents", style.Danger, func() { r.work(310 * ms) })
				r.work(50 * ms) // until the next try
				r.leaf("payments", "POST bank.example/v1/intents", 140*ms)
				r.leaf("postgres", "INSERT payment", 9*ms)
			})
			r.leaf("postgres", "INSERT order", 12*ms)
		})
		r.leaf("gateway", "render JSON", 11*ms)
	})
	return r.spans
}

// build is a run of the checks of a repository.
func build() []trace.Span {
	r := newRecorder()
	job := func(name string, steps func()) func() {
		return func() { r.call(name, name, style.Neutral, steps) }
	}
	step := func(name string, d time.Duration) { r.leaf("", name, d) }
	setup := func() {
		step("check out", 3*time.Second)
		step("restore cache", 11*time.Second)
	}
	r.call("build", "push to main", style.Neutral, func() {
		r.work(2 * time.Second)
		r.together(
			job("lint", func() { setup(); step("go vet", 14*time.Second); step("golangci-lint", 48*time.Second) }),
			job("test", func() {
				setup()
				step("go build", 27*time.Second)
				r.together(
					func() { step("unit tests", 64*time.Second) },
					func() { step("race detector", 118*time.Second) },
					func() {
						r.call("", "browser tests", style.Danger, func() {
							step("start server", 6*time.Second)
							step("chromium", 44*time.Second)
							r.call("", "webkit", style.Danger, func() { r.work(71 * time.Second) })
						})
					},
				)
				step("upload coverage", 4*time.Second)
			}),
			job("docs", func() { setup(); step("build site", 22*time.Second); step("check links", 9*time.Second) }),
		)
		job("image", func() {
			setup()
			r.together(
				func() { step("linux/amd64", 52*time.Second) },
				func() { step("linux/arm64", 97*time.Second) },
			)
			step("push", 13*time.Second)
		})()
		job("deploy", func() {
			step("migrate database", 8*time.Second)
			step("roll out", 41*time.Second)
			step("smoke test", 12*time.Second)
		})()
	})
	return r.spans
}
