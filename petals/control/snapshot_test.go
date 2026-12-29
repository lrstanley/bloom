// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"bloomfx.dev/petals/feedback"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true.

// states draws a button in st in each state worth drawing, over a few rows.
func states(st ButtonStyles) bloom.Child {
	at := time.Unix(0, 0)
	clock := func() time.Time { return at }
	var f bloom.Focus
	btn := func(label string) *Button {
		b := NewButton(label).Styles(st).FocusFrom(&f)
		b.now = clock
		return b
	}
	save := key.New("app.save", "save", "ctrl+s")

	focused := btn("Focused")
	f.Set(focused.ID())
	hovered := btn("Hovered")
	hovered.hovered = true
	pressed := btn("Pressed")
	pressed.down = true
	loading := btn("Loading").Glyph("▶")
	loading.SetLoading(true)
	held := btn("Hold to delete").Hold(time.Second)
	held.startHold(holdMouse)
	at = at.Add(500 * time.Millisecond)

	return bloom.Column(
		bloom.Row(btn("Idle"), hovered, focused, pressed).Gap(1),
		bloom.Row(btn("Run").Glyph("▶").Key(save), btn("Save").Key(save.WithKeys("s")).Mnemonic(true)).Gap(1),
		bloom.Row(btn("Off").Disabled(true), btn("Deploy").Status(feedback.Denied, "no"), btn("Maybe").Key(save).Status(feedback.Unknown, "")).Gap(1),
		bloom.Row(loading, held).Gap(1),
	)
}

func TestButtonVariants(t *testing.T) {
	t.Parallel()

	themes := []struct {
		name string
		sc   style.Scope
	}{
		{"16", style.Default().Scope},
		{"none", style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope},
	}
	for _, th := range themes {
		for _, v := range style.Variants() {
			t.Run(th.name+"-"+v.String(), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New().Render(64, 4, states(ButtonStylesFor(th.sc, style.Primary, v))))
			})
		}
		t.Run(th.name+"-boxed", func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, bloom.New().Render(64, 12, states(BoxedButtonStylesFor(th.sc, style.Primary, style.Outline))))
		})
	}
}

func TestButtonTones(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope
	rows := make([]bloom.Child, 0, len(style.Variants()))
	for _, v := range style.Variants() {
		var row []bloom.Child
		for _, tn := range style.Tones() {
			row = append(row, NewButton(tn.String()).Styles(ButtonStylesFor(sc, tn, v)))
		}
		rows = append(rows, bloom.Row(row...).Gap(1))
	}
	snapshot.RequireEqual(t, bloom.New().Render(80, 5, bloom.Column(rows...)))
}

func TestButtonNarrow(t *testing.T) {
	t.Parallel()

	b := NewButton("Deploy to production").Glyph("▶").Key(key.New("app.deploy", "deploy", "ctrl+d"))
	snapshot.RequireEqual(t, bloom.New().Render(12, 1, b))
}

// choices draws two choices in st: one focused, with the pointer over an
// option, and one disabled. If across is set, they're laid out across.
func choices(st ChoiceStyles, across bool) bloom.Child {
	focused := NewChoice(strategies()...).Styles(st).Across(across).Select(1)
	focused.Focus()
	focused.hovered = 3
	disabled := NewChoice(strategies()...).Styles(st).Across(across).Select(1).Disabled(true)
	return bloom.Column(focused, disabled).Gap(1)
}

func TestChoiceLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range ChoiceLooks() {
			for _, across := range []bool{false, true} {
				always := look == Segments || look == Cycle
				if always && across {
					continue // always across
				}
				for _, w := range []int{64, 28} {
					way := "down"
					if across || always {
						way = "across"
					}
					t.Run(fmt.Sprintf("%s-%s-%s-%d", depth, look, way, w), func(t *testing.T) {
						t.Parallel()
						snapshot.RequireEqual(t, bloom.New().Render(w, 0, choices(ChoiceStylesFor(sc, look, style.Primary), across)))
					})
				}
			}
		}
	}
}

// The thumb of segments is drawn halfway between the option it left and the
// one it's going to, over the labels between them.
func TestChoiceMidSlide(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		t.Run(depth, func(t *testing.T) {
			t.Parallel()
			st := ChoiceStylesFor(sc, Segments, style.Primary)
			st.Slide = style.Transition{Duration: time.Second}
			at := time.Unix(0, 0)
			c := NewChoice(strategies()...).Styles(st)
			c.now = func() time.Time { return at }
			c.choose(3)
			at = at.Add(time.Second / 2)
			snapshot.RequireEqual(t, bloom.New().Render(48, 1, c))
		})
	}
}

// toggles draws toggles in st in each state worth drawing: each value,
// focused with and without a label, under the pointer, kept from being
// changed by a status, and disabled. A toggle with a detail and a
// group follow.
func toggles(st ToggleStyles) bloom.Child {
	tg := func(label string) *Toggle { return newToggle(label, Brackets).Styles(st) }
	focused := tg("Focused").SetState(Checked)
	focused.Focus()
	bare := tg("").SetState(Checked)
	bare.Focus()
	hovered := tg("Hovered")
	hovered.hovered = true
	return bloom.Column(
		bloom.Row(tg("Checked").SetState(Checked), tg("Off"), tg("Mixed").SetState(Mixed)).Gap(2),
		bloom.Row(focused, hovered, bare).Gap(2),
		bloom.Row(tg("Denied").Status(feedback.Denied, "admins only"), tg("Disabled").SetState(Checked).Disabled(true)).Gap(2),
		tg("Notify").Detail("when a deploy fails or is promoted to production"),
		NewGroup(tg("All"), tg("One").SetState(Checked), tg("Two")),
	)
}

func TestToggleLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range ToggleLooks() {
			for _, w := range []int{64, 28} {
				t.Run(fmt.Sprintf("%s-%s-%d", depth, look, w), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, bloom.New().Render(w, 0, toggles(ToggleStylesFor(sc, look, style.Primary))))
				})
			}
		}
	}
}

// Trailing toggles have their switch at the right edge.
func TestToggleTrailingLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		t.Run(depth, func(t *testing.T) {
			t.Parallel()
			tg := func(label string) *Toggle {
				return NewSwitch(label).Styles(ToggleStylesFor(sc, Pill, style.Primary)).Trailing(true)
			}
			focused := tg("Focused").SetState(Checked)
			focused.Focus()
			snapshot.RequireEqual(t, bloom.New().Render(40, 0, bloom.Column(
				tg("Git blame").Detail("Show who last changed the cursor's line"),
				focused,
				tg("Denied").Status(feedback.Denied, "admins only"),
				NewGroup(tg("All"), tg("One").SetState(Checked), tg("Two")),
			)))
		})
	}
}

// A switch's knob is drawn halfway from off to on.
func TestToggleMidSlide(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range ToggleLooks() {
			if !look.Switch() {
				continue
			}
			t.Run(depth+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				st := ToggleStylesFor(sc, look, style.Primary)
				st.Slide = style.Transition{Duration: time.Second}
				at := time.Unix(0, 0)
				tg := newToggle("Wrap", look).Styles(st)
				tg.now = func() time.Time { return at }
				tg.Flip()
				at = at.Add(time.Second / 2)
				snapshot.RequireEqual(t, bloom.New().Render(20, 1, tg))
			})
		}
	}
}

// sliders draws sliders in look, on sc, in each state worth drawing: at
// rest, focused, dragged, a range with its end focused, a gradient, and
// disabled.
func sliders(sc style.Scope, look SliderLook, vertical bool) bloom.Child {
	mk := func(s *Slider, tones ...style.Tone) *Slider {
		return s.Styles(SliderStylesFor(sc, look, tones...)).Vertical(vertical).ShowValue(true)
	}
	focused := mk(NewSlider()).Label("Focused").SetValue(33)
	focused.Focus()
	dragged := mk(NewSlider()).Label("Dragged").SetValue(71)
	dragged.grab.on = true
	span := mk(NewRange()).Label("Range").SetRange(21, 64)
	span.Focus()
	span.activate(thumbTo)
	all := []bloom.Child{
		mk(NewSlider()).Label("Idle").SetValue(50).TickEvery(25), focused, dragged, span,
		mk(NewSlider(), style.Info, style.Warning, style.Danger).Label("Heat").SetValue(86),
		mk(NewSlider()).Label("Off").SetValue(40).Disabled(true),
	}
	if vertical {
		return bloom.Row(all...).Gap(1)
	}
	return bloom.Column(all...).Gap(1)
}

func TestSliderLooks(t *testing.T) {
	t.Parallel()

	scopes := depths()
	// The bar's thumb moves in eighths only in colors that can be mixed, which
	// the others don't have.
	scopes["mixed"] = style.New(style.Derive(style.Colors{
		Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		ANSI: [16]color.Color{
			lipgloss.Color("#15161e"), lipgloss.Color("#f7768e"), lipgloss.Color("#9ece6a"), lipgloss.Color("#e0af68"),
			lipgloss.Color("#7aa2f7"), lipgloss.Color("#bb9af7"), lipgloss.Color("#7dcfff"), lipgloss.Color("#a9b1d6"),
			lipgloss.Color("#414868"), lipgloss.Color("#f7768e"), lipgloss.Color("#9ece6a"), lipgloss.Color("#e0af68"),
			lipgloss.Color("#7aa2f7"), lipgloss.Color("#bb9af7"), lipgloss.Color("#7dcfff"), lipgloss.Color("#c0caf5"),
		},
	}, style.DepthTrue)).Scope
	for depth, sc := range scopes {
		for _, look := range SliderLooks() {
			for _, size := range []bloom.Size{{W: 48, H: 14}, {W: 22, H: 14}} {
				t.Run(fmt.Sprintf("%s-%s-across-%d", depth, look, size.W), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, bloom.New().Render(size.W, size.H, sliders(sc, look, false)))
				})
			}
			for _, size := range []bloom.Size{{W: 56, H: 14}, {W: 56, H: 6}} {
				t.Run(fmt.Sprintf("%s-%s-down-%d", depth, look, size.H), func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, bloom.New().Render(size.W, size.H, sliders(sc, look, true)))
				})
			}
		}
	}
}

// ratings draws ratings in look, on sc, in each state worth drawing: at
// rest, focused, with the pointer over a higher and a lower score, with half
// steps, read-only with a count, and disabled.
func ratings(sc style.Scope, look RatingLook) bloom.Child {
	mk := func(v float64) *Rating {
		return NewRating().Styles(RatingStylesFor(sc, look, look.Tone())).SetValue(v).ShowValue(true)
	}
	focused, higher, lower := mk(3), mk(2), mk(4)
	focused.Focus()
	higher.hover, lower.hover = 4, 2
	return bloom.Column(
		mk(3), focused, higher, lower, mk(3.5).Half(true),
		mk(4.4).ReadOnly(true).Count(1284), mk(3).Disabled(true),
	)
}

func TestRatingLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range RatingLooks() {
			for _, w := range []int{24, 10} {
				t.Run(fmt.Sprintf("%s-%s-%d", depth, look, w), func(t *testing.T) {
					t.Parallel()
					// The dots are characters that spinners are made of.
					snapshot.RequireEqual(t, bloom.New().Render(w, 7, ratings(sc, look)), snapshot.WithSpinners(true))
				})
			}
		}
	}
}
