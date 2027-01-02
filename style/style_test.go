// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"fmt"
	"image/color"
	"math"
	"reflect"
	"regexp"
	"testing"

	"bloomfx.dev/bloom/anim"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func hex(s string) color.Color {
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err != nil {
		panic(err)
	}
	return color.RGBA{R: r, G: g, B: b, A: 0xff}
}

func ansiOf(hexes ...string) (out [16]color.Color) {
	for i, h := range hexes {
		out[i] = hex(h)
	}
	return out
}

// samples are the color sets that tests derive palettes from. They include
// dark and light sets, one whose bright slots are mostly its grays
// (solarized), and sets where the terminal reported only its background
// and text.
var samples = map[string]Colors{
	"dark": {
		Bg: hex("#1a1b26"), Fg: hex("#c0caf5"),
		ANSI: ansiOf("#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
			"#414868", "#ff899d", "#9fe044", "#faba4a", "#8db0ff", "#c7a9ff", "#a4daff", "#c0caf5"),
	},
	"light": {
		Bg: hex("#eff1f5"), Fg: hex("#4c4f69"),
		ANSI: ansiOf("#5c5f77", "#d20f39", "#40a02b", "#df8e1d", "#1e66f5", "#ea76cb", "#179299", "#acb0be",
			"#6c6f85", "#de293e", "#49af3d", "#eea02d", "#456eff", "#fe85d8", "#2d9fa8", "#bcc0cc"),
	},
	"solarized": {
		Bg: hex("#002b36"), Fg: hex("#839496"),
		ANSI: ansiOf("#073642", "#dc322f", "#859900", "#b58900", "#268bd2", "#d33682", "#2aa198", "#eee8d5",
			"#002b36", "#cb4b16", "#586e75", "#657b83", "#839496", "#6c71c4", "#93a1a1", "#fdf6e3"),
	},
	"reported": {Bg: hex("#101010"), Fg: hex("#d0d0d0")},
	"black":    {Bg: hex("#000000"), Fg: hex("#ffffff")},
	"mid-gray": {Bg: hex("#707070"), Fg: hex("#ffffff")},
	"painted": {
		Bg: hex("#fafafa"), Fg: hex("#202020"), Paint: true,
	},
}

func contrast(a, b color.Color) float64 { return rgbOf(a).contrast(rgbOf(b)) }

// isRGB reports whether c is a color that the palette chose, rather than the
// terminal's default or one of its 16 colors.
func isRGB(c color.Color) bool {
	switch c.(type) {
	case nil, ansi.BasicColor:
		return false
	}
	return true
}

// TestDeriveContrast checks that text, marks and lines on every layer keep
// their minimum contrast with what they are drawn on.
func TestDeriveContrast(t *testing.T) {
	t.Parallel()
	for name, c := range samples {
		for _, d := range []Depth{DepthTrue, Depth256} {
			t.Run(name+"/"+d.String(), func(t *testing.T) {
				t.Parallel()
				checkContrast(t, Derive(c, d))
			})
		}
	}
}

// TestIndex256On checks that a color which has to change to be readable keeps
// its hue, and that one that is readable already stays as it is.
func TestIndex256On(t *testing.T) {
	t.Parallel()
	page := rgbOf(hex("#d0d0d0"))
	red := rgbOf(hex("#d7005f"))
	got := rgbOf(index256On(red, page, minColor))
	if c := got.contrast(page); c < minColor {
		t.Errorf("%v has a contrast of %.2f", got.color(), c)
	}
	if o := got.lab(); o.a < 2*math.Abs(o.b) {
		t.Errorf("red became %v", got.color())
	}
	if got, want := index256On(red, white, minColor), index256(red); got != want {
		t.Errorf("readable red changed from %v to %v", want, got)
	}
	// Nothing has that much contrast with a light gray, and black has the most.
	if got, want := index256On(red, page, 21), index256(black); got != want {
		t.Errorf("got %v, want black, %v", got, want)
	}
}

