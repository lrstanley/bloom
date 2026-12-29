// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the format of the pictures
	"io"
	"net/http"
	"sync"
)

const (
	met  = "https://images.metmuseum.org/CRDImages/"
	nasa = "https://images-assets.nasa.gov/image/"

	// maxBytes is the largest download, many times what the pictures need.
	maxBytes = 16 << 20
)

// work is a picture on the wall. size is that of its image, in pixels, so that it
// has its room before it's downloaded.
type work struct {
	url, title, by string
	size           image.Point
}

func (w work) String() string { return w.title + " — " + w.by }

// works are all in the public domain. The paintings are from The Met's Open Access
// collection, and the photos from NASA's image library.
var works = []work{
	{met + "as/web-large/DP130155.jpg", "The Great Wave", "Katsushika Hokusai, c. 1830–32", image.Pt(600, 403)},
	{met + "ep/web-large/DP-42549-001.jpg", "Wheat Field with Cypresses", "Vincent van Gogh, 1889", image.Pt(599, 477)},
	{met + "ep/web-large/DP119115.jpg", "The Harvesters", "Pieter Bruegel the Elder, 1565", image.Pt(600, 442)},
	{met + "ep/web-large/DP353257.jpg", "Woman with a Pitcher", "Johannes Vermeer, c. 1662", image.Pt(555, 624)},
	{met + "ep/web-large/DP-16323-001.jpg", "Self-Portrait", "Rembrandt, 1660", image.Pt(515, 625)},
	{nasa + "as17-148-22727/as17-148-22727~medium.jpg", "The Blue Marble", "NASA, Apollo 17 crew, 1972", image.Pt(1280, 1280)},
	{nasa + "as08-14-2383/as08-14-2383~medium.jpg", "Earthrise", "NASA, Apollo 8 crew, 1968", image.Pt(1280, 1280)},
	{
		nasa + "GSFC_20171208_Archive_e000842/GSFC_20171208_Archive_e000842~medium.jpg",
		"Pillars of Creation", "NASA, ESA, and the Hubble Heritage Team", image.Pt(1280, 1199),
	},
	{nasa + "PIA01370/PIA01370~orig.jpg", "Jupiter's Great Red Spot", "NASA/JPL", image.Pt(800, 920)},
}

// fetchFunc returns the file at url.
type fetchFunc func(ctx context.Context, url string) ([]byte, error)

// download fetches a file from the web.
func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("can't be downloaded")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server says %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err == nil && len(b) > maxBytes {
		err = errors.New("too large")
	}
	return b, err
}

// once returns a fetchFunc that keeps what fetch returns. A picture is read again
// to show it larger, and the article has some of those on the wall.
func once(fetch fetchFunc) fetchFunc {
	var mu sync.Mutex // the loader reads several pictures at once
	files := map[string][]byte{}
	return func(ctx context.Context, url string) ([]byte, error) {
		mu.Lock()
		b, ok := files[url]
		mu.Unlock()
		if ok {
			return b, nil
		}
		b, err := fetch(ctx, url)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		files[url] = b
		mu.Unlock()
		return b, nil
	}
}

// read returns a func for [picture.Loader.Load] that fetches and decodes w.
func (w work) read(fetch fetchFunc) func(context.Context) (image.Image, error) {
	return func(ctx context.Context) (image.Image, error) {
		b, err := fetch(ctx, w.url)
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(bytes.NewReader(b))
		return img, err
	}
}
