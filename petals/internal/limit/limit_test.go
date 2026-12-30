// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package limit

import "testing"

func TestOf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		limits Limits
		f      float64
		want   Level
	}{
		{Limits{}, 1, Calm},
		{Limits{0.7, 0.9}, 0.69, Calm},
		{Limits{0.7, 0.9}, 0.7, Warned},
		{Limits{0.7, 0.9}, 0.9, Endangered},
		{Limits{Warn: 0.7}, 0, Calm},
		{Limits{Warn: 0.7}, 1, Warned},
		{Limits{Danger: 0.9}, 0.89, Calm},
		{Limits{Danger: 0.9}, 0.95, Endangered},
		{Limits{0.3, 0.1}, 0.31, Calm}, // less is worse
		{Limits{0.3, 0.1}, 0.3, Warned},
		{Limits{0.3, 0.1}, 0.1, Endangered},
		{Limits{0.3, 0.1}, 0, Endangered},
	} {
		if got := tc.limits.Of(tc.f); got != tc.want {
			t.Errorf("%v at %v = %d, want %d", tc.limits, tc.f, got, tc.want)
		}
	}
}