// checkContrast checks the contrast on every layer of p.
func checkContrast(t *testing.T, p Palette) {
	t.Helper()
	const slack = 0.08 // for rounding to 8 bits per channel
	for _, l := range Layers() {
		g := p.On(l)
		fill := g.Fill.Color
		if fill == nil {
			fill = p.Page
		}
		check := func(what string, s Swatch, under color.Color, floor float64) {
			t.Helper()
			if !isRGB(s.Color) || !isRGB(under) {
				return
			}
			if got := contrast(s.Color, under); got < floor-slack {
				t.Errorf("%s: %s: contrast %.2f, want at least %.2f", l, what, got, floor)
			}
		}
		check("text", g.Text, fill, minText)
		check("muted", g.Muted, fill, minText)
		check("subtle", g.Subtle, fill, minSubtle)
		check("line", g.Line, fill, minLine)
		check("on control", g.OnControl, g.Control.Color, minText)
		check("on inset", g.OnInset, g.Inset.Color, minText)
		check("danger on inset", g.OnInsetDanger, g.Inset.Color, minColor)
		for _, tn := range Tones() {
			ts := g.Tone(tn)
			check(tn.String()+" text", ts.Text, fill, minColor)
			check(tn.String()+" on fill", ts.OnFill, ts.Fill.Color, minColor)
			check(tn.String()+" on soft", ts.OnSoft, ts.Soft.Color, minColor)
		}
	}
}

// TestDeriveShades checks that the layers differ from the background and
// from each other, and that the states of a layer differ from the layer. It
// checks true color and 256 colors.
func TestDeriveShades(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256} {
		for name, c := range samples {
			t.Run(d.String()+"/"+name, func(t *testing.T) {
				t.Parallel()
				p := Derive(c, d)
				bg := p.Background.Fill.Color
				if bg == nil {
					bg = c.Bg
					if d == Depth256 {
						bg = index256(rgbOf(c.Bg))
					}
				}
				for _, l := range []Layer{Surface, Raised, Overlay, Inset, SelectedRow} {
					if same(p.On(l).Fill.Color, bg) {
						t.Errorf("%s is drawn the same as the background", l)
					}
					if !New(p).On(l).Shaded() {
						t.Errorf("%s isn't shaded", l)
					}
				}
				if same(p.Raised.Fill.Color, p.Overlay.Fill.Color) {
					t.Error("overlay is drawn the same as raised")
				}
				if same(p.Surface.Fill.Color, p.Raised.Fill.Color) {
					t.Error("raised is drawn the same as surface")
				}
				for _, l := range Layers() {
					g := p.On(l)
					fill := g.Fill.Color
					if fill == nil {
						fill = bg
					}
					for what, s := range map[string]Swatch{"hover": g.Hover, "active": g.Active, "selected": g.Selected} {
						if same(s.Color, fill) {
							t.Errorf("%s: %s is drawn the same as the layer", l, what)
						}
					}
					if same(g.Hover.Color, g.Active.Color) {
						t.Errorf("%s: hover is drawn the same as active", l)
					}
				}
				if d == Depth256 {
					p.each(func(s *Swatch) {
						if _, ok := s.Color.(color.RGBA); ok {
							t.Errorf("swatch %v isn't fitted to 256 colors", s.Color)
						}
					})
				}
			})
		}
	}
}

// TestLayerSteps checks that each layer is at least the minimum distance
// from the one under it, on both light and dark pages. It allows for
// rounding to 8 bits per channel.
func TestLayerSteps(t *testing.T) {
	t.Parallel()
	pages := map[string][2]string{
		"latte":           {"#eff1f5", "#4c4f69"},
		"solarized-light": {"#fdf6e3", "#657b83"},
		"gruvbox-light":   {"#fbf1c7", "#3c3836"},
		"github-light":    {"#ffffff", "#24292f"},
		"frappe":          {"#303446", "#c6d0f5"},
		"tokyonight":      {"#1a1b26", "#c0caf5"},
		"dracula":         {"#282a36", "#f8f8f2"},
	}
	const rounding = 0.003
	for name, page := range pages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := Derive(Colors{Bg: hex(page[0]), Fg: hex(page[1]), Paint: true}, DepthTrue)
			steps := []struct {
				from, to Layer
				least    float64
			}{
				{Background, Surface, minSurfaceStep},
				{Surface, Raised, minRaisedStep},
				{Raised, Overlay, minOverlayStep},
			}
			for _, st := range steps {
				d := rgbOf(p.On(st.from).Fill.Color).distance(rgbOf(p.On(st.to).Fill.Color))
				if d < st.least-rounding {
					t.Errorf("%s is %.4f off %s, want at least %.4f", st.to, d, st.from, st.least)
				}
			}
		})
	}
}

// TestIndex256Gray checks that a dark gray-blue snaps to a gray, which it
// looks like, rather than to navy, which a match by RGB can give.
func TestIndex256Gray(t *testing.T) {
	t.Parallel()
	raised := Derive(samples["dark"], DepthTrue).Raised.Fill.Color
	got := rgbOf(index256(rgbOf(raised)))
	if c := got.chroma(); c > 0.05 {
		t.Errorf("raised %v snaps to %v, chroma %.3f", raised, got.color(), c)
	}
}

