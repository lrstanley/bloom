// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
)

func TestGo(t *testing.T) {
	t.Parallel()
	browse(t, 110, 14, New(project()).At("code/bloom"), func(d *desk) {
		if got := d.cursor(); got != "code/bloom/fx" {
			t.Fatalf("starts on %q", got)
		}
		d.shows("steep/", "fade.go") // the parent, and what's in fx
		d.press("down", "right")
		if got := d.m.Dir(); got != "code/bloom/layer" {
			t.Fatalf("right went to %q", got)
		}
		if got := last[GoMsg](d).Dir; got != "code/bloom/layer" {
			t.Errorf("sent that it went to %q", got)
		}
		if got := d.cursor(); got != "code/bloom/layer/layer.go" {
			t.Errorf("the cursor is on %q", got)
		}
		d.shows("type Layer struct {")

		// Up lands on the directory it came from, and back on where it was.
		d.press("down", "left")
		if d.m.Dir() != "code/bloom" || d.cursor() != "code/bloom/layer" {
			t.Errorf("left went to %q, on %q", d.m.Dir(), d.cursor())
		}
		d.press("enter")
		if got := d.cursor(); got != "code/bloom/layer/stack.go" {
			t.Errorf("back on %q", got)
		}
		d.press("backspace", "backspace", "backspace")
		if d.m.Dir() != "." || d.cursor() != "code" {
			t.Errorf("went up to %q, on %q", d.m.Dir(), d.cursor())
		}
		d.press("left") // there's nothing above the root
		if d.m.Dir() != "." {
			t.Errorf("left the root for %q", d.m.Dir())
		}
	})
}

func TestStaysInside(t *testing.T) {
	t.Parallel()
	browse(t, 80, 14, New(project()).At("../../code"), func(d *desk) {
		if got := d.m.Dir(); got != "code" {
			t.Errorf("starts in %q", got)
		}
		for p, want := range map[string]string{
			"../..": ".", "/code/../..": ".", "code/./bloom/": "code/bloom", "/": ".", "": ".", "/code": "code",
		} {
			d.run(d.m.Go(p))
			if got := d.m.Dir(); got != want {
				t.Errorf("Go(%q) went to %q, want %q", p, got, want)
			}
		}
	})
}

func TestMouse(t *testing.T) {
	t.Parallel()
	browse(t, 110, 14, New(project()).At("code/bloom"), func(d *desk) {
		d.click("layer/")
		if d.m.Dir() != "code/bloom" || d.cursor() != "code/bloom/layer" {
			t.Fatalf("a click went to %q, on %q", d.m.Dir(), d.cursor())
		}
		d.click("stack.go") // in the preview of layer
		if d.cursor() != "code/bloom/layer/stack.go" {
			t.Fatalf("a click in the preview went to %q", d.cursor())
		}
		d.shows("type Stack")
		d.click("fx/") // in the parent
		if d.m.Dir() != "code/bloom/fx" {
			t.Fatalf("a click in the parent went to %q", d.m.Dir())
		}
		d.click("code")
		if d.m.Dir() != "code" || d.cursor() != "code/bloom" {
			t.Fatalf("a crumb went to %q, on %q", d.m.Dir(), d.cursor())
		}
		d.click("steep/")
		d.click("steep/")
		if d.m.Dir() != "code/steep" {
			t.Errorf("a double click went to %q", d.m.Dir())
		}
		d.click("hidden off")
		d.shows("hidden on")
	})
}

func TestPick(t *testing.T) {
	t.Parallel()
	pick := func(p Picks, keys ...string) (got string) {
		browse(t, 60, 14, New(project()).At("code/bloom").Look(Single).Picks(p), func(d *desk) {
			d.press(keys...)
			for _, msg := range d.sent {
				if msg, ok := msg.(PickMsg); ok {
					got = paths(msg.Entries)
				}
			}
		})
		return got
	}
	for _, tt := range []struct {
		picks Picks
		keys  string
		want  string
	}{
		{Files, "o", ""}, // a directory
		{Files, "down down enter", "code/bloom/go.mod"},
		{Files, "down down o", "code/bloom/go.mod"},
		{Files, "O", ""},
		{Dirs, "o", "code/bloom/fx"},
		{Dirs, "down enter O", "code/bloom/layer"},
		{Dirs, "down down o", ""}, // a file
		{Any, "o", "code/bloom/fx"},
		{Any, "down down o", "code/bloom/go.mod"},
		{Any, "O", "code/bloom"},
	} {
		if got := pick(tt.picks, strings.Fields(tt.keys)...); got != tt.want {
			t.Errorf("%v: %s picked %q, want %q", tt.picks, tt.keys, got, tt.want)
		}
	}
}

