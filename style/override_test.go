// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"image/color"
	"reflect"
	"testing"

	"charm.land/lipgloss/v2"
)

// swatchesOf returns every swatch in p, by layer and then in the order
// of Ground.swatches.
func swatchesOf(p Palette) (out []Swatch) {
	p.each(func(s *Swatch) { out = append(out, *s) })
	return out
}

func TestOverrideReuse(t *testing.T) {
	t.Parallel()
	th := New(Derive(samples["dark"], DepthTrue))
	o := NewOverride(WithTone(Primary, Danger))
	a := th.On(Raised).With(o)
	if a != th.On(Raised).With(o) {
		t.Error("the same override of the same theme isn't the same scope")
	}
	if a.Layer() != Raised {
		t.Errorf("it moved to %v", a.Layer())
	}
	if a.On(Surface).Theme() != a.Theme() {
		t.Error("another layer loses the override")
	}
	if th.With(nil) != th.Scope {
		t.Error("a nil override changes the scope")
	}
	if th.Scope.With(o) == New(th.Palette()).With(o) {
		t.Error("two themes share a result")
	}
}

// An override keeps what it doesn't set, and an inner one wins over an
// outer one.
func TestOverrideKeeps(t *testing.T) {
	t.Parallel()
	th := New(Derive(samples["dark"], DepthTrue), WithBorder(lipgloss.DoubleBorder()))
	outer := th.With(NewOverride(WithTone(Primary, Danger), WithTone(Info, Warning)))
	inner := outer.With(NewOverride(WithTone(Primary, Success)))
	if got := inner.Theme().Border(); got != lipgloss.DoubleBorder() {
		t.Error("it lost the border")
	}
	if got, want := inner.ToneText(Primary), th.ToneText(Success); !reflect.DeepEqual(got, want) {
		t.Error("the inner tone doesn't win")
	}
	if got, want := inner.ToneText(Info), th.ToneText(Warning); !reflect.DeepEqual(got, want) {
		t.Error("it lost the outer tone")
	}
	if !reflect.DeepEqual(th.Palette(), Derive(samples["dark"], DepthTrue)) {
		t.Error("the theme itself changed")
	}
}

// TestWithToneDerived checks that moving the primary tone of a finished
// palette gives about what deriving it with that tone would. They aren't
// equal, because the finished colors are rounded, and a small difference can
// make a shade one step stronger.
func TestWithToneDerived(t *testing.T) {
	t.Parallel()
	near := map[Depth]float64{DepthTrue: 0.06, Depth256: 0.14, Depth16: 0} //nolint:exhaustive // Without color, attributes mark each tone.
	for name, c := range samples {
		if name == "mid-gray" {
			continue // light and dark text suit it equally, so rounding decides
		}
		for depth, most := range near {
			got := swatchesOf(retone(Derive(c, depth), Primary, Danger))
			c := c
			c.Primary = Red
			for i, w := range swatchesOf(Derive(c, depth)) {
				s := got[i]
				if same(s.Color, w.Color) || isRGB(s.Color) && isRGB(w.Color) &&
					rgbOf(s.Color).distance(rgbOf(w.Color)) < most {
					continue
				}
				t.Errorf("%s at %v: swatch %d is %v, want %v", name, depth, i, s, w)
			}
		}
	}
}

// A palette can lack the page's color, as an unpainted one from bubbletint
// does. Moving its primary tone still moves its selected rows.
func TestWithToneUnknownPage(t *testing.T) {
	t.Parallel()
	p := Derive(samples["dark"], DepthTrue)
	p.Page = nil
	was, got := p.SelectedRow.Fill, retone(p, Primary, Danger).SelectedRow.Fill
	if rgbOf(got.Color).lab().a <= rgbOf(was.Color).lab().a {
		t.Errorf("the selected row went from %v to %v, which isn't redder", was, got)
	}
}

func TestOverrideContrast(t *testing.T) {
	t.Parallel()
	for name, c := range samples {
		for _, d := range []Depth{DepthTrue, Depth256} {
			p := Derive(c, d)
			for _, tn := range Tones() {
				t.Run(name+"/"+d.String()+"/"+tn.String(), func(t *testing.T) {
					t.Parallel()
					checkContrast(t, retone(p, Primary, tn))
					checkContrast(t, retone(p, Danger, tn))
					for _, amount := range []float64{0.05, 0.2, 0.35, 0.5} {
						checkContrast(t, tint(p, tn, amount))
					}
				})
			}
		}
	}
}

func TestWithTint(t *testing.T) {
	t.Parallel()
	hue := func(c color.Color) float64 { o := rgbOf(c).lab(); return o.a }
	for name, c := range samples {
		p := Derive(c, DepthTrue)
		got := tint(p, Danger, 0.2)
		if got.Background.Fill.Color == nil {
			t.Errorf("%s: the tinted page isn't painted", name)
			continue
		}
		if hue(got.Background.Fill.Color) <= hue(c.Bg) {
			t.Errorf("%s: the page isn't redder", name)
		}
		if got.Depth != p.Depth {
			t.Errorf("%s: the depth is %v", name, got.Depth)
		}
	}
	for _, depth := range []Depth{Depth16, DepthNone} {
		p := Derive(samples["dark"], depth)
		if !reflect.DeepEqual(tint(p, Danger, 0.2), p) {
			t.Errorf("at %v, a tint changes the palette", depth)
		}
	}
	// Nothing can be mixed into a page of an unknown color.
	unknown := Derive(samples["dark"], DepthTrue)
	unknown.Page, unknown.Surface.Fill = nil, Swatch{}
	if !reflect.DeepEqual(tint(unknown, Danger, 0.2), unknown) {
		t.Error("a page of an unknown color is tinted")
	}
}

func TestWithStyles(t *testing.T) {
	t.Parallel()
	type button struct{ open, close string }
	type list struct{ mark string }
	th := New(Derive(samples["dark"], DepthTrue))
	add := func(s string) *Override {
		return NewOverride(WithStyles(func(_ Scope, b *button) { b.open += s; b.close = s }))
	}
	outer := th.With(add("a"))
	b, c := outer.With(add("b")), outer.With(add("c"))
	for _, tt := range []struct {
		sc   Scope
		want button
	}{
		{th.Scope, button{"", ""}},
		{outer, button{"a", "a"}},
		{b, button{"ab", "b"}},
		{c, button{"ac", "c"}},
		{b.On(Raised), button{"ab", "b"}},
	} {
		if got := Restyle(tt.sc, button{}); got != tt.want {
			t.Errorf("got %v, want %v", got, tt.want)
		}
	}
	if got := Restyle(b, list{"x"}); got != (list{"x"}) {
		t.Errorf("styles of another type became %v", got)
	}
}
