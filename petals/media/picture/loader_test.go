// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/decode/decodetest"
	tea "charm.land/bubbletea/v2"
)

// spy records the names of the files that are opened.
type spy struct {
	fstest.MapFS

	mu     sync.Mutex
	opened []string
}

func (s *spy) Open(name string) (fs.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opened = append(s.opened, name)
	return s.MapFS.Open(name)
}

func files(m map[string][]byte) *spy {
	s := &spy{MapFS: fstest.MapFS{}}
	for name, data := range m {
		s.MapFS[name] = &fstest.MapFile{Data: data, Mode: 0o644}
	}
	return s
}

// Pictures are read once they're in sight, and not before.
func TestLoaderReadsWhatIsInSight(t *testing.T) {
	t.Parallel()
	data := map[string][]byte{}
	for i := range 6 {
		data[fmt.Sprintf("%d.png", i)] = decodetest.PNG(100, 100)
	}
	fsys := files(data)
	l := NewLoader(fsys)
	rows := make([]bloom.Child, 6)
	for i := range rows {
		rows[i] = bloom.Fixed(5, l.Open(fmt.Sprintf("%d.png", i)))
	}
	at := 0
	onScreen(t, tea.ImageProtocolKitty, 20, 10, l, func() bloom.Child { return bloom.Scroll(bloom.Column(rows...), at) }, func(s *screen) {
		expect := func(want ...string) {
			t.Helper()
			slices.Sort(fsys.opened)
			if !slices.Equal(fsys.opened, want) {
				t.Errorf("read %v, want %v", fsys.opened, want)
			}
			if got := s.boxes(); len(got) != 2 {
				t.Errorf("the terminal draws %v", got)
			}
		}
		expect("0.png", "1.png")
		at = 20
		s.send(tea.KeyPressMsg{Code: 'x'})
		expect("0.png", "1.png", "4.png", "5.png")
	})
}

// What shows while a picture is read, and when it can't be.
func TestLoaderStates(t *testing.T) {
	t.Parallel()
	png := decodetest.PNG(40, 40)
	broken := slices.Clone(png)
	for i := 60; i < len(broken); i++ {
		broken[i] = 0
	}
	fsys := files(map[string][]byte{
		"ok.png": png, "broken.png": broken, "note.txt": []byte("hello"), "dir/a.png": png, "large.png": decodetest.PNG(400, 400),
	})
	l := NewLoader(fsys).Limits(Limits{Bytes: 1 << 20, Pixels: 10_000})
	for name, want := range map[string]string{
		"broken.png": "Damaged", "note.txt": "Not an image", "dir": "Not a file", "large.png": "Too large", "none.png": "Not found",
	} {
		p := l.Open(name)
		onScreen(t, tea.ImageProtocolKitty, 30, 8, l, child(p), func(s *screen) {
			s.shows(path.Base(name), want)
			if p.Err() == nil || p.Image() != nil {
				t.Errorf("%s: %v", name, p.Err())
			}
		})
	}
	for want, load := range map[string]func(context.Context) (image.Image, error){
		"Can't be decoded":      func(context.Context) (image.Image, error) { panic("oh") },
		"There's no image":      func(context.Context) (image.Image, error) { return nil, nil }, //nolint:nilnil // what a program could do
		"Took too long to read": func(ctx context.Context) (image.Image, error) { time.Sleep(time.Hour); return nil, ctx.Err() },
		"No ␊␛[31mred␛[m here":  func(context.Context) (image.Image, error) { return nil, errors.New("no \n\x1b[31mred\x1b[m here") },
	} {
		other := NewLoader(nil)
		p := other.Load(load)
		onScreen(t, tea.ImageProtocolKitty, 40, 8, other, child(p), func(s *screen) {
			s.shows(want)
			time.Sleep(2 * time.Hour) // until the one that hangs is done
		})
	}
}

func TestLoaderPlaceholder(t *testing.T) {
	t.Parallel()
	l := NewLoader(files(map[string][]byte{"a.png": decodetest.PNG(200, 200)}))
	p := l.Open("a.png").Pixels(200, 200)
	ui := bloom.New()
	out := func() string { return ui.Render(30, 12, bloom.Column(p, bloom.Text("after"))) }
	if got := out(); !strings.Contains(got, "a.png") || !strings.Contains(got, "Loading…") {
		t.Errorf("before it's read:\n%s", got)
	}
	was, _ := ui.Frame().Rect(p.ID())
	p.SetImage(decodetest.Halves(200, 200))
	out()
	if now, _ := ui.Frame().Rect(p.ID()); now != was {
		t.Errorf("it moved from %v to %v", was, now)
	}
	// The loader has nothing left to look for.
	if cmd, _ := l.Update(tea.FocusMsg{}, ui.Frame()); cmd != nil {
		t.Error("it still looks for the picture")
	}
}

