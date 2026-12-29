// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"strings"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/decode"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/media/picture"
	tea "charm.land/bubbletea/v2"
)

const (
	// previewAfter is how long the cursor rests on an entry before it's read,
	// so that moving past files doesn't read them all.
	previewAfter = 80 * time.Millisecond
	// previewFor is how long making a preview can take.
	previewFor = 10 * time.Second
	// previewsAtOnce is how many files are read at once. A read that hangs, as
	// on a network that's gone, can't be stopped, and holds on to one of them.
	previewsAtOnce = 3
	// imageMax is how many pixels of an image's longer side are enough. A wide
	// pane has about as many. Images are only shrunk by powers of 2, so up to
	// twice as many are kept.
	imageMax = 2048
	// longLine is how many characters of a line show. Files made by programs
	// can be a single line.
	longLine = 2000
)

// Limits are how much of a file is read to preview it. They keep a file that is
// huge, or made to use up memory, from doing so.
type Limits struct {
	// Text is how many bytes of a text file show.
	Text int64
	// Image is the size in bytes of the largest image file that shows, and
	// Pixels how many pixels it can have. A small file can hold an image that
	// is enormous once it's decoded. The size is read before the rest is.
	Image  int64
	Pixels int64
}

// DefaultLimits returns 256 KiB of text, and images of up to 32 MiB and 25
// million pixels, which is enough for the photos of a 24-megapixel camera.
func DefaultLimits() Limits { return Limits{Text: 256 << 10, Image: 32 << 20, Pixels: 25_000_000} }

// Preview is what [Model.Previewer] shows of a file. It shows the image if
// there is one, and otherwise the text.
type Preview struct {
	// Text is the file's text. It can have styles, for example those of a
	// syntax highlighter. Other escape sequences are taken out. Text from the
	// file itself should go through [Clean] first.
	Text string
	// Image is drawn as large as fits, but a small one stays small. How sharp it
	// is depends on the terminal (see [bloom.Picture]).
	// Don't change it once it's returned.
	Image image.Image
	// Note is a line about the file, such as "12 files, 3 MB unpacked". It goes
	// under the text, or with the size and date if there is nothing else.
	Note string
}

func (p *Preview) empty() bool { return p.Text == "" && p.Image == nil && p.Note == "" }

// preview is the state of the preview pane.
type preview struct {
	entry Entry
	on    bool               // whether there's an entry to preview
	stale bool               // whether to read it again though it's the same
	seq   int                // tells its messages from those of the ones before
	stop  context.CancelFunc // stops reading it, while it's being read

	slow   bool // whether to say that it's reading
	hidden bool // whether the contents are concealed
	forced bool // whether the user asked to see them
	note   string
	img    *picture.Picture
	buf    *bloom.Buffer
	pos    bloom.ViewportPos
}

type (
	previewTickMsg struct {
		id  bloom.ID
		seq int
	}
	// previewSlowMsg comes when reading has taken a while.
	previewSlowMsg struct {
		id  bloom.ID
		seq int
	}
	previewMsg struct {
		id  bloom.ID
		seq int
		buf *bloom.Buffer
		img image.Image
		// note is what there is to say about the file, or why it has no preview.
		note string
	}
)

// follow previews the entry under the cursor, if it isn't the one previewed.
// Nothing is read while f, the frame on screen, has no preview pane.
func (m *Model) follow(f *bloom.Frame) tea.Cmd {
	e, ok := m.Cursor()
	if !ok || m.jump != nil || !m.paneShown(f) {
		if m.pv.on {
			m.dropPreview()
		}
		return nil
	}
	if m.pv.on && !m.pv.stale && m.pv.entry.same(&e) {
		return nil
	}
	was := m.pv
	m.dropPreview()
	m.pv.on, m.pv.entry = true, e
	if was.on && was.entry.Path == e.Path {
		m.pv.pos, m.pv.forced = was.pos, was.forced // the same file, which has changed
	}
	switch {
	case e.Err != "":
		return nil
	case e.IsDir():
		m.prune(e.Path)
		m.showChild()
		m.child.Collection().Home()
	case !e.Mode.IsRegular():
		// Opening a pipe waits for a program to write to it, and opening
		// a device can do anything.
		m.pv.note = kind(e.Mode)
		return nil
	case !m.pv.forced && m.conceal != nil && m.conceal(e):
		m.pv.hidden = true
		return nil
	}
	msg := previewTickMsg{m.id, m.pv.seq}
	return tea.Tick(previewAfter, func(time.Time) tea.Msg { return msg })
}

func (m *Model) paneShown(f *bloom.Frame) bool {
	if f == nil {
		return false
	}
	_, ok := f.Rect(m.paneID())
	return ok
}

// refollow has the preview made again, at the next Update.
func (m *Model) refollow() { m.pv.stale = true }

// dropPreview forgets what the preview shows, and stops reading it.
func (m *Model) dropPreview() {
	if m.pv.stop != nil {
		m.pv.stop()
	}
	m.pv = preview{seq: m.pv.seq + 1}
}

// ShowContents previews the file under the cursor even if its contents are
// concealed (see [Model.Conceal]), until the cursor leaves it.
func (m *Model) ShowContents() tea.Cmd {
	if !m.pv.hidden {
		return nil
	}
	m.pv.hidden, m.pv.forced = false, true
	return m.preview()
}

// preview reads the entry the preview is for.
func (m *Model) preview() tea.Cmd {
	if m.pv.entry.IsDir() {
		return m.read(m.pv.entry.Path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), previewFor)
	m.pv.stop = cancel
	id, seq, e := m.id, m.pv.seq, m.pv.entry
	ld := loader{fsys: m.fsys, limits: m.limits, custom: m.previewer, highlight: m.highlight}
	slots := m.slots
	return tea.Batch(func() tea.Msg {
		defer cancel()
		msg := ld.run(ctx, slots, e)
		msg.id, msg.seq = id, seq
		return msg
	}, tea.Tick(slowAfter, func(time.Time) tea.Msg { return previewSlowMsg{id, seq} }))
}

