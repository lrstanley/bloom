// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package decode

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

// turn is how the pixels of an image are laid out, as EXIF numbers it. Cameras
// store a photo as the sensor saw it, and say which way up it goes. It is from 1
// to 8, and the image is on its side from 5.
type turn uint16

const upright turn = 1

// sideways reports whether the image is as wide as its pixels are high.
func (t turn) sideways() bool { return t >= 5 }

// turnOf returns the turn of the image that a file starting with head holds. It
// is upright unless the file is a JPEG that says otherwise.
func turnOf(head []byte) turn {
	b, ok := bytes.CutPrefix(head, []byte{0xff, 0xd8})
	for ok && len(b) >= 4 && b[0] == 0xff {
		if b[1] == 0xff { // padding
			b = b[1:]
			continue
		}
		size := int(binary.BigEndian.Uint16(b[2:]))
		if b[1] == 0xda || size < 2 || len(b) < 2+size { // 0xda starts the pixels
			break
		}
		if tiff, is := bytes.CutPrefix(b[4:2+size], []byte("Exif\x00\x00")); is && b[1] == 0xe1 {
			return turnIn(tiff)
		}
		b = b[2+size:]
	}
	return upright
}

// turnIn returns the turn that tiff, the contents of an EXIF block, has.
func turnIn(tiff []byte) turn {
	var order binary.ByteOrder = binary.LittleEndian
	switch {
	case len(tiff) < 8:
		return upright
	case bytes.HasPrefix(tiff, []byte("MM\x00*")):
		order = binary.BigEndian
	case !bytes.HasPrefix(tiff, []byte("II*\x00")):
		return upright
	}
	at := uint64(order.Uint32(tiff[4:]))
	if at+2 > uint64(len(tiff)) {
		return upright
	}
	tags := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(tags) < 12 {
			break
		}
		// A tag has its number, its type, how many values it has, and the value.
		// 3 is the type of a 16-bit number.
		if order.Uint16(tags) == 0x0112 && order.Uint16(tags[2:]) == 3 {
			if t := turn(order.Uint16(tags[8:])); t >= 1 && t <= 8 {
				return t
			}
			break
		}
		tags = tags[12:]
	}
	return upright
}

// turned is an image that shows the right way up.
type turned struct {
	image.Image

	turn turn
}

// Bounds implements [image.Image].
func (t turned) Bounds() image.Rectangle {
	b := t.Image.Bounds()
	if t.turn.sideways() {
		return image.Rect(0, 0, b.Dy(), b.Dx())
	}
	return image.Rect(0, 0, b.Dx(), b.Dy())
}

// At implements [image.Image].
func (t turned) At(x, y int) color.Color { return t.Image.At(t.source(x, y)) }

// source returns where in the pixels of the file the pixel at x, y is.
func (t turned) source(x, y int) (sx, sy int) {
	b := t.Image.Bounds()
	if t.turn.sideways() {
		x, y = y, x
	}
	if t.turn == 2 || t.turn == 3 || t.turn >= 7 {
		x = b.Dx() - 1 - x
	}
	if t.turn == 3 || t.turn == 4 || t.turn == 6 || t.turn == 7 {
		y = b.Dy() - 1 - y
	}
	return b.Min.X + x, b.Min.Y + y
}

// RGBA64At implements [image.RGBA64Image], which is much faster to read.
func (t turned) RGBA64At(x, y int) color.RGBA64 {
	return reads(t.Image)(t.source(x, y))
}