func TestMarks(t *testing.T) {
	t.Parallel()
	fsys := project()
	browse(t, 90, 14, New(fsys).At("code/bloom").Multiple(true), func(d *desk) {
		d.press("space") // a directory, which can't be picked
		if got := paths(d.m.Marked()); got != "" {
			t.Fatalf("marked %q", got)
		}
		d.press("down", "down", "space")
		if got := paths(last[MarkMsg](d).Entries); got != "code/bloom/go.mod" {
			t.Fatalf("sent that %q are marked", got)
		}
		d.press("up", "enter", "space")
		d.shows("2 selected · 78 B")
		d.press("left")
		d.shows("1 marked", "■")
		// Filtering, or hiding files, leaves the marks as they are.
		d.press("/")
		d.write("logo")
		d.press("enter", "space", "esc")
		if got, want := paths(d.m.Marked()), "code/bloom/go.mod code/bloom/layer/layer.go code/bloom/logo.png"; got != want {
			t.Fatalf("marked %q, want %q", got, want)
		}
		d.press("o")
		if got := last[PickMsg](d); len(got.Entries) != 3 || got.Dir != "code/bloom" {
			t.Errorf("picked %q in %q", paths(got.Entries), got.Dir)
		}

		// The mark of a file goes with it.
		delete(fsys, "code/bloom/go.mod")
		d.press("r")
		if got, want := paths(last[MarkMsg](d).Entries), "code/bloom/layer/layer.go code/bloom/logo.png"; got != want {
			t.Errorf("after a refresh, %q are marked, want %q", got, want)
		}
		d.press("esc")
		if got := paths(d.m.Marked()); got != "" {
			t.Errorf("esc left %q marked", got)
		}
	})
}

func TestShown(t *testing.T) {
	t.Parallel()
	browse(t, 110, 14, New(project()).At("code/bloom").Glob("*.MD", "*.go"), func(d *desk) {
		d.shows("README.md", "fx/", "*.md *.go")
		d.hides("go.mod", ".env")
		d.m.Glob()
		d.shows("go.mod")
		d.press(".")
		d.shows(".env", "hidden on")
		d.m.Reject(func(e Entry) string {
			if e.Size > 20 {
				return "too large"
			}
			return ""
		})
		d.shows("too large")
		d.run(d.m.Reveal("code/bloom/README.md"))
		d.sent = nil
		d.press("enter", "o")
		if len(d.sent) > 0 {
			t.Errorf("a rejected file sent %v", d.sent)
		}
	})
}

func TestReveal(t *testing.T) {
	t.Parallel()
	browse(t, 110, 14, New(project()), func(d *desk) {
		d.run(d.m.Reveal("code/bloom/.env"))
		if d.cursor() != "code/bloom/.env" || d.m.skip.Has(walk.Hidden) {
			t.Errorf("revealed %q", d.cursor())
		}
		d.run(d.m.Reveal("code/bloom/layer/gone.go"))
		if d.cursor() != "code/bloom/layer/layer.go" {
			t.Errorf("a file that's gone revealed %q", d.cursor())
		}
	})
}

