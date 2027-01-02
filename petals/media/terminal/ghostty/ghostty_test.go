// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ghostty

import (
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/media/terminal/terminaltest"
	"getsteep.dev/steep/reel/vt"
)

func TestEngine(t *testing.T) { t.Parallel(); terminaltest.Engine(t, New) }

// The rows are dropped a page at a time, and a page has more of them the narrower it is.
func TestHistory(t *testing.T) {
	t.Parallel()
	for _, cols := range []int{20, 80, 200} {
		for _, rows := range []int{0, 1, 500, 10_000} {
			t.Run(strconv.Itoa(cols)+"/"+strconv.Itoa(rows), func(t *testing.T) {
				t.Parallel()
				e, err := New(terminal.Config{Cols: cols, Rows: 5, History: rows})
				if err != nil {
					t.Fatal(err)
				}
				defer e.(*emulator).Close()
				write := func(n int) {
					if _, err = e.Write([]byte(strings.Repeat("\r\nrow", n))); err != nil {
						t.Fatal(err)
					}
				}
				write(rows + 5)
				for range 600 { // more than two pages
					write(10)
					if got := e.State().History; got < rows || rows == 0 && got > 0 {
						t.Fatalf("the history has %d rows, want %d at least", got, rows)
					}
				}
			})
		}
	}
}

// The encoder panics for a name that it doesn't know.
func TestNamed(t *testing.T) {
	t.Parallel()
	term, err := runtime().Open(t.Context(), 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for code, name := range named {
		if _, err = term.EncodeKey(vt.Key{Code: name}); err != nil {
			t.Errorf("%#x: %v", code, err)
		}
	}
}
