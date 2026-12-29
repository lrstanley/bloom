// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
	"testing/fstest"
)

// exif returns an EXIF block whose only tag is how the image is turned.
func exif(order binary.AppendByteOrder, t uint16) []byte {
	out := []byte("II*\x00")
	if order == binary.BigEndian {
		out = []byte("MM\x00*")
	}
	out = order.AppendUint32(out, 8)
	out = order.AppendUint16(out, 1)
	out = order.AppendUint16(out, 0x0112)
	out = order.AppendUint16(out, 3)
	out = order.AppendUint32(out, 1)
	out = order.AppendUint16(out, t)
	return order.AppendUint32(append(out, 0, 0), 0)
}

// photo returns a JPEG image of w×h pixels, with tiff as its EXIF block, after
// a block of before bytes.
func photo(w, h, before int, tiff []byte) []byte {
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
	out = block(out, 0xe1, append([]byte("Exif\x00\x00"), tiff...))
	return append(out, b.Bytes()[2:]...)
}

func TestTurnOf(t *testing.T) {
	t.Parallel()
	for want := upright; want <= 8; want++ {
		for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
			if got := turnOf(photo(8, 8, 100, exif(order, uint16(want)))); got != want {
				t.Errorf("a %v photo turned %d is turned %d", order, want, got)
			}
		}
	}
	good := exif(binary.LittleEndian, 6)
	far := bytes.Clone(good)
	binary.LittleEndian.PutUint32(far[4:], 1<<32-1)
	for name, tiff := range map[string][]byte{
		"none": nil, "zero": exif(binary.LittleEndian, 0), "nine": exif(binary.LittleEndian, 9),
		"cut": good[:14], "far": far, "other": []byte("not a TIFF header"),
	} {
		if got := turnOf(photo(8, 8, 0, tiff)); got != upright {
			t.Errorf("%s: turned %d", name, got)
		}
	}
	if got := turnOf(picture(8, 8)); got != upright {
		t.Errorf("a PNG is turned %d", got)
	}
}

func FuzzTurnOf(f *testing.F) {
	f.Add(photo(8, 8, 10, exif(binary.LittleEndian, 6)))
	f.Add(photo(8, 8, 0, exif(binary.BigEndian, 3)))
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

// A photo taken with the camera on its side shows upright, however little text
// is read of a file.
func TestPreviewPhoto(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a.jpg": {Data: photo(24, 12, 60000, exif(binary.BigEndian, 6)), Mode: 0o644}}
	m := New(fsys).Limits(Limits{Text: 10, Image: 1 << 20, Pixels: 24 * 12})
	browseIn(t, tinted(), 80, 20, m, func(d *desk) {
		d.shows(strings.Repeat("▀", 12), "12 × 24 jpeg")
		d.hides(strings.Repeat("▀", 13))
	})
}
