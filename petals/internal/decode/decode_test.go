// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package decode

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"bloomfx.dev/petals/internal/decode/decodetest"
)

var ample = Limits{Bytes: 1 << 20, Pixels: 1 << 20}

func decode(ctx context.Context, data []byte, lim Limits) (Header, image.Image, error) {
	h, ok := HeaderOf(data)
	if !ok {
		return h, nil, errors.New("not an image")
	}
	img, err := h.Decode(ctx, bytes.NewReader(data), int64(len(data)), lim)
	return h, img, err
}

func TestDecode(t *testing.T) {
	t.Parallel()
	png := decodetest.PNG(30, 10)
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	for name, tt := range map[string]struct {
		ctx  context.Context //nolint:containedctx // a test case
		data []byte
		lim  Limits
		want error
	}{
		"fine":            {t.Context(), png, ample, nil},
		"just fits":       {t.Context(), png, Limits{int64(len(png)), 300}, nil},
		"too many pixels": {t.Context(), png, Limits{1 << 20, 299}, ErrTooLarge},
		"too many bytes":  {t.Context(), png, Limits{int64(len(png)) - 1, 300}, ErrTooLarge},
		"cut":             {t.Context(), png[:50], ample, ErrDamaged},
		"stopped":         {stopped, png, ample, context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, img, err := decode(tt.ctx, tt.data, tt.lim)
			if !errors.Is(err, tt.want) || (img == nil) != (tt.want != nil) {
				t.Errorf("got %v, %v, want %v", img != nil, err, tt.want)
			}
			if h.Width != 30 || h.Height != 10 || h.Format != "png" {
				t.Errorf("the header is %+v", h)
			}
		})
	}
	if _, ok := HeaderOf([]byte("text")); ok {
		t.Error("text is an image")
	}
}

func TestDecodeTurns(t *testing.T) {
	t.Parallel()
	h, img, err := decode(t.Context(), decodetest.Photo(24, 12, 0, decodetest.EXIF(binary.BigEndian, 6)), ample)
	if err != nil {
		t.Fatal(err)
	}
	if want := image.Pt(12, 24); image.Pt(h.Width, h.Height) != want || img.Bounds().Size() != want {
		t.Errorf("it's %v, and the header says %d×%d", img.Bounds(), h.Width, h.Height)
	}
}

func TestReaderStops(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	r := NewReader(ctx, bytes.NewReader([]byte("abc")))
	if n, err := r.Read(make([]byte, 1)); n != 1 || err != nil {
		t.Errorf("read %d, %v", n, err)
	}
	cancel()
	if _, err := io.ReadAll(r); !errors.Is(err, context.Canceled) {
		t.Errorf("read on: %v", err)
	}
}

func TestGuard(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		slots := make(chan struct{}, 1)
		if v, err := Guard(t.Context(), slots, func() (int, error) { return 3, nil }); v != 3 || err != nil {
			t.Errorf("got %v, %v", v, err)
		}
		if _, err := Guard(t.Context(), slots, func() (int, error) { panic("oh") }); !errors.Is(err, ErrPanicked) {
			t.Errorf("a panic gives %v", err)
		}

		// One that hangs keeps its slot, and the next one waits for it.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := Guard(ctx, slots, func() (int, error) { time.Sleep(5 * time.Second); return 0, nil }); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("one that hangs gives %v", err)
		}
		if _, err := Guard(ctx, slots, func() (int, error) { return 0, nil }); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("it ran without a slot: %v", err)
		}
		start := time.Now()
		if _, err := Guard(t.Context(), slots, func() (int, error) { return 0, nil }); err != nil || time.Since(start) != 4*time.Second {
			t.Errorf("it waited %v: %v", time.Since(start), err)
		}
	})
}

func TestFactor(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		size, box image.Point
		cover     bool
		want      int
	}{
		{image.Pt(1000, 500), image.Pt(1000, 500), false, 1},
		{image.Pt(1000, 500), image.Pt(501, 500), false, 1},
		{image.Pt(1000, 500), image.Pt(500, 500), false, 2},
		{image.Pt(1000, 500), image.Pt(250, 250), false, 4},
		{image.Pt(1000, 500), image.Pt(250, 250), true, 2},
		{image.Pt(1000, 500), image.Pt(130, 0), false, 4},
		{image.Pt(1000, 500), image.Pt(130, 0), true, 4},
		{image.Pt(1000, 500), image.Point{}, false, 1},
		{image.Pt(1000, 500), image.Pt(1, 1), false, 512},
	} {
		if got := Factor(tt.size, tt.box, tt.cover); got != tt.want {
			t.Errorf("Factor(%v, %v, %v) = %d, want %d", tt.size, tt.box, tt.cover, got, tt.want)
		}
	}
}

func TestShrink(t *testing.T) {
	t.Parallel()
	img := decodetest.Halves(9, 5)
	if Shrink(img, 1) != image.Image(img) {
		t.Error("1 makes another image")
	}
	// Its bounds don't start at 0, and it isn't a multiple of 2 wide.
	got := Shrink(img.SubImage(image.Rect(2, 1, 9, 4)), 2)
	if want := image.Rect(0, 0, 4, 2); got.Bounds() != want {
		t.Fatalf("it's %v, want %v", got.Bounds(), want)
	}
	red, blue := color.RGBA{R: 220, A: 255}, color.RGBA{B: 220, A: 255}
	if got.At(0, 0) != red || got.At(1, 1) != blue || got.At(3, 1) != blue {
		t.Errorf("it's %v, %v and %v", got.At(0, 0), got.At(1, 1), got.At(3, 1))
	}

	// See-through pixels have no color.
	half := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	half.SetNRGBA(0, 0, color.NRGBA{R: 200, A: 255})
	half.SetNRGBA(1, 0, color.NRGBA{R: 200, A: 255})
	if got, _ := color.NRGBAModel.Convert(Shrink(half, 2).At(0, 0)).(color.NRGBA); got.R < 198 || got.R > 202 || got.A != 127 {
		t.Errorf("half see-through, it's %v", got)
	}
}

func TestCrop(t *testing.T) {
	t.Parallel()
	img := decodetest.Halves(8, 4)
	r := image.Rect(3, 1, 5, 9)
	for _, of := range []image.Image{img, turned{img, upright}} {
		got := Crop(of, r)
		if got.Bounds() != image.Rect(3, 1, 5, 4) || got.At(3, 1) != img.At(3, 1) || got.At(4, 1) != img.At(4, 1) {
			t.Errorf("%T: %v", of, got.Bounds())
		}
	}
}
