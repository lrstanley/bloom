// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"io/fs"
	"path"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/decode"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
)

const (
	// lookAfter is how long after a message a loader looks for pictures that came
	// into sight. Scrolling past pictures therefore doesn't read them all.
	lookAfter = 50 * time.Millisecond
	// readFor is how long reading a picture can take.
	readFor = 10 * time.Second
	// readsAtOnce is how many pictures are read at once. A read that hangs, as on
	// a network that's gone, can't be stopped, and holds on to one of them.
	readsAtOnce = 3
	// keepPixels is how large an image can be to stay in memory after a viewer has
	// shown it.
	keepPixels = 1 << 20
)

// Limits are how large an image that a [Loader] reads can be. They keep a file
// that is huge, or made to use up memory, from doing so.
type Limits struct {
	// Bytes is the size of the file, and Pixels how many pixels it can have. A
	// small file can hold an image that is enormous once it's decoded. The size is
	// read before the rest is.
	Bytes, Pixels int64
}

// DefaultLimits returns 64 MiB and 50 million pixels.
func DefaultLimits() Limits { return Limits{Bytes: 64 << 20, Pixels: 50_000_000} }

var (
	errNotImage = errors.New("not an image")
	errNotFile  = errors.New("not a file")
	errEmpty    = errors.New("there's no image")
)

// Loader reads pictures once they're in sight, outside the program's Update, and
// a few at a time. An image that's much larger than where it shows is kept at a
// smaller size, and read again if it's shown larger. Make one with [NewLoader],
// and give its [Loader.Update] every message.
type Loader struct {
	fsys   fs.FS
	limits Limits
	slots  chan struct{} // held by the reads that run, also by those that hang

	partial int        // how many pictures aren't read, or not at their full size
	seen    []*Picture // those of them that were laid out since the last look
	spare   []*Picture // read in full for a viewer that has moved on
	reading int
	looking bool // a lookMsg is on its way
}

type (
	// lookMsg has a loader look for pictures in sight, once the frame has been
	// drawn that shows what the messages before it did.
	lookMsg struct{ l *Loader }

	readMsg struct {
		l   *Loader
		p   *Picture
		seq int
		out result
		err error
	}
	// result is an image that was read, whose sides are a factor-th of size.
	result struct {
		img    image.Image
		size   image.Point
		factor int
	}
)

// QuietMsg implements [bloom.QuietMsg]. The frame that a Root would schedule for
// a lookMsg would have the loader look again, and so on.
func (lookMsg) QuietMsg() {}

// NewLoader returns a loader of the images in fsys. PNG, JPEG and GIF files work.
// Others do if the program imports their decoder for the image package.
func NewLoader(fsys fs.FS) *Loader {
	return &Loader{fsys: fsys, limits: DefaultLimits(), slots: make(chan struct{}, readsAtOnce)}
}

// Limits sets how large an image that [Loader.Open] reads can be. The default is
// [DefaultLimits]. What's given to [Loader.Load] has to set limits of its own.
func (l *Loader) Limits(lim Limits) *Loader { l.limits = lim; return l }

// Open returns a picture of the image file called name. The file is read once
// the picture is in sight. If that fails, the picture says why, as does
// [Picture.Err].
//
// The name is also the picture's [Picture.Alt] text, until that's set.
func (l *Loader) Open(name string) *Picture {
	return l.Load(func(ctx context.Context) (image.Image, error) {
		return open(ctx, l.fsys, name, l.limits)
	}).Alt(safe.Line(path.Base(name)))
}

// Load returns a picture that load makes once it's in sight, for example by
// downloading it. load runs outside the program's Update, so it can't use what
// the program changes there. It should return when ctx ends, and it can run
// again to show the picture larger. If it reads what others made, it should limit
// how many bytes and pixels it takes.
func (l *Loader) Load(load func(ctx context.Context) (image.Image, error)) *Picture {
	p := New(nil)
	p.loader, p.read = l, load
	l.count(p)
	return p
}

// Update reads the pictures that came into sight, and reports whether it used
// msg. f is the frame on screen, from [bloom.Root.Frame]. Pass it every message.
func (l *Loader) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case lookMsg:
		// Every loader ignores those of the others, or they'd go on forever.
		if msg.l != l {
			return nil, false
		}
		l.looking = false
		return l.look(f), true
	case readMsg:
		if msg.l == l {
			l.done(msg)
			return tea.Batch(l.look(f), l.lookLater()), true
		}
	}
	return l.lookLater(), false
}

