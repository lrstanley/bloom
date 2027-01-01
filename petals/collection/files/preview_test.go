// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"bloomfx.dev/petals/internal/decode/decodetest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// spy records what is opened, and can stand in for some of the files.
type spy struct {
	fstest.MapFS

	mu     sync.Mutex
	opened []string
	open   func(name string) (f fs.File, ok bool, err error) // ok is false for the map's
}

func (s *spy) Open(name string) (fs.File, error) {
	s.mu.Lock()
	s.opened = append(s.opened, name)
	s.mu.Unlock()
	if s.open != nil {
		if f, ok, err := s.open(name); ok {
			return f, err
		}
	}
	return s.MapFS.Open(name)
}

// previews returns what the preview shows of data, in a file called name.
func previews(t *testing.T, m func(fsys fs.FS) *Model, name string, f *fstest.MapFile) (out string) {
	t.Helper()
	fsys := fstest.MapFS{name: f}
	browse(t, 60, 12, m(fsys), func(d *desk) {
		var b strings.Builder
		for l := range strings.Lines(d.view()) {
			if _, pane, ok := strings.Cut(l, "│"); ok {
				b.WriteString(pane)
			}
		}
		out = b.String()
	})
	return out
}

func TestPreviewContents(t *testing.T) {
	t.Parallel()
	small := func(fsys fs.FS) *Model { return New(fsys).Limits(Limits{Text: 100, Image: 1000, Pixels: 5000}) }
	bin := func(b string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(b), Mode: 0o644} }
	broken := decodetest.PNG(30, 30)
	broken = broken[:len(broken)-40]
	for name, tt := range map[string]struct {
		name string
		file *fstest.MapFile
		want string
	}{
		"text":           {"a.txt", file("one\ntwo\n"), "1 one"},
		"long text":      {"a.txt", file(strings.Repeat("abcdefghi\n", 20)), "first 100 B"},
		"escapes":        {"a.txt", file("x\x1b[2J\x1b]52;c;aGk=\x07y"), "x␛[2J␛]52;c;aGk=␇y"},
		"reordered":      {"a.txt", file("a\u202egnp.exe"), "a<U+202E>gnp.exe"},
		"empty":          {"a.txt", file(""), "empty file"},
		"binary":         {"a.txt", bin("a\x00b"), "binary file"},
		"not utf-8":      {"a.txt", bin("caf\xe9 au lait"), "binary file"},
		"image":          {"a.txt", bin(string(decodetest.PNG(30, 10))), "30 × 10 png"}, // whatever its name says
		"too many":       {"a.png", bin(string(decodetest.PNG(100, 100))), "100 × 100 png, too large"},
		"bomb":           {"a.png", bin(string(bomb(60_000, 60_000))), "60000 × 60000 png, too large"},
		"damaged":        {"a.png", bin(string(broken)), "damaged"},
		"pipe":           {"p", &fstest.MapFile{Mode: fs.ModeNamedPipe}, "named pipe"},
		"device":         {"p", &fstest.MapFile{Mode: fs.ModeDevice}, "device"},
		"secret by name": {"id_ed25519", file("KEY"), "This file may hold secrets"},
	} {
		if got := previews(t, small, tt.name, tt.file); !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q isn't in the preview:\n%s", name, tt.want, got)
		}
	}
}

// bomb returns the start of a PNG image that says it is w×h pixels.
func bomb(w, h uint32) []byte {
	head := append([]byte("IHDR"), make([]byte, 13)...)
	binary.BigEndian.PutUint32(head[4:], w)
	binary.BigEndian.PutUint32(head[8:], h)
	copy(head[12:], []byte{8, 6})
	out := append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 0, 13)
	out = append(out, head...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(head))
}