// TestDeriveFlat checks that layers with flat surfaces don't count as
// shaded, so that widgets draw lines instead.
func TestDeriveFlat(t *testing.T) {
	t.Parallel()
	c := samples["dark"]
	c.Flat = true
	th := New(Derive(c, DepthTrue))
	for _, l := range []Layer{Surface, Raised, Overlay} {
		if th.On(l).Shaded() {
			t.Errorf("%s is shaded with flat surfaces", l)
		}
	}
}

// TestDeriveBasic checks the palettes for 16 colors and for none. They must
// use only the terminal's own colors, shade nothing, and use attributes and
// lines instead.
func TestDeriveBasic(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		c    Colors
		d    Depth
	}{
		{"16", samples["dark"], Depth16},
		{"16-unknown", Colors{}, Depth16},
		{"unknown-true", Colors{}, DepthTrue},
		{"none", samples["dark"], DepthNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := Derive(tc.c, tc.d)
			mono := tc.d == DepthNone
			p.each(func(s *Swatch) {
				if isRGB(s.Color) || (mono && s.Color != nil) {
					t.Errorf("swatch has color %v", s.Color)
				}
			})
			th := New(p)
			for _, l := range Layers() {
				if th.On(l).Shaded() {
					t.Errorf("%s is shaded", l)
				}
			}
			if !th.On(Raised).Box(Idle).GetBorderTop() {
				t.Error("a dialog's box has no line")
			}
			if p.Background.Primary.OnFill.Attr&Reverse == 0 {
				t.Error("a solid fill isn't reversed")
			}
			if p.SelectedRow.Text.Attr&Reverse == 0 {
				t.Error("text on the selected row isn't reversed")
			}
			if mono && p.Background.Danger.Text.Attr == 0 {
				t.Error("danger text has nothing to mark it")
			}
		})
	}
}

// TestDeriveSolarizedBright checks that a tone whose bright slot is gray
// uses its normal slot.
func TestDeriveSolarizedBright(t *testing.T) {
	t.Parallel()
	c := samples["solarized"]
	d := newDeriver(c, DepthTrue)
	if got := d.tones[Primary].c; got.chroma() < 0.06 {
		t.Errorf("primary is gray: %v", got.color())
	}
}

func TestDeriveSlots(t *testing.T) {
	t.Parallel()
	c := samples["dark"]
	c.Primary, c.Secondary = Green, Cyan
	p := Derive(c, DepthTrue)
	want := newDeriver(c, DepthTrue).tones[Success].c.color()
	if got := p.Background.Primary.Fill.Color; !same(got, want) {
		t.Errorf("primary is %v, want the green slot %v", got, want)
	}
}

// TestDeriveUnknownSlots checks the palette for a terminal that reported its
// background and text, but none of its 16 colors. Tones must use the
// terminal's own slots, with solid fills in reverse video. Surfaces must
// still be shaded.
func TestDeriveUnknownSlots(t *testing.T) {
	t.Parallel()
	p := Derive(samples["reported"], DepthTrue)
	ts := p.Background.Danger
	if ts.Text.Color != ansi.Red {
		t.Errorf("danger text is %v, want the terminal's red", ts.Text.Color)
	}
	if ts.OnFill.Attr&Reverse == 0 {
		t.Error("danger's fill isn't reversed")
	}
	if !isRGB(ts.Soft.Color) {
		t.Error("danger's soft fill isn't shaded")
	}
	if !New(p).On(Raised).Shaded() {
		t.Error("raised isn't shaded")
	}
}

var roleTag = regexp.MustCompile(`^(-|@[a-z0-9$-]+(:[a-z]+)*|[a-z0-9$-]+(:[a-z]+)*(@[a-z0-9$-]+(:[a-z]+)*)?)$`)

// TestPaletteTags checks that every field of a palette has a role tag, so
// that a source that maps by the tags fills in every field.
func TestPaletteTags(t *testing.T) {
	t.Parallel()
	var walk func(reflect.Type, string)
	walk = func(rt reflect.Type, path string) {
		for f := range rt.Fields() {
			tag, ok := f.Tag.Lookup("role")
			name := path + "." + f.Name
			switch {
			case !ok:
				t.Errorf("%s has no role tag", name)
				continue
			case !roleTag.MatchString(tag):
				t.Errorf("%s: role tag %q doesn't parse", name, tag)
			}
			if f.Type.Kind() == reflect.Struct && f.Type != reflect.TypeFor[Swatch]() {
				walk(f.Type, name)
			}
		}
	}
	walk(reflect.TypeFor[Palette](), "Palette")
}