// lookLater has the loader look for pictures in sight, soon.
func (l *Loader) lookLater() tea.Cmd {
	if l.looking || l.partial == 0 {
		return nil
	}
	l.looking = true
	return tea.Tick(lookAfter, func(time.Time) tea.Msg { return lookMsg{l} })
}

// laid notes that p was laid out, and isn't read as far as it could be.
func (l *Loader) laid(p *Picture) {
	if !slices.Contains(l.seen, p) {
		l.seen = append(l.seen, p)
	}
}

// look reads as many as it can of the pictures that were in sight in f.
func (l *Loader) look(f *bloom.Frame) tea.Cmd {
	var cmds []tea.Cmd
	for _, p := range l.seen {
		var inSight []want
		for _, w := range p.wants {
			// It can have been read since it was laid out.
			if _, ok := f.Rect(w.id); ok && p.lacks(w) {
				inSight = append(inSight, w)
			}
		}
		p.wants = p.wants[:0]
		if len(inSight) > 0 && !p.reading && l.reading < readsAtOnce {
			cmds = append(cmds, l.start(p, inSight))
		}
	}
	clear(l.seen)
	l.seen = l.seen[:0]
	l.spare = slices.DeleteFunc(l.spare, func(p *Picture) bool {
		if p.read == nil {
			return true // it was given another image meanwhile
		}
		if p.factor == 0 && !p.inSight(f) {
			p.img = nil
		}
		return p.factor != 0 || p.img == nil
	})
	return tea.Batch(cmds...)
}

// start reads p, as large as it has to be for wants.
func (l *Loader) start(p *Picture, wants []want) tea.Cmd {
	l.reading++
	p.reading = true
	read, slots, seq := p.read, l.slots, p.seq
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readFor)
		defer cancel()
		out, err := decode.Guard(ctx, slots, func() (result, error) {
			img, err := read(ctx)
			if err != nil {
				return result{}, err
			}
			if img == nil || img.Bounds().Empty() {
				return result{}, errEmpty
			}
			size, factor := img.Bounds().Size(), 0
			for _, w := range wants {
				if by := decode.Factor(size, w.box, w.cover); factor == 0 || by < factor {
					factor = by
				}
			}
			return result{decode.Shrink(img, factor), size, factor}, nil
		})
		return readMsg{l, p, seq, out, err}
	}
}

// done shows the picture that was read, or why it couldn't be.
func (l *Loader) done(msg readMsg) {
	p := msg.p
	l.reading--
	p.reading = false
	if msg.seq != p.seq {
		return // it was reloaded, or given another image, meanwhile
	}
	if p.err = msg.err; p.err == nil {
		p.img, p.size, p.factor = msg.out.img, msg.out.size, msg.out.factor
	}
	l.count(p)
}

// release lets go of an image that was read in full for a viewer, which would add
// up over many of them. If p is in sight elsewhere, the image stays until it has
// been read again at the size it needs there.
func (l *Loader) release(p *Picture) {
	if p.reading {
		p.seq++ // it can be reading all of it
	}
	if p.read == nil || p.err != nil || p.img == nil || p.img.Bounds().Size() != p.size || p.size.X*p.size.Y <= keepPixels {
		return
	}
	p.factor = 0
	l.spare = append(l.spare, p)
	l.count(p)
}

// count updates whether p is among the pictures that can still be read, or be
// read at a larger size.
func (l *Loader) count(p *Picture) {
	partial := p.read != nil && p.err == nil && p.factor != 1
	switch {
	case partial && !p.partial:
		l.partial++
	case !partial && p.partial:
		l.partial--
	}
	p.partial = partial
}

// reason returns err in a few words, as a sentence.
func reason(err error) string {
	text := safe.Reason(err)
	if r, n := utf8.DecodeRuneInString(text); n > 0 {
		return string(unicode.ToUpper(r)) + text[n:]
	}
	return "Can't be read"
}

// open reads an image file, and turns the image the right way up.
func open(ctx context.Context, fsys fs.FS, name string, lim Limits) (image.Image, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotFile
	}
	r := decode.NewReader(ctx, f)
	head, err := io.ReadAll(io.LimitReader(r, decode.HeadSize))
	if err != nil {
		return nil, err
	}
	h, ok := decode.HeaderOf(head)
	if !ok {
		return nil, errNotImage
	}
	return h.Decode(ctx, io.MultiReader(bytes.NewReader(head), r), info.Size(), decode.Limits(lim))
}
