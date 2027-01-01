// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package styled

import (
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
)

// Shared has the styles of many petals that look the same, such as those of the messages of a
// conversation. They're made once for each layer that the petals are drawn on, and not for
// each petal, since the styles of one can take more memory than what it shows. Make one with
// [Styles.Share].
type Shared[S any] struct {
	of   Styles[S]
	made []made[S]
	n    int
}

type made[S any] struct {
	sc     style.Scope
	motion anim.MotionLevel
	s      *S
	n      int
}

// layers is how many layers the styles are kept for.
const layers = 8

// Share returns styles that look as s does now. They're the same ones until something is
// changed in s, which doesn't change those.
func (s *Styles[S]) Share() *Shared[S] {
	if s.shared == nil {
		s.shared = &Shared[S]{of: *s}
	}
	return s.shared
}

// On returns the styles for drawing on sc, which are only for reading, and a number that no
// others have.
func (s *Shared[S]) On(sc style.Scope) (st *S, n int) {
	motion := anim.Motion()
	for i := range s.made {
		if m := &s.made[i]; m.sc == sc && m.motion == motion {
			return m.s, m.n
		}
	}
	if len(s.made) == layers {
		s.made = append(s.made[:0], s.made[1:]...)
	}
	s.n++
	own := s.of.On(sc)
	s.made = append(s.made, made[S]{sc, motion, &own, s.n})
	return &own, s.n
}
