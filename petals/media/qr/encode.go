// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr

import (
	"errors"
	"strconv"
	"strings"
)

// Level is how much of a code can be unreadable, such as dirty or covered, with
// the text still recovered. A higher level needs a larger code for the same text.
type Level uint8

const (
	// L recovers about 7% of the code. A screen has no dirt or creases, so this
	// is enough for one, and gives the smallest code.
	L Level = iota
	// M recovers about 15% of the code.
	M
	// Q recovers about 25% of the code.
	Q
	// H recovers about 30% of the code.
	H
)

var levelNames = [...]string{"L", "M", "Q", "H"}

// String returns the level's letter, such as "L".
func (l Level) String() string {
	if int(l) < len(levelNames) {
		return levelNames[l]
	}
	return "level(" + strconv.Itoa(int(l)) + ")"
}

// Levels returns every level, from [L] to [H].
func Levels() []Level { return []Level{L, M, Q, H} }

// ErrTooLong is returned for a text that doesn't fit in the largest QR code, at
// the level asked for. That holds 2953 bytes at [L] and 1273 at [H], and more if
// the text is only digits, or only digits, capital letters and a few symbols.
var ErrTooLong = errors.New("qr: the text is too long for a QR code")

// Matrix is a QR code as a square of modules, which are the dark and light
// squares it's made of. Make one with [Encode].
type Matrix struct {
	version int
	level   Level
	size    int
	dark    []bool // row by row
}

// Encode returns text as the smallest QR code that holds it at the given level.
// The error is [ErrTooLong] if there is none.
//
// Text that isn't ASCII is stored as UTF-8, which is what scanners expect.
func Encode(text string, level Level) (*Matrix, error) {
	level = min(level, H)
	m := modeOf(text)
	for v := 1; v <= maxVersion; v++ {
		if headerBits+m.countBits(v)+m.dataBits(len(text)) <= dataBytes(v, level)*8 {
			return newMatrix(v, level, interleave(m.encode(text, v, level), v, level)), nil
		}
	}
	return nil, ErrTooLong
}

// Size returns how many modules a side of the code has, without the quiet zone
// around it: from 21 to 177.
func (m *Matrix) Size() int { return m.size }

// Version returns the code's version, from 1 to 40, which stands for its size.
func (m *Matrix) Version() int { return m.version }

// Level returns the level the code was encoded at.
func (m *Matrix) Level() Level { return m.level }

// Dark reports whether the module in column x of row y is dark. Outside of the
// code, which is where its quiet zone is, all of them are light.
func (m *Matrix) Dark(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.size && y < m.size && m.dark[y*m.size+x]
}

const (
	maxVersion = 40
	headerBits = 4 // the mode, before the count
)

// mode is how the characters of a text are packed into bits.
type mode uint8

const (
	numeric      mode = iota // 3 digits in 10 bits
	alphanumeric             // 2 characters in 11 bits
	bytewise                 // a byte in 8 bits
)

// alphabet has the characters that alphanumeric can pack, in the order of their
// values.
const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// modeOf returns the mode that packs text the closest.
func modeOf(text string) mode {
	m := numeric
	for i := range len(text) {
		switch c := text[i]; {
		case c >= '0' && c <= '9':
		case strings.IndexByte(alphabet, c) >= 0:
			m = alphanumeric
		default:
			return bytewise
		}
	}
	return m
}

// countBits returns how many bits the length of the text takes in a version.
func (m mode) countBits(version int) int {
	class := 0
	if version >= 10 {
		class++
	}
	if version >= 27 {
		class++
	}
	return [...][3]int{numeric: {10, 12, 14}, alphanumeric: {9, 11, 13}, bytewise: {8, 16, 16}}[m][class]
}

// dataBits returns how many bits n characters take.
func (m mode) dataBits(n int) int {
	switch m {
	case numeric:
		return n/3*10 + [...]int{0, 4, 7}[n%3]
	case alphanumeric:
		return n/2*11 + n%2*6
	case bytewise:
	}
	return n * 8
}

