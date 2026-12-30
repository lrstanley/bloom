// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// truecolor returns the scope of a surface in a true color theme. The theme
// defines its own 16 colors, so all of its colors can be mixed.
func truecolor() style.Scope {
	var ansi [16]color.Color
	for i, hex := range []string{
		"#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
		"#414868", "#ff899d", "#9fe044", "#faba4a", "#8db0ff", "#c7a9ff", "#a4daff", "#c0caf5",
	} {
		ansi[i] = lipgloss.Color(hex)
	}
	return style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), ANSI: ansi, Paint: true,
	}, style.DepthTrue)).On(style.Surface)
}

// spinDepths returns a scope for each color depth that snapshots are
// drawn in.
func spinDepths() map[string]style.Scope {
	return map[string]style.Scope{
		"truecolor": truecolor(),
		"16":        style.New(style.Derive(style.Colors{}, style.Depth16)).Scope,
		"nocolor":   style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope,
	}
}

// gallery draws a row for each spin: its name, then its first four frames,
// then the same frames in a gradient of the primary and secondary tones.
// Each frame comes from a spinner that has spun for that long.
func gallery(sc style.Scope) bloom.Child {
	spins := allSpins()
	names := make([]string, 0, len(spins))
	for name := range spins {
		names = append(names, name)
	}
	slices.Sort(names)
	rows := make([]bloom.Child, 0, len(names))
	for _, name := range names {
		sp := spins[name]
		row := []bloom.Child{bloom.Fixed(12, bloom.Text(name))}
		for _, tones := range [][]style.Tone{{style.Primary}, {style.Primary, style.Secondary}} {
			for i := range 4 {
				s, _ := clocked("", SpinnerStylesFor(sc, sp, tones...))
				s.Start()
				s.now = func() time.Time { return s.started.Add(time.Duration(i) * sp.Every) }
				row = append(row, bloom.Fixed(sp.Width()+1, s))
			}
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(row...)))
	}
	return bloom.Column(rows...)
}

func TestSpinGallery(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, bloom.New().Render(70, len(allSpins()), gallery(sc)))
		})
	}
}

// variants draws one spinner of each kind, each in its own row.
func variants(sc style.Scope) bloom.Child {
	at := func(label string, st SpinnerStyles, d time.Duration) *Spinner {
		s, tick := clocked(label, st)
		s.Start()
		tick(d)
		return s
	}
	shimmering := DefaultSpinnerStyles(sc)
	shimmering.Shimmer = 1600 * time.Millisecond
	dotted := DefaultSpinnerStyles(sc)
	dotted.Ellipsis = true
	gradient := SpinnerStylesFor(sc, Scramble(6), style.Primary, style.Secondary)

	elapsed := at("Building bloom", DefaultSpinnerStyles(sc), 12*time.Second).ShowElapsed(0)
	slow := at("Waiting on the registry", SpinnerStylesFor(sc, Scanner(5), style.Info), 95*time.Second).
		ShowElapsed(0).SlowAfter(time.Minute)
	finished := func(o Outcome, label string) *Spinner {
		return at(label, DefaultSpinnerStyles(sc), 3*time.Second).ShowElapsed(0).Finish(o)
	}
	return bloom.Column(
		at("", DefaultSpinnerStyles(sc), 0),
		at("Loading", DefaultSpinnerStyles(sc), 160*time.Millisecond),
		at("Thinking", shimmering, 800*time.Millisecond),
		at("Thinking", dotted, 900*time.Millisecond),
		at("Fetching packages", gradient, 300*time.Millisecond),
		elapsed, slow,
		finished(Succeeded, "Built bloom"),
		finished(Failed, "Tests failed"),
		finished(Warned, "Built, with warnings"),
		finished(Canceled, "Canceled"),
		at("A label too long for the room it has", DefaultSpinnerStyles(sc), 0).ShowElapsed(0),
	)
}

func TestSpinnerVariants(t *testing.T) {
	t.Parallel()

	for name, sc := range spinDepths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, bloom.New().Render(32, 12, variants(sc)))
		})
	}
}