func TestPreviewReads(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"a.txt": file("a"), "b.txt": file("b"), "c.env": file("PASSWORD=c"), "d.txt": file("d"),
		"pipe": {Mode: fs.ModeNamedPipe},
	}
	fsys := &spy{MapFS: files}
	opened := func() []string {
		fsys.mu.Lock()
		defer fsys.mu.Unlock()
		out := fsys.opened
		fsys.opened = nil
		return out
	}
	browse(t, 80, 12, New(fsys), func(d *desk) {
		if got := opened(); !slices.Equal(got, []string{"a.txt"}) {
			t.Fatalf("opened %q first", got)
		}
		// Moving past a file doesn't open it.
		d.update(keyPress("down"))
		d.update(keyPress("down"))
		d.update(keyPress("down"))
		d.wait()
		if got := opened(); !slices.Equal(got, []string{"d.txt"}) {
			t.Errorf("moving to d opened %q", got)
		}
		// Nor does resting on a secret, or on a pipe.
		d.press("down", "up", "up")
		if got := opened(); !slices.Equal(got, []string{"d.txt"}) {
			t.Errorf("moving to c opened %q", got)
		}
		d.shows("v shows it")
		d.hides("PASSWORD")
		d.press("v")
		d.shows("PASSWORD=c")
		d.press("up", "down")
		d.hides("PASSWORD")

		opened()
		d.press("p", "up", "down", "up")
		if got := opened(); len(got) > 0 {
			t.Errorf("without a preview, it opened %q", got)
		}
		d.press("p")
		if got := opened(); !slices.Equal(got, []string{"b.txt"}) {
			t.Errorf("showing the preview opened %q", got)
		}
		d.w = 40
		d.send(tea.WindowSizeMsg{Width: 40, Height: 12})
		d.press("up")
		if got := opened(); len(got) > 0 {
			t.Errorf("with no room for a preview, it opened %q", got)
		}
	})
}

// slow is a file that isn't what it was listed as.
type slow struct {
	fs.File

	read func(p []byte) (int, error)
}

func (s slow) Read(p []byte) (int, error) { return s.read(p) }

func TestPreviewFails(t *testing.T) {
	t.Parallel()
	fsys := &spy{MapFS: fstest.MapFS{
		"denied": file("x"), "endless": file("x"), "panics": file("x"), "swapped": file("x"),
		"pipe-now": {Mode: fs.ModeNamedPipe},
	}}
	fsys.open = func(name string) (fs.File, bool, error) {
		switch name {
		case "denied":
			return nil, true, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
		case "swapped": // for a pipe, since it was listed
			f, err := fsys.MapFS.Open("pipe-now")
			return f, true, err
		case "endless":
			f, err := fsys.MapFS.Open(name)
			return slow{f, func(p []byte) (int, error) { return len(p), nil }}, true, err
		case "panics":
			f, err := fsys.MapFS.Open(name)
			return slow{f, func([]byte) (int, error) { panic("broken") }}, true, err
		}
		return nil, false, nil
	}
	browse(t, 90, 12, New(fsys), func(d *desk) {
		d.shows("permission denied")
		d.press("down")
		d.shows("binary file") // it stopped at the limit
		d.press("down")
		d.shows("can't be previewed")
		d.press("down", "down")
		d.shows("named pipe")
	})
}

// A read that hangs gives up, and doesn't keep the next file from being read.
func TestPreviewHangs(t *testing.T) {
	t.Parallel()
	fsys := &spy{MapFS: fstest.MapFS{"a": file("x"), "b": file("bee")}}
	fsys.open = func(name string) (fs.File, bool, error) {
		if name == "a" {
			time.Sleep(time.Hour)
		}
		return nil, false, nil
	}
	browse(t, 80, 12, New(fsys), func(d *desk) {
		d.shows("took too long to read")
		d.press("down")
		d.shows("bee")
		time.Sleep(2 * time.Hour) // let the read end
	})
}

