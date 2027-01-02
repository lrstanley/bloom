// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"errors"
	"image/color"
	"reflect"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// source is a [Source] that fills a palette with p, or returns err. The styles
// example checks that bubbletint's roles are one.
type source struct {
	p    Palette
	prof colorprofile.Profile
	err  error
}

type darkness bool

func (d darkness) Dark() bool { return bool(d) }

func (s source) Profile() colorprofile.Profile { return s.prof }
func (s source) Palette() darkness             { return darkness(s.p.Dark) }

func (s source) Scan(dst any) error {
	p, ok := dst.(*Palette)
	if !ok {
		return errors.New("not a palette")
	}
	// Scan doesn't set the fields that have no role.
	depth, dark := p.Depth, p.Dark
	*p = s.p
	p.Depth, p.Dark = depth, dark
	return s.err
}

func TestFrom(t *testing.T) {
	t.Parallel()
	for name, prof := range map[string]colorprofile.Profile{"dark": colorprofile.ANSI256, "light": colorprofile.ANSI} {
		want := New(Derive(samples[name], DepthOf(prof)), WithBorder(lipgloss.ThickBorder()))
		got, err := From(source{p: want.Palette(), prof: prof}, WithBorder(lipgloss.ThickBorder()))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Palette(), want.Palette()) || got.Border() != want.Border() {
			t.Errorf("%s: the theme isn't the source's", name)
		}
	}
	fail := errors.New("unknown role")
	if th, err := From(source{err: fail}); !errors.Is(err, fail) || th != nil {
		t.Errorf("got %v and %v, want no theme and the source's error", th, err)
	}
}

func TestWithToneColor(t *testing.T) {
	t.Parallel()
	orange, navy, gray := hex("#ff5f00"), hex("#101040"), hex("#808080")
	for name, c := range samples {
		for _, d := range []Depth{DepthTrue, Depth256} {
			p := Derive(c, d)
			for _, tn := range Tones() {
				for _, col := range []color.Color{orange, navy, gray, color.White} {
					checkContrast(t, recolor(p, tn, col))
				}
			}
			if t.Failed() {
				t.Fatalf("with %s at %v", name, d)
			}
		}
	}

	p := Derive(samples["dark"], DepthTrue)
	got := recolor(p, Primary, orange)
	if got.Raised.Primary.Fill.Color != orange {
		t.Errorf("the fill is %v, want the color itself", got.Raised.Primary.Fill.Color)
	}
	if got.Background.Selected == p.Background.Selected || got.SelectedRow.Fill == p.SelectedRow.Fill {
		t.Error("selected rows keep the tint of the old primary tone")
	}
	if !reflect.DeepEqual(got.Background.Danger, p.Background.Danger) {
		t.Error("another tone changed")
	}
	if got := recolor(p, Info, ansi.Green).Background.Info.Text.Color; got != color.Color(ansi.Green) {
		t.Errorf("the terminal's green became %v", got)
	}
	if !reflect.DeepEqual(recolor(p, Primary, nil), p) {
		t.Error("a nil color changes the palette")
	}
}

// With 16 colors, a tone takes the look of the one with the closest hue.
func TestWithToneColorBasic(t *testing.T) {
	t.Parallel()
	p := Derive(Colors{}, Depth16)
	for col, want := range map[string]Tone{
		"#ff0000": Danger, "#ffd000": Warning, "#00c040": Success, "#00b0c0": Info,
		"#3060ff": Primary, "#b040e0": Secondary, "#808080": Neutral,
	} {
		if got := recolor(p, Primary, hex(col)); !reflect.DeepEqual(got, retone(p, Primary, want)) {
			t.Errorf("%s isn't drawn as %v", col, want)
		}
	}
	none := Derive(Colors{}, DepthNone)
	if !reflect.DeepEqual(recolor(none, Primary, hex("#ff0000")), none) {
		t.Error("a color changes a palette without any")
	}
}

func TestLerp(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256} {
		for from, a := range samples {
			for to, b := range samples {
				x, y := New(Derive(a, d)), New(Derive(b, d), WithBorder(lipgloss.ThickBorder()))
				if Lerp(x, y, 0) != x || Lerp(x, y, 1) != y {
					t.Fatal("a fade doesn't start and end at its themes")
				}
				for i := 1; i < 10; i++ {
					mid := Lerp(x, y, float64(i)/10)
					checkContrast(t, mid.Palette())
					if mid.Border() != y.Border() || mid.Depth() != d {
						t.Errorf("the border or depth isn't that of the new theme")
					}
				}
				if t.Failed() {
					t.Fatalf("from %s to %s at %v", from, to, d)
				}
			}
		}
	}
}

// A fade leaves and arrives without a jump, also for colors with less contrast
// than Derive gives them, which are up to whoever wrote the palette.
func TestLerpEnds(t *testing.T) {
	t.Parallel()
	a, b := Derive(samples["dark"], DepthTrue), Derive(samples["painted"], DepthTrue)
	a.Background.Fill = Swatch{Color: a.Page}
	a.Background.Muted.Color, b.Raised.Text.Color = hex("#303040"), hex("#d0d0d0")
	for at, want := range map[float64]Palette{0.001: a, 0.999: b} {
		got := swatchesOf(lerp(a, b, at))
		for i, w := range swatchesOf(want) {
			if isRGB(got[i].Color) && isRGB(w.Color) && rgbOf(got[i].Color).distance(rgbOf(w.Color)) > 0.02 {
				t.Errorf("at %v, swatch %d is %v, want about %v", at, i, got[i].Color, w.Color)
			}
		}
	}
}

// Nothing is between two themes that the terminal picks the colors of.
func TestLerpBasic(t *testing.T) {
	t.Parallel()
	dark := New(Derive(samples["dark"], DepthTrue))
	for _, d := range []Depth{Depth16, DepthNone} {
		a, b := New(Derive(samples["dark"], d)), New(Derive(samples["light"], d))
		if Lerp(a, b, 0.1) != b || Lerp(dark, b, 0.1) != b || Lerp(b, dark, 0.1) != dark {
			t.Errorf("a fade at %v isn't at its end", d)
		}
	}
}
