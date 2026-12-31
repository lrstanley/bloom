// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
)

func init() { clip.Native = false }

func TestData(t *testing.T) {
	t.Parallel()

	fs, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	h := steep.NewHarness(t, newModel(fs), demo.Options("data", 84, 24, effects.Mouse())...)
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	keys := func(ms int, ks ...string) {
		for _, k := range ks {
			h.Key(k)
			beat(ms)
		}
	}
	typed := func(s string) {
		for _, r := range s {
			k := string(r)
			if r == ' ' {
				k = "space"
			}
			h.Key(k)
			beat(45)
		}
	}
	h.Wait(`▸ {"name": "ledger", …}`).Wait("q quit")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("start"))
	beat(800)

	// Objects fold with a click, or the keys. The path follows the cursor.
	h.Locate(reel.Contains(`{"name": "ledger"`)).LeftClick()
	h.Wait(`"replicas": 1`).Wait("path .services[1]")
	beat(600)
	keys(250, "down", "down", "down")
	h.Wait("path .services[1].image")
	h.Key("y").Wait("✓ copied path")
	beat(700)

	// The filter takes a path with a condition, and stays put while it's typed.
	h.Key("/").Wait("select(…) or text")
	beat(400)
	typed(".services[] | select(.replicas")
	h.Wait("not finished")
	typed(" > 1)")
	h.Wait("2 matches").WaitNot(`"ledger"`).WaitNot("✓ copied path")
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("filtered"))
	beat(900)
	keys(300, "enter", "space")
	h.Wait(`"image": "ghcr.io/acme/gateway:2.14.0"`)
	beat(700)

	// Or any text, in keys and values.
	keys(200, "esc", "/")
	typed("acme")
	h.Wait("3 matches")
	beat(700)
	keys(200, "esc")
	h.WaitNot("3 matches")

	// YAML keeps its anchors, and has a row for each document.
	h.Key("tab").Wait("apiVersion: apps/v1")
	beat(500)
	h.Key("/")
	typed("..resources")
	h.Wait("2 matches").Wait("resources: *small")
	beat(500)
	keys(250, "enter", "L")
	h.Wait("cpu: 500m").Wait("───────────────━━━━━━━━━━━━━────") // once the tabs' line has moved
	h.WaitSettle().AssertSnapshot(snapshot.WithSuffix("yaml"))
	beat(900)

	// A click on a part of the path goes there.
	h.Locate(reel.Contains(".template")).Hover()
	beat(400)
	h.Locate(reel.Contains(".template")).LeftClick()
	h.Wait("path doc 1 .spec.template ")
	beat(600)
	h.Key("esc").WaitNot("2 matches")

	// JSON Lines has a row for each too, and shows as YAML as well.
	h.Key("tab").Wait(`▸ {"at": "09:24:42", …}`)
	beat(400)
	h.Key("/")
	typed("select(.ms > 1000)")
	h.Wait("2 matches")
	beat(700)
	keys(400, "enter", "s")
	h.Wait("▸ --- at: 09:24:42 …")
	beat(700)

	h.Key("q")
	h.WaitFinished()
}

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{\n  \"a\": oops\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load([]string{bad}); err == nil || !strings.HasPrefix(err.Error(), "bad.json: line 2, column 8: ") {
		t.Errorf("got %v", err)
	}
	if _, err := load([]string{filepath.Join(dir, "none.yaml")}); err == nil {
		t.Error("a file that isn't there opens")
	}
}