func TestPreviewer(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a.zip": file("PK"), "b.txt": file("bee"), "c.txt": file("sea"), "d.key": file("dee")}
	var asked []string
	m := New(fsys).Previewer(func(_ context.Context, e Entry) (Preview, error) {
		asked = append(asked, e.Path)
		switch e.Path {
		case "a.zip":
			return Preview{Text: "12 files\x1b[2J", Note: "3 MB\x1b unpacked"}, nil
		case "c.txt":
			return Preview{}, errors.New("no sea")
		}
		return Preview{}, nil
	}).Highlight(func(name, text string) string {
		return lipgloss.NewStyle().Bold(true).Render(name + ":" + text)
	})
	browse(t, 80, 12, m, func(d *desk) {
		d.shows("1 12 files", "3 MB␛ unpacked")
		d.press("down")
		d.shows("b.txt:bee")
		d.press("down")
		d.shows("no sea")
		d.press("down")
		if want := []string{"a.zip", "b.txt", "c.txt"}; !slices.Equal(asked, want) {
			t.Errorf("asked for %q, want %q", asked, want)
		}
	})
}

func TestPreviewScrolls(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a.txt": file(strings.Repeat("line\n", 40)), "b.txt": file("b")}
	browse(t, 80, 12, New(fsys), func(d *desk) {
		d.press("J")
		d.shows("│ 6 line")
		d.press("J", "K")
		if got := d.m.pv.pos.Line; got != 5 {
			t.Errorf("at line %d", got)
		}
		fsys["a.txt"] = file(strings.Repeat("LINE\n", 41))
		d.run(d.m.Refresh())
		d.shows(" 6 LINE")
		d.press("down", "up")
		d.shows(" 1 LINE")
	})
}

// Images are drawn in half blocks, where there are colors for them.
func TestPreviewImage(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a.png": {Data: decodetest.PNG(24, 12), Mode: 0o644}}
	browse(t, 80, 12, New(fsys), func(d *desk) {
		d.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
		d.hides("▀")
		d.shows("24 × 12 png")
	})
	browseIn(t, tinted(), 80, 12, New(fsys), func(d *desk) {
		d.shows(strings.Repeat("▀", 24), "24 × 12 png")
	})
}

// A photo taken with the camera on its side shows upright, however little text
// is read of a file.
func TestPreviewPhoto(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a.jpg": {Data: decodetest.Photo(24, 12, 60000, decodetest.EXIF(binary.BigEndian, 6)), Mode: 0o644}}
	m := New(fsys).Limits(Limits{Text: 10, Image: 1 << 20, Pixels: 24 * 12})
	browseIn(t, tinted(), 80, 20, m, func(d *desk) {
		d.shows(strings.Repeat("▀", 12), "12 × 24 jpeg")
		d.hides(strings.Repeat("▀", 13))
	})
}

// A terminal that can draw images draws the preview.
func TestPreviewDrawnByTerminal(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a.png": {Data: decodetest.PNG(400, 200), Mode: 0o644}}
	browse(t, 80, 12, New(fsys), func(d *desk) {
		d.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
		imgs := d.ui.ViewSize(d.w, d.h, d.m).Images
		if len(imgs) != 1 || imgs[0].Width < 30 || imgs[0].Image.Bounds().Dx() != 400 {
			t.Errorf("it draws %+v", imgs)
		}
	})
}

// A browser of an [os.Root] doesn't leave it by a link.
func TestConfined(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(p, text string) {
		p = filepath.Join(dir, p)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	write("out/secret.txt", "outside")
	write("in/a.txt", "inside")
	for _, l := range [][2]string{{"../out/secret.txt", "in/leak"}, {"../out", "in/leaks"}, {"a.txt", "in/ok"}} {
		if err := os.Symlink(l[0], filepath.Join(dir, l[1])); err != nil {
			t.Skip(err)
		}
	}
	root, err := os.OpenRoot(filepath.Join(dir, "in"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	entries, err := readDir(root.FS(), ".", ByName, usual)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if leaks := strings.HasPrefix(e.Name, "leak"); leaks != (e.Err != "") {
			t.Errorf("%s: %q", e.Name, e.Err)
		}
		if e.Name == "ok" && (e.Link != "a.txt" || e.Size != int64(len("inside"))) {
			t.Errorf("ok is %+v", e)
		}
	}
	ld := loader{fsys: root.FS(), limits: DefaultLimits()}
	if _, err = ld.builtin(t.Context(), Entry{Path: "leak"}); err == nil {
		t.Error("it read a file outside the root")
	}
}
