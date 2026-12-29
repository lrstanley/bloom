// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package decode reads image files that can come from anywhere. A file that is
// huge, damaged, or made to use up memory or time gives an error. The
// petals that show images share it.
package decode

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"  // a format that every petal shows
	_ "image/jpeg" // a format that every petal shows
	_ "image/png"  // a format that every petal shows
	"io"
)

// HeadSize is how many bytes of a file to read for [HeaderOf]. The size of
// a photo comes after what the camera says about it.
const HeadSize = 256 << 10

// Limits are how large an image can be. A small file can hold an image that is
// enormous once it's decoded, so its size is read before the rest is.
type Limits struct {
	Bytes  int64 // of the file
	Pixels int64
}

var (
	// ErrTooLarge is returned for an image that is over the [Limits].
	ErrTooLarge = errors.New("too large")
	// ErrDamaged is returned for a file that can't be decoded.
	ErrDamaged = errors.New("damaged")
	// ErrPanicked is returned by [Guard] for a function that panicked.
	ErrPanicked = errors.New("can't be decoded")
)

// Header is what the start of an image file says about it.
type Header struct {
	// Width and Height are the size of the image in pixels, the right way up.
	Width, Height int
	// Format is the name of the file's format, such as "png".
	Format string

	turn turn
}

// HeaderOf returns the header of the file that starts with head, and whether
// it's an image in a known format.
func HeaderOf(head []byte) (Header, bool) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil {
		return Header{}, false
	}
	h := Header{Width: cfg.Width, Height: cfg.Height, Format: format, turn: turnOf(head)}
	if h.turn.sideways() {
		h.Width, h.Height = h.Height, h.Width
	}
	return h, true
}

// Decode reads the image from r, which starts at the start of the file, and
// turns it the right way up. size is the size of the file in bytes. It returns
// [ErrTooLarge], [ErrDamaged], or the error of ctx.
func (h Header) Decode(ctx context.Context, r io.Reader, size int64, lim Limits) (image.Image, error) {
	w, ht := int64(h.Width), int64(h.Height)
	if size > lim.Bytes || w <= 0 || ht <= 0 || w > lim.Pixels/ht {
		return nil, ErrTooLarge
	}
	// The size can be wrong, as it is for a file that is still being written.
	img, _, err := image.Decode(io.LimitReader(NewReader(ctx, r), lim.Bytes))
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil:
		return nil, ErrDamaged
	}
	if h.turn != upright {
		img = turned{img, h.turn}
	}
	return img, nil
}

// NewReader returns a reader that reads from r until ctx ends. A decoder that
// spends its time on a file made to be slow stops at its next read.
func NewReader(ctx context.Context, r io.Reader) io.Reader { return reader{ctx, r} }

type reader struct {
	ctx context.Context //nolint:containedctx // it's only for as long as the read
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// Guard returns what fn does, run in one of slots, a channel with room for as
// many as can run at once. When ctx ends, Guard returns its error even if fn
// hangs, as a read does on a network that is gone. fn keeps its slot until it
// returns. If fn panics, as a decoder can with a file made to break it, Guard
// returns [ErrPanicked].
func Guard[T any](ctx context.Context, slots chan struct{}, fn func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	var none T
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return none, ctx.Err()
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- result{err: ErrPanicked}
			}
			<-slots
		}()
		v, err := fn()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.v, r.err
	case <-ctx.Done():
		return none, ctx.Err()
	}
}