// previewed shows the preview that was read.
func (m *Model) previewed(msg previewMsg) {
	m.pv.slow, m.pv.stop = false, nil
	m.pv.buf, m.pv.note = msg.buf, msg.note
	if msg.img != nil {
		m.pv.img = picture.New(msg.img)
	}
}

// scrollPreview moves the preview half a pane down, or up if dir is negative.
func (m *Model) scrollPreview(dir int) tea.Cmd {
	if m.frame == nil {
		return nil
	}
	if v, ok := m.frame().Viewport(m.textID()); ok {
		if m.pv.pos = v.HalfPageDown(); dir < 0 {
			m.pv.pos = v.HalfPageUp()
		}
	}
	return nil
}

// loader makes previews, outside the program's Update. It has copies of the
// model's options, which can change meanwhile.
type loader struct {
	fsys      fs.FS
	limits    Limits
	custom    func(ctx context.Context, e Entry) (Preview, error)
	highlight func(name, text string) string
}

// run makes the preview of e, in one of slots. When ctx ends, it returns even
// if a read of the file doesn't. The read keeps its slot until it does.
func (l *loader) run(ctx context.Context, slots chan struct{}, e Entry) previewMsg {
	msg, err := decode.Guard(ctx, slots, func() (previewMsg, error) { return l.make(ctx, e), nil })
	if err != nil {
		return failed(err)
	}
	return msg
}

// failed returns a preview that says why there is none.
func failed(err error) previewMsg {
	if errors.Is(err, decode.ErrPanicked) {
		return previewMsg{note: "can't be previewed"}
	}
	return previewMsg{note: safe.Reason(err)}
}

func (l *loader) make(ctx context.Context, e Entry) previewMsg {
	var p Preview
	var err error
	if l.custom != nil {
		p, err = l.custom(ctx, e)
	}
	if err == nil && p.empty() {
		p, err = l.builtin(ctx, e)
	}
	if err != nil {
		return failed(err)
	}
	msg := previewMsg{note: Clean(p.Note)}
	switch {
	case p.Image != nil:
		// All of a photo would take a lot of memory.
		msg.img = decode.Shrink(p.Image, decode.Factor(p.Image.Bounds().Size(), image.Pt(imageMax, imageMax), false))
	case p.Text != "":
		msg.buf = bloom.NewBuffer(p.Text)
	}
	return msg
}

// builtin previews the text and images that the petal knows.
func (l *loader) builtin(ctx context.Context, e Entry) (Preview, error) {
	f, err := l.fsys.Open(e.Path)
	if err != nil {
		return Preview{}, err
	}
	defer f.Close()
	// The entry was listed a while ago. Look at what was opened instead.
	info, err := f.Stat()
	if err != nil {
		return Preview{}, err
	}
	if !info.Mode().IsRegular() {
		return Preview{Note: kind(info.Mode())}, nil
	}

	r := decode.NewReader(ctx, f)
	head, err := io.ReadAll(io.LimitReader(r, max(l.limits.Text+1, decode.HeadSize)))
	if err != nil {
		return Preview{}, err
	}
	if h, is := decode.HeaderOf(head); is {
		return l.image(ctx, h, io.MultiReader(bytes.NewReader(head), r), info.Size())
	}
	var note string
	if int64(len(head)) > l.limits.Text {
		head = head[:l.limits.Text]
		note = "first " + feedback.Bytes(float64(len(head)))
	}
	text, ok := textOf(head)
	switch {
	case !ok:
		return Preview{Note: "binary file"}, nil
	case text == "":
		return Preview{Note: "empty file"}, nil
	}
	if l.highlight != nil {
		text = l.highlight(e.Name, text)
	}
	return Preview{Text: text, Note: note}, nil
}

// image decodes the image with header h, unless it's larger than the limits.
func (l *loader) image(ctx context.Context, h decode.Header, r io.Reader, size int64) (Preview, error) {
	note := fmt.Sprintf("%d × %d %s", h.Width, h.Height, h.Format)
	img, err := h.Decode(ctx, r, size, decode.Limits{Bytes: l.limits.Image, Pixels: l.limits.Pixels})
	switch {
	case errors.Is(err, decode.ErrTooLarge):
		return Preview{Note: note + ", too large to preview"}, nil
	case errors.Is(err, decode.ErrDamaged):
		return Preview{Note: note + ", damaged"}, nil
	case err != nil:
		return Preview{}, err
	}
	return Preview{Image: img, Note: note}, nil
}

// textOf returns b as text that is safe to show, and whether b is text at all.
// It can end in the middle of a character, where the file was cut.
func textOf(b []byte) (string, bool) {
	b = bytes.TrimPrefix(b, []byte("\ufeff"))
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if c := b[len(b)-i]; utf8.RuneStart(c) {
			if !utf8.FullRune(b[len(b)-i:]) {
				b = b[:len(b)-i]
			}
			break
		}
	}
	if bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return "", false
	}
	text := strings.TrimSuffix(safe.Lines(string(b)), "\n")
	if longest(text) <= longLine {
		return text, true
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		n := 0
		for at := range line {
			n++
			if n > longLine {
				lines[i] = line[:at] + "…"
				break
			}
		}
	}
	return strings.Join(lines, "\n"), true
}

// longest returns how many bytes the longest line of s has.
func longest(s string) int {
	n := 0
	for line := range strings.Lines(s) {
		n = max(n, len(line))
	}
	return n
}