func TestSwatchesCount(t *testing.T) {
	t.Parallel()
	var g Ground
	n := 0
	var count func(reflect.Type)
	count = func(rt reflect.Type) {
		for f := range rt.Fields() {
			switch ft := f.Type; {
			case ft == reflect.TypeFor[Swatch]():
				n++
			case ft.Kind() == reflect.Struct:
				count(ft)
			}
		}
	}
	count(reflect.TypeFor[Ground]())
	if got := len(g.swatches()); got != n {
		t.Errorf("swatches returns %d, want every one of the %d", got, n)
	}
}

func render(st lipgloss.Style) string { return st.Render("x") }

// TestToneStates checks that each state looks different from idle at every
// depth. It also checks that disabled wins over hover and focus, and that
// invalid uses the danger tone.
func TestToneStates(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256, Depth16, DepthNone} {
		th := New(Derive(samples["dark"], d))
		for _, l := range []Layer{Background, Raised} {
			s := th.On(l)
			for _, tn := range Tones() {
				for _, v := range Variants() {
					idle := render(s.Tone(tn, v, Idle))
					for _, st := range []State{Hover, Focus, Active} {
						if v == Link && st == Active {
							continue // the same as hover
						}
						if got := render(s.Tone(tn, v, st)); got == idle {
							t.Errorf("%s/%s: %s %s: %s looks the same as idle", d, l, tn, v, st)
						}
					}
					dis := render(s.Tone(tn, v, Disabled))
					if got := render(s.Tone(tn, v, Disabled|Hover|Focus)); got != dis {
						t.Errorf("%s/%s: %s %s: hover and focus show while disabled", d, l, tn, v)
					}
					if got := render(s.Tone(tn, v, Invalid)); got != render(s.Tone(Danger, v, Idle)) {
						t.Errorf("%s/%s: %s %s: invalid isn't danger", d, l, tn, v)
					}
				}
			}
		}
	}
}

func TestRowAndField(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth16, DepthNone} {
		th := New(Derive(samples["light"], d))
		if render(th.Row(Selected|Focus)) == render(th.Row(Idle)) {
			t.Errorf("%s: the selected row doesn't show", d)
		}
		if render(th.Row(Selected)) == render(th.Row(Selected|Focus)) && d != DepthNone {
			t.Errorf("%s: an unfocused list's selection isn't quieter", d)
		}
		if render(th.Field(Idle)) == render(lipgloss.NewStyle()) {
			t.Errorf("%s: a field doesn't show", d)
		}
		for _, l := range []Layer{Background, Surface, Raised} {
			sc := th.On(l)
			if render(sc.Row(Selected|Focus|Hover)) == render(sc.Row(Selected|Focus)) {
				t.Errorf("%s/%s: a selected row under the pointer doesn't show", d, l)
			}
			if render(sc.Row(Selected|Hover)) == render(sc.Row(Selected)) && d != DepthNone {
				t.Errorf("%s/%s: an unfocused list's selection under the pointer doesn't show", d, l)
			}
			if render(sc.Field(Focus)) == render(sc.Field(Idle)) {
				t.Errorf("%s/%s: a focused field with no border doesn't show", d, l)
			}
			if render(sc.Field(Invalid|Focus)) == render(sc.Field(Invalid)) {
				t.Errorf("%s/%s: a focused invalid field doesn't show its focus", d, l)
			}
		}
	}
}

// TestFrame checks that a frame's border shows in its tone, at every depth
// and on every layer, even where a box's border is hidden.
func TestFrame(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256, Depth16, DepthNone} {
		th := New(Derive(samples["dark"], d))
		for _, l := range []Layer{Background, Surface, Raised, Overlay} {
			sc := th.On(l)
			f := sc.Frame(Warning, Idle)
			if !f.GetBorderTop() || f.GetBorderStyle() == lipgloss.HiddenBorder() {
				t.Errorf("%s/%s: the frame's line doesn't show", d, l)
			}
			if d == DepthTrue && f.GetBorderTopForeground() != sc.ToneText(Warning).GetForeground() {
				t.Errorf("%s/%s: the frame's line isn't in its tone", d, l)
			}
			if d == DepthTrue && sc.Frame(Neutral, Focus).GetBorderTopForeground() != sc.ToneText(Primary).GetForeground() {
				t.Errorf("%s/%s: a focused neutral frame isn't primary", d, l)
			}
		}
	}
}

