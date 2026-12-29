// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestSort(t *testing.T) {
	t.Parallel()
	dir := func(name string) Entry { return Entry{Name: name, Mode: fs.ModeDir} }
	es := []Entry{
		{Name: "file10", Size: 1, ModTime: time.Unix(3, 0)},
		{Name: "File9", Size: 5, ModTime: time.Unix(1, 0)},
		{Name: "file09", Size: 5, ModTime: time.Unix(2, 0)},
		dir("zoo"),
		{Name: "a"},
		dir("Bar"),
	}
	for _, tt := range []struct {
		name  string
		order func(a, b Entry) int
		want  string
	}{
		{"name", ByName, "Bar zoo a File9 file09 file10"},
		{"size", BySize, "Bar zoo File9 file09 file10 a"},
		{"time", ByTime, "Bar zoo file10 file09 File9 a"},
	} {
		got := slices.Clone(es)
		sorted(got, tt.order)
		names := make([]string, len(got))
		for i, e := range got {
			names[i] = e.Name
		}
		if s := strings.Join(names, " "); s != tt.want {
			t.Errorf("by %s: %s, want %s", tt.name, s, tt.want)
		}
	}
}

// odd is a filesystem that lists names it shouldn't.
type odd struct{ broken }

type oddEntry struct {
	fs.DirEntry

	name string
}

func (e oddEntry) Name() string { return e.name }

func (o odd) ReadDir(name string) ([]fs.DirEntry, error) {
	des, err := o.broken.ReadDir(name)
	for i, name := range []string{"..", "../../etc/passwd", "/etc", "caf\xe9"} {
		des = append(des, oddEntry{des[i%len(des)], name})
	}
	return des, err
}

func TestOddNames(t *testing.T) {
	t.Parallel()
	es, err := readDir(odd{broken{MapFS: project()}}, ".", ByName)
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, e := range es {
		if e.Err == "its name can't be used" {
			bad++
		} else if !fs.ValidPath(e.Path) || strings.Contains(e.Name, "/") {
			t.Errorf("%q can be used", e.Path)
		}
	}
	if bad != 4 {
		t.Errorf("%d names can't be used, want 4", bad)
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range []string{"plain", "a\x1b[31mred", "\u202egnp.exe", "caf\xe9", "a\r\nb\tc", "\u009b2J", "👩\u200d💻", "\ufeffx"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c := Clean(s)
		if ansi.Strip(c) != c || strings.ContainsAny(c, "\n\r\t\x1b\u202e") {
			t.Errorf("Clean(%q) = %q", s, c)
		}
		if Clean(c) != c {
			t.Errorf("Clean(%q) = %q, which isn't clean", s, c)
		}
	})
}

func TestClean(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"naïve 日本.txt":     "naïve 日本.txt",
		"👩\u200d💻":         "👩\u200d💻",
		"a\nb":             "a␊b",
		"\x1b]0;x\x07":     "␛]0;x␇",
		"x\u202egnp.exe":   "x<U+202E>gnp.exe",
		"pay\u200bpal":     "pay<U+200B>pal",
		"\u009b31m":        "<U+009B>31m",
		"caf\xe9":          "caf\ufffd",
		"\x7f":             "␡",
		"a\U000e0041b.txt": "a<U+E0041>b.txt",
	} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	if got := clean("a\r\n\tb\rc", true); got != "a\n\tb␍c" {
		t.Errorf("lines: %q", got)
	}
}

func TestSensitive(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]bool{
		".env": true, ".env.production": true, ".env.example": false, "prod.env": true, "app/server.PEM": true,
		".ssh/id_ed25519": true, ".ssh/id_ed25519.pub": false, ".ssh/config": false, "id_generator.go": false,
		"home/.docker/config.json": true, "config.json": false, ".bash_history": true, "main.go": false,
		".password-store/mail.gpg": true, "environment.md": false,
	} {
		if got := Sensitive(Entry{Path: p}); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
	if !Sensitive(Entry{Path: "readme.txt", Link: "../.env"}) {
		t.Error("a link to a secret isn't sensitive")
	}
}

func TestDisk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	d, at, err := DiskOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Path(at); got != dir {
		t.Errorf("Path(%q) = %q, want %q", at, got, dir)
	}
	if _, err = fs.Stat(d.FS(), at); err != nil {
		t.Error(err)
	}
	name, err := d.Name(string(d))
	if name != "." || err != nil {
		t.Errorf("the root is %q, %v", name, err)
	}
	if name, err = Disk(dir).Name(filepath.Dir(dir)); err == nil {
		t.Errorf("%q is on the disk", name)
	}
}

func TestGlobs(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		patterns, name string
		want           bool
	}{
		{"", "a.go", true},
		{"*.go", "A.GO", true},
		{"*.GO", "a.go", true},
		{"*.go *.mod", "go.mod", true},
		{"*.go", "a.rs", false},
		{"[", "[", true},
		{"[", "a", false},
	} {
		if got := newGlobs(strings.Fields(tt.patterns)).shows(tt.name); got != tt.want {
			t.Errorf("%q shows %q: %v", tt.patterns, tt.name, got)
		}
	}
	if _, _, ok := matcher("*.go")("layer/a.go", nil); !ok {
		t.Error("a pattern doesn't match a path by its last part")
	}
	if _, _, ok := matcher("lago")("layer/a.go", nil); !ok {
		t.Error("letters don't match a path")
	}
}