// encode returns the data of a code that holds text, padded to the size of the
// version.
func (m mode) encode(text string, version int, level Level) []byte {
	size := dataBytes(version, level)
	b := bitList{buf: make([]byte, 0, size)}
	b.add(1<<m, headerBits)
	b.add(len(text), m.countBits(version))
	switch m {
	case numeric:
		for ; text != ""; text = text[min(3, len(text)):] {
			part := text[:min(3, len(text))]
			n := 0
			for i := range len(part) {
				n = n*10 + int(part[i]-'0')
			}
			b.add(n, m.dataBits(len(part)))
		}
	case alphanumeric:
		for ; len(text) >= 2; text = text[2:] {
			b.add(strings.IndexByte(alphabet, text[0])*len(alphabet)+strings.IndexByte(alphabet, text[1]), 11)
		}
		if text != "" {
			b.add(strings.IndexByte(alphabet, text[0]), 6)
		}
	case bytewise:
		for i := range len(text) {
			b.add(int(text[i]), 8)
		}
	}
	// Up to 4 zero bits end the data, more fill its last byte, and then these
	// two bytes take turns.
	b.add(0, min(headerBits, size*8-b.n))
	b.add(0, -b.n&7)
	for pad := 0xEC; len(b.buf) < size; pad ^= 0xEC ^ 0x11 {
		b.add(pad, 8)
	}
	return b.buf
}

// bitList is a list of n bits, from the highest of each byte to the lowest.
type bitList struct {
	buf []byte
	n   int
}

// add appends the lowest n bits of v, from the highest of them.
func (b *bitList) add(v, n int) {
	for i := n - 1; i >= 0; i-- {
		if b.n&7 == 0 {
			b.buf = append(b.buf, 0)
		}
		if v>>i&1 != 0 {
			b.buf[b.n>>3] |= 0x80 >> (b.n & 7)
		}
		b.n++
	}
}

// eccBytes is how many bytes of error correction a block has, and blocks how many
// blocks the data is split into, by level and version. They're from table 9 of
// ISO/IEC 18004.
//
//nolint:dupl // they only have the same shape
var (
	eccBytes = [...][maxVersion]uint8{
		L: {7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28, 28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
		M: {10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28},
		Q: {13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30, 28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
		H: {17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28, 30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	}
	blocks = [...][maxVersion]uint8{
		L: {1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8, 8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25},
		M: {1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49},
		Q: {1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20, 23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68},
		H: {1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25, 25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81},
	}
)

// totalBytes returns how many bytes of data and error correction a version holds,
// which is what's left of its modules beside the patterns that are the same in
// every code.
func totalBytes(version int) int {
	n := (16*version+128)*version + 64
	if version >= 2 {
		align := version/7 + 2
		n -= (25*align-10)*align - 55
		if version >= 7 {
			n -= 36
		}
	}
	return n / 8
}

// dataBytes returns how many bytes of data a version holds.
func dataBytes(version int, level Level) int {
	return totalBytes(version) - int(eccBytes[level][version-1])*int(blocks[level][version-1])
}

// interleave splits data into blocks, and returns the bytes of all the blocks in
// turn, followed by those of their error correction. Damage in one spot is then
// spread over the blocks.
func interleave(data []byte, version int, level Level) []byte {
	count, ecc, total := int(blocks[level][version-1]), int(eccBytes[level][version-1]), totalBytes(version)
	// The first blocks have a byte of data less, if it doesn't divide evenly.
	short, long := len(data)/count, len(data)%count
	out, div := make([]byte, total), divisor(ecc)
	for i := range count {
		n := short
		if i >= count-long {
			n++
		}
		var block []byte
		block, data = data[:n], data[n:]
		for j, b := range block {
			at := j*count + i
			if j == short {
				at -= count - long // only the long blocks have this byte
			}
			out[at] = b
		}
		for j, b := range remainder(block, div) {
			out[total-ecc*count+j*count+i] = b
		}
	}
	return out
}

// mul multiplies two elements of the field that error correction works in, which
// is GF(2⁸) modulo x⁸ + x⁴ + x³ + x² + 1.
func mul(a, b byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ z>>7*0x1D
		z ^= b >> i & 1 * a
	}
	return z
}

// divisor returns the Reed-Solomon generator polynomial of the given degree. Its
// highest coefficient is 1, and is left out.
func divisor(degree int) []byte {
	out := make([]byte, degree)
	out[degree-1] = 1
	root := byte(1)
	for range degree {
		for i := range out {
			out[i] = mul(out[i], root)
			if i+1 < degree {
				out[i] ^= out[i+1]
			}
		}
		root = mul(root, 2)
	}
	return out
}

// remainder returns the error correction of data: what's left of it when it's
// divided by div.
func remainder(data, div []byte) []byte {
	out := make([]byte, len(div))
	for _, b := range data {
		f := b ^ out[0]
		copy(out, out[1:])
		out[len(out)-1] = 0
		for i, d := range div {
			out[i] ^= mul(d, f)
		}
	}
	return out
}