// TestOnto checks that text drawn on a fill keeps its own color and takes
// the fill's background.
func TestOnto(t *testing.T) {
	t.Parallel()
	th := New(Derive(samples["dark"], DepthTrue))
	sc := th.On(Inset)
	got := Onto(sc.Subtle(), sc.Field(Idle))
	if got.GetForeground() != sc.Subtle().GetForeground() || got.GetBackground() != sc.Field(Idle).GetBackground() {
		t.Error("Onto didn't keep the text's color on the fill's background")
	}
	raised := th.On(Raised)
	if f := raised.Filled(raised.Muted()); f.GetBackground() != raised.Fill().GetBackground() || f.GetForeground() != raised.Muted().GetForeground() {
		t.Error("Filled didn't draw muted text on the layer's fill")
	}
}

func TestMotion(t *testing.T) { //nolint:paralleltest // sets the program's motion
	th := New(Default().p)
	if tr := th.Motion(MotionDialog); !tr.Enabled() || !tr.Move {
		t.Errorf("dialog motion = %+v, want it to move", tr)
	}
	if tr := th.Motion(MotionPopup); tr.Move {
		t.Error("a popup moves; it should only fade")
	}
	reduced := New(th.p, WithMotion(anim.Reduced))
	if tr := reduced.Motion(MotionDialog); tr.Move || tr.Duration >= th.Motion(MotionDialog).Duration {
		t.Errorf("reduced dialog motion = %+v", tr)
	}
	if tr := New(th.p, WithMotion(anim.Off)).Motion(MotionToast); tr.Enabled() {
		t.Errorf("motion off still animates: %+v", tr)
	}

	anim.SetMotion(anim.Off)
	defer anim.SetMotion(anim.Full)
	if tr := th.Motion(MotionToast); tr.Enabled() {
		t.Error("the program's motion off doesn't turn the theme's off")
	}
}

