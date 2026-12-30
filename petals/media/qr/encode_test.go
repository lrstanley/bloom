// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr

import (
	"bufio"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"strings"
	"testing"
)

// filler returns a text for mode m that takes about 3/4 of a version, so that a code
// of it has both data and padding.
func filler(m mode, version int, level Level) string {
	from := map[mode]string{numeric: "3141592653589793", alphanumeric: "BLOOM/PETALS:42 $%", bytewise: "bloom petals, é ✿ "}[m]
	n := 0
	for headerBits+m.countBits(version)+m.dataBits(n+1) <= dataBytes(version, level)*8 {
		n++
	}
	return strings.Repeat(from, n/len(from)+1)[:n*3/4]
}

// drawn returns the code of a text in one version, with one mask.
func drawn(m mode, text string, version int, level Level, mask int) *Matrix {
	d := newDrawing(version, level, interleave(m.encode(text, version, level), version, level))
	d.format(mask)
	d.mask(mask)
	return d.Matrix
}

func sum(m *Matrix) uint32 {
	b := make([]byte, len(m.dark))
	for i, dark := range m.dark {
		b[i] = '0'
		if dark {
			b[i] = '1'
		}
	}
	return crc32.ChecksumIEEE(b)
}

// TestEncodeAsQrencode compares every version and level, in every mode, to the codes
// that qrencode makes. testdata/qrencode.tsv has the mode, version, level, mask and
// checksum of each, for the text that filler returns. The mask is given because the
// standard leaves some of how to choose one open, and any of them can be scanned.
func TestEncodeAsQrencode(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/qrencode.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	for sc := bufio.NewScanner(f); sc.Scan(); n++ {
		var m mode
		var version, mask int
		var level Level
		var want uint32
		if _, err = fmt.Sscanf(sc.Text(), "%d\t%d\t%d\t%d\t%x", &m, &version, &level, &mask, &want); err != nil {
			t.Fatal(err)
		}
		if got := sum(drawn(m, filler(m, version, level), version, level, mask)); got != want {
			t.Errorf("mode %d, version %d-%s: the code differs from qrencode's", m, version, level)
		}
	}
	if n != 3*maxVersion*len(Levels()) {
		t.Errorf("compared %d codes", n)
	}
}

func TestEncodePicksTheSmallest(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text    string
		level   Level
		version int
	}{
		{"", L, 1},
		{strings.Repeat("7", 41), L, 1},
		{strings.Repeat("7", 42), L, 2},
		{strings.Repeat("A", 25), L, 1},
		{strings.Repeat("A", 26), L, 2},
		{strings.Repeat("a", 17), L, 1},
		{strings.Repeat("a", 18), L, 2},
		{strings.Repeat("a", 7), H, 1},
		{strings.Repeat("a", 8), H, 2},
		{strings.Repeat("é", 9), L, 2},
		{strings.Repeat("7", 7089), L, 40},
		{strings.Repeat("A", 4296), L, 40},
		{strings.Repeat("a", 2953), L, 40},
		{strings.Repeat("a", 1273), H, 40},
	} {
		m, err := Encode(tt.text, tt.level)
		if err != nil {
			t.Errorf("%d characters at %s: %v", len(tt.text), tt.level, err)
			continue
		}
		if m.Version() != tt.version || m.Size() != tt.version*4+17 || m.Level() != tt.level {
			t.Errorf("%d characters at %s: version %d-%s, %d modules, want version %d",
				len(tt.text), tt.level, m.Version(), m.Level(), m.Size(), tt.version)
		}
	}
	for text, level := range map[string]Level{
		strings.Repeat("7", 7090): L, strings.Repeat("A", 4297): L, strings.Repeat("a", 2954): L, strings.Repeat("a", 1274): H,
	} {
		if _, err := Encode(text, level); !errors.Is(err, ErrTooLong) {
			t.Errorf("%d characters at %s: error %v", len(text), level, err)
		}
	}
}

// Each mask undoes itself, so encoding has to end with one mask on.
func TestEncodeMask(t *testing.T) {
	t.Parallel()
	const text = "https://bloomfx.dev"
	for _, level := range Levels() {
		m, err := Encode(text, level)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for mask := range masks {
			found = found || sum(drawn(bytewise, text, m.Version(), level, mask)) == sum(m)
		}
		if !found {
			t.Errorf("%s: the code has none of the masks", level)
		}
	}
}

func TestDarkOutside(t *testing.T) {
	t.Parallel()
	m, err := Encode("x", L)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Dark(0, 0) || !m.Dark(20, 0) || m.Dark(-1, 0) || m.Dark(0, -1) || m.Dark(21, 0) || m.Dark(0, 21) {
		t.Error("the corners are dark, and what's around the code is light")
	}
}

func BenchmarkEncode(b *testing.B) {
	for name, text := range map[string]string{"link": "https://bloomfx.dev", "largest": strings.Repeat("a", 2953)} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Encode(text, L); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