func TestSkip(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		".gitignore":     file("/dist\n*.log\n"),
		".gitattributes": file("*.lock linguist-generated\n"),
		"api.go":         file("// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage api\n"),
		"go.lock":        file("one\n"),
		"main.go":        file("package main\n"),
		"run.log":        file("started\n"),
		"dist/app.js":    file("app()\n"),
		"logs/old.log":   file("stopped\n"),
	}
	browse(t, 130, 14, New(fsys), func(d *desk) {
		d.shows("main.go", "api.go", "go.lock", ". hidden off", "i ignored off", "I generated on")
		d.hides("dist/", "run.log", ".gitignore")
		d.press("i")
		d.shows("dist/", "run.log", "ignored on")
		d.press("I")
		d.shows("main.go", "generated off")
		d.hides("api.go", "go.lock")
		d.press("I", "i")
		d.shows("api.go", "go.lock")
		d.hides("dist/", "run.log")

		d.run(d.m.Go("logs"))
		d.shows("Only ignored files", "i shows them")
		d.run(d.m.Go("dist")) // going into a directory shows what's in it
		d.shows("app.js")

		d.run(d.m.Reveal("run.log"))
		if d.cursor() != "run.log" || d.m.Skips() != walk.Hidden {
			t.Errorf("revealed %q, and leaves out %v", d.cursor(), d.m.Skips())
		}
		d.m.Skip(usual | generated)
		d.run(d.m.Reveal("api.go"))
		if d.cursor() != "api.go" || d.m.Skips() != usual|walk.Attributes {
			t.Errorf("revealed %q, and leaves out %v", d.cursor(), d.m.Skips())
		}
	})
}

func TestJumpSkips(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		".gitignore":  file("/dist\n"),
		"a/main.go":   file("package main\n"),
		"a/api.go":    file("// Code generated by a tool. DO NOT EDIT.\n"),
		"dist/app.js": file("app()\n"),
	}
	browse(t, 110, 14, New(fsys), func(d *desk) {
		d.press("z")
		d.shows("main.go", "api.go")
		d.hides("app.js")
		d.press("esc", "i", "I", "z")
		d.shows("main.go", "app.js")
		d.hides("api.go")
	})
}

func TestTree(t *testing.T) {
	t.Parallel()
	browse(t, 90, 14, New(project()).At("code").Look(Tree).Multiple(true), func(d *desk) {
		d.press("right")
		d.shows("layer/", "go.mod")
		d.press("down", "down", "right", "down", "space")
		if got := d.cursor(); got != "code/bloom/layer/layer.go" {
			t.Fatalf("on %q:\n%s", got, d.view())
		}
		d.shows("package layer", "1 selected")
		d.press("left", "left") // to layer, and collapse it
		d.shows("1 marked")
		d.press("backspace")
		if d.m.Dir() != "." {
			t.Errorf("backspace went to %q", d.m.Dir())
		}
		if d.cursor() != "code" {
			t.Errorf("on %q", d.cursor())
		}
	})
}

// The parent is read when it comes on screen, and what isn't on screen is
// forgotten.
func TestLookChanges(t *testing.T) {
	t.Parallel()
	browse(t, 110, 14, New(project()).At("code/bloom").Look(Tree), func(d *desk) {
		d.hides("steep/")
		d.press("t") // any message
		d.m.Look(Miller)
		d.press("t")
		d.shows("steep/", "fade.go")
		d.press("down", "enter", "left", "left", "up")
		d.press("down")
		for dir := range d.m.dirs {
			if !within(dir, d.m.dir) && dir != "code/steep" {
				t.Errorf("%s is still kept", dir)
			}
		}
	})
}

// The preview of a directory follows what shows.
func TestPreviewDir(t *testing.T) {
	t.Parallel()
	browse(t, 90, 14, New(project()).At("code"), func(d *desk) {
		d.shows("README.md")
		d.hides(".env")
		d.press(".")
		d.shows(".env")
		d.press(".")
		d.hides(".env")
		d.m.Glob("*.mod")
		d.shows("go.mod")
		d.hides("README.md")
	})
}

// A file that was made after its directory was read can be revealed.
func TestRevealNew(t *testing.T) {
	t.Parallel()
	fsys := project()
	browse(t, 90, 14, New(fsys).At("code/bloom/layer"), func(d *desk) {
		d.press("end")
		fsys["code/bloom/layer/new.go"] = file("package layer\n")
		d.run(d.m.Reveal("code/bloom/layer/new.go"))
		if got := d.cursor(); got != "code/bloom/layer/new.go" {
			t.Errorf("on %q", got)
		}
	})
}