func TestMemo(t *testing.T) {
	t.Parallel()
	n := 0
	build := Memo(func(*Theme) int { n++; return n })
	a, b := New(Palette{}), New(Palette{})
	build(a)
	build(a)
	if n != 1 {
		t.Errorf("built %d times for one theme", n)
	}
	build(b)
	build(a)
	if n != 2 {
		t.Errorf("built %d times for two themes in turn", n)
	}
	for range recentSize {
		build(New(Palette{}))
	}
	n = 0
	build(a)
	if n != 1 {
		t.Error("a theme from long ago is still kept")
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for got, want := range map[string]string{
		(Selected | Hover).String(): "hover|selected",
		Idle.String():               "idle",
		Danger.String():             "danger",
		Outline.String():            "outline",
		SelectedRow.String():        "selected-row",
		Depth256.String():           "256",
		(Bold | Reverse).String():   "bold|reverse",
		MotionToast.String():        "toast",
		Black.String():              "black",
		BrightWhite.String():        "bright-white",
		(BrightWhite + 1).String():  "slot(16)",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if len(States()) != 6 || States()[5] != Invalid {
		t.Errorf("States() = %v", States())
	}
}

func BenchmarkDerive(b *testing.B) {
	c := samples["dark"]
	for b.Loop() {
		_ = Derive(c, Depth256)
	}
}

func BenchmarkTone(b *testing.B) {
	th := New(Derive(samples["dark"], DepthTrue))
	for b.Loop() {
		_ = th.Tone(Danger, Soft, Hover)
	}
}

// TestSelectedOnSelected checks something selected on the selected row, such
// as a chosen tab in it. It must still differ from the row at every depth.
// That must also hold for a palette that draws it the same as the row, as
// one scanned from bubbletint's roles does.
func TestSelectedOnSelected(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256, Depth16, DepthNone} {
		for name, c := range samples {
			p := Derive(c, d)
			check := func(what string, th *Theme) {
				t.Helper()
				sr := th.On(SelectedRow)
				if render(sr.Row(Selected|Focus)) == render(sr.Fill()) {
					t.Errorf("%s/%s: %s: a selected row on the selected row doesn't show", d, name, what)
				}
				if render(sr.Tone(Primary, Ghost, Selected)) == render(sr.Tone(Primary, Ghost, Idle)) {
					t.Errorf("%s/%s: %s: a selected ghost on the selected row doesn't show", d, name, what)
				}
			}
			check("derived", New(p))
			p.SelectedRow.Selected = p.SelectedRow.Fill
			th := New(p)
			check("scanned", th)
			if got := th.Palette().SelectedRow.Selected; !same(got.Color, p.SelectedRow.Active.Color) || got.Attr != p.SelectedRow.Active.Attr {
				t.Errorf("%s/%s: selected on the selected row is %v, want its active shade", d, name, got)
			}
		}
	}
}

// TestNoReverseUnderline checks that no style is both reversed and
// underlined. Lip Gloss draws the spaces of underlined text without reverse
// video, which leaves holes in a reversed fill. It also checks that a solid
// fill in reverse video still shows hover and press where its color is the
// terminal's own.
//
// TODO: drop the reverse-and-underline check once a Lip Gloss release
// includes https://github.com/charmbracelet/lipgloss/pull/795. Keep the
// checks that states differ.
func TestNoReverseUnderline(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256, Depth16, DepthNone} {
		for name, c := range samples {
			th := New(Derive(c, d))
			check := func(what string, st lipgloss.Style) {
				t.Helper()
				if st.GetReverse() && st.GetUnderline() {
					t.Errorf("%s/%s: %s is reversed and underlined", d, name, what)
				}
			}
			for _, l := range Layers() {
				s := th.On(l)
				for _, st := range []State{Idle, Hover, Focus, Active, Selected, Hover | Focus, Selected | Focus, Selected | Hover} {
					check(fmt.Sprintf("%s row %s", l, st), s.Row(st))
					check(fmt.Sprintf("%s field %s", l, st), s.Field(st))
					for _, tn := range Tones() {
						for _, v := range Variants() {
							check(fmt.Sprintf("%s %s %s %s", l, tn, v, st), s.Tone(tn, v, st))
						}
					}
				}
			}
			for _, l := range Layers() {
				s := th.On(l)
				for _, tn := range Tones() {
					idle, hover, active := render(s.Tone(tn, Solid, Idle)), render(s.Tone(tn, Solid, Hover)), render(s.Tone(tn, Solid, Active))
					if hover == idle || active == idle || active == hover {
						t.Errorf("%s/%s: %s: solid %s doesn't show its hover and press apart", d, name, l, tn)
					}
					// With no color, there are too few attributes to tell
					// every pair of states apart. A focused part shows its
					// focus and whether it is selected. It doesn't show the
					// difference between hover and press, because a press
					// only lasts as long as a click.
					mono := d == DepthNone
					if !mono && render(s.Tone(tn, Solid, Hover|Focus)) == render(s.Tone(tn, Solid, Active|Focus)) {
						t.Errorf("%s/%s: %s: a focused solid %s doesn't show its hover and press apart", d, name, l, tn)
					}
					for _, v := range Variants() {
						for _, st := range []State{Idle, Hover, Active, Selected} {
							if render(s.Tone(tn, v, st|Focus)) == render(s.Tone(tn, v, st)) {
								t.Errorf("%s/%s: %s: %s %s %s hides its focus", d, name, l, tn, v, st)
							}
						}
						if render(s.Tone(tn, v, Selected|Focus)) == render(s.Tone(tn, v, Idle)) {
							t.Errorf("%s/%s: %s: a selected, focused %s %s looks idle", d, name, l, tn, v)
						}
						focus := render(s.Tone(tn, v, Focus))
						if !mono && (render(s.Tone(tn, v, Hover|Focus)) == focus || render(s.Tone(tn, v, Active|Focus)) == focus) {
							t.Errorf("%s/%s: %s: a focused %s %s doesn't show its hover or press", d, name, l, tn, v)
						}
					}
				}
			}
		}
	}
}

// TestFieldFallbacks checks that an invalid field keeps the danger color
// with 16 colors. It also checks that a field is underlined on a flat,
// unpainted layer, where its inset can't show.
func TestFieldFallbacks(t *testing.T) {
	t.Parallel()
	th := New(Derive(samples["dark"], Depth16))
	if got := th.Palette().Background.OnInsetDanger.Color; got == nil {
		t.Error("an invalid field has no color with 16 colors")
	}
	// If the inset of a raised layer rounds to the page's color, the inset
	// must keep that color. Left unset, it would show the layer's own fill.
	near := Derive(Colors{Bg: hex("#101010"), Fg: hex("#ffffff")}, DepthTrue)
	for _, l := range Layers() {
		if g := near.On(l); g.Fill.Color != nil && g.Inset.Color == nil {
			t.Errorf("%s: its inset takes the layer's fill", l)
		}
	}

	c := samples["dark"]
	c.Flat = true
	flat := New(Derive(c, DepthTrue))
	for _, l := range []Layer{Background, Surface, Raised, Overlay} {
		if !flat.On(l).Field(Idle).GetUnderline() {
			t.Errorf("%s: a field on a flat layer isn't underlined", l)
		}
	}
}

