// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package elapsed

import "testing"

func TestExact(t *testing.T) {
	t.Parallel()
	tests := []struct {
		v, step float64
		want    string
	}{
		{0, 1, "0s"},
		{0.5, 0.5, "500ms"},
		{0.25, 0.25, "250ms"},
		{1.25, 0.25, "1.25s"},
		{1.2203, 1e-4, "1.2203s"},
		{1.2203, 1e-3, "1.22s"},
		{0.000015, 5e-6, "15µs"},
		{0.00001, 1e-9, "10µs"},
		{5e-9, 1e-9, "5ns"},
		{0.001, 1e-3, "1ms"},
		{0.0009999999999, 1e-3, "1ms"},
		{59.9999999999, 1, "1m"},
		{60, 30, "1m"},
		{72.5, 0.5, "1m12.5s"},
		{5400, 1800, "1h30m"},
		{3605, 5, "1h5s"},
		{90000, 3600, "1d1h"},
		{-1.5, 0.5, "-1.5s"},
	}
	for _, tt := range tests {
		if got := Exact(tt.v, tt.step); got != tt.want {
			t.Errorf("%v by %v is %q, want %q", tt.v, tt.step, got, tt.want)
		}
	}
}