// Going up puts the cursor on the directory that leads back, whatever its name.
func TestUpFromDots(t *testing.T) {
	t.Parallel()
	browse(t, 90, 14, New(fstest.MapFS{"a./b/d": file(""), "a./c/d": file("")}).At("a./c"), func(d *desk) {
		d.press("left")
		if got := d.cursor(); got != "a./c" {
			t.Errorf("on %q", got)
		}
	})
}

// Moving past a directory in a tree doesn't change its row, and one that was
// forgotten meanwhile is collapsed.
func TestTreeRows(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"a/one": file(""), "b": {Mode: fs.ModeDir | 0o755}, "c/two": file(""), "z": file(""),
	}
	browse(t, 90, 14, New(fsys).Look(Tree), func(d *desk) {
		d.press("down", "down", "up", "up")
		if _, at, _ := d.m.rows.Cursor(); at != "a" || d.m.rows.Collection().Len() != 4 {
			t.Fatalf("on %q of %d", at, d.m.rows.Collection().Len())
		}
		if it := d.m.rows.Source().Item(1); !it.Lazy {
			t.Errorf("resting on b changed it to %+v", it)
		}
		d.press("right")
		d.shows("one")
		d.press("down", "down", "right") // b, which is empty
		if it := d.m.rows.Source().Item(1); it.Lazy || it.Icon == "" {
			t.Errorf("an empty directory is %+v", it)
		}

		// What's read again while a branch is collapsed shows once it's expanded.
		d.press("home", "left", "down")
		fsys["a/three"] = file("")
		d.press("up", "right")
		d.shows("three")

		d.m.Look(Miller)
		d.press("down", "down")
		d.m.Look(Tree)
		d.press("up")
		if d.m.rows.Expanded("a") {
			t.Error("a is expanded, with nothing in it")
		}
		d.press("home", "right")
		d.shows("three")
	})
}

func TestJump(t *testing.T) {
	t.Parallel()
	browse(t, 90, 14, New(project()).At("code"), func(d *desk) {
		d.press("z")
		d.shows("bloom/fx/slide.go", "steep/", "Find a path", "  13")
		d.hides(".env", "notes.txt")
		d.write("layst")
		d.press("enter")
		if d.cursor() != "code/bloom/layer/stack.go" {
			t.Fatalf("jumped to %q", d.cursor())
		}
		d.press("z", "esc")
		if d.m.jump != nil || d.m.Dir() != "code/bloom/layer" {
			t.Error("esc didn't close the jump where it was")
		}
		d.shows("type Stack") // the preview is back
		d.m.Glob("*.mod").Picks(Dirs)
		d.run(d.m.Go("code"))
		d.press("z")
		d.hides("go.mod")
		d.click("bloom/fx/")
		d.press("enter")
		if d.m.Dir() != "code/bloom/fx" {
			t.Errorf("jumped to %q", d.m.Dir())
		}
	})
}

func TestJumpAgain(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"files.jump-go": {"ctrl+g"}, "files.jump-close": {"ctrl+x"}})
	if err != nil {
		t.Fatal(err)
	}
	browse(t, 90, 14, New(project()).At("code/bloom").Rebind(km), func(d *desk) {
		// What the first jump still finds doesn't show in one opened right after it.
		d.update(keyPress("z"))
		d.update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
		if d.m.jump != nil {
			t.Fatal("ctrl+x didn't close the jump")
		}
		d.run(d.m.Go("code/steep"))
		d.press("z")
		if n := d.m.jump.Len(); n != 1 {
			t.Errorf("found %d paths below code/steep, want 1", n)
		}
		d.hides("layer")
		d.write("mod")
		d.press("esc", "enter") // neither is its key now
		if d.m.jump == nil {
			t.Fatal("esc or enter closed the jump")
		}
		d.send(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
		if d.m.jump != nil || d.cursor() != "code/steep/go.mod" {
			t.Errorf("jumped to %q", d.cursor())
		}
	})
}

// many is a directory with n files in each of its directories.
type many struct{ dirs, n int }

func (m many) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (m many) ReadDir(name string) ([]fs.DirEntry, error) {
	n, mode := m.n, fs.FileMode(0)
	if name == "." {
		n, mode = m.dirs, fs.ModeDir
	}
	out := make([]fs.DirEntry, n)
	for i := range out {
		out[i] = fs.FileInfoToDirEntry(manyInfo{fmt.Sprintf("%05d", i), mode})
	}
	return out, nil
}