// TestInsetFocusContrast checks the focus shade of a field, as the terminal
// draws it. The field's text and the danger text of an invalid value must be
// as readable as on the plain inset, or reach their minimum contrast. Focus
// must still show. The palettes are ones where the selected shade alone
// would fail.
func TestInsetFocusContrast(t *testing.T) {
	t.Parallel()
	red := color.RGBA{0xca, 0, 0, 0xff}
	white := Colors{Bg: color.Black, Fg: color.White, Flat: true, Paint: true}
	white.ANSI[4], white.ANSI[12], white.ANSI[1], white.ANSI[9] = color.White, color.White, red, red
	gray := Colors{Bg: lipgloss.Color("#888888"), Fg: lipgloss.Color("#252525"), Flat: true, Paint: true}
	gray.ANSI[4], gray.ANSI[12] = lipgloss.Color("#001830"), lipgloss.Color("#001830")
	gray.ANSI[1], gray.ANSI[9] = lipgloss.Color("#441010"), lipgloss.Color("#441010")
	for name, c := range map[string]Colors{"white primary": white, "gray": gray} {
		for _, d := range []Depth{DepthTrue, Depth256} {
			g := Derive(c, d).Background
			well, focus := rgbOf(g.Inset.Color), rgbOf(g.InsetFocus.Color)
			for what, ink := range map[string]Swatch{"text": g.OnInset, "danger": g.OnInsetDanger} {
				floor := min(minColor, rgbOf(ink.Color).contrast(well))
				if what == "text" {
					floor = min(minFg, rgbOf(ink.Color).contrast(well))
				}
				if got := rgbOf(ink.Color).contrast(focus); got < floor-0.01 {
					t.Errorf("%s/%s: %s on the focus well: contrast %.2f, want at least %.2f", name, d, what, got, floor)
				}
			}
			if same(g.InsetFocus.Color, g.Inset.Color) && g.InsetFocus.Attr == 0 {
				t.Errorf("%s/%s: a focus well drawn as the well has nothing else to show focus", name, d)
			}
		}
	}
}

// TestUnsetStateSwatches checks a palette written by hand that doesn't set
// SelectedHover or InsetFocus. A hovered selected row must look like a plain
// selected row, and a focused field like a plain field.
func TestUnsetStateSwatches(t *testing.T) {
	t.Parallel()
	p := Derive(samples["dark"], DepthTrue)
	for _, l := range Layers() {
		p.On(l).SelectedHover, p.On(l).InsetFocus = Swatch{}, Swatch{}
	}
	th := New(p)
	if got := th.Row(Selected | Focus | Hover).GetBackground(); got != th.Row(Selected|Focus).GetBackground() {
		t.Errorf("selected row under the pointer = %v, want the selection", got)
	}
	if got := th.Field(Focus).GetBackground(); got != th.Field(Idle).GetBackground() {
		t.Errorf("focused field = %v, want the well", got)
	}
}

// TestSoftShaded checks that SoftShaded is true only where the soft fill, in
// the given state, differs from the layer.
func TestSoftShaded(t *testing.T) {
	t.Parallel()
	for _, d := range []Depth{DepthTrue, Depth256, Depth16, DepthNone} {
		th := New(Derive(samples["dark"], d))
		for _, l := range Layers() {
			if got, want := th.On(l).SoftShaded(Neutral, Idle), d < Depth16; got != want {
				t.Errorf("%s/%s: SoftShaded = %v, want %v", d, l, got, want)
			}
		}
	}

	// With the hover shade unset, a hovered part has no fill, even though it
	// has one at rest.
	p := Derive(samples["dark"], DepthTrue)
	p.On(Raised).Tone(Neutral).SoftHover = Swatch{}
	sc := New(p).On(Raised)
	if !sc.SoftShaded(Neutral, Idle) || sc.SoftShaded(Neutral, Hover) {
		t.Errorf("unset hover shade: SoftShaded idle %v, hover %v", sc.SoftShaded(Neutral, Idle), sc.SoftShaded(Neutral, Hover))
	}
}

// TestFocused checks that Focused marks every style, whatever attributes it
// already has, so that a widget's own parts show focus as a tone does.
func TestFocused(t *testing.T) {
	t.Parallel()

	plain := lipgloss.NewStyle()
	type attrs struct{ underline, italic, reverse bool }
	tests := []struct {
		name string
		in   lipgloss.Style
		want attrs
	}{
		{"plain", plain, attrs{underline: true}},
		{"reversed", plain.Reverse(true), attrs{italic: true, reverse: true}},
		{"underlined", plain.Underline(true), attrs{underline: true, italic: true}},
		// Already italic, so reverse video and underline swap.
		{"italic reversed", plain.Italic(true).Reverse(true), attrs{underline: true, italic: true}},
		{"italic underlined", plain.Italic(true).Underline(true), attrs{italic: true, reverse: true}},
		// First made legible, which replaces the underline with italic. Then
		// the reverse video becomes an underline.
		{"reversed underlined", plain.Reverse(true).Underline(true), attrs{underline: true, italic: true}},
	}
	for _, tt := range tests {
		got := Focused(tt.in)
		if a := (attrs{got.GetUnderline(), got.GetItalic(), got.GetReverse()}); a != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, a, tt.want)
		}
	}
}

