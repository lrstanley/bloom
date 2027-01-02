// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package demo holds the helpers that the examples' tests share. The main
// one, [Options], returns the steep options for a tour, which is recorded
// when exporting is turned on. "task docs:demos", from the repository root,
// does that, and the docs build runs it. Set STEEP_EXPORT_DIR to record
// somewhere else:
//
//	STEEP_EXPORT_DIR=/tmp/previews STEEP_EXPORT_MODE=on go test -count 1 ./...
//
// The docs pages load the recordings as .webp files. To record other formats
// too, set DEMO_FORMATS to a comma-separated list of extensions, for example
// "gif,mp4".
package demo

import (
	"bytes"
	"image/color"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/render"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// look is the backdrop that a tour's window is framed on. It is a linear
// gradient, whose angle is in degrees clockwise from up, with a drop shadow
// under the window.
type look struct {
	angle  float64
	colors []color.Color
	shadow color.Color
}

var (
	// plum is the backdrop of most tours. It fades from bloom's plum to its
	// plum black, so the window stands out without the backdrop drawing the
	// eye.
	plum = look{
		angle:  160,
		colors: []color.Color{lipgloss.Color("#3a1835"), lipgloss.Color("#120c17")},
		shadow: color.NRGBA{R: 0x06, G: 0x03, B: 0x08, A: 0xd9},
	}

	// looks holds the backdrops of the tours that are shown most prominently,
	// on the homepage and the motion pages. They are brighter gradients of
	// bloom's petals.
	looks = map[string]look{
		"showcase": {
			angle:  135,
			colors: []color.Color{lipgloss.Color("#ff6f91"), lipgloss.Color("#ff9a8b"), lipgloss.Color("#ffc29b")},
			shadow: color.NRGBA{R: 0x2b, G: 0x13, B: 0x28, A: 0xb3},
		},
		"effects": {
			angle:  145,
			colors: []color.Color{lipgloss.Color("#a3284f"), lipgloss.Color("#2b1328")},
			shadow: color.NRGBA{R: 0x0d, G: 0x0a, B: 0x12, A: 0xd9},
		},
		"transitions": {
			angle:  145,
			colors: []color.Color{lipgloss.Color("#c4625a"), lipgloss.Color("#2b1328")},
			shadow: color.NRGBA{R: 0x0d, G: 0x0a, B: 0x12, A: 0xd9},
		},
	}
)

// quality is how closely the .webp of a tour matches it, from 0 to 100, for
// tours that show photos. The others are lossless, which is smaller for text, and
// for pictures made of half blocks too, as those are squares of one color. Only
// photos that the terminal draws at their full detail are many times larger.
var quality = map[string]int{"gallery": 80}

// Options returns the steep options for a w×h true color tour. When exporting
// is turned on, the tour is recorded to name.webp in docs/public/demos, where
// the docs pages load it from. The extra effects are drawn after the others,
// which [effects.Mouse] requires.
func Options(name string, w, h int, extra ...reel.Effect) []steep.Option {
	frame, ok := looks[name]
	if !ok {
		frame = plum
	}

	return []steep.Option{
		steep.WithWindowSize(w, h),
		// Relative to the test's package directory, _examples/<example>.
		steep.WithArtifacts("../../docs/public/demos"),
		steep.WithTimeout(20 * time.Second),
		// Longer than a busy machine takes between two frames of an animation,
		// or a tour would take it to be over.
		steep.WithSettle(400 * time.Millisecond),
		steep.WithColor(steep.ColorTrueColor),
		steep.WithRecording(reel.Profile{
			Outputs: reel.MustFiles(outputs(name)...),
			Render: []render.Option{
				render.WithWindowChrome(true),
				render.WithPadding(10),
				// The margin is as wide as the shadow's offset and blur
				// together, so that the image's edge doesn't cut the shadow
				// off.
				render.WithMargin(40),
				render.WithBackdrop(render.LinearGradient(frame.angle, frame.colors...)),
				render.WithShadow(0, 12, 28, frame.shadow),
				render.WithBorderRadius(10),
			},
			Effects: append([]reel.Effect{effects.Keys(time.Second), effects.Pause()}, extra...),
		}),
	}
}

// Recording reports whether the tours are being recorded, as "task
// docs:demos" does. They are if STEEP_EXPORT_MODE is on, always, or true.
// Exporting only on failure doesn't count.
var Recording = sync.OnceValue(func() bool {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("STEEP_EXPORT_MODE"))); v {
	case "on", "always":
		return true
	default:
		on, _ := strconv.ParseBool(v)
		return on
	}
})

// Hold returns how long a tour pauses on a screen, so that people can follow
// the recording. It returns d while [Recording], and 0 otherwise, so that the
// tests run quickly.
//
// Use it only for a pause that is for the viewer, for example before the next
// key press, with a wait guarding the step after. If an animation must finish
// before an assertion, or before the pointer goes to a spot that is still
// moving, sleep for the full time instead.
func Hold(d time.Duration) time.Duration {
	if Recording() {
		return d
	}
	return 0
}

// Spinning is for a snapshot taken while a petal loads, whose spinner can be
// at any frame. Snapshots show the glyphs of common spinners as "?", but two
// frames of [feedback.QuadGap] aren't among them, so this replaces those too.
//
// [feedback.QuadGap]: https://pkg.go.dev/bloomfx.dev/petals/feedback#QuadGap
func Spinning() snapshot.Option {
	return snapshot.WithTransform(func(b []byte) []byte {
		b = bytes.ReplaceAll(b, []byte("⠖"), []byte("?"))
		return bytes.ReplaceAll(b, []byte("⠲"), []byte("?"))
	})
}

// ResizeInBand makes h.Resize reach the program. The harness has no
// pseudo-terminal that could signal a resize, so this turns on in-band resize
// reports.
func ResizeInBand(t *testing.T, h *steep.Harness) {
	t.Helper()
	if _, err := h.Session().Write([]byte(ansi.SetModeInBandResize)); err != nil {
		t.Fatal(err)
	}
}

// outputs returns the files that a tour called name is recorded to:
// name.webp, and one for each extension in DEMO_FORMATS.
func outputs(name string) []string {
	out := []string{name + ".webp"}
	if q, ok := quality[name]; ok {
		out[0] += "?quality=" + strconv.Itoa(q)
	}
	for ext := range strings.SplitSeq(os.Getenv("DEMO_FORMATS"), ",") {
		if ext = strings.TrimPrefix(strings.TrimSpace(ext), "."); ext != "" && ext != "webp" {
			out = append(out, name+"."+ext)
		}
	}
	return out
}