type manyInfo struct {
	name string
	mode fs.FileMode
}

func (i manyInfo) Name() string      { return i.name }
func (manyInfo) Size() int64         { return 0 }
func (i manyInfo) Mode() fs.FileMode { return i.mode }
func (manyInfo) ModTime() time.Time  { return modified }
func (i manyInfo) IsDir() bool       { return i.mode.IsDir() }
func (manyInfo) Sys() any            { return nil }

func TestJumpMost(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		dirs, want int
		more       bool
	}{{19, 19 + 19*1000, false}, {30, 20_000, true}} {
		m := New(many{tt.dirs, 1000})
		m.most = 20_000
		browse(t, 90, 14, m, func(d *desk) {
			d.press("z")
			if n := d.m.jump.Len(); n != tt.want {
				t.Errorf("found %d paths, want %d", n, tt.want)
			}
			const text = "There are more paths"
			if got := strings.Contains(d.view(), text); got != tt.more {
				t.Errorf("saying that there are more: %v, want %v", got, tt.more)
			}
		})
	}
}

func TestBookmarks(t *testing.T) {
	t.Parallel()
	m := New(project()).Bookmarks(Bookmark{Path: "/code/bloom/fx/", Label: "Effects"}, Bookmark{Path: "code"})
	browse(t, 90, 14, m, func(d *desk) {
		d.press("b")
		d.shows("Effects", "Bookmark this directory")
		d.press("enter")
		if d.m.Dir() != "code/bloom/fx" {
			t.Fatalf("went to %q", d.m.Dir())
		}
		d.press("B")
		if got := last[BookmarkMsg](d).Bookmarks; len(got) != 1 || got[0].Path != "code" {
			t.Errorf("left with %v", got)
		}
		d.press("B")
		if got := last[BookmarkMsg](d).Bookmarks; len(got) != 2 || got[1].Path != "code/bloom/fx" {
			t.Errorf("left with %v", got)
		}
		d.click("★ bookmarks")
		d.shows("Remove this bookmark")
	})
}

func TestEmptyAndFailed(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"empty": {Mode: fs.ModeDir | 0o755}, "dots/.a": file(""), "gone": {Mode: fs.ModeSymlink, Data: []byte("nowhere")},
	}
	browse(t, 90, 14, New(broken{fsys, "locked"}), func(d *desk) {
		d.shows("Only hidden files", "broken link")
		d.press("enter")
		d.shows(". shows them")
		d.run(d.m.Go("empty"))
		d.shows("Empty directory")
		d.run(d.m.Go("locked"))
		d.shows("Can't be read", "permission denied")
		d.press("left")
		if d.m.Dir() != "." {
			t.Error("can't leave a directory that can't be read")
		}
		d.run(d.m.Go("dots/missing"))
		d.shows("not found")
	})
	browse(t, 90, 14, New(broken{fsys, "empty"}).Look(Tree), func(d *desk) {
		d.press("down", "right")
		d.shows("empty/  permission denied")
	})

	// It can be tried again, also after the browser forgot it.
	mended := &broken{fstest.MapFS{"a/one": file(""), "b": {Mode: fs.ModeDir | 0o755}}, "a"}
	browse(t, 90, 14, New(mended).Look(Tree), func(d *desk) {
		d.press("right")
		d.shows("a/  permission denied")
		d.m.Look(Miller)
		d.press("down", "up")
		d.m.Look(Tree)
		mended.dir = ""
		d.press("r")
		d.hides("permission denied")
		d.press("right")
		d.shows("one")

		mended.dir = "a"
		d.press("r")
		d.shows("permission denied")
		mended.dir = ""
		d.press("down", "r")
		d.hides("permission denied")
	})
}

// broken is a filesystem with a directory that can't be read.
type broken struct {
	fstest.MapFS

	dir string
}

func (b broken) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == b.dir {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return b.MapFS.ReadDir(name)
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	fsys := project()
	browse(t, 110, 14, New(fsys).At("code/bloom/layer"), func(d *desk) {
		d.press("down")
		fsys["code/bloom/layer/art.go"] = file("package layer\n")
		fsys["code/bloom/layer/stack.go"] = file("package other\n")
		d.run(d.m.Refresh())
		d.shows("art.go", "package other")
		if d.cursor() != "code/bloom/layer/stack.go" {
			t.Errorf("the cursor went to %q", d.cursor())
		}
	})
}

