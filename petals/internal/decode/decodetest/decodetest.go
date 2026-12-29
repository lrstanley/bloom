// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package decodetest makes image files for tests.
package decodetest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
)

// Halves returns an image of w×h pixels, red on the left and blue on the right.
func Halves(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 220, A: 255}
			if x >= w/2 {
				c = color.NRGBA{B: 220, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// PNG returns the file of [Halves].
func PNG(w, h int) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, Halves(w, h)); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// EXIF returns an EXIF block whose only tag is how the image is turned.
func EXIF(order binary.AppendByteOrder, turn uint16) []byte {
	out := []byte("II*\x00")
	if order == binary.BigEndian {
		out = []byte("MM\x00*")
	}
	out = order.AppendUint32(out, 8)
	out = order.AppendUint16(out, 1)
	out = order.AppendUint16(out, 0x0112)
	out = order.AppendUint16(out, 3)
	out = order.AppendUint32(out, 1)
	out = order.AppendUint16(out, turn)
	return order.AppendUint32(append(out, 0, 0), 0)
}

// Photo returns a JPEG image of w×h pixels, with exif as its EXIF block, after
// a block of before bytes.
func Photo(w, h, before int, exif []byte) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		panic(err)
	}
	block := func(out []byte, marker byte, data []byte) []byte {
		out = append(out, 0xff, marker)
		out = binary.BigEndian.AppendUint16(out, uint16(len(data)+2)) //nolint:gosec // it's small
		return append(out, data...)
	}
	out := block([]byte{0xff, 0xd8}, 0xe2, make([]byte, before))
	out = block(out, 0xe1, append([]byte("Exif\x00\x00"), exif...))
	return append(out, b.Bytes()[2:]...)
}