// A large image is kept at about the size it's shown at, and is read again when
// that isn't enough.
func TestLoaderShrinks(t *testing.T) {
	t.Parallel()
	fsys := files(map[string][]byte{"a.png": decodetest.PNG(1600, 1600)})
	l := NewLoader(fsys)
	p := l.Open("a.png")
	size := bloom.Size{W: 10, H: 5}
	root := func() bloom.Child { return bloom.Row(bloom.Fixed(size.W, bloom.Column(bloom.Fixed(size.H, p)))) }
	onScreen(t, tea.ImageProtocolKitty, 160, 80, l, root, func(s *screen) {
		for _, tt := range []struct {
			size  bloom.Size
			want  int // pixels
			reads int
		}{
			{size, 100, 1},
			{bloom.Size{W: 16, H: 8}, 200, 2},
			{bloom.Size{W: 20, H: 10}, 200, 2},
			{bloom.Size{W: 10, H: 5}, 200, 2}, // it isn't worth reading again
			{bloom.Size{W: 160, H: 80}, 1600, 3},
		} {
			size = tt.size
			s.send(tea.KeyPressMsg{Code: 'x'})
			if got := p.Image().Bounds().Dx(); got != tt.want || len(fsys.opened) != tt.reads {
				t.Errorf("%v: it has %d pixels after %d reads, want %d after %d", tt.size, got, len(fsys.opened), tt.want, tt.reads)
			}
			if got := s.boxes(); len(got) != 1 || got[0].Dx() != tt.size.W {
				t.Errorf("%v: it's at %v", tt.size, got)
			}
		}
	})
}

func TestReload(t *testing.T) {
	t.Parallel()
	fsys := files(nil)
	l := NewLoader(fsys)
	p := l.Open("a.png")
	onScreen(t, tea.ImageProtocolKitty, 30, 8, l, child(p), func(s *screen) {
		s.shows("Not found")
		fsys.MapFS["a.png"] = &fstest.MapFile{Data: decodetest.PNG(40, 40), Mode: 0o644}
		s.send(tea.KeyPressMsg{Code: 'x'})
		s.shows("Not found") // it doesn't try again by itself
		p.Reload()
		s.send(tea.KeyPressMsg{Code: 'x'})
		if p.Err() != nil || len(s.boxes()) != 1 {
			t.Errorf("%v:\n%s", p.Err(), s.text())
		}
	})
}

// Two loaders don't keep each other busy.
func TestLoadersSettle(t *testing.T) {
	t.Parallel()
	a, b := NewLoader(files(nil)), NewLoader(files(nil))
	a.Open("never placed")
	b.Open("never placed")
	ui := bloom.New()
	ui.Render(10, 5, nil)
	// Each looks once after a message, and not after the other's look.
	if cmd, _ := a.Update(tea.FocusMsg{}, ui.Frame()); cmd == nil {
		t.Fatal("it doesn't look")
	}
	if cmd, used := b.Update(lookMsg{a}, ui.Frame()); cmd != nil || used {
		t.Error("the other looks because it did")
	}
	if cmd, used := a.Update(lookMsg{a}, ui.Frame()); cmd != nil || !used {
		t.Error("it looks again")
	}
}

// A program that does nothing goes quiet, although a picture isn't read in full
// and the Root schedules a frame after each message that can change something.
func TestLoaderGoesQuiet(t *testing.T) {
	t.Parallel()
	l := NewLoader(files(map[string][]byte{"a.png": decodetest.PNG(1600, 1600)}))
	p := l.Open("a.png")
	root := child(bloom.Row(bloom.Fill(p).ID("box").Animate()))
	onScreen(t, tea.ImageProtocolKitty, 10, 5, l, root, func(s *screen) {
		s.send(tea.KeyPressMsg{Code: 'x'}) // fails if it stays busy
		if p.factor == 1 {
			t.Error("the picture is read in full")
		}
	})
}

// A photo taken with the camera on its side shows upright.
func TestLoaderPhoto(t *testing.T) {
	t.Parallel()
	l := NewLoader(files(map[string][]byte{"a.jpg": decodetest.Photo(80, 40, 100, decodetest.EXIF(binary.BigEndian, 6))}))
	p := l.Open("a.jpg").Sizing(Natural)
	onScreen(t, tea.ImageProtocolKitty, 40, 20, l, child(p), func(s *screen) {
		if got := s.boxes(); len(got) != 1 || got[0].Size() != image.Pt(4, 4) {
			t.Errorf("it's at %v", got)
		}
	})
}