// slowDirs is a filesystem whose directories are read, and then wait for the
// gate to open before that's known. A nil gate is open.
type slowDirs struct {
	fstest.MapFS

	gate chan struct{}
}

func (s *slowDirs) ReadDir(name string) ([]fs.DirEntry, error) {
	des, err := s.MapFS.ReadDir(name)
	if s.gate != nil {
		<-s.gate
	}
	return des, err
}

func TestSlowReads(t *testing.T) {
	t.Parallel()
	fsys := &slowDirs{MapFS: fstest.MapFS{"a/one": file(""), "a/b/two": file(""), "z": file("")}}
	browse(t, 90, 14, New(fsys).Look(Tree), func(d *desk) {
		// A read that is going on may have missed the last change.
		fsys.gate = make(chan struct{})
		d.start(d.m.Refresh())
		synctest.Wait()
		fsys.MapFS["y"] = file("")
		d.start(d.m.Refresh())
		close(fsys.gate)
		d.wait()
		d.shows("○ y")

		// A branch that's collapsed before it's read isn't left loading.
		fsys.gate = make(chan struct{})
		d.update(keyPress("right"))
		synctest.Wait()
		d.update(keyPress("left"))
		close(fsys.gate)
		d.wait()
		if d.m.rows.Loading("a") || d.m.rows.Expanded("a") {
			t.Error("a is loading, or expanded")
		}
		// What's expanded inside it stays so.
		d.press("right", "down", "right")
		d.shows("two")
		d.press("up", "left", ".", "right")
		d.shows("two")
	})
}

// The size of what's marked is that of the files as they are now.
func TestMarkedSize(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a/one": file("12345"), "z": file("")}
	browse(t, 110, 14, New(fsys).At("a").Multiple(true), func(d *desk) {
		d.press("space", "left")
		d.shows("1 selected · 5 B")
		fsys["a/one"] = file("1234567890")
		d.press("down", "up")
		d.shows("1 selected · 10 B")
	})
}

func TestRebindAndOwnKeys(t *testing.T) {
	t.Parallel()
	var deleted string
	km, err := key.NewMap(map[string][]string{"files.hidden": {"ctrl+h"}, "files.up": {"u"}})
	if err != nil {
		t.Fatal(err)
	}
	m := New(project()).At("code/bloom").Rebind(km)
	m.Keys(key.Do(key.New("app.delete", "delete", "x"), func() tea.Cmd {
		e, _ := m.Cursor()
		deleted = e.Path
		return nil
	}))
	browse(t, 110, 14, m, func(d *desk) {
		d.shows("ctrl+h hidden off")
		d.press("x")
		if deleted != "code/bloom/fx" {
			t.Errorf("deleted %q", deleted)
		}
		d.press("u")
		if d.m.Dir() != "code" {
			t.Errorf("u went to %q", d.m.Dir())
		}
	})
}

func TestHandleKey(t *testing.T) {
	t.Parallel()
	browse(t, 90, 14, New(project()), func(d *desk) {
		for _, k := range []string{"enter", "enter", "/", "g", "o", ".", "enter", "z", "a", "esc", "b", "esc"} {
			cmd, used := d.m.HandleKey(keyPress(k), d.ui.Frame())
			if !used {
				t.Errorf("%s wasn't used", k)
			}
			d.run(cmd)
			d.draw()
		}
		if d.m.Dir() != "code/bloom" || d.cursor() != "code/bloom/go.mod" {
			t.Errorf("on %q", d.cursor())
		}
		if _, used := d.m.HandleKey(keyPress("w"), d.ui.Frame()); used {
			t.Error("w was used")
		}
	})
}

func TestBlurred(t *testing.T) {
	t.Parallel()
	browse(t, 90, 14, New(project()), func(d *desk) {
		d.m.Blur()
		d.press("enter")
		if d.m.Dir() != "." {
			t.Error("it takes keys while blurred")
		}
	})
}
