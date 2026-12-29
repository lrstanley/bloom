// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package decode

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"bloomfx.dev/petals/internal/decode/decodetest"
)

func TestTurnOf(t *testing.T) {
	t.Parallel()
	for want := upright; want <= 8; want++ {
		for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
			if got := turnOf(decodetest.Photo(8, 8, 100, decodetest.EXIF(order, uint16(want)))); got != want {
				t.Errorf("a %v photo turned %d is turned %d", order, want, got)
			}
		}
	}
	good := decodetest.EXIF(binary.LittleEndian, 6)
	far := bytes.Clone(good)
	binary.LittleEndian.PutUint32(far[4:], 1<<32-1)
	for name, tiff := range map[string][]byte{
		"none": nil, "zero": decodetest.EXIF(binary.LittleEndian, 0), "nine": decodetest.EXIF(binary.LittleEndian, 9),
		"cut": good[:14], "far": far, "other": []byte("not a TIFF header"),
	} {
		if got := turnOf(decodetest.Photo(8, 8, 0, tiff)); got != upright {
			t.Errorf("%s: turned %d", name, got)
		}
	}
	if got := turnOf(decodetest.PNG(8, 8)); got != upright {
		t.Errorf("a PNG is turned %d", got)
	}
}

func FuzzTurnOf(f *testing.F) {
	f.Add(decodetest.Photo(8, 8, 10, decodetest.EXIF(binary.LittleEndian, 6)))
	f.Add(decodetest.Photo(8, 8, 0, decodetest.EXIF(binary.BigEndian, 3)))
	f.Fuzz(func(t *testing.T, head []byte) {
		if got := turnOf(head); got < 1 || got > 8 {
			t.Errorf("turned %d", got)
		}
	})
}

// EXIF says where the first row and the first column of the pixels belong.
func TestTurned(t *testing.T) {
	t.Parallel()
	first, end := color.Gray{100}, color.Gray{200}
	img := image.NewGray(image.Rect(5, 5, 8, 7)) // 3×2, and not at 0
	img.SetGray(5, 5, first)
	img.SetGray(7, 5, end)
	for i, want := range []struct{ size, first, end image.Point }{
		{image.Pt(3, 2), image.Pt(0, 0), image.Pt(2, 0)}, // row at the top, column on the left
		{image.Pt(3, 2), image.Pt(2, 0), image.Pt(0, 0)}, // top, right
		{image.Pt(3, 2), image.Pt(2, 1), image.Pt(0, 1)}, // bottom, right
		{image.Pt(3, 2), image.Pt(0, 1), image.Pt(2, 1)}, // bottom, left
		{image.Pt(2, 3), image.Pt(0, 0), image.Pt(0, 2)}, // left, top
		{image.Pt(2, 3), image.Pt(1, 0), image.Pt(1, 2)}, // right, top
		{image.Pt(2, 3), image.Pt(1, 2), image.Pt(1, 0)}, // right, bottom
		{image.Pt(2, 3), image.Pt(0, 2), image.Pt(0, 0)}, // left, bottom
	} {
		got := turned{img, turn(i + 1)}
		if got.Bounds() != (image.Rectangle{Max: want.size}) {
			t.Errorf("turned %d, it is %v", i+1, got.Bounds())
		}
		if got.At(want.first.X, want.first.Y) != first || got.At(want.end.X, want.end.Y) != end {
			t.Errorf("turned %d, the first row isn't from %v to %v", i+1, want.first, want.end)
		}
	}
}