// TestDistance checks the ends of the scale, and that red and green are closer
// than they look to most people.
func TestDistance(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		a, b     color.Color
		from, to float64
	}{
		{hex("#7aa2f7"), hex("#7aa2f7"), 0, 0},
		{hex("#000000"), hex("#ffffff"), 0.999, 1.001},
		{nil, lipgloss.NoColor{}, 0, 0},
		{hex("#ff0000"), hex("#0000ff"), 0.3, 0.6},
		{hex("#d04040"), hex("#808020"), 0.01, 0.08},
	} {
		got := Distance(c.a, c.b)
		if got < c.from || got > c.to {
			t.Errorf("%v and %v: got %.3f, want %.3f to %.3f", c.a, c.b, got, c.from, c.to)
		}
		if back := Distance(c.b, c.a); back != got {
			t.Errorf("%v and %v: %v one way and %v the other", c.a, c.b, got, back)
		}
	}
	a, b := hex("#d04040"), hex("#808020")
	if all := rgbOf(a).distance(rgbOf(b)); all < 2*Distance(a, b) {
		t.Errorf("red and green are %.3f apart, and %.3f for the color-blind", all, Distance(a, b))
	}
}

// TestHasColor checks that HasColor is false for nil and for NoColor.
func TestHasColor(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		c    color.Color
		want bool
	}{{nil, false}, {lipgloss.NoColor{}, false}, {lipgloss.Color("#ff0000"), true}, {lipgloss.Red, true}} {
		if got := HasColor(c.c); got != c.want {
			t.Errorf("HasColor(%#v) = %v, want %v", c.c, got, c.want)
		}
	}
}

func TestGuard(t *testing.T) {
	t.Parallel()
	under := rgbOf(hex("#b542c7"))
	green := rgbOf(hex("#00c040"))
	// It can't be light enough, but it can be dark enough and still be green.
	if got := green.guard(under, 4.5); got == black || got == white || got.contrast(under) < 4.5 {
		t.Errorf("got %v, with a contrast of %.2f", got, got.contrast(under))
	}
	if got := green.guard(under, 21); got != white {
		t.Errorf("got %v, and not the one with the most contrast", got)
	}
}

func TestReadable(t *testing.T) {
	t.Parallel()

	for _, bg := range []string{"#000000", "#1a1b26", "#3b4261", "#777777", "#c8d3f5", "#ffffff"} {
		for _, fg := range []string{"#565f89", "#f7768e", "#9ece6a", "#e0af68", "#0000ff", "#ffff00", "#777777"} {
			for _, ratio := range []float64{3, 4.5} {
				got := Readable(hex(fg), hex(bg), ratio)
				if c := rgbOf(got).contrast(rgbOf(hex(bg))); c < ratio {
					t.Errorf("%s on %s: got %v, with a contrast of %.2f, want %v", fg, bg, got, c, ratio)
				}
				if rgbOf(hex(fg)).contrast(rgbOf(hex(bg))) >= ratio && got != hex(fg) {
					t.Errorf("%s on %s is readable, but was changed to %v", fg, bg, got)
				}
			}
		}
	}
	// It's changed no more than it has to be.
	was, now := hex("#565f89"), Readable(hex("#565f89"), hex("#1a1b26"), 4.5)
	if c := rgbOf(now).contrast(rgbOf(hex("#1a1b26"))); c > 4.7 || Distance(was, now) > 0.2 {
		t.Errorf("%v was changed to %v, with a contrast of %.2f", was, now, c)
	}
	// The most contrast that gray has is less than 7.
	if got := Readable(hex("#777777"), hex("#777777"), 7); rgbOf(got) != black {
		t.Errorf("on gray: got %v, want black", got)
	}
	for _, c := range [][2]color.Color{
		{nil, hex("#000000")},
		{hex("#000000"), nil},
		{lipgloss.NoColor{}, hex("#000000")},
		{ansi.Blue, hex("#000000")},
		{hex("#000000"), ansi.IndexedColor(4)},
	} {
		if got := Readable(c[0], c[1], 4.5); got != c[0] {
			t.Errorf("%v on %v: got %v, want it unchanged", c[0], c[1], got)
		}
	}
}
